# Examples

The main [README](../README.md) covers quick starts for eval, function binding, async, modules, bytecode, ProxyValue, conversion, and pools. This page adds examples that need more setup.

## Host bridge with typed ops and a registry round trip

[docs/examples/host-bridge/main.go](examples/host-bridge/main.go) creates a sandboxed runtime, registers a typed `sum` op, passes a Go struct to JavaScript, calls the op, and returns the original struct through the registry.

Run it from the repository root:

```bash
go run ./docs/examples/host-bridge
```

Expected output:

```text
GET /health count=3 total=6 roundtrip={Method:GET Path:/health Count:3}
```

The example uses `DisableFS`, `DisableClock`, and `MaxExecutionTime`. `ToJsValue` registers the `Request` object with `__registry_id`. When JavaScript passes the object back, `ToGoValue[Request]` finds the original Go value in the registry.

## Compile a module and run its bytecode

Pass `TypeModule` to both `Compile` and `Eval` when the source is a module. `Compile` returns owned bytecode. `Eval` accepts the bytecode with `Bytecode` and returns the namespace when `ModuleNamespace` is set:

```go
bytecode, err := ctx.Compile("math.js", qjs.Code(`
	export const add = (a, b) => a + b;
	export default { add };
`), qjs.TypeModule())
if err != nil {
	log.Fatal(err)
}

ns, err := ctx.Eval(
	"math.js",
	qjs.Bytecode(bytecode),
	qjs.TypeModule(),
	qjs.ModuleNamespace(),
)
if err != nil {
	log.Fatal(err)
}
defer ns.Free()

add := ns.GetPropertyStr("add")
defer add.Free()

two := ctx.NewInt32(2)
defer two.Free()
three := ctx.NewInt32(3)
defer three.Free()

result, err := ctx.Invoke(add, ctx.Global(), two, three)
if err != nil {
	log.Fatal(err)
}
defer result.Free()
fmt.Println(result.Int32())
```

The program prints `5`. Without `ModuleNamespace`, `Eval` returns the `default` export, which is the object `{ add }` in this example. The bytecode is a plain `[]byte` with no `Free`, so you can compile once and evaluate it in another runtime, such as each runtime created by a pool.

## Stop a runaway script

`MaxExecutionTime` applies to each top-level execution window. A long loop returns an error wrapping `ErrExecutionTimeout` and leaves the runtime usable:

```go
rt, err := qjs.New(qjs.Option{
	DisableFS:        true,
	MaxExecutionTime: 250,
})
if err != nil {
	log.Fatal(err)
}
defer rt.Close()

_, err = rt.Context().Eval("loop.js", qjs.Code("while (true) {}"))
if errors.Is(err, qjs.ErrExecutionTimeout) {
	fmt.Println("stopped the loop")
}

value, err := rt.Context().Eval("ok.js", qjs.Code("1 + 1"))
if err != nil {
	log.Fatal(err)
}
defer value.Free()
fmt.Println(value.Int32())
```

## Cancel an in-flight evaluation

A cancelable context interrupts long-running JavaScript through the QuickJS interrupt handler. The goroutine that cancels the context must not call runtime methods:

```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

rt, err := qjs.New(qjs.Option{
	Context:   ctx,
	DisableFS: true,
})
if err != nil {
	log.Fatal(err)
}
defer rt.Close()

go func() {
	time.Sleep(50 * time.Millisecond)
	cancel()
}()

_, err = rt.Context().Eval("loop.js", qjs.Code("while (true) {}"))
if errors.Is(err, context.Canceled) {
	fmt.Println("canceled the evaluation")
}
```

## Read-only filesystem and fake clock

`FS` mounts a read-only filesystem at `/`, and `DisableClock` replaces host time with wazero's fake clock:

```go
rt, err := qjs.New(qjs.Option{
	FS:           os.DirFS("testdata"),
	DisableClock: true,
})
if err != nil {
	log.Fatal(err)
}
defer rt.Close()

file, err := rt.Context().Eval("read.js", qjs.Code(`std.loadFile("01_global/04_result_number.js")`))
if err != nil {
	log.Fatal(err)
}
defer file.Free()
fmt.Print(file.String())
```

`std.loadFile` reads from the mounted `testdata` directory. A write attempt inside the same runtime fails because the mount exposes read-only files. `Date.now()` returns a deterministic fake-clock value until `ConfigureModule` re-enables the sys clock.

## More examples

- [Async functions and promise resolution](../README.md#async-operations)
- [ProxyValue pass-through](../README.md#proxyvalue-support)
- [Runtime pool](../README.md#pool)
- [Custom wasm builds](../README.md#custom-webassembly-builds)
