package qjs

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/tetratelabs/wazero/api"
)

// ProxyRegistry stores Go functions that can be called from JavaScript.
// It provides thread-safe registration and retrieval of functions with automatic ID generation.
type ProxyRegistry struct {
	nextID   uint64
	mu       sync.RWMutex
	proxies  map[uint64]any
	contexts map[uint32]*Context
}

// NewProxyRegistry creates a new thread-safe proxy registry.
func NewProxyRegistry() *ProxyRegistry {
	return &ProxyRegistry{
		proxies:  make(map[uint64]any),
		contexts: make(map[uint32]*Context),
	}
}

// Register adds a function to the registry and returns its unique ID.
// This method is thread-safe and can be called concurrently.
func (r *ProxyRegistry) Register(fn any) uint64 {
	if fn == nil {
		return 0
	}

	id := atomic.AddUint64(&r.nextID, 1)
	r.mu.Lock()
	r.proxies[id] = fn
	r.mu.Unlock()

	return id
}

// Get retrieves a function by its ID.
// Returns the function and true if found, nil and false otherwise.
// This method is thread-safe and can be called concurrently.
func (r *ProxyRegistry) Get(id uint64) (any, bool) {
	if id == 0 {
		return nil, false
	}

	r.mu.RLock()
	fn, ok := r.proxies[id]
	r.mu.RUnlock()

	return fn, ok
}

// Unregister removes a function from the registry by its ID.
// Returns true if the function was found and removed, false otherwise.
// This method is thread-safe and can be called concurrently.
func (r *ProxyRegistry) Unregister(id uint64) bool {
	if id == 0 {
		return false
	}

	r.mu.Lock()

	_, exists := r.proxies[id]
	if exists {
		delete(r.proxies, id)
	}

	r.mu.Unlock()

	return exists
}

// Len returns the number of registered functions.
// This method is thread-safe.
func (r *ProxyRegistry) Len() int {
	r.mu.RLock()
	count := len(r.proxies)
	r.mu.RUnlock()

	return count
}

// Clear removes all registered functions from the registry.
// This method is thread-safe.
func (r *ProxyRegistry) Clear() {
	r.mu.Lock()
	r.proxies = make(map[uint64]any)
	r.contexts = make(map[uint32]*Context)
	r.mu.Unlock()
}

func (r *ProxyRegistry) registerContext(raw uint32, ctx *Context) {
	r.mu.Lock()
	if r.contexts == nil {
		r.contexts = make(map[uint32]*Context)
	}
	r.contexts[raw] = ctx
	r.mu.Unlock()
}

func (r *ProxyRegistry) contextByPointer(raw uint32) (*Context, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if ctx, ok := r.contexts[raw]; ok {
		return ctx, true
	}

	if len(r.contexts) == 1 {
		for _, ctx := range r.contexts {
			return ctx, true
		}
	}

	return nil, false
}

// JsFunctionProxy is the Go host function that will be imported by the WASM module.
// It corresponds to the following C declaration:
//
//	__attribute__((import_module("env"), import_name("jsFunctionProxy")))
//	extern JSValue jsFunctionProxy(JSContext *ctx, JSValueConst this, int argc, JSValueConst *argv);
//
// Parameters:
//   - ctx: 	JSContext pointer
//   - this: 	JSValueConst this (the "this" value)
//   - argc: 	int argc (number of arguments)
//   - argv: 	pointer to argv (an array of JSValueConst/JSValue, each 8 bytes - uint64)
type JsFunctionProxy = func(
	ctx context.Context,
	module api.Module,
	jsCtx uint32,
	thisVal uint64,
	argc uint32,
	argv uint32,
) (rs uint64)

var (
	jsProxyParamTypes  = []api.ValueType{api.ValueTypeI32, api.ValueTypeI64, api.ValueTypeI32, api.ValueTypeI32}
	jsProxyResultTypes = []api.ValueType{api.ValueTypeI64}
)

func hostProxyFunction(proxy JsFunctionProxy) api.GoModuleFunc {
	return func(ctx context.Context, mod api.Module, stack []uint64) {
		stack[0] = proxy(
			ctx,
			mod,
			api.DecodeU32(stack[0]),
			stack[1],
			api.DecodeU32(stack[2]),
			api.DecodeU32(stack[3]),
		)
	}
}

func sharedProxyFunction(ctx context.Context, mod api.Module, stack []uint64) {
	stack[0] = sharedFuncProxy(
		ctx,
		mod,
		api.DecodeU32(stack[0]),
		stack[1],
		api.DecodeU32(stack[2]),
		api.DecodeU32(stack[3]),
	)
}

// createFuncProxyWithRegistry creates a WASM function proxy that bridges JavaScript function calls to Go functions.
// It handles parameter extraction, error recovery, and result conversion between JS and Go.
func createFuncProxyWithRegistry(registry *ProxyRegistry) JsFunctionProxy {
	return func(
		_ context.Context,
		module api.Module,
		jsCtx uint32,
		thisVal uint64,
		argc uint32,
		argv uint32,
	) (rs uint64) {
		var this *This

		defer func() {
			if r := recover(); r != nil {
				rs = recoverProxyPanic(registry, jsCtx, this, r)
			}
		}()

		var goFunc Function
		goFunc, this = getProxyFuncParams(registry, module.Memory(), thisVal, argc, argv)

		result, err := goFunc(this)
		if err != nil {
			return this.context.ThrowError(err).Raw()
		}

		return validateAndReturnResult(this, result)
	}
}

func recoverProxyPanic(registry *ProxyRegistry, jsCtx uint32, this *This, recovered any) (rs uint64) {
	defer func() {
		if recover() != nil {
			rs = jsMKVal(jsTagUndefined, 0)
		}
	}()

	if this == nil {
		ctx, ok := registry.contextByPointer(jsCtx)
		if !ok {
			return jsMKVal(jsTagUndefined, 0)
		}

		this = &This{context: ctx}
	}

	return handlePanicRecovery(this, recovered)
}

// handlePanicRecovery handles panics during Go function execution.
func handlePanicRecovery(this *This, r any) uint64 {
	recoveredErr := newProxyErr(0, r)
	if this.isAsync && this.promise != nil {
		errVal := this.context.NewError(recoveredErr)
		rejectErr := this.promise.Reject(errVal)

		return this.context.ThrowError(combineErrors(recoveredErr, rejectErr)).Raw()
	}

	return this.context.ThrowError(recoveredErr).Raw()
}

// validateAndReturnResult validates the function result and handles JavaScript exceptions.
func validateAndReturnResult(this *This, result *Value) uint64 {
	if this.context.HasException() {
		panic(this.context.Exception())
	}

	if result == nil {
		return jsMKVal(jsTagUndefined, 0)
	}

	return result.Raw()
}

// getProxyFuncParams extracts and validates parameters for proxy function calls.
// It parses WASM memory to extract function ID, context, arguments, and async information.
func getProxyFuncParams(
	registry *ProxyRegistry,
	mem api.Memory,
	thisRef uint64,
	argc uint32,
	argv uint32,
) (Function, *This) {
	if argc < 4 {
		panic(fmt.Errorf("qjs: proxy call with %d arguments", argc))
	}

	functionHandle := readProxyWord(mem, argv)
	jsContextHandle := readProxyWord(mem, argv+8)
	isAsync := readProxyWord(mem, argv+16)

	goFunc, goContext := retrieveGoResources(registry, functionHandle, jsContextHandle)
	this := &This{
		context: goContext,
		Value:   goContext.NewValue(NewHandle(goContext.runtime, thisRef)),
		isAsync: isAsync != 0,
	}

	if this.isAsync {
		this.promise = goContext.NewValue(NewHandle(goContext.runtime, readProxyWord(mem, argv+24)))
	}

	argCount := int(argc) - 4
	if argCount <= len(this.argBuf) {
		this.args = this.argBuf[:argCount]
	} else {
		this.args = make([]*Value, argCount)
	}

	for i := range argCount {
		this.args[i] = goContext.cloneValueFromRaw(readProxyWord(mem, argv+32+uint32(i)*8))
	}

	return goFunc, this
}

func readProxyWord(mem api.Memory, offset uint32) uint64 {
	word, ok := mem.ReadUint64Le(offset)
	if !ok {
		panic(fmt.Errorf("qjs: proxy read out of bounds at %d", offset))
	}

	return word
}

// retrieveGoResources retrieves and validates Go function and context from the registry.
func retrieveGoResources(
	registry *ProxyRegistry,
	functionHandle uint64,
	jsContextHandle uint64,
) (Function, *Context) {
	// Retrieve and validate function
	fn, _ := registry.Get(functionHandle)
	goFunc, _ := fn.(Function)
	jsContext, _ := registry.Get(jsContextHandle)
	goContext, _ := jsContext.(*Context)

	return goFunc, goContext
}
