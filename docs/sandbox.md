# Sandbox and resource limits

QJS runs JavaScript inside WebAssembly, but the default runtime still exposes host resources through WASI. Choose options that match the trust level of the scripts you run.

## Filesystem

- By default, `CWD` is mounted read-write at `/`. QuickJS `std` file APIs can read and write files under that mount.
- `Option.FS` mounts a Go `fs.FS` read-only at `/`. QJS wraps the filesystem to hide `io.Writer` and `io.WriterAt` methods, so writes fail even when the underlying filesystem can write.
- `Option.DisableFS` removes the filesystem mount. It takes precedence over `FS` and `CWD`.
- When `FS` and `CWD` are both set, `FS` wins.
- `CWD` defaults to `os.Getwd()` when empty. Module loading through `Load` and `Eval` uses the same WASI view.

Use `DisableFS: true` for scripts that need no files. Use `FS: os.DirFS(dir)` for read-only data.

## Clock and randomness

- By default, QJS enables wall clock, monotonic clock, and sleep host functions, so `Date.now()` and timers use the host clock.
- `DisableClock: true` removes those host functions and leaves wazero's deterministic fake clock in place. `Date.now()` does not track wall time.
- `RandSource` provides bytes for `wasi_snapshot_preview1.random_get`. The bundled wasm does not import `random_get`, so `RandSource` has no effect on the bundled build. A custom wasm module that imports `random_get` uses this reader. Without a source, wazero's random source is deterministic.

QuickJS exposes the `qjs:std` and `qjs:os` modules as the global `std` and `os` objects, along with global timer helpers. Those helpers do not provide a Node.js module layer.

## Stdio and module hooks

- `Stdout` and `Stderr` default to `os.Stdout` and `os.Stderr`.
- `ConfigureModule` runs after QJS applies its module defaults. It can add environment variables with `WithEnv`, arguments with `WithArgs`, or change other wazero module settings. Return nil to keep the current configuration. Do not change the module name in a shared runtime.

A `ConfigureModule` hook can re-enable wall clock functions with `WithSysWalltime`, `WithSysNanotime`, and `WithSysNanosleep`, or add a filesystem mount after QJS applies `DisableClock` or `DisableFS`. Treat the hook as part of your trust boundary.

## Resource limits

- `MemoryLimit` sets the QuickJS heap limit in bytes.
- `MaxStackSize` sets the QuickJS JavaScript stack limit in bytes.
- `GCThreshold` sets the QuickJS GC trigger.
- `MaxExecutionTime` is a per-call budget in milliseconds. Zero disables it. A custom wasm module must export `QJS_EnableInterruptHandler` when this option is set.
- A cancelable `Context` stops long-running execution through the interrupt handler. `CloseOnContextDone` also makes wazero close the module when the context ends; the interrupt handler works without that flag. Once the context is canceled, every later top-level call returns the context error. Discard the runtime and do not return it to a pool.
- Timeouts return an error wrapping `ErrExecutionTimeout`. Context termination returns an error wrapping `context.Canceled` or `context.DeadlineExceeded`.

A wasm trap poisons the runtime and later calls return `ErrRuntimePoisoned`. Close the runtime and discard it. `Pool.Put` closes poisoned runtimes instead of returning them to the pool.

## WASM bytes

- The bundled `qjs.wasm` is embedded by default. `SetDefaultWasmBytes` changes the process-wide bytes and must run before `New`.
- `QuickJSWasmBytes` overrides the wasm for one runtime.
- Building with `-tags qjs_external_wasm` omits the bundled bytes. `New` returns `ErrNoWasmBytes` until bytes are supplied.
- A custom wasm module must export the functions the Go side calls, including `malloc`, `free`, linear memory, and the `QJS_*` wrappers declared in `qjswasm/qjs.h`. Modules used with `MaxExecutionTime` or context cancellation must also export `QJS_EnableInterruptHandler`.

## Hardening checklist

- Set `DisableFS: true` unless scripts need files. Prefer `FS` when they only read.
- Set `DisableClock: true` for deterministic tests. Pass `RandSource` only for custom wasm that imports `random_get`; the bundled wasm ignores it.
- Set `MaxExecutionTime` and a `Context` with a deadline for user-supplied scripts.
- Set `MemoryLimit`, `MaxStackSize`, and `GCThreshold` to bound heap and stack growth.
- Register only the Go callbacks the script needs. Use `RegisterOps` for typed operations.
- Use one runtime per goroutine or a `Pool`. Do not share a `Runtime` across goroutines.
