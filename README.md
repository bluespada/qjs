# QJS - JavaScript in Go with QuickJS and Wazero

<p align="center">
  <a href="https://pkg.go.dev/github.com/bluespada/qjs#section-readme" target="_blank" rel="noopener">
    <img src="https://img.shields.io/badge/go.dev-reference-blue?logo=go&logoColor=white" alt="Go.Dev reference" />
  </a>
  <a href="https://goreportcard.com/report/github.com/bluespada/qjs" target="_blank" rel="noopener">
    <img src="https://goreportcard.com/badge/github.com/bluespada/qjs" alt="go report card" />
  </a>
  <a href="https://github.com/bluespada/qjs/actions" target="_blank" rel="noopener">
    <img src="https://github.com/bluespada/qjs/actions/workflows/ci.yml/badge.svg" alt="test status" />
  </a>
  <a href="https://opensource.org/licenses/MIT" target="_blank" rel="noopener">
    <img src="https://img.shields.io/badge/license-MIT-brightgreen.svg" alt="MIT license" />
  </a>
</p>

QJS is a CGO-Free, modern, secure JavaScript runtime for Go applications, built on the powerful QuickJS engine and Wazero WebAssembly runtime.

QJS allows you to run JavaScript code safely and efficiently, with full support for ES2023 features, async/await, and Go-JS interoperability.

> **Fork notice:** QJS is a fork of [fastschema/qjs](https://github.com/fastschema/qjs), maintained at [bluespada/qjs](https://github.com/bluespada/qjs).

## Features

- **JavaScript ES6+ Support**: Full ES2023 compatibility via QuickJS (NG fork).
- **WebAssembly Execution**: Secure, sandboxed runtime using Wazero.
- **Go-JS Interoperability**: Seamless data conversion between Go and JavaScript.
- **ProxyValue Support**: Zero-copy sharing of Go values with JavaScript via lightweight proxies.
- **Function Binding**: Expose Go functions to JavaScript and vice versa.
- **Async/Await**: Full support for asynchronous JavaScript execution.
- **Memory Safety**: Memory-safe execution environment with configurable limits.
- **No CGO Dependencies**: Pure Go implementation with WebAssembly.

## Documentation

- [docs/README.md](docs/README.md) links the architecture, conversion and ownership, sandbox, and additional example guides.

## Benchmarks

### Factorial Calculation

Computing factorial(10) 1,000,000 times

| Iteration | GOJA | ModerncQuickJS | QJS |
| --- | --- | --- | --- |
| 1 | 1.128s | 1.897s | 737.635ms |
| 2 | 1.134s | 1.936s | 742.670ms |
| 3 | 1.123s | 1.898s | 738.737ms |
| 4 | 1.120s | 1.900s | 754.692ms |
| 5 | 1.132s | 1.918s | 756.924ms |
| Average | 1.127s | 1.910s | **746.132ms** |
| Total | 5.637s | 9.549s | **3.731s** |
| Speed | 1.51x | 2.56x | 1.00x |

*Benchmarks run on AMD Ryzen 7 7840HS, 32GB RAM, Linux*

### AreWeFastYet V8-V7

| Metric | GOJA | ModerncQuickJS | QJS |
| --- | --- | --- | --- |
| Richards | 345 | 189 | **434** |
| DeltaBlue | 411 | 205 | **451** |
| Crypto | 203 | 305 | **393** |
| RayTrace | 404 | 347 | **488** |
| EarleyBoyer | 779 | 531 | **852** |
| RegExp | **381** | 145 | 142 |
| Splay | 1289 | 856 | **1408** |
| NavierStokes | 324 | 436 | **588** |
| Score (version 7) | 442 | 323 | **498** |
| Duration (seconds) | 78.349s | 97.240s | **72.004s** |

*Benchmarks run on AMD Ryzen 7 7840HS, 32GB RAM, Linux*

### Benchmark-jsr run on maintainer laptop

*Benchmarks run on the maintainer's laptop machine: AMD Ryzen 7 5825U with Radeon Graphics, 16 logical CPUs, Linux, Go 1.27.5, GOMAXPROCS=16, using the benchmark-jsr harness. Speed is relative to bluespada/qjs.*

#### Factorial Calculation

Computing factorial(10) 1,000,000 times

| Iteration | fastschema/qjs | bluespada/qjs | goja | sobek | modernc/quickjs | otto |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | 2.355s | 1.645s | 2.518s | 2.445s | 2.172s | 32.158s |
| 2 | 2.481s | 1.654s | 2.566s | 2.397s | 2.140s | 32.068s |
| 3 | 2.544s | 1.623s | 2.456s | 2.388s | 2.175s | 32.106s |
| 4 | 1.721s | 1.623s | 2.443s | 2.398s | 2.159s | 32.030s |
| 5 | 1.716s | 1.629s | 2.450s | 2.389s | 2.164s | 32.233s |
| Average | 2.164s | 1.635s | 2.487s | 2.404s | 2.162s | 32.119s |
| Total | 10.818s | 8.174s | 12.433s | 12.018s | 10.811s | 160.594s |
| Speed | 1.32x | 1.00x | 1.52x | 1.47x | 1.32x | 19.65x |

#### AreWeFastYet V8-V7

| Metric | fastschema/qjs | bluespada/qjs | goja | sobek | modernc/quickjs | otto |
| --- | --- | --- | --- | --- | --- | --- |
| Richards | 152 | 157 | 126 | 123 | 124 | 15.1 |
| DeltaBlue | 168 | 169 | 149 | 154 | 144 | 15.7 |
| Crypto | 126 | 154 | 76.5 | 80.9 | 91.8 | 17.4 |
| RayTrace | 167 | 239 | 163 | 172 | 274 | 50.9 |
| EarleyBoyer | 303 | 353 | 320 | 326 | 351 | 59.6 |
| RegExp | 50.3 | 75.2 | 146 | 146 | 116 | - |
| Splay | 615 | 715 | 682 | 695 | 746 | 135 |
| NavierStokes | 211 | 346 | 126 | 126 | 240 | 28.3 |
| Score (version 7) | 179 | 224 | 177 | 180 | 206 | incomplete |
| Duration (seconds) | 172.862s | 134.338s | 171.591s | 167.786s | 142.733s | 643.416s |

*Otto does not complete the V8 RegExp suite, so its score is incomplete.*

## Example Usage

### Basic Execution

```go
rt, err := qjs.New()
if err != nil {
	log.Fatal(err)
}

defer rt.Close()
ctx := rt.Context()

result, err := ctx.Eval("test.js", qjs.Code(`
	const person = {
		name: "Alice",
		age: 30,
		city: "New York"
	};

	const info = Object.keys(person).map(key =>
		key + ": " + person[key]
	).join(", ");

	// The last expression is the return value
	({ person: person, info: info });
`))
if err != nil {
	log.Fatal("Eval error:", err)
}
defer result.Free()
// Output: name: Alice, age: 30, city: New York
log.Println(result.GetPropertyStr("info").String())
// Output: Alice
log.Println(result.GetPropertyStr("person").GetPropertyStr("name").String())
// Output: 30
log.Println(result.GetPropertyStr("person").GetPropertyStr("age").Int32())
```

### Go function binding

```go
ctx.SetFunc("goFunction", func(this *qjs.This) (*qjs.Value, error) {
    return this.Context().NewString("Hello from Go!"), nil
})

result, err := ctx.Eval("test.js", qjs.Code(`
	const message = goFunction();
	message;
`))
if err != nil {
	log.Fatal("Eval error:", err)
}
defer result.Free()

// Output: Hello from Go!
log.Println(result.String())
```

### HTTP Handlers in JavaScript
```go
package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/bluespada/qjs"
)

func must[T any](val T, err error) T {
	if err != nil {
		log.Fatalf("Error: %v", err)
	}
	return val
}

const script = `
// JS handlers for HTTP routes
const about = () => {
	return "QuickJS in Go - Hello World!";
};

const contact = () => {
	return "Contact us at contact@example.com";
};

export default { about, contact };
`

func main() {
	rt := must(qjs.New())
	defer rt.Close()
	ctx := rt.Context()

	// Precompile the script to bytecode
	byteCode := must(ctx.Compile("script.js", qjs.Code(script), qjs.TypeModule()))
	// Use a pool of runtimes for concurrent requests
	pool := qjs.NewPool(3, qjs.Option{}, func(r *qjs.Runtime) error {
		results := must(r.Context().Eval("script.js", qjs.Bytecode(byteCode), qjs.TypeModule()))
		// Store the exported functions in the global object for easy access
		r.Context().Global().SetPropertyStr("handlers", results)
		return nil
	})

	// Register HTTP handlers based on JS functions
	val := must(ctx.Eval("script.js", qjs.Bytecode(byteCode), qjs.TypeModule()))
	methodNames := must(val.GetOwnPropertyNames())
	val.Free()
	for _, methodName := range methodNames {
		http.HandleFunc("/"+methodName, func(w http.ResponseWriter, r *http.Request) {
			runtime := must(pool.Get())
			defer pool.Put(runtime)

			// Call the corresponding JS function
			handlers := runtime.Context().Global().GetPropertyStr("handlers")
			result := must(handlers.InvokeJS(methodName))
			fmt.Fprint(w, result.String())
			result.Free()
		})
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "Hello from Go's HTTP server!")
	})

	log.Println("Server listening on :8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatalf("Server error: %v\n", err)
	}
}
```

### Async operations

**Awaiting a promise**

```go
// A Runtime belongs to a single goroutine. Background work may run elsewhere, but
// every call into the runtime must be made on the goroutine that owns it.
var pending *qjs.This

workDone := make(chan struct{})

ctx.SetAsyncFunc("asyncFunction", func(this *qjs.This) {
	pending = this

	go func() {
		defer close(workDone)

		// Blocking work only: no runtime calls from this goroutine
		time.Sleep(100 * time.Millisecond)
	}()
})

result, err := ctx.Eval("test.js", qjs.Code(`
async function main() {
	const result = await asyncFunction();
	return result;
}
({ main: main() });
`))

if err != nil {
	log.Fatal("Eval error:", err)
}
defer result.Free()

<-workDone

// Resolve on the owning goroutine
resolved := ctx.NewString("Async result from Go!")
pending.Promise().Resolve(resolved)
resolved.Free()

mainFunc := result.GetPropertyStr("main")

// Wait for the promise to resolve
val, err := mainFunc.Await()
if err != nil {
	log.Fatal("Await error:", err)
}

// Output: Async result from Go!
log.Println("Awaited value:", val.String())
```

`Await()` consumes the promise reference on both success and failure. Do not use the promise after awaiting it; a later `Free()` is a no-op.

**Top level await**

```go
// asyncFunction is already defined above
result, err := ctx.Eval("test.js", qjs.Code(`
	async function main() {
		const result = await asyncFunction();
		return result;
	}
	await main()
`), qjs.FlagAsync())

if err != nil {
	log.Fatal("Eval error:", err)
}

defer result.Free()
log.Println(result.String())
```

### Call JS function from Go

```go
// Call JS function from Go
result, err := ctx.Eval("test.js", qjs.Code(`
	function add(a, b) {
		return a + b;
	}

	function errorFunc() {
		throw new Error("test error");
	}

	({
		addFunc: add,
		errorFunc: errorFunc
	});
`))

if err != nil {
	log.Fatal("Eval error:", err)
}
defer result.Free()

jsAddFunc := result.GetPropertyStr("addFunc")
defer jsAddFunc.Free()

goAddFunc, err := qjs.JsFuncToGo[func(int, int) (int, error)](jsAddFunc)
if err != nil {
	log.Fatal("Func conversion error:", err)
}

total, err := goAddFunc(1, 2)
if err != nil {
	log.Fatal("Func execution error:", err)
}

// Output: 3
log.Println("Addition result:", total)

jsErrorFunc := result.GetPropertyStr("errorFunc")
defer jsErrorFunc.Free()

goErrorFunc, err := qjs.JsFuncToGo[func() (any, error)](jsErrorFunc)
if err != nil {
	log.Fatal("Func conversion error:", err)
}

_, err = goErrorFunc()
if err != nil {
	// Output:
	// JS function execution failed: Error: test error
  //  at errorFunc (test.js:7:13)
	log.Println(err.Error())
}
```

### ES Modules

```go
// Load a utility module
if _, err = ctx.Load("math-utils.js", qjs.Code(`
	export function add(a, b) {
		return a + b;
	}

	export function multiply(a, b) {
		return a * b;
	}

	export function power(base, exponent) {
		return Math.pow(base, exponent);
	}

	export const PI = 3.14159;
	export const E = 2.71828;
	export default {
		add,
		multiply,
		power,
		PI,
		E
	};
`)); err != nil {
	log.Fatal("Module load error:", err)
}

// Use the module
result, err := ctx.Eval("use-math.js", qjs.Code(`
	import mathUtils, { add, multiply, power, PI } from 'math-utils.js';

	const calculations = {
		addition: add(10, 20),
		multiplication: multiply(6, 7),
		power: power(2, 8),
		circleArea: PI * power(5, 2),
		defaultAdd: mathUtils.add(10, 20)
	};

	export default calculations;
`), qjs.TypeModule())

if err != nil {
	log.Fatal("Module eval error:", err)
}

// Output:
// Addition: 30
// Multiplication: 42
// Power: 256
// Circle Area: 78.54
// Default Add: 30
fmt.Printf("Addition: %d\n", result.GetPropertyStr("addition").Int32())
fmt.Printf("Multiplication: %.0f\n", result.GetPropertyStr("multiplication").Float64())
fmt.Printf("Power: %.0f\n", result.GetPropertyStr("power").Float64())
fmt.Printf("Circle Area: %.2f\n", result.GetPropertyStr("circleArea").Float64())
fmt.Printf("Default Add: %.d\n", result.GetPropertyStr("defaultAdd").Int32())
result.Free()
```

By default, module evaluation returns the module's `default` export when it has one, and `undefined` otherwise. Pass `qjs.ModuleNamespace()` to get the module namespace object instead, which exposes named exports and `default`. `ModuleNamespace()` only applies to module evaluation with `TypeModule`; global scripts, `Load`, and compile-only evaluation ignore it:

```go
ns, err := ctx.Eval("math-utils.js",
	qjs.Code(`export const add = (a, b) => a + b; export default { add };`),
	qjs.TypeModule(),
	qjs.ModuleNamespace(),
)
if err != nil {
	log.Fatal("Module eval error:", err)
}
defer ns.Free()

add := ns.GetPropertyStr("add")
defer add.Free()
```

### Bytecode Compilation

```go
script := `
	function fibonacci(n) {
		if (n <= 1) return n;
		return fibonacci(n - 1) + fibonacci(n - 2);
	}

	function factorial(n) {
		return n <= 1 ? 1 : n * factorial(n - 1);
	}

	const result = {
		fib10: fibonacci(10),
		fact5: factorial(5),
		timestamp: Date.now()
	};

	result;
`

// Compile the script to bytecode
bytecode, err := ctx.Compile("math-functions.js", qjs.Code(script))
if err != nil {
	log.Fatal("Compilation error:", err)
}

fmt.Printf("Bytecode size: %d bytes\n", len(bytecode))

// Execute the compiled bytecode
result, err := ctx.Eval("compiled-math.js", qjs.Bytecode(bytecode))
if err != nil {
	log.Fatal("Bytecode execution error:", err)
}

fmt.Printf("Fibonacci(10): %d\n", result.GetPropertyStr("fib10").Int32())
fmt.Printf("Factorial(5): %d\n", result.GetPropertyStr("fact5").Int32())
result.Free()
```

### ProxyValue Support

ProxyValue is a feature that allows you to pass Go values directly to JavaScript without full serialization, enabling efficient sharing of complex objects, functions, and resources.

ProxyValue creates a lightweight JavaScript wrapper around Go values, storing only a reference ID rather than copying the entire value. This is particularly useful for **pass-through scenarios** where JavaScript receives a Go value and passes it back to Go without needing to access its contents.

Key benefits:
- **Zero-copy data sharing** - no serialization/deserialization overhead.
- **Pass-through efficiency** - JavaScript can hold and return Go values without conversion.
- **Type preservation** - original Go types are maintained across boundaries.
- **Resource efficiency** - perfect for objects like `context.Context`, database connections, or large structs.

#### Basic ProxyValue Usage

```go
// Create a Go function that accepts context and a number
goFuncWithContext := func(c context.Context, num int) int {
	// Access context values in Go
	log.Println("Context value:", c.Value("key"))
	return num * 2
}

// Convert Go function to JavaScript function
jsFuncWithContext, err := qjs.ToJsValue(ctx, goFuncWithContext)
if err != nil {
	log.Fatal("Func conversion error:", err)
}
defer jsFuncWithContext.Free()
ctx.Global().SetPropertyStr("funcWithContext", jsFuncWithContext)

// Create a helper function that returns a ProxyValue
ctx.SetFunc("$context", func(this *qjs.This) (*qjs.Value, error) {
	// Create context as ProxyValue - JavaScript will never access its contents
	passContext := context.WithValue(context.Background(), "key", "value123")
	val := ctx.NewProxyValue(passContext)
	return val, nil
})

// JavaScript gets context as ProxyValue and passes it to Go function
result, err := ctx.Eval("test.js", qjs.Code(`
	funcWithContext($context(), 10);
`))
if err != nil {
	log.Fatal("Eval error:", err)
}
defer result.Free()

// Output: 20
log.Println("Result:", result.Int32())
```

### GO-JS Conversion

```go
package main

import (
	"fmt"
	"log"

	"github.com/bluespada/qjs"
)

type Post struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Author User   `json:"author"`
}

type User struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Age  int    `json:"age"`
}

// Method on User struct
func (u User) GetDisplayName() string {
	return fmt.Sprintf("%s (%d)", u.Name, u.Age)
}

func (u User) IsAdult() bool {
	return u.Age >= 18
}

func main() {
	rt, err := qjs.New()
	if err != nil {
		log.Fatalf("Failed to create QuickJS runtime: %v", err)
	}
	defer rt.Close()
	ctx := rt.Context()

	ctx.Global().SetPropertyStr("goInt", ctx.NewInt32(55))
	ctx.Global().SetPropertyStr("goString", ctx.NewString("Hello, World!"))
	jsUser, err := qjs.ToJsValue(ctx, User{ID: 1, Name: "Alice", Age: 25})
	if err != nil {
		log.Fatalf("Failed to convert User to JS value: %v", err)
	}
	ctx.Global().SetPropertyStr("goUser", jsUser)

	result, err := ctx.Eval("test.js", qjs.Code(`
		const post = {
			id: goInt,
			name: goString,
			author: goUser,
			displayName: goUser.GetDisplayName(),
			isAdult: goUser.IsAdult()
		};
		post;
	`))
	if err != nil {
		log.Fatalf("Failed to evaluate JS code: %v", err)
	}
	defer result.Free()

	goPost, err := qjs.ToGoValue[Post](result)
	if err != nil {
		log.Fatalf("Failed to convert JS value to Post: %v", err)
	}

	// Output:
	// Post ID: 55
	// Post Name: Hello, World!
	// Author ID: 1
	// Author Name: Alice
	// Author Age: 25
	// Author Display Name: Alice (25)
	// Author Is Adult: true
	log.Printf("Post ID: %d\n", goPost.ID)
	log.Printf("Post Name: %s\n", goPost.Name)
	log.Printf("Author ID: %d\n", goPost.Author.ID)
	log.Printf("Author Name: %s\n", goPost.Author.Name)
	log.Printf("Author Age: %d\n", goPost.Author.Age)
	log.Printf("Author Display Name: %s\n", goPost.Author.GetDisplayName())
	log.Printf("Author Is Adult: %t\n", goPost.Author.IsAdult())
}
```

### Pool

```go
package main

import (
	"log"
	"sync"

	"github.com/bluespada/qjs"
)

func main() {
	setupFunc := func(rt *qjs.Runtime) error {
		ctx := rt.Context()
		ctx.Eval("setup.js", qjs.Code(`
			function getMessage(workerId, taskId) {
				return "Hello from pooled runtime: " + workerId + "-" + taskId;
			}
		`))
		return nil
	}
	// Create a pool with 3 runtimes
	pool := qjs.NewPool(3, qjs.Option{}, setupFunc)
	numWorkers := 5
	numTasks := 3
	var wg sync.WaitGroup

	for i := range numWorkers {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for j := 0; j < numTasks; j++ {
				rt, err := pool.Get()
				if err != nil {
					log.Fatalf("Failed to get runtime from pool: %v", err)
				}
				defer pool.Put(rt)
				ctx := rt.Context()
				workerIdValue := ctx.NewInt32(int32(workerID))
				taskIdValue := ctx.NewInt32(int32(j))
				ctx.Global().SetPropertyStr("workerID", workerIdValue)
				ctx.Global().SetPropertyStr("taskID", taskIdValue)

				// Use the runtime
				result, err := ctx.Eval("pool-test.js", qjs.Code(`
					({
						message: getMessage(workerID, taskID),
						timestamp: Date.now(),
					});
				`))
				if err != nil {
					log.Fatalf("JS execution error: %v", err)
				}
				defer result.Free()
				log.Println(result.GetPropertyStr("message").String())
			}
		}(i)
	}
	wg.Wait()
}
```

## Installation

```bash
go get github.com/bluespada/qjs
```


```go
import "github.com/bluespada/qjs"
```

**Compatible with Go 1.27.0+**

## Architecture

```
┌─────────────┐      ┌─────────────┐      ┌─────────────┐
│   Your Go   │      │   Wazero    │      │   QuickJS   │
│ Application │ ---> │ WebAssembly │ ---> │ JavaScript  │
│             │      │  Runtime    │      │   Engine    │
└─────────────┘      └─────────────┘      └─────────────┘
       ^                    ^                     ^
       │                    │                     │
   Structured           Sandboxed              ES2023
      Data              Execution            JavaScript
       │                    │                     │
       └────────────────────┴─────────────────────┘
                           QJS
```

## API Reference

### Core Types

| Type | Description |
|------|-------------|
| `Runtime` | Main JavaScript runtime instance |
| `Context` | JavaScript execution context |
| `Value` | JavaScript value wrapper |
| `Pool` | Runtime pool for performance |
| `ProxyRegistry` | Thread-safe registry for ProxyValue objects |

### Key Methods

```go
// Runtime Management
qjs.SetDefaultWasmBytes(wasm)            // Set default wasm before creating runtimes
rt, err := qjs.New(options...)           // Create runtime
rt.Close()                               // Cleanup runtime
ctx.Eval(filename, code, flags...)        // Execute JavaScript
rt.Load(filename, code)                  // Load module
rt.Compile(filename, code)               // Compile to bytecode
...

// Context Operations  
ctx := ctx                      // Get context
ctx.Global()                             // Access global object
ctx.SetFunc(name, fn)                    // Bind Go function
ctx.SetAsyncFunc(name, fn)               // Bind async function
ctx.NewString(s)                         // Create JS string
ctx.NewObject()                          // Create JS object
ctx.NewProxyValue(v)                     // Create ProxyValue from Go value
...

// Value Operations
value.String()                           // Convert to Go string
value.Int32()                            // Convert to Go int32
value.Bool()                             // Convert to Go bool
value.GetPropertyStr(name)               // Get object property
value.SetPropertyStr(name, val)          // Set object property
value.IsQJSProxyValue()                  // Check if value is a ProxyValue
value.Free()                             // Release memory
...

// ProxyValue Operations
qjs.ToGoValue[T](value)                 // Extract Go value from a JS or ProxyValue
qjs.ToJsValue(ctx, goValue)             // Convert Go value to JS (auto-detects ProxyValue need)
...
```

### Configuration Options

```go
type Option struct {
    CWD                string        // Working directory
    StartFunctionName  string        // Module start function to invoke
    Context            context.Context // Cancellation context
    CloseOnContextDone bool          // Close the wasm module when Context is done
    DisableBuildCache  bool          // Use a dedicated runtime and disable the build cache
    CacheDir           string        // Compilation cache directory
    MemoryLimit        int           // QuickJS heap limit
    MaxStackSize       int           // QuickJS JavaScript stack limit
    MaxExecutionTime   int           // Per-call timeout in milliseconds
    GCThreshold        int           // GC trigger threshold
    QuickJSWasmBytes   []byte        // Custom QuickJS wasm module
    ProxyFunction      any           // Custom host callback proxy
    Stdout             io.Writer     // Module stdout
    Stderr             io.Writer     // Module stderr
    RandSource         io.Reader     // WASI random_get source for modules that import it
    FS                 fs.FS         // Read-only filesystem mounted at "/" in place of CWD
    DisableFS          bool          // Remove filesystem access (wins over FS and CWD)
    DisableClock       bool          // Remove wall/monotonic clock and sleep host functions
    ConfigureModule    func(wazero.ModuleConfig) wazero.ModuleConfig
}
```

`ConfigureModule` runs after qjs applies its defaults (start functions, stdio, clock, filesystem, and random source), so it can add or override wazero module settings such as environment variables and arguments. It applies to both shared and dedicated runtimes. Do not change the module name in shared runtimes, because host callbacks are dispatched by module name. Returning nil keeps the previous configuration. Arguments set through `WithArgs` are visible to JavaScript as `scriptArgs`.

`QuickJSWasmBytes` replaces the bundled module for a single runtime. `SetDefaultWasmBytes` sets the process-wide default and must be called before creating runtimes. Builds with `-tags qjs_external_wasm` omit the bundled `qjs.wasm` and return `ErrNoWasmBytes` from `New` until bytes are supplied.

`FS` mounts an `fs.FS` read-only at `/`. `DisableFS` removes filesystem access and takes precedence over `FS` and `CWD`. `DisableClock` replaces the host clock with wazero's deterministic fake clock. `RandSource` is only consumed when the wasm module imports `wasi_snapshot_preview1.random_get`; the bundled `qjs.wasm` does not.

A wasm trap during `Eval`, `Load`, `Compile`, `Invoke`, `InvokeJS`, `Await`, or `CallConstructor` is returned as an error wrapping `ErrWasmTrap` (or as an Error `Value` from `CallConstructor`) and poisons the runtime. Later calls return an error wrapping `ErrRuntimePoisoned`, and `Close()` skips the QuickJS cleanup call so teardown cannot panic while still closing the wazero module.

## Performance & Security

**Optimization Tips:**
1. Use runtime pools for concurrent applications.
2. Compile frequently-used scripts to bytecode.
3. Use ProxyValue for large objects or shared state to avoid serialization overhead.
4. Minimize small object conversions between Go and JS - prefer ProxyValue for complex types.
5. Set appropriate memory limits.

**Security**

- **Filesystem access is restricted only when configured**: by default `CWD` is mounted read-write at `/` for `std` file APIs. Set `DisableFS: true` to remove filesystem access, or `FS` to mount a read-only `fs.FS` at `/`.
- **Randomness is deterministic by default**: wazero's WASI random source is deterministic unless `RandSource` is set, and the bundled wasm does not import `random_get`.
- **No network access** from JavaScript with the bundled module and default options.
- **WebAssembly isolates host memory**.
- **No CGO attack surface**.
- **Deterministic resource cleanup**.

### Memory Management

**Critical Rules:**
- Always call `result.Free()` on JavaScript values.
- Always call `rt.Close()` when done with runtime.
- Don't free functions registered to global object.
- Don't free object properties directly – free the entire object.

```go
// Correct pattern
result, err := ctx.Eval("script.js", code)
if err != nil {
  return err
}

// Always free values
defer result.Free()
```

**Choose QJS when you need:**
- Secure modern JavaScript features.
- Single dependency (Wazero), no CGO.
- Supports plugin systems and user-generated code.
- Compliant with strict security requirements.
- High performance with low memory footprint.

## Building from Source

### Prerequisites

- Go 1.27.0+
- WASI SDK (for WebAssembly compilation)
- CMake 3.16+
- Make

### Quick Build

**Development Setup:**

```bash
# Clone with submodules
git clone --recursive https://github.com/bluespada/qjs.git
cd qjs

# Install WASI SDK (Linux/macOS)
curl -L https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-20/wasi-sdk-20.0-linux.tar.gz | tar xz
sudo mv wasi-sdk-20.0 /opt/wasi-sdk

# Build WebAssembly module
make build

# Run tests
go test ./...
```

### Custom WebAssembly builds

`make build` links an 8 MiB wasm stack by default. Override it with `QJS_WASM_STACK_SIZE` (must be a multiple of 65536 bytes); initial memory is computed as stack size plus 1,310,720 bytes:

```bash
make build QJS_WASM_STACK_SIZE=4194304
```

To use your own wasm without the bundled copy, embed it in your application and pass it with `qjs.Option{QuickJSWasmBytes: wasm}`, or set it once with `qjs.SetDefaultWasmBytes(wasm)` and build with `-tags qjs_external_wasm`. The tagged build omits the bundled `qjs.wasm` (~1.01 MiB), so `qjs.New()` returns `ErrNoWasmBytes` until bytes are supplied:

```go
//go:embed my-qjs.wasm
var myQJS []byte

func init() { qjs.SetDefaultWasmBytes(myQJS) }
```

```bash
go build -tags qjs_external_wasm
```

Custom wasm must export the functions the runtime expects. Modules used with `MaxExecutionTime` or context cancellation must also export `QJS_EnableInterruptHandler`.

**Code Standards:**
- Follow standard Go conventions (`gofmt`, `golangci-lint`).
- Add tests for new features.
- Update documentation for API changes.
- Keep commit messages clear and descriptive.

## Contributing

We'd love your help making QJS better! Here's how:

1. **Found a bug?** [Open an issue](https://github.com/bluespada/qjs/issues).
2. **Want a feature?** Start a discussion.
3. **Ready to code?** Fork, branch, test, and submit a PR.
4. **Review PRs** - help review and test contributions.
5. **Star the repo** - it helps us grow!

## Support & Community

- **Documentation**: [GoDoc](https://godoc.org/github.com/bluespada/qjs)
- **Issues**: [GitHub Issues](https://github.com/bluespada/qjs/issues)
- **Discussions**: [GitHub Discussions](https://github.com/bluespada/qjs/discussions)

**Getting Help:**
1. Check existing issues and documentation.
2. Create a minimal reproduction case.
3. Include Go version, OS, and QJS version.
4. Be specific about expected vs actual behavior.

## Roadmap

### Achieved

- **Enhanced ProxyValue capabilities.** Registry-backed pass-through keeps Go values and function proxies intact across the JS boundary, with panic recovery and async callback support.
- **Improved GO-JS type conversions.** Dedicated converters cover scalars, structs, maps, sets, arrays, typed arrays, ArrayBuffers, dates, BigInt, channels, functions, and JSON-unmarshaler fields.
- **More examples and documentation.** README examples and reference sections cover async ownership, module namespaces, sandbox controls, custom wasm builds, pooling, and error handling. The [docs/](docs/README.md) guides cover architecture, conversion rules, ownership, sandbox limits, and a runnable host-bridge example.
- **Performance optimizations.** Shared wazero runtimes, compilation caching, pooled exported functions, typed conversion fast paths, lower-allocation runtime and conversion paths, and a repeatable benchmark suite.

### Planned

- **Node.js-like standard library.** The bundled wasm exposes the QuickJS `qjs:std` and `qjs:os` modules, but there is no Node.js-compatible module layer for `fs`, `path`, `process`, or CommonJS.
- Further performance work guided by the benchmark results.

## License

MIT License - see [LICENSE](LICENSE) file.

## Acknowledgments

Built on the shoulders of giants:

- **[QuickJS](https://bellard.org/quickjs/)** by Fabrice Bellard - The elegant JavaScript engine.
- **[Wazero](https://wazero.io/)** - Pure Go WebAssembly runtime.
- **[QuickJS-NG](https://github.com/quickjs-ng/quickjs)** - Maintained QuickJS fork.
- **[fastschema/qjs](https://github.com/fastschema/qjs)** - The upstream project this repository forks.

---

**Ready to run JavaScript safely in your Go apps?**

```bash
go get github.com/bluespada/qjs
```

**Questions? Ideas? Contributions?** We're here to help → [Start a discussion](https://github.com/bluespada/qjs/discussions)
