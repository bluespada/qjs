# Conversions and ownership

QJS converts values through `ToJsValue`, `ToGoValue`, typed helpers such as `JsArrayToGo`, `JsSetToGo`, and `JsFuncToGo`, and the `Context` constructors. Conversion errors include the failing value, element index, or map key when available.

## Go to JavaScript

`qjs.ToJsValue(ctx, value)` handles these categories:

- `nil` becomes `null`.
- bools, signed and unsigned integers, and floats become JavaScript numbers. A `uint64` above `math.MaxInt64` becomes `float64`.
- strings become JavaScript strings. `[]byte` becomes an `ArrayBuffer`, and `time.Time` or `*time.Time` becomes a `Date`.
- structs become JS objects. Exported fields use their JSON tag name when a tag exists. Embedded fields are promoted, methods are exposed, and circular references are tracked.
- slices and arrays become JS arrays. Maps become JS objects with stringified keys. Channels become objects with `type`, `send`, `receive`, and `close` members.
- functions become JS functions. `Context.Function` creates a callable proxy. `Context.SetFunc`, `Context.SetAsyncFunc`, and `Context.RegisterOp` register a callback on the global object.
- pointers to non-struct values are followed and converted. A pointer to a struct keeps pointer receiver methods available on the JS object.

`ToJsValue` registers each object it creates in the runtime registry and stores `__registry_id` and `__go_type` on the object. `ToGoValue` checks that registry entry first, so a Go value that crosses into JavaScript and comes back can be returned without rebuilding it. The registry stores the value as passed. Pass a pointer struct when you need the same instance back; a value struct returns the registered value.

Property writes from JavaScript do not write back to the registered Go value because the registry lookup happens before field conversion. Methods exposed on the JS object call the original Go receiver, so a pointer receiver method can mutate the original struct.

If a script deletes `__registry_id` or sets an unknown ID, conversion falls back to normal field conversion. If the ID names a known entry with the wrong Go type, the type assertion returns an error and there is no field fallback.

Use `Context.NewProxyValue` when JavaScript only needs to hold a value for a callback. `Value.IsQJSProxyValue` detects that wrapper. `__registry_id` and `__go_type` are bookkeeping properties visible to JavaScript, so treat them as part of the conversion contract.

`Context.RegisterOps` checks every op before registering any of them. An empty op name returns `ErrEmptyOpName`; a nil function returns `ErrNilOpFunction`.

## JavaScript to Go

`qjs.ToGoValue[T](value, samples...)` uses the sample type to choose a target. Helpers such as `JsArrayToGo`, `JsSetToGo`, `JsObjectOrMapToGoStruct`, and `JsFuncToGo` expose the same conversion paths directly.

- `*Value` returns the original wrapper. `Value` returns a copy of the wrapper struct.
- Proxy values and registry-backed objects return the registered Go value when it matches `T`.
- Primitive values convert to Go numbers, strings, bools, and `*big.Int` or `big.Int` for BigInt values. NaN and infinity return conversion errors for numeric targets.
- `Date` becomes `time.Time`. `RegExp` becomes its string form. `ArrayBuffer` and typed array views become `[]byte`, with offset and length applied for typed arrays.
- Arrays convert to slices, arrays, `[]any`, or a JSON-backed target for other types. Sets use a direct path for slices, arrays, and interfaces, and a JSON fallback for other targets.
- Maps and plain objects convert to Go maps or structs. Struct fields follow JSON tags and embedded field promotion. Field types that implement `json.Unmarshaler` decode from their JSON representation.
- Functions convert to Go function types through `JsFuncToGo`. The returned Go function holds a cloned JS function value and can call back into the runtime.
- Nested values share a `Tracker` so circular references return an error instead of recursing forever.

Conversion failures wrap the cause with a message that names the source. When a direct numeric conversion would overflow the Go type, the error names the value and target type.

## Value lifetime and handles

QuickJS values are reference-counted. Keep these rules in mind when mixing the typed API with `Value` and `Handle`:

- Values returned by `Eval`, `Load`, property getters, constructors, and calls belong to the caller. Call `Free` when done.
- `SetPropertyStr`, `SetProperty`, and `SetPropertyIndex` clone the stored value. The caller keeps its reference and must still call `Free`.
- `Await` consumes the promise reference once it reaches `QJS_Await`, on success and failure. If it fails before that point, such as when the value is not a promise, the caller still owns the promise and must free it. An error after `QJS_Await` returns a nil value. The resolved value returned on success is owned by the caller.
- `Global` and the cached constructor values live with the `Context`. Do not free them or functions registered through `SetFunc` or `SetAsyncFunc`.
- `Context.Function` returns an owned JavaScript function. `SetFunc` and `SetAsyncFunc` consume that function when registering it. Free a `Context.Function` value only when you did not register it.
- `Handle` values returned by `NewStringHandle` and `NewBytes` are raw wasm payloads, not JS values. Call `Handle.Free`.
- `Handle.String` and `Handle.Bytes` copy the payload and leave the handle alive. `Handle.StringOwned` and `Handle.BytesOwned` copy and consume the handle.

`Context.ParseJSON` and the constructors return owned values. `NewArray`, `NewMap`, and `NewSet` return wrappers that embed a `Value`, and `Free` is promoted from that embedded value. Immediate values such as numbers, bools, `null`, and `undefined` do not hold a heap reference, so `Free` is a cheap no-op after clearing the handle.

## Low-level memory

`Runtime.Mem()` returns a `Mem` wrapper with checked `Read`, `Write`, `ReadString`, `WriteString`, and primitive helpers. `Malloc` can grow wasm memory, so do not keep a slice returned by `Mem.Read` across another allocation or call. Read the range again after memory can move.

For packed values, `Mem.UnpackPtr` reads an 8-byte little-endian payload and returns the 32-bit address and size. `Mem.UnpackPtr` panics on a read error. Use the error-returning methods when you need to handle bad pointers.
