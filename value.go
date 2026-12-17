package qjs

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"time"
	"unsafe"
)

type (
	Function      func(ctx *This) (*Value, error)
	AsyncFunction func(ctx *This)
	JSAtom        uint32
)

type Value struct {
	handle  *Handle
	context *Context
	// goErr carries an error from a poisoned runtime that cannot call wasm.
	goErr error
}

type This struct {
	*Value

	context *Context
	args    []*Value
	argBuf  [4]*Value
	promise *Value
	isAsync bool
}

type JSPropertyEnum struct {
	isEnumerable bool
	atom         JSAtom
}

const jsPropertyEnumSize = uint32(unsafe.Sizeof(JSPropertyEnum{}))

// Atom represents a JavaScript atom:
// Object property names and some strings are stored as Atoms (unique strings) to save memory and allow fast comparison.
type Atom struct {
	*Value

	context *Context
}

type OwnProperty struct {
	isEnumerable bool
	atom         Atom
}

func (p OwnProperty) String() string {
	return p.atom.String()
}

// Free releases the property's atom reference.
func (p OwnProperty) Free() {
	p.atom.Free()
}

func (t *This) Context() *Context {
	return t.context
}

func (t *This) Args() []*Value {
	return t.args
}

func (t *This) Promise() *Value {
	if t.promise == nil {
		t.promise = t.context.NewUndefined()
	}

	return t.promise
}

func (t *This) IsAsync() bool {
	return t.isAsync
}

func (a Atom) Free() {
	if a.Value == nil || a.handle == nil || a.handle.raw == 0 || a.context.runtime.moduleClosed() {
		return
	}

	raw := a.handle.raw
	a.context.Call("JS_FreeAtom", a.context.Raw(), raw)
	a.handle.raw = 0
}

func (a Atom) String() string {
	result := a.context.Call("QJS_AtomToCString", a.context.Raw(), a.Raw())
	defer result.handle.Free()

	return result.handle.StringOwned()
}

func (a Atom) ToValue() *Value {
	return a.context.Call("JS_AtomToValue", a.context.Raw(), a.Raw())
}

func (v *Value) Handle() *Handle {
	return v.handle
}

func (v *Value) Raw() uint64 {
	if v == nil || v.handle == nil {
		return 0
	}

	return v.handle.raw
}

func (v *Value) Free() {
	if v != nil && v.Raw() != 0 {
		if jsValueHasRefCount(v.handle.raw) {
			v.context.FreeJsValue(v.handle.raw)
		}

		v.handle.raw = 0
	}
}

func (v *Value) Context() *Context {
	return v.context
}

func (v *Value) Ctx() uint64 {
	return v.context.Raw()
}

func (v *Value) Call(name string, args ...uint64) *Value {
	return v.context.Call(name, args...)
}

func (v *Value) Clone() *Value {
	if v != nil && v.goErr != nil {
		return v.context.newGoErrorValue(v.goErr)
	}

	raw := v.Raw()
	if !jsValueHasRefCount(raw) {
		return v.context.newImmediateValue(raw)
	}

	return v.Call("QJS_CloneValue", v.Ctx(), raw)
}

func (v *Value) Type() string {
	if v != nil && v.goErr != nil {
		return "Error"
	}

	// Check Symbol first, as it is a special case
	if v.IsSymbol() {
		return "Symbol"
	}

	if v.IsQJSProxyValue() {
		return "QJSProxyValue"
	}

	if v.IsNaN() {
		return "NaN"
	}

	if v.IsInfinity() {
		return "Infinity"
	}

	if v.IsBigInt() {
		return "BigInt"
	}

	if v.IsNumber() {
		return "Number"
	}

	if v.IsDate() {
		return "Date"
	}

	if v.IsBool() {
		return "Boolean"
	}

	if v.IsNull() {
		return "Null"
	}

	if v.IsUndefined() {
		return "Undefined"
	}

	if v.IsUninitialized() {
		return "Uninitialized"
	}

	if v.IsString() {
		return "String"
	}

	if v.IsError() {
		return "Error"
	}

	if v.IsArray() {
		return "Array"
	}

	if v.IsMap() {
		return "Map"
	}

	if v.IsSet() {
		return "Set"
	}

	// Check Promise before Function and Constructor.
	if v.IsPromise() {
		return "Promise"
	}

	// Check Constructor before Function.
	if v.IsConstructor() {
		name := v.GetPropertyStr("name")
		defer name.Free()

		constructorName := ""
		if name.IsString() && name.String() != "" {
			constructorName = " " + name.String()
		}

		return "Constructor" + constructorName
	}

	if v.IsFunction() {
		return "Function"
	}

	if v.IsByteArray() {
		return "ArrayBuffer"
	}

	return "unknown"
}

func (v *Value) NewUndefined() *Value {
	return v.context.NewUndefined()
}

// GetOwnPropertyNames returns the names of the properties of the value.
func (v *Value) GetOwnPropertyNames() (_ []string, err error) {
	pList := v.GetOwnProperties()

	names := make([]string, len(pList))

	for i := range names {
		names[i] = pList[i].String()
		pList[i].Free()
	}

	return names, nil
}

func (v *Value) GetOwnProperties() []OwnProperty {
	packed := v.context.Call("QJS_GetOwnPropertyNames", v.Ctx(), v.Raw())
	// The packed header is a libc allocation we own and the only handle on the array
	// address, so it has to be released here.
	defer packed.handle.Free()

	if packed.Raw() == 0 {
		return []OwnProperty{}
	}

	ptr, entriesCount := v.context.runtime.mem.UnpackPtr(packed.Raw())

	// The array itself belongs to the QuickJS allocator, so it goes back through
	// js_free rather than libc free. The atoms stay owned by the returned values.
	defer v.context.FreePropertyEnum(uint64(ptr))

	if entriesCount == 0 {
		return []OwnProperty{}
	}

	// Block size: number of entries * sizeof(JSPropertyEnum)
	blockSize := entriesCount * jsPropertyEnumSize
	bytes := v.context.MemRead(ptr, uint64(blockSize))

	// SAFETY: This converts C memory layout to Go structs.
	// The memory comes from QJS C code and matches JSPropertyEnum layout.
	// This is safe because:
	// 1. Memory size is validated (size * jsPropertyEnumSize)
	// 2. JSPropertyEnum layout matches C struct layout
	// 3. Memory lifetime is managed by context.FreeHandle()
	entries := unsafe.Slice((*JSPropertyEnum)(unsafe.Pointer(&bytes[0])), entriesCount)

	property := make([]OwnProperty, len(entries))

	for i, entry := range entries {
		property[i].isEnumerable = entry.isEnumerable
		property[i].atom = Atom{
			context: v.context,
			Value: v.context.NewValue(NewHandle(
				v.context.runtime,
				uint64(entry.atom),
			)),
		}
	}

	return property
}

// FreePropertyEnum releases a JSPropertyEnum array allocated by QuickJS.
// The array is a QuickJS allocation, so it goes back through js_free rather than
// libc free. The atoms stay owned by the returned OwnProperty values.
func (c *Context) FreePropertyEnum(addr uint64) {
	if c.runtime.moduleClosed() {
		return
	}

	c.Call("QJS_FreePropertyEnum", c.Raw(), addr)
}

func (v *Value) GetProperty(name *Value) *Value {
	atom := v.Call("JS_ValueToAtom", v.Ctx(), name.Raw())
	// JS_ValueToAtom leases an owned atom, and it is a JSAtom rather than a
	// JSValue, so it must be released with JS_FreeAtom.
	defer Atom{context: v.context, Value: atom}.Free()

	return v.Call("JS_GetProperty", v.Ctx(), v.Raw(), atom.Raw())
}

func (v *Value) SetProperty(name, val *Value) {
	atom := v.Call("JS_ValueToAtom", v.Ctx(), name.Raw())
	// JS_ValueToAtom leases an owned atom, and it is a JSAtom rather than a
	// JSValue, so it must be released with JS_FreeAtom.
	defer Atom{context: v.context, Value: atom}.Free()

	// JS_SetProperty takes ownership of val, so hand it a reference of its own.
	v.Call("JS_SetProperty", v.Ctx(), v.Raw(), atom.Raw(), val.Clone().Raw())
}

// GetPropertyStr returns the value of the property with the given name.
func (v *Value) GetPropertyStr(name string) *Value {
	if v != nil && v.goErr != nil {
		return v.context.newGoErrorValue(v.goErr)
	}

	nameVal := v.context.NewStringHandle(name)
	defer nameVal.Free()

	return v.Call("JS_GetPropertyStr", v.Ctx(), v.Raw(), nameVal.Raw())
}

// SetPropertyStr sets the value of the property with the given name.
func (v *Value) SetPropertyStr(name string, val *Value) {
	if val != nil {
		nameVal := v.context.NewStringHandle(name)
		defer nameVal.Free()

		// JS_SetPropertyStr takes ownership of val, so hand it a reference of its own.
		v.Call("JS_SetPropertyStr", v.Ctx(), v.Raw(), nameVal.Raw(), val.Clone().Raw())
	}
}

// HasPropertyIndex returns true if the value has the property with the given index.
func (v *Value) HasPropertyIndex(index int64) bool {
	prop := v.context.NewAtomIndex(index)
	defer prop.Free()

	return v.Call("JS_HasProperty", v.Ctx(), v.Raw(), prop.Raw()).Bool()
}

// HasProperty returns true if the value has the property with the given name.
func (v *Value) HasProperty(name string) bool {
	prop := v.context.NewAtom(name)
	defer prop.Free()

	return v.Call("JS_HasProperty", v.Ctx(), v.Raw(), prop.Raw()).Bool()
}

// DeleteProperty deletes the property with the given name.
func (v *Value) DeleteProperty(name string) bool {
	prop := v.context.NewAtom(name)
	defer prop.Free()

	return v.Call("JS_DeleteProperty", v.Ctx(), v.Raw(), prop.Raw(), uint64(1)).Bool()
}

// Invoke call the object's method with the given name and arguments.
func (v *Value) Invoke(fname string, args ...any) (value *Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			if trap := trapErrorFromPanic(r); trap != nil {
				value = nil
				err = fmt.Errorf("failed to invoke %s: %w", fname, trap)

				return
			}

			if ctxErr := contextErrorFromPanic(r); ctxErr != nil {
				value = nil
				err = fmt.Errorf("failed to invoke %s: %w", fname, ctxErr)

				return
			}

			panic(r)
		}
	}()

	jsArgs := make([]*Value, len(args))
	for i, arg := range args {
		if jsArgs[i], err = ToJsValue(v.context, arg); err != nil {
			return nil, err
		}
		defer jsArgs[i].Free()
	}

	return v.InvokeJS(fname, jsArgs...)
}

// InvokeJS call the object's method with the given name and JS arguments.
func (v *Value) InvokeJS(fname string, args ...*Value) (value *Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			if trap := trapErrorFromPanic(r); trap != nil {
				value = nil
				err = fmt.Errorf("failed to invoke %s: %w", fname, trap)

				return
			}

			if ctxErr := contextErrorFromPanic(r); ctxErr != nil {
				value = nil
				err = fmt.Errorf("failed to invoke %s: %w", fname, ctxErr)

				return
			}

			panic(r)
		}
	}()

	if err := v.context.runtime.beginExecution(); err != nil {
		return nil, fmt.Errorf("failed to invoke %s: %w", fname, err)
	}
	defer v.context.runtime.endExecution()

	if !v.IsObject() {
		return v.NewUndefined(), ErrCallFuncOnNonObject
	}

	fn := v.GetPropertyStr(fname)
	defer fn.Free()

	if !fn.IsFunction() {
		return v.NewUndefined(), fmt.Errorf("JS property '%s' is not a function", fname)
	}

	argc, argvPtr := createJsCallArgs(v.context, args...)
	defer v.context.FreeHandle(argvPtr)

	jsCallArgs := []uint64{v.Ctx(), fn.Raw(), v.Raw(), argc, argvPtr}
	result := v.Call("QJS_Call", jsCallArgs...)

	return normalizeJsValue(v.context, result)
}

// SetPropertyIndex sets the value of the property with the given index.
func (v *Value) SetPropertyIndex(index int64, val *Value) {
	// JS_SetPropertyUint32 takes ownership of val, so hand it a reference of its own.
	v.Call("JS_SetPropertyUint32", v.Ctx(), v.Raw(), uint64(index), val.Clone().Raw())
}

// GetPropertyIndex returns the value of the property with the given index.
func (v *Value) GetPropertyIndex(index int64) *Value {
	return v.Call("QJS_GetPropertyUint32", v.Ctx(), v.Raw(), uint64(index))
}

// Len returns the length of the array.
func (v *Value) Len() int64 {
	l := v.GetPropertyStr("length")
	defer l.Free()

	return l.Int64()
}

// ByteLen returns the length of the ArrayBuffer.
func (v *Value) ByteLen() int64 {
	return v.GetPropertyStr("byteLength").Int64()
}

// ToByteArray returns the byte array of the ArrayBuffer.
func (v *Value) ToByteArray() []byte {
	v2 := v.Clone()
	defer v2.Free()

	result := v2.context.Call("QJS_GetArrayBuffer", v2.context.Raw(), v2.Raw())
	defer result.handle.Free()

	return result.handle.Bytes()
}

func (v *Value) Exception() error {
	if v != nil && v.goErr != nil {
		return v.goErr
	}

	cause := v.String()

	stack := v.GetPropertyStr("stack")
	defer stack.Free()

	if stack.IsUndefined() {
		return errors.New(cause)
	}

	stackStr := stack.String()

	return errors.New(cause + "\n" + stackStr)
}

func (v *Value) IsNumber() bool {
	tag := v.tag()

	return tag == jsTagInt || isJSFloat64Tag(tag)
}

func (v *Value) IsNaN() bool {
	if f, ok := v.numberFloat64(); ok {
		return math.IsNaN(f)
	}

	return v.String() == "NaN"
}

func (v *Value) IsInfinity() bool {
	if f, ok := v.numberFloat64(); ok {
		return math.IsInf(f, 1)
	}

	return v.String() == "Infinity"
}

func (v *Value) IsBigInt() bool {
	tag := v.tag()

	return tag == jsTagBigInt || tag == jsTagShortBigInt
}

func (v *Value) IsDate() bool {
	return v.Call("JS_IsDate", v.Raw()).handle.Bool()
}

func (v *Value) IsBool() bool {
	return v.tag() == jsTagBool
}

func (v *Value) IsNull() bool {
	return v.tag() == jsTagNull
}

func (v *Value) IsUndefined() bool {
	return v.tag() == jsTagUndefined
}

// func (v *Value) IsException() bool {
// 	return v.Call("QJS_IsException", v.Raw()).handle.Bool()
// }

func (v *Value) IsUninitialized() bool {
	return v.tag() == jsTagUninitialized
}

func (v *Value) IsString() bool {
	tag := v.tag()

	return tag == jsTagString || tag == jsTagStringRope
}

func (v *Value) IsSymbol() bool {
	return v.tag() == jsTagSymbol
}

func (v *Value) IsQJSProxyValue() bool {
	return v.IsObject() && v.IsGlobalInstanceOf("QJS_PROXY_VALUE")
}

func (v *Value) IsObject() bool {
	return v.tag() == jsTagObject
}

func (v *Value) IsArray() bool {
	return v.Call("QJS_IsArray", v.Raw()).handle.Bool()
}

func (v *Value) IsError() bool {
	if v != nil && v.goErr != nil {
		return true
	}

	return v.Call("QJS_IsError", v.Ctx(), v.Raw()).handle.Bool()
}

func (v *Value) IsFunction() bool {
	return v.Call("QJS_IsFunction", v.Ctx(), v.Raw()).handle.Bool()
}

func (v *Value) IsConstructor() bool {
	return v.Call("QJS_IsConstructor", v.Ctx(), v.Raw()).handle.Bool()
}

func (v *Value) IsPromise() bool {
	return v.Call("QJS_IsPromise", v.Ctx(), v.Raw()).handle.Bool()
}

// Resolve resolves a promise with the given arguments.
// This method is intended for use with Go function bindings (this.Promise() in async Go functions).
// It will NOT work with native JavaScript promises created via "new Promise()".
// For native JS promises, use direct function calls or Promise.withResolvers instead.
func (v *Value) Resolve(args ...*Value) error {
	if v.IsPromise() {
		result, err := v.InvokeJS("resolve", args...)
		if err != nil {
			return err
		}

		result.Free()
	}

	return nil
}

// Reject rejects a promise with the given arguments.
// This method is intended for use with Go function bindings (this.Promise() in async Go functions).
// It will NOT work with native JavaScript promises created via "new Promise()".
// For native JS promises, use direct function calls or Promise.withResolvers instead.
func (v *Value) Reject(args ...*Value) error {
	if v.IsPromise() {
		result, err := v.InvokeJS("reject", args...)
		if err != nil {
			return err
		}

		result.Free()
	}

	return nil
}

func (v *Value) Await() (value *Value, err error) {
	awaitStarted := false

	defer func() {
		// QJS_Await consumes the promise reference on every terminal path.
		if awaitStarted && v.handle != nil {
			v.handle.raw = 0
		}

		if r := recover(); r != nil {
			if trap := trapErrorFromPanic(r); trap != nil {
				value = nil
				err = fmt.Errorf("failed to await JS promise: %w", trap)

				return
			}

			if ctxErr := contextErrorFromPanic(r); ctxErr != nil {
				value = nil
				err = fmt.Errorf("failed to await JS promise: %w", ctxErr)

				return
			}

			panic(r)
		}
	}()

	if err := v.context.runtime.beginExecution(); err != nil {
		return nil, fmt.Errorf("failed to await JS promise: %w", err)
	}
	defer v.context.runtime.endExecution()

	if !v.IsPromise() {
		return nil, newInvalidJsInputErr("Promise", v)
	}

	awaitStarted = true
	result := v.Call("QJS_Await", v.Ctx(), v.Raw())

	return normalizeJsValue(v.context, result)
}

func (v *Value) IsMap() bool {
	return v.IsObject() && v.IsGlobalInstanceOf("Map") ||
		v.String() == "[object Map]"
}

func (v *Value) IsSet() bool {
	return v.IsObject() && v.IsGlobalInstanceOf("Set") ||
		v.String() == "[object Set]"
}

// IsGlobalInstanceOf checks if the value is an instance of the given global constructor.
func (v *Value) IsGlobalInstanceOf(name string) bool {
	ctor := v.context.Global().GetPropertyStr(name)
	defer ctor.Free()

	if ctor.IsUndefined() {
		return false
	}

	instanceOf := v.Call("QJS_IsInstanceOf", v.Ctx(), v.Raw(), ctor.Raw())

	return instanceOf.handle.Bool()
}

// IsByteArray return true if the value is array buffer.
func (v *Value) IsByteArray() bool {
	return v.IsObject() && v.IsGlobalInstanceOf("ArrayBuffer") ||
		v.String() == "[object ArrayBuffer]"
}

// Object returns the object value of the value.
func (v *Value) Object() *Value {
	return v.Call("JS_ToObject", v.Ctx(), v.Raw())
}

// ForEach iterates over the properties of the object and calls the given function for each property.
func (v *Value) ForEach(fn func(key *Value, value *Value)) {
	if !v.IsObject() {
		return
	}

	props := v.GetOwnProperties()
	for _, prop := range props {
		key := prop.atom

		keyValue := key.ToValue()
		if keyValue.String() == "length" {
			keyValue.Free()
			key.Free()

			continue // Skip the length property
		}

		value := v.GetProperty(keyValue)
		fn(keyValue, value)

		keyValue.Free()
		key.Free()
		value.Free()
	}
}

// Bytes reads the packed payload without releasing it. The returned bytes are a copy.
// Use for payloads owned elsewhere, such as an ArrayBuffer's backing store; for
// bytecode from Compile, the payload is owned and released by compile itself.
func (v *Value) Bytes() []byte {
	return v.handle.Bytes()
}

func (v *Value) String() string {
	if v != nil && v.goErr != nil {
		return v.goErr.Error()
	}

	result := v.Call("QJS_ToCString", v.Ctx(), v.Raw())
	defer result.handle.Free()

	return result.handle.StringOwned()
}

// JSONStringify returns the JSON string representation of the value.
func (v *Value) JSONStringify() (_ string, err error) {
	defer func() {
		r := AnyToError(recover())
		if r != nil {
			err = fmt.Errorf("failed to stringify JS value: %w", r)
		}
	}()

	if err := v.context.runtime.beginExecution(); err != nil {
		return "", fmt.Errorf("failed to stringify JS value: %w", err)
	}
	defer v.context.runtime.endExecution()

	result := v.Call("QJS_JSONStringify", v.Ctx(), v.Raw())
	defer result.handle.Free()

	if err := v.context.runtime.executionError(); err != nil {
		if v.context.HasException() {
			_ = v.context.Exception()
		}

		return "", fmt.Errorf("failed to stringify JS value: %w", err)
	}

	if v.context.HasException() {
		return "", fmt.Errorf("failed to stringify JS value: %w", v.context.takeException())
	}

	return result.handle.StringOwned(), nil
}

// DateTime returns the date value of the value.
func (v *Value) DateTime(tzs ...string) *time.Time {
	var loc *time.Location
	if len(tzs) > 0 && tzs[0] != "" {
		loc = ParseTimezone(tzs[0])
	} else {
		loc = time.Local
	}

	if !v.IsDate() {
		return nil
	}

	epochValue := v.Call("QJS_ToEpochTime", v.Ctx(), v.Raw())
	defer epochValue.Free()

	epoch := epochValue.handle.Float64()

	// Check for NaN which indicates an invalid Date
	// Note: NaN != NaN is true, so this checks for NaN
	if epoch != epoch {
		return nil
	}

	epochNs := int64(epoch * 1e6)
	t := time.Unix(0, epochNs).In(loc)

	return &t
}

// Bool returns the boolean value of the value.
func (v *Value) Bool() bool {
	raw := v.Raw()
	if jsValueTag(raw) == jsTagBool {
		return int32(raw) != 0
	}

	return v.Call("JS_ToBool", v.Ctx(), raw).handle.Bool()
}

// Int32 returns the int32 value of the value.
// in c int is 32 bit, but in go it is depends on the architecture.
func (v *Value) Int32() int32 {
	return v.Call("QJS_ToInt32", v.Ctx(), v.Raw()).handle.Int32()
}

func (v *Value) Int64() int64 {
	return v.Call("QJS_ToInt64", v.Ctx(), v.Raw()).handle.Int64()
}

// Uint32 returns the uint32 value of the value.
func (v *Value) Uint32() uint32 {
	return v.Call("QJS_ToUint32", v.Ctx(), v.Raw()).handle.Uint32()
}

// Float64 returns the float64 value of the value.
func (v *Value) Float64() float64 {
	if f, ok := v.numberFloat64(); ok {
		return f
	}

	return v.Call("QJS_ToFloat64", v.Ctx(), v.Raw()).handle.Float64()
}

// BigInt returns the big.Int value of the value.
func (v *Value) BigInt() *big.Int {
	if !v.IsBigInt() {
		return nil
	}

	val, _ := new(big.Int).SetString(v.String(), 10)

	return val
}

// ToArray returns the array value of the value. DO NOT FREE.
func (v *Value) ToArray() (*Array, error) {
	if !v.IsArray() {
		return nil, fmt.Errorf("expected JS array, got %s=%s", v.Type(), v.String())
	}

	return NewArray(v), nil
}

// ToMap returns the map value of the value. DO NOT FREE.
func (v *Value) ToMap() *Map {
	if !v.IsMap() {
		return nil
	}

	return NewMap(v)
}

// ToSet returns the set value of the value. DO NOT FREE.
func (v *Value) ToSet() *Set {
	if !v.IsSet() {
		return nil
	}

	return NewSet(v)
}

// New creates a new instance of the value as a constructor with the given arguments.
func (v *Value) New(args ...*Value) *Value {
	return v.CallConstructor(args...)
}

func (v *Value) newErrorValue(err error) (result *Value) {
	if v == nil || v.context == nil {
		return nil
	}

	if v.context.runtime.poisoned() {
		return v.context.newGoErrorValue(err)
	}

	if v.context.runtime.moduleClosed() {
		return nil
	}

	defer func() {
		if recover() != nil {
			result = nil
		}
	}()

	return v.context.NewError(err)
}

func (c *Context) newGoErrorValue(err error) *Value {
	return &Value{
		context: c,
		handle:  NewHandle(c.runtime, 0),
		goErr:   err,
	}
}

// CallConstructor calls the constructor with the given arguments.
func (v *Value) CallConstructor(args ...*Value) (result *Value) {
	defer func() {
		if r := recover(); r != nil {
			if trap := trapErrorFromPanic(r); trap != nil {
				result = v.newErrorValue(trap)

				return
			}

			panic(r)
		}
	}()

	if err := v.context.runtime.beginExecution(); err != nil {
		return v.newErrorValue(err)
	}
	defer v.context.runtime.endExecution()

	if !v.IsConstructor() {
		return v.context.NewError(ErrObjectNotAConstructor)
	}

	argc, argvPtr := createJsCallArgs(v.context, args...)
	defer v.context.FreeHandle(argvPtr)

	jsCallArgs := []uint64{v.Ctx(), v.Raw(), argc, argvPtr}
	result = v.Call("JS_CallConstructor", jsCallArgs...)

	if err := v.context.runtime.executionError(); err != nil {
		if v.context.HasException() {
			_ = v.context.Exception()
		}
		result.Free()

		return v.newErrorValue(err)
	}

	return result
}

// The Consume variants transfer one reference to QuickJS instead of duplicating it.
// They exist for internal call sites that build a value purely to hand it over;
// using them avoids both the duplicate and the leak that would follow if such a site
// were switched to the public (non-consuming) setters.

// setPropertyStrConsume stores val under name and transfers ownership to QuickJS.
// The caller's handle is invalidated, so a later Free or use is a no-op.
func (v *Value) setPropertyStrConsume(name string, val *Value) {
	if val == nil {
		return
	}

	nameVal := v.context.NewStringHandle(name)
	defer nameVal.Free()

	v.Call("JS_SetPropertyStr", v.Ctx(), v.Raw(), nameVal.Raw(), val.Raw())

	if val.handle != nil {
		val.handle.raw = 0
	}
}

// setPropertyIndexConsume stores val at index and transfers ownership to QuickJS.
// The caller's handle is invalidated, so a later Free or use is a no-op.
func (v *Value) setPropertyIndexConsume(index int64, val *Value) {
	if val == nil {
		return
	}

	v.Call("JS_SetPropertyUint32", v.Ctx(), v.Raw(), uint64(index), val.Raw())

	if val.handle != nil {
		val.handle.raw = 0
	}
}
