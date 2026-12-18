# Runtime architecture

QJS compiles QuickJS to WebAssembly and runs it through wazero. Go code calls exported wasm functions, and QuickJS calls back into Go through host imports. There is no CGO boundary.

## Main components

- `Runtime` owns one wasm module instance, a `Context`, a linear memory handle, a proxy registry, and the `Option` values used to create it.
- `Context` wraps the QuickJS `JSContext` for that runtime. Callers use it from the owning goroutine.
- `Value` is a JavaScript `JSValue` handle. It may point to wasm memory or hold an immediate value encoded in the handle.
- `Handle` wraps a raw wasm pointer or packed payload used by low-level APIs and C helpers.
- `Mem` exposes checked reads and writes on wasm linear memory.
- `ProxyRegistry` stores Go callbacks and values behind numeric IDs shared with QuickJS.

## Shared and dedicated runtimes

`qjs.New` normally reuses a process-wide wazero runtime for the same `CloseOnContextDone` and `CacheDir` settings, and caches the compiled QuickJS module by wasm bytes in that runtime. Each `Runtime` still instantiates its own wasm module and creates its own QuickJS runtime, so JavaScript globals, prototypes, and heaps stay isolated between runtimes. `qjs.New` may be called from multiple goroutines. Each returned `Runtime` still follows the single-goroutine rule below.

Two options force a dedicated wazero runtime:

- `DisableBuildCache: true` keeps the runtime isolated from the shared compilation path.
- A custom `ProxyFunction` that is not a `JsFunctionProxy` cannot use the shared path because shared runtimes dispatch host callbacks by module name.

`Option.ConfigureModule` runs after QJS applies its module defaults. It works for shared and dedicated runtimes. Do not change the module name in a shared runtime.

## Execution lifecycle

High-level entry points such as `Eval`, `Load`, `Compile`, `Invoke`, `InvokeJS`, `Await`, and `CallConstructor` open an execution window.

- The outer window arms `MaxExecutionTime` and checks the runtime `Context`.
- Nested calls keep the outer deadline and interrupt reason.
- The QuickJS interrupt handler calls back into Go and stops long-running JavaScript when the deadline passes or the context is canceled.
- `Eval` returns an error wrapping `ErrExecutionTimeout` on a timeout, and an error wrapping the context error on cancellation.

`Option.Context` is fixed when the runtime is created. Once it is canceled or its deadline passes, every later top-level call returns the context error. A runtime created with `CloseOnContextDone` also has its wasm module closed. Discard the runtime after cancellation; do not return it to a pool.

`CloseOnContextDone` makes wazero close the module when the context ends. The interrupt handler still covers runtimes without that flag, so a cancelable context or `MaxExecutionTime` can stop a busy loop.

## Traps and poisoning

A wasm trap is recovered into an error that wraps `ErrWasmTrap` by the high-level calls that return errors (`Eval`, `Load`, `Compile`, `Invoke`, `InvokeJS`, `Await`). `CallConstructor` returns an Error `*Value` on a trap and on later calls to a poisoned runtime. Low-level calls without an error return, such as `GetPropertyStr`, `String`, and `Call`, panic when a trap occurs.

The runtime is marked poisoned after a trap. Later high-level calls return an error wrapping `ErrRuntimePoisoned`. `Close` skips the QuickJS cleanup call on a poisoned runtime but still closes the wazero module and runtime. A trapped runtime must not be reused. `Pool.Put` closes poisoned runtimes instead of returning them to the pool.

## Ownership model

QuickJS uses reference-counted values. The Go layer encodes those references in handles.

- Values created by `Context` constructors, `Eval`, `Load`, property getters, and calls are owned by the caller. Call `Free` when done.
- `Value.Await` consumes the promise reference once it reaches `QJS_Await`, on both success and failure. If `Await` fails before that point because the value is not a promise or the runtime rejects the call, the caller still owns the promise and must free it. When `Await` returns an error after entering `QJS_Await`, it returns a nil value. The resolved value returned on success is owned by the caller.
- `Value.Clone` adds a reference for refcounted values and copies immediate values.
- `SetPropertyStr`, `SetProperty`, and `SetPropertyIndex` clone the value they store, so the caller keeps its own reference.
- `Global` and values cached by the context stay alive with the context. Do not free the cached global object or functions registered through `SetFunc` or `SetAsyncFunc`.
- `Context.Function` returns an owned JavaScript function. `SetFunc` and `SetAsyncFunc` consume that function when registering it, so do not free a function you registered through them.
- `Context.NewStringHandle` and `Context.NewBytes` return raw handles. Call `Handle.Free` on them.
- `Handle.StringOwned` and `Handle.BytesOwned` consume the handle and release the borrowed payload. `Handle.String` and `Handle.Bytes` copy data and leave the handle alive.

`Value.Free` is a no-op after the handle has been released. This makes cleanup after an early return or a later `Await` safe.

## Modules and bytecode

`Context.Eval` evaluates global code by default. Add `TypeModule` to evaluate an ES module. Module evaluation returns the default export when one exists and `undefined` otherwise. Add `ModuleNamespace` to return the namespace object instead. `ModuleNamespace` is ignored for global scripts, `Load`, and `Compile` calls.

`Context.Load` always compiles as a module and returns the module value without running it. The module loader resolves a path as given, then tries `.js`, `.mjs`, `/index.js`, and `/index.mjs`. JSON modules return the parsed document as the default export.

`Context.Compile` returns bytecode as a plain `[]byte`. It is not a `Value`, so there is nothing to `Free`. Pass the bytes with `Bytecode`. The bytecode is not tied to the compiling context and can be evaluated by another runtime using the same wasm build, such as each runtime created by a pool. Use `TypeModule` on both calls when the source is a module.

## Async callbacks

A `Runtime` is owned by one goroutine. `SetAsyncFunc` runs its callback on that goroutine. The callback may start background work on another goroutine, but that goroutine must not touch the runtime. Capture the `*This` and resolve its promise on the owning goroutine.

Top-level await uses `FlagAsync` with global code. `Await` runs QuickJS pending jobs until the promise settles and then returns the result.

## Pools and concurrency

For concurrent work, create independent runtimes or use `Pool`. `NewPool(size, option, setupFuncs...)` sets the queue capacity, the runtime options, and optional setup callbacks that run for each newly created runtime. `Pool.Get` takes a runtime from the queue or creates a new one, so concurrent callers can have more runtimes in use than the queue capacity. `Pool.Put` refreshes the QuickJS stack top, returns a healthy runtime to the queue, and closes the runtime when the queue is full or the runtime is poisoned. Do not use a runtime after `Put`. `Pool.Get` and `Pool.Put` are safe to call from multiple goroutines; each checked-out runtime still belongs to one goroutine. `Pool.Put` performs cleanup for a poisoned runtime, so the caller does not need to close it after `Put`.

A pooled runtime keeps its JavaScript globals, registered callbacks, and registry entries between checkouts. Setup callbacks run only when a new runtime is created, not on each `Get`. Clear state in your setup or wrapper code if a pool shares runtimes across requests with different data. The pool has no `Close` method, so runtimes left in the queue stay open. Do not call `Put` twice for the same `*Runtime`; the pool does not track checkout state and can hand the same runtime to two goroutines.
