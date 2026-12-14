package qjs

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	wsp1 "github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed qjs.wasm
var wasmBytes []byte

var (
	// cachePrimed records that cachedRuntimeConfig points at a warmed compilation
	// cache. The compiled module itself is deliberately not retained: wazero >= 1.12
	// binds function type IDs to the compiling runtime's store, so a module cached
	// here could not be instantiated elsewhere anyway.
	cachePrimed         bool
	cachedRuntimeConfig wazero.RuntimeConfig
	cachedBytesHash     uint64
	compilationMutex    sync.Mutex
)

// Runtime wraps a QuickJS WebAssembly runtime with memory management.
//
// A Runtime is not safe for concurrent use. It and its Context, Value, Atom, and
// Handle values must be driven from a single goroutine. Background work on another
// goroutine is fine, but bring the result back and make every runtime call,
// including promise resolution, on the owning goroutine.
//
// This is a hard constraint rather than a missing lock: wazero's api.Function.Call
// is documented as not goroutine safe, and host callbacks invoked from inside wasm
// re-enter Go on the same goroutine, so a plain mutex would deadlock on the first
// synchronous SetFunc call.
type Runtime struct {
	wrt      wazero.Runtime
	module   api.Module
	malloc   api.Function
	free     api.Function
	mem      *Mem
	option   Option
	handle   *Handle
	context  *Context
	registry *ProxyRegistry
	freed    atomic.Bool
}

func createGlobalCompiledModule(
	ctx context.Context,
	closeOnContextDone bool,
	disableBuildCache bool,
	cacheDir string,
	quickjsWasmBytes ...[]byte,
) (err error) {
	// Protect global compilation state with mutex
	compilationMutex.Lock()
	defer compilationMutex.Unlock()

	var qjsBytes []byte
	if len(quickjsWasmBytes) > 0 && len(quickjsWasmBytes[0]) > 0 {
		qjsBytes = quickjsWasmBytes[0]
	} else {
		qjsBytes = wasmBytes
	}

	// Calculate hash of the bytes to check if we need to recompile
	currentHash := hashBytes(qjsBytes)

	// Check if we need to compile or recompile
	if !cachePrimed || cachedBytesHash != currentHash || disableBuildCache {
		var cache wazero.CompilationCache
		if cacheDir == "" {
			cache = wazero.NewCompilationCache()
		} else if cache, err = wazero.NewCompilationCacheWithDir(cacheDir); err != nil {
			return fmt.Errorf("failed to create compilation cache with dir %s: %w", cacheDir, err)
		}

		cachedRuntimeConfig = wazero.
			NewRuntimeConfig().
			WithCompilationCache(cache).
			WithCloseOnContextDone(closeOnContextDone)
		wrt := wazero.NewRuntimeWithConfig(ctx, cachedRuntimeConfig)
		// The throwaway runtime only warms the shared compilation cache, so close it
		// rather than leaking a runtime per recompile.
		defer func() { _ = wrt.Close(ctx) }()

		// Prime the shared cache; the module handle is not kept.
		if _, err = wrt.CompileModule(ctx, qjsBytes); err != nil {
			return fmt.Errorf("failed to compile qjs module: %w", err)
		}

		cachePrimed = true
		cachedBytesHash = currentHash
	}

	return nil
}

// New creates a QuickJS runtime with optional configuration.
func New(options ...Option) (runtime *Runtime, err error) {
	defer func() {
		rerr := AnyToError(recover())
		if rerr != nil {
			runtime = nil
			err = fmt.Errorf("failed to create QJS runtime: %w", rerr)
		}
	}()

	proxyRegistry := NewProxyRegistry()

	option, err := getRuntimeOption(proxyRegistry, options...)
	if err != nil {
		return nil, fmt.Errorf("failed to get runtime options: %w", err)
	}

	if err := createGlobalCompiledModule(
		option.Context,
		option.CloseOnContextDone,
		option.DisableBuildCache,
		option.CacheDir,
		option.QuickJSWasmBytes,
	); err != nil {
		return nil, fmt.Errorf("failed to create global compiled module: %w", err)
	}

	runtime = &Runtime{
		option:   option,
		context:  &Context{Context: option.Context},
		registry: proxyRegistry,
	}

	runtime.wrt = wazero.NewRuntimeWithConfig(
		option.Context,
		cachedRuntimeConfig,
	)

	// wazero >= v1.12 resolves import signatures by per-store FunctionTypeID, so a
	// CompiledModule produced on another runtime carries foreign type IDs and fails
	// instantiation with a signature mismatch. Compile on this runtime instead; the
	// shared CompilationCache above keeps it a cache hit.
	moduleBytes := wasmBytes
	if len(option.QuickJSWasmBytes) > 0 {
		moduleBytes = option.QuickJSWasmBytes
	}

	instanceModule, err := runtime.wrt.CompileModule(option.Context, moduleBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to compile qjs module for runtime: %w", err)
	}

	if _, err := wsp1.Instantiate(option.Context, runtime.wrt); err != nil {
		return nil, fmt.Errorf("failed to instantiate WASI: %w", err)
	}

	if _, err := runtime.wrt.NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithFunc(option.ProxyFunction).
		Export("jsFunctionProxy").
		Instantiate(option.Context); err != nil {
		return nil, fmt.Errorf("failed to setup host module: %w", err)
	}

	fsConfig := wazero.
		NewFSConfig().
		WithDirMount(runtime.option.CWD, "/")
	if runtime.module, err = runtime.wrt.InstantiateModule(
		option.Context,
		instanceModule,
		wazero.NewModuleConfig().
			WithStartFunctions(option.StartFunctionName).
			WithSysWalltime().
			WithSysNanotime().
			WithSysNanosleep().
			WithFSConfig(fsConfig).
			WithStdout(option.Stdout).
			WithStderr(option.Stderr),
	); err != nil {
		return nil, fmt.Errorf("failed to instantiate module: %w", err)
	}

	runtime.initializeRuntime()

	return runtime, nil
}

func (r *Runtime) Raw() uint64 {
	return r.handle.raw
}

// FreeQJSRuntime frees the QJS runtime.
// Freeing twice is undefined behavior in QuickJS, so a repeated call panics with
// ErrRuntimeAlreadyFreed instead of reaching the WASM side.
func (r *Runtime) FreeQJSRuntime() {
	if r == nil {
		return
	}

	if r.freed.Load() {
		panic(fmt.Errorf("failed to free QJS runtime: %w", ErrRuntimeAlreadyFreed))
	}

	r.freed.Store(true)

	defer func() {
		err := AnyToError(recover())
		if err != nil {
			panic(fmt.Errorf("failed to free QJS runtime: %w", err))
		}
	}()

	r.Call("QJS_Free", r.handle.raw)
}

// Mem returns the WebAssembly memory interface for this runtime.
func (r *Runtime) Mem() *Mem {
	return r.mem
}

// String returns a string representation of the runtime.
func (r *Runtime) String() string {
	return fmt.Sprintf("QJSRuntime: %p", r)
}

// Close cleanly shuts down the runtime and frees all associated resources.
func (r *Runtime) Close() {
	if r == nil {
		return
	}

	// Free the runtime unless it was already released through FreeQJSRuntime.
	if r.handle != nil && !r.freed.Load() {
		r.FreeQJSRuntime()
	}

	r.handle = nil

	// Close WASM module
	if r.module != nil {
		_ = r.module.Close(r.context)
		r.module = nil
	}

	// Clear references
	if r.context != nil {
		r.context = nil
	}

	if r.registry != nil {
		r.registry.Clear()
		r.registry = nil
	}

	// Clear function references
	r.malloc = nil
	r.free = nil
	r.mem = nil
}

// Load executes a JavaScript file in the runtime's context.
func (r *Runtime) Load(file string, flags ...EvalOptionFunc) (*Value, error) {
	return r.context.Load(file, flags...)
}

// Eval executes JavaScript code in the runtime's context.
func (r *Runtime) Eval(file string, flags ...EvalOptionFunc) (*Value, error) {
	return r.context.Eval(file, flags...)
}

// Compile compiles JavaScript code to bytecode without executing it.
func (r *Runtime) Compile(file string, flags ...EvalOptionFunc) ([]byte, error) {
	return r.context.Compile(file, flags...)
}

// Context returns the JavaScript execution context for this runtime.
func (r *Runtime) Context() *Context {
	return r.context
}

// Call invokes a WebAssembly function by name with the given arguments.
func (r *Runtime) Call(name string, args ...uint64) *Handle {
	return NewHandle(r, r.call(name, args...))
}

// Malloc allocates memory in the WebAssembly linear memory and return a pointer to it.
func (r *Runtime) Malloc(size uint64) uint64 {
	ptrs, err := r.malloc.Call(r.context, size)
	if err != nil {
		panic(fmt.Errorf("failed to allocate memory: %w", err))
	}

	return ptrs[0]
}

// FreeHandle releases memory allocated in WebAssembly linear memory.
func (r *Runtime) FreeHandle(ptr uint64) {
	if _, err := r.free.Call(r.context, ptr); err != nil {
		panic(fmt.Errorf("failed to free memory: %w", err))
	}
}

// FreeJsValue frees a JavaScript value in the QuickJS runtime.
func (r *Runtime) FreeJsValue(val uint64) {
	r.Call("QJS_FreeValue", r.context.Raw(), val)
}

// NewBytesHandle creates a handle for byte data in WebAssembly memory.
func (r *Runtime) NewBytesHandle(b []byte) *Handle {
	if len(b) == 0 {
		return nil
	}

	ptr := r.Malloc(uint64(len(b)))
	r.mem.MustWrite(uint32(ptr), b)

	return NewHandle(r, ptr)
}

// NewStringHandle creates a handle for string data with null termination.
func (r *Runtime) NewStringHandle(v string) *Handle {
	// Allocate len+1 for null terminator
	ptr := r.Malloc(uint64(len(v) + 1))

	// Write string data
	r.mem.MustWrite(uint32(ptr), []byte(v))
	// Add null terminator
	r.mem.MustWrite(uint32(ptr)+uint32(len(v)), []byte{0})

	return NewHandle(r, ptr)
}

// initializeRuntime sets up the runtime components after module instantiation.
func (r *Runtime) initializeRuntime() {
	r.malloc = r.module.ExportedFunction("malloc")
	r.free = r.module.ExportedFunction("free")
	r.mem = &Mem{mem: r.module.Memory()}
	r.handle = r.Call(
		"New_QJS",
		uint64(r.option.MemoryLimit),
		uint64(r.option.MaxStackSize),
		uint64(r.option.MaxExecutionTime),
		uint64(r.option.GCThreshold),
	)

	r.context.handle = r.Call("QJS_GetContext", r.handle.raw)
	r.context.runtime = r
}

func (r *Runtime) call(name string, args ...uint64) uint64 {
	fn := r.module.ExportedFunction(name)
	if fn == nil {
		panic(fmt.Errorf("WASM function %s not found", name))
	}

	results, err := fn.Call(r.context, args...)
	if err != nil {
		stack := debug.Stack()
		panic(fmt.Errorf("failed to call %s: %w\nstack: %s", name, err, stack))
	}

	if len(results) == 0 {
		return 0
	}

	return results[0]
}

// Pool manages a collection of reusable QuickJS runtimes.
type Pool struct {
	pools      chan *Runtime
	size       int
	option     Option
	setupFuncs []func(*Runtime) error
	mu         sync.Mutex
}

// NewPool creates a new runtime pool with the specified size and configuration.
func NewPool(size int, option Option, setupFuncs ...func(*Runtime) error) *Pool {
	if size <= 0 {
		panic("pool size must be greater than 0")
	}

	p := &Pool{
		pools:      make(chan *Runtime, size),
		size:       size,
		option:     option,
		setupFuncs: setupFuncs,
	}

	return p
}

// Get returns a runtime from the pool or creates a new one if the pool is empty.
// The caller must call Put() to return the runtime when finished.
func (p *Pool) Get() (*Runtime, error) {
	if p == nil {
		return nil, errors.New("pool is nil")
	}

	// Try to get from pool first
	select {
	case rt := <-p.pools:
		return p.prepareRuntimeForUse(rt), nil
	// Pool is empty, need to create new runtime
	default:
	}

	// Double-check with lock to avoid race conditions
	p.mu.Lock()
	defer p.mu.Unlock()

	select {
	case rt := <-p.pools:
		return p.prepareRuntimeForUse(rt), nil
	default:
		return p.createNewRuntime()
	}
}

// Put returns the runtime back to the pool for reuse.
// If the pool is full, the runtime is closed to prevent resource leaks.
func (p *Pool) Put(rt *Runtime) {
	if rt == nil {
		return
	}

	// Update stack top before returning to pool
	if rt.handle != nil {
		rt.Call("QJS_UpdateStackTop", rt.handle.raw)
	}

	select {
	case p.pools <- rt:
		// Successfully returned to pool
	default:
		// Pool is full, close the runtime
		rt.Close()
	}
}

// prepareRuntimeForUse prepares a pooled runtime for use.
func (p *Pool) prepareRuntimeForUse(rt *Runtime) *Runtime {
	if rt != nil && rt.handle != nil {
		rt.Call("QJS_UpdateStackTop", rt.handle.raw)
	}

	return rt
}

// createNewRuntime creates a new runtime with setup functions applied.
func (p *Pool) createNewRuntime() (*Runtime, error) {
	rt, err := New(p.option)
	if err != nil {
		return nil, fmt.Errorf("failed to create new runtime: %w", err)
	}

	// Apply setup functions
	for i, setupFunc := range p.setupFuncs {
		err := setupFunc(rt)
		if err != nil {
			rt.Close()

			return nil, fmt.Errorf("setup function %d failed: %w", i, err)
		}
	}

	return rt, nil
}
