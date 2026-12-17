package qjs

import "math"

const (
	jsTagBigInt        = -9
	jsTagSymbol        = -8
	jsTagString        = -7
	jsTagStringRope    = -6
	jsTagObject        = -1
	jsTagInt           = 0
	jsTagBool          = 1
	jsTagNull          = 2
	jsTagUndefined     = 3
	jsTagUninitialized = 4
	jsTagShortBigInt   = 7
	jsTagFloat64       = 8

	jsFloat64TagAddend = 0x7ff80000 - jsTagBigInt + 1

	jsNaNValue = uint64(0xfffffff6) << 32

	jsTagRefCountThreshold = ^uint32(8)
)

func jsValueTag(raw uint64) int32 {
	return int32(raw >> 32)
}

func isJSFloat64Tag(tag int32) bool {
	return uint32(tag-jsTagBigInt) >= uint32(jsTagFloat64-jsTagBigInt)
}

func (v *Value) tag() int32 {
	if v != nil && v.goErr != nil {
		return jsTagUndefined
	}

	return jsValueTag(v.Raw())
}

func jsMKVal(tag int32, val uint32) uint64 {
	return uint64(uint32(tag))<<32 | uint64(val)
}

func jsValueHasRefCount(raw uint64) bool {
	return uint32(raw>>32) >= jsTagRefCountThreshold
}

func jsEncodeFloat64(val float64) uint64 {
	bits := math.Float64bits(val)
	if bits&0x7fffffffffffffff > 0x7ff0000000000000 {
		return jsNaNValue
	}

	return bits - uint64(jsFloat64TagAddend)<<32
}

func (c *Context) newImmediateValue(raw uint64) *Value {
	return &Value{context: c, handle: NewHandle(c.runtime, raw)}
}

func (c *Context) cloneValueFromRaw(raw uint64) *Value {
	if !jsValueHasRefCount(raw) {
		return c.newImmediateValue(raw)
	}

	return c.newImmediateValue(c.runtime.call("QJS_CloneValue", c.Raw(), raw))
}

func (v *Value) numberFloat64() (float64, bool) {
	raw := v.Raw()

	switch tag := jsValueTag(raw); {
	case tag == jsTagInt:
		return float64(int32(raw)), true
	case isJSFloat64Tag(tag):
		return math.Float64frombits(raw + uint64(jsFloat64TagAddend)<<32), true
	default:
		return 0, false
	}
}
