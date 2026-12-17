package qjs

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"math"
	stdruntime "runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	wsp1 "github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed qjs.wasm
var wasmBytes []byte

var (
	// Dedicated runtimes use a shared compilation cache. wazero 1.12 ties function
	// type IDs to the compiling store, so each runtime compiles the module itself.
	cachePrimed              bool
	cachedRuntimeConfig      wazero.RuntimeConfig
	cachedBytesKey           compiledModuleKey
	cachedCloseOnContextDone bool
	cachedCacheDir           string
	compilationMutex         sync.Mutex
)

type sharedRuntimeKey struct {
	closeOnContextDone bool
	cacheDir           string
}

type compiledModuleKey struct {
	isDefault bool
	hash      uint64
}

type sharedRuntimeState struct {
	runtime  wazero.Runtime
	compiled map[compiledModuleKey]wazero.CompiledModule
}

var (
	sharedRuntimeMutex sync.Mutex
	sharedRuntimes     = make(map[sharedRuntimeKey]*sharedRuntimeState)
	sharedProxies      sync.Map // module name -> JsFunctionProxy
	sharedModuleSeq    atomic.Uint64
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
type runtimeTrap struct {
	err error
}

type Runtime struct {
	wrt        wazero.Runtime
	module     api.Module
	malloc     api.Function
	free       api.Function
	mem        *Mem
	option     Option
	handle     *Handle
	context    *Context
	registry   *ProxyRegistry
	freed      atomic.Bool
	trap       atomic.Pointer[runtimeTrap]
	sharedName string
	funcs      map[string][]api.Function

	interruptID     uint64
	execDepth       int
	deadlineNanos   int64
	interruptReason int32
}

func compilationContext(ctx context.Context) context.Context {
	return experimental.WithCompilationWorkers(ctx, stdruntime.GOMAXPROCS(0))
}

func moduleConfig(option Option, name string) wazero.ModuleConfig {
	config := wazero.NewModuleConfig().
		WithStartFunctions(option.StartFunctionName).
		WithStdout(option.Stdout).
		WithStderr(option.Stderr)

	if name != "" {
		config = config.WithName(name)
	}

	if !option.DisableClock {
		config = config.
			WithSysWalltime().
			WithSysNanotime().
			WithSysNanosleep()
	}

	switch {
	case option.DisableFS:
	case option.FS != nil:
		config = config.WithFSConfig(wazero.NewFSConfig().WithFSMount(readOnlyFS{fsys: option.FS}, "/"))
	default:
		config = config.WithFSConfig(wazero.NewFSConfig().WithDirMount(option.CWD, "/"))
	}

	if option.RandSource != nil {
		config = config.WithRandSource(option.RandSource)
	}

	if option.ConfigureModule != nil {
		if configured := option.ConfigureModule(config); configured != nil {
			config = configured
		}
	}

	return config
}

// readOnlyFS hides io.Writer and io.WriterAt from wazero's fs.FS adapter.
type readOnlyFS struct {
	fsys fs.FS
}

type readOnlyFile struct {
	fs.File
}

type readOnlyDir struct {
	fs.ReadDirFile
}

func (r readOnlyFS) Open(name string) (fs.File, error) {
	file, err := r.fsys.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}

	if dir, ok := file.(fs.ReadDirFile); ok {
		return readOnlyDir{ReadDirFile: dir}, nil
	}

	return readOnlyFile{File: file}, nil
}

func moduleKey(moduleBytes []byte) compiledModuleKey {
	if len(moduleBytes) == len(wasmBytes) && &moduleBytes[0] == &wasmBytes[0] {
		return compiledModuleKey{isDefault: true}
	}

	return compiledModuleKey{hash: hashBytes(moduleBytes)}
}

func canUseSharedRuntime(option Option, customProxy bool) bool {
	if option.DisableBuildCache {
		return false
	}

	if customProxy {
		proxy, ok := option.ProxyFunction.(JsFunctionProxy)

		return ok && proxy != nil
	}

	return true
}

func createGlobalCompiledModule(
	ctx context.Context,
	closeOnContextDone bool,
	disableBuildCache bool,
	cacheDir string,
	quickjsWasmBytes ...[]byte,
) (wazero.RuntimeConfig, error) {
	compilationMutex.Lock()
	defer compilationMutex.Unlock()

	var qjsBytes []byte
	if len(quickjsWasmBytes) > 0 && len(quickjsWasmBytes[0]) > 0 {
		qjsBytes = quickjsWasmBytes[0]
	} else {
		qjsBytes = wasmBytes
	}

	currentKey := moduleKey(qjsBytes)

	if !cachePrimed || cachedBytesKey != currentKey ||
		cachedCloseOnContextDone != closeOnContextDone ||
		cachedCacheDir != cacheDir ||
		disableBuildCache {
		var cache wazero.CompilationCache
		var err error
		if cacheDir == "" {
			cache = wazero.NewCompilationCache()
		} else if cache, err = wazero.NewCompilationCacheWithDir(cacheDir); err != nil {
			return nil, fmt.Errorf("failed to create compilation cache with dir %s: %w", cacheDir, err)
		}

		runtimeConfig := wazero.
			NewRuntimeConfig().
			WithCompilationCache(cache).
			WithCloseOnContextDone(closeOnContextDone)
		wrt := wazero.NewRuntimeWithConfig(ctx, runtimeConfig)
		// The throwaway runtime only primes the shared compilation cache.
		defer func() { _ = wrt.Close(ctx) }()

		if _, err = wrt.CompileModule(compilationContext(ctx), qjsBytes); err != nil {
			return nil, fmt.Errorf("failed to compile qjs module: %w", err)
		}

		cachedRuntimeConfig = runtimeConfig
		cachePrimed = true
		cachedBytesKey = currentKey
		cachedCloseOnContextDone = closeOnContextDone
		cachedCacheDir = cacheDir
	}

	return cachedRuntimeConfig, nil
}

func ensureSharedRuntime(
	ctx context.Context,
	key sharedRuntimeKey,
	moduleBytes []byte,
	moduleKey compiledModuleKey,
) (wazero.Runtime, wazero.CompiledModule, error) {
	sharedRuntimeMutex.Lock()
	defer sharedRuntimeMutex.Unlock()

	state := sharedRuntimes[key]
	if state == nil {
		runtimeConfig := wazero.NewRuntimeConfig().WithCloseOnContextDone(key.closeOnContextDone)
		if key.cacheDir != "" {
			cache, err := wazero.NewCompilationCacheWithDir(key.cacheDir)
			if err != nil {
				return nil, nil, fmt.Errorf(
					"failed to create global compiled module: failed to create compilation cache with dir %s: %w",
					key.cacheDir, err,
				)
			}

			runtimeConfig = runtimeConfig.WithCompilationCache(cache)
		}

		wrt := wazero.NewRuntimeWithConfig(context.Background(), runtimeConfig)
		if _, err := wsp1.Instantiate(ctx, wrt); err != nil {
			_ = wrt.Close(context.Background())

			return nil, nil, fmt.Errorf("failed to instantiate WASI: %w", err)
		}

		if _, err := wrt.NewHostModuleBuilder("env").
			NewFunctionBuilder().
			WithGoModuleFunction(api.GoModuleFunc(sharedProxyFunction), jsProxyParamTypes, jsProxyResultTypes).
			Export("jsFunctionProxy").
			NewFunctionBuilder().
			WithGoModuleFunction(api.GoModuleFunc(interruptHostFunction), interruptParamTypes, interruptResultTypes).
			Export("qjsInterruptCheck").
			Instantiate(ctx); err != nil {
			_ = wrt.Close(context.Background())

			return nil, nil, fmt.Errorf("failed to setup host module: %w", err)
		}

		state = &sharedRuntimeState{
			runtime:  wrt,
			compiled: make(map[compiledModuleKey]wazero.CompiledModule),
		}
		sharedRuntimes[key] = state
	}

	if compiled := state.compiled[moduleKey]; compiled != nil {
		return state.runtime, compiled, nil
	}

	compiled, err := state.runtime.CompileModule(compilationContext(ctx), moduleBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create global compiled module: failed to compile qjs module: %w", err)
	}

	state.compiled[moduleKey] = compiled

	return state.runtime, compiled, nil
}

func sharedFuncProxy(
	ctx context.Context,
	module api.Module,
	jsCtx uint32,
	thisVal uint64,
	argc uint32,
	argv uint32,
) uint64 {
	loaded, ok := sharedProxies.Load(module.Name())
	if !ok {
		panic(fmt.Errorf("qjs: proxy called for unregistered module %q", module.Name()))
	}

	proxy, ok := loaded.(JsFunctionProxy)
	if !ok {
		panic(fmt.Errorf("qjs: proxy for module %q has type %T", module.Name(), loaded))
	}

	return proxy(ctx, module, jsCtx, thisVal, argc, argv)
}

func newSharedRuntimeInstance(option Option, proxyRegistry *ProxyRegistry) (*Runtime, error) {
	moduleBytes := wasmBytes
	if len(option.QuickJSWasmBytes) > 0 {
		moduleBytes = option.QuickJSWasmBytes
	}

	key := sharedRuntimeKey{
		closeOnContextDone: option.CloseOnContextDone,
		cacheDir:           option.CacheDir,
	}

	wrt, compiled, err := ensureSharedRuntime(option.Context, key, moduleBytes, moduleKey(moduleBytes))
	if err != nil {
		return nil, err
	}

	proxy, ok := option.ProxyFunction.(JsFunctionProxy)
	if !ok {
		return nil, fmt.Errorf("invalid proxy function type %T", option.ProxyFunction)
	}

	moduleName := fmt.Sprintf("qjs-%d", sharedModuleSeq.Add(1))
	sharedProxies.Store(moduleName, proxy)

	module, err := wrt.InstantiateModule(
		option.Context,
		compiled,
		moduleConfig(option, moduleName),
	)
	if err != nil {
		sharedProxies.Delete(moduleName)

		return nil, fmt.Errorf("failed to instantiate module: %w", err)
	}

	runtime := &Runtime{
		wrt:        wrt,
		module:     module,
		option:     option,
		context:    &Context{Context: option.Context},
		registry:   proxyRegistry,
		sharedName: moduleName,
	}

	defer func() {
		if r := recover(); r != nil {
			sharedProxies.Delete(moduleName)
			_ = module.Close(option.Context)
			panic(r)
		}
	}()

	if err := runtime.initializeRuntime(); err != nil {
		runtime.Close()

		return nil, fmt.Errorf("failed to initialize runtime: %w", err)
	}

	return runtime, nil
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
	customProxy := len(options) > 0 && options[0].ProxyFunction != nil

	option, err := getRuntimeOption(proxyRegistry, options...)
	if err != nil {
		return nil, fmt.Errorf("failed to get runtime options: %w", err)
	}

	if canUseSharedRuntime(option, customProxy) {
		return newSharedRuntimeInstance(option, proxyRegistry)
	}

	runtimeConfig, err := createGlobalCompiledModule(
		option.Context,
		option.CloseOnContextDone,
		option.DisableBuildCache,
		option.CacheDir,
		option.QuickJSWasmBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create global compiled module: %w", err)
	}

	runtime = &Runtime{
		option:   option,
		context:  &Context{Context: option.Context},
		registry: proxyRegistry,
	}

	runtime.wrt = wazero.NewRuntimeWithConfig(
		option.Context,
		runtimeConfig,
	)

	// wazero 1.12 resolves import signatures by per-store FunctionTypeID, so a
	// CompiledModule from another runtime carries foreign type IDs and fails
	// instantiation. Compile on this runtime; the shared cache makes it a hit.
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

	proxyBuilder := runtime.wrt.NewHostModuleBuilder("env").NewFunctionBuilder()
	if proxy, ok := option.ProxyFunction.(JsFunctionProxy); ok {
		proxyBuilder = proxyBuilder.WithGoModuleFunction(
			hostProxyFunction(proxy),
			jsProxyParamTypes,
			jsProxyResultTypes,
		)
	} else {
		proxyBuilder = proxyBuilder.WithFunc(option.ProxyFunction)
	}

	if _, err := proxyBuilder.
		Export("jsFunctionProxy").
		NewFunctionBuilder().
		WithGoModuleFunction(api.GoModuleFunc(interruptHostFunction), interruptParamTypes, interruptResultTypes).
		Export("qjsInterruptCheck").
		Instantiate(option.Context); err != nil {
		return nil, fmt.Errorf("failed to setup host module: %w", err)
	}

	if runtime.module, err = runtime.wrt.InstantiateModule(
		option.Context,
		instanceModule,
		moduleConfig(option, ""),
	); err != nil {
		return nil, fmt.Errorf("failed to instantiate module: %w", err)
	}

	if err := runtime.initializeRuntime(); err != nil {
		runtime.Close()

		return nil, fmt.Errorf("failed to initialize runtime: %w", err)
	}

	return runtime, nil
}

func (r *Runtime) Raw() uint64 {
	return r.handle.raw
}

func (r *Runtime) moduleClosed() bool {
	return r == nil || r.module == nil || r.module.IsClosed()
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

	if r.interruptID != 0 {
		interruptRuntimes.Delete(r.interruptID)
		r.interruptID = 0
	}

	if r.moduleClosed() {
		return
	}

	// A trapped wasm module may have an unbalanced shadow stack; any call into
	// it, including QuickJS cleanup, can trap again and panic teardown.
	if r.poisoned() {
		return
	}

	defer func() {
		err := AnyToError(recover())
		if err != nil {
			panic(fmt.Errorf("failed to free QJS runtime: %w", err))
		}
	}()

	r.callWithContext(context.Background(), "QJS_Free", r.handle.raw)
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

	if r.sharedName != "" {
		sharedProxies.Delete(r.sharedName)
		r.sharedName = ""
	} else if r.wrt != nil {
		_ = r.wrt.Close(r.option.Context)
	}

	r.wrt = nil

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
	r.funcs = nil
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
	if r.poisoned() {
		panic(r.trapError())
	}

	ptrs, err := r.malloc.Call(r.context, size)
	if err != nil {
		panic(fmt.Errorf("failed to allocate memory: %w", err))
	}

	return ptrs[0]
}

// FreeHandle releases memory allocated in WebAssembly linear memory.
func (r *Runtime) FreeHandle(ptr uint64) {
	if r.moduleClosed() || r.poisoned() {
		return
	}

	if _, err := r.free.Call(r.context, ptr); err != nil {
		panic(fmt.Errorf("failed to free memory: %w", err))
	}
}

// FreeJsValue frees a JavaScript value in the QuickJS runtime.
func (r *Runtime) FreeJsValue(val uint64) {
	if r.moduleClosed() || r.poisoned() {
		return
	}

	r.callWithContext(context.Background(), "QJS_FreeValue", r.context.Raw(), val)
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
func (r *Runtime) initializeRuntime() error {
	r.funcs = make(map[string][]api.Function)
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
	r.registry.registerContext(uint32(r.context.Raw()), r.context)

	if r.needsInterruptHandler() {
		if r.module.ExportedFunction("QJS_EnableInterruptHandler") == nil {
			return errors.New(
				"execution timeout or context cancellation requires a wasm module " +
					"exporting QJS_EnableInterruptHandler",
			)
		}

		r.interruptID = interruptSeq.Add(1)
		interruptRuntimes.Store(r.interruptID, r)
		r.Call("QJS_EnableInterruptHandler", r.handle.raw, r.interruptID)
	}

	return validateRuntimeJSValueLayout(r)
}

var validateRuntimeJSValueLayout = func(r *Runtime) error {
	return r.validateJSValueLayout()
}

func (r *Runtime) validateJSValueLayout() error {
	if r.context.Raw() == 0 {
		return fmt.Errorf("%w: QJS_GetContext returned zero", ErrIncompatibleJSValueLayout)
	}

	intRaw, err := r.probeJSValue("QJS_NewInt32", r.context.Raw(), uint64(uint32(42)))
	if err != nil {
		return err
	}

	floatRaw, err := r.probeJSValue("QJS_NewFloat64", r.context.Raw(), math.Float64bits(3.5))
	if err != nil {
		return err
	}

	return checkJSValueLayout(intRaw, floatRaw)
}

func (r *Runtime) probeJSValue(name string, args ...uint64) (uint64, error) {
	fn := r.module.ExportedFunction(name)
	if fn == nil {
		return 0, fmt.Errorf("%w: missing export %s", ErrIncompatibleJSValueLayout, name)
	}

	results, err := fn.Call(r.context, args...)
	if err != nil {
		return 0, fmt.Errorf("%w: calling %s: %w", ErrIncompatibleJSValueLayout, name, err)
	}

	if len(results) == 0 {
		return 0, fmt.Errorf("%w: %s returned no results", ErrIncompatibleJSValueLayout, name)
	}

	return results[0], nil
}

func checkJSValueLayout(intRaw, floatRaw uint64) error {
	wantInt := jsMKVal(jsTagInt, 42)
	if intRaw != wantInt {
		return fmt.Errorf(
			"%w: QJS_NewInt32(42) returned %#x, want %#x",
			ErrIncompatibleJSValueLayout,
			intRaw,
			wantInt,
		)
	}

	wantFloat := jsEncodeFloat64(3.5)
	if floatRaw != wantFloat {
		return fmt.Errorf(
			"%w: QJS_NewFloat64(3.5) returned %#x, want %#x",
			ErrIncompatibleJSValueLayout,
			floatRaw,
			wantFloat,
		)
	}

	return nil
}

func (r *Runtime) call(name string, args ...uint64) uint64 {
	return r.callWithContext(r.context, name, args...)
}

func (r *Runtime) callWithContext(ctx context.Context, name string, args ...uint64) uint64 {
	if r.poisoned() {
		return 0
	}

	r.beginCall()
	defer r.endExecution()

	fn := r.acquireFunc(name)
	if fn == nil {
		panic(fmt.Errorf("WASM function %s not found", name))
	}

	defer r.releaseFunc(name, fn)

	results, err := fn.Call(ctx, args...)
	if err != nil {
		if contextErr := contextErrorFromPanic(err); contextErr != nil {
			stack := debug.Stack()
			panic(fmt.Errorf("failed to call %s: %w\nstack: %s", name, err, stack))
		}

		panic(r.recordTrap(name, err))
	}

	if len(results) == 0 {
		return 0
	}

	return results[0]
}

func (r *Runtime) trapError() error {
	if r == nil {
		return nil
	}

	state := r.trap.Load()
	if state == nil {
		return nil
	}

	return fmt.Errorf("%w: %w", ErrRuntimePoisoned, state.err)
}

func (r *Runtime) poisoned() bool {
	return r != nil && r.trap.Load() != nil
}

func (r *Runtime) recordTrap(name string, err error) error {
	state := &runtimeTrap{
		err: fmt.Errorf("%w: failed to call %s: %w", ErrWasmTrap, name, err),
	}
	if r.trap.CompareAndSwap(nil, state) {
		return state.err
	}

	return r.trapError()
}

func trapErrorFromPanic(r any) error {
	err, ok := r.(error)
	if !ok {
		return nil
	}

	if errors.Is(err, ErrWasmTrap) || errors.Is(err, ErrRuntimePoisoned) {
		return err
	}

	return nil
}

func (r *Runtime) acquireFunc(name string) api.Function {
	list := r.funcs[name]
	if len(list) == 0 {
		return r.module.ExportedFunction(name)
	}

	fn := list[len(list)-1]
	r.funcs[name] = list[:len(list)-1]

	return fn
}

func (r *Runtime) releaseFunc(name string, fn api.Function) {
	r.funcs[name] = append(r.funcs[name], fn)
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

	if rt.poisoned() {
		rt.Close()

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
