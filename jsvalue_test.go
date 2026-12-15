package qjs_test

import (
	"math"
	"testing"

	"github.com/bluespada/qjs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func evalValue(t *testing.T, ctx *qjs.Context, code string) *qjs.Value {
	t.Helper()

	val, err := ctx.Eval("test.js", qjs.Code(code))
	require.NoError(t, err)
	t.Cleanup(val.Free)

	return val
}

func TestValueScalarPredicates(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	tests := []struct {
		name        string
		code        string
		isNumber    bool
		isString    bool
		isBigInt    bool
		isBool      bool
		isNull      bool
		isUndefined bool
		isSymbol    bool
		isObject    bool
	}{
		{name: "int", code: "42", isNumber: true},
		{name: "negative_int", code: "-7", isNumber: true},
		{name: "float", code: "3.5", isNumber: true},
		{name: "large_integer", code: "2147483648", isNumber: true},
		{name: "string", code: `"hello"`, isString: true},
		{name: "concatenated_string", code: `(() => { const a = "he"; return a + "llo"; })()`, isString: true},
		{name: "short_bigint", code: "1n", isBigInt: true},
		{name: "big_bigint", code: `BigInt("999999999999999999999999")`, isBigInt: true},
		{name: "bool_true", code: "true", isBool: true},
		{name: "bool_false", code: "false", isBool: true},
		{name: "null", code: "null", isNull: true},
		{name: "undefined", code: "undefined", isUndefined: true},
		{name: "symbol", code: `Symbol("s")`, isSymbol: true},
		{name: "object", code: "({})", isObject: true},
		{name: "array", code: "[]", isObject: true},
		{name: "function", code: "(() => {})", isObject: true},
		{name: "date", code: "new Date(0)", isObject: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val := evalValue(t, ctx, tt.code)
			assert.Equal(t, tt.isNumber, val.IsNumber())
			assert.Equal(t, tt.isString, val.IsString())
			assert.Equal(t, tt.isBigInt, val.IsBigInt())
			assert.Equal(t, tt.isBool, val.IsBool())
			assert.Equal(t, tt.isNull, val.IsNull())
			assert.Equal(t, tt.isUndefined, val.IsUndefined())
			assert.Equal(t, tt.isSymbol, val.IsSymbol())
			assert.Equal(t, tt.isObject, val.IsObject())
		})
	}
}

func TestValueFloat64Decoding(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	tests := []struct {
		name string
		code string
		want float64
	}{
		{name: "int", code: "42", want: 42},
		{name: "negative_int", code: "-7", want: -7},
		{name: "large_integer", code: "2147483648", want: 2147483648},
		{name: "float", code: "3.5", want: 3.5},
		{name: "negative_float", code: "-0.25", want: -0.25},
		{name: "max_float", code: "1e308", want: 1e308},
		{name: "subnormal", code: "5e-324", want: 5e-324},
		{name: "int32_boundary", code: "2147483647", want: 2147483647},
		{name: "int32_min", code: "-2147483648", want: -2147483648},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val := evalValue(t, ctx, tt.code)
			assert.Equal(t, tt.want, val.Float64())
		})
	}

	t.Run("string_coercion_falls_back_to_wasm", func(t *testing.T) {
		val := evalValue(t, ctx, `"3.5"`)
		assert.Equal(t, 3.5, val.Float64())
	})

	t.Run("bool_coercion_falls_back_to_wasm", func(t *testing.T) {
		val := evalValue(t, ctx, "true")
		assert.Equal(t, 1.0, val.Float64())
	})

	t.Run("negative_zero", func(t *testing.T) {
		val := evalValue(t, ctx, "(-1) * 0")
		require.True(t, val.IsNumber())
		assert.True(t, math.Signbit(val.Float64()))
	})
}

func TestValueNaNInfinityPredicates(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	t.Run("number_is_nan", func(t *testing.T) {
		val := evalValue(t, ctx, "NaN")
		assert.True(t, val.IsNaN())
		assert.True(t, math.IsNaN(val.Float64()))
		assert.False(t, val.IsInfinity())
	})

	t.Run("number_is_positive_infinity", func(t *testing.T) {
		val := evalValue(t, ctx, "Infinity")
		assert.False(t, val.IsNaN())
		assert.True(t, val.IsInfinity())
		assert.True(t, math.IsInf(val.Float64(), 1))
	})

	t.Run("number_is_negative_infinity", func(t *testing.T) {
		val := evalValue(t, ctx, "-Infinity")
		assert.False(t, val.IsNaN())
		assert.False(t, val.IsInfinity())
		assert.True(t, math.IsInf(val.Float64(), -1))
	})

	t.Run("finite_number", func(t *testing.T) {
		val := evalValue(t, ctx, "42")
		assert.False(t, val.IsNaN())
		assert.False(t, val.IsInfinity())
	})

	t.Run("string_with_nan_text_keeps_string_semantics", func(t *testing.T) {
		val := evalValue(t, ctx, `"NaN"`)
		assert.True(t, val.IsNaN())
		assert.False(t, val.IsInfinity())
	})

	t.Run("object_with_nan_to_string_keeps_string_semantics", func(t *testing.T) {
		val := evalValue(t, ctx, `({ toString() { return "NaN"; } })`)
		assert.True(t, val.IsNaN())
	})
}

func TestPrimitiveFunctionArguments(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	var (
		seenA int64
		seenS string
		seenB bool
		seenF float64
		seenI int8
	)

	fn := must(qjs.FuncToJS(ctx, func(a int64, s string, b bool, f float64, small int8) string {
		seenA = a
		seenS = s
		seenB = b
		seenF = f
		seenI = small

		return ""
	}))
	defer fn.Free()
	ctx.Global().SetPropertyStr("capture", fn)

	result := must(ctx.Eval("test.js", qjs.Code(`capture(7, "x", true, 1.5, 1)`)))
	defer result.Free()
	assert.Equal(t, int64(7), seenA)
	assert.Equal(t, "x", seenS)
	assert.True(t, seenB)
	assert.Equal(t, 1.5, seenF)
	assert.Equal(t, int8(1), seenI)

	err := extractErr(ctx.Eval("test.js", qjs.Code(`capture(NaN, "x", true, 1.5, 1)`)))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NaN")

	err = extractErr(ctx.Eval("test.js", qjs.Code(`capture(Infinity, "x", true, 1.5, 1)`)))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Infinity")

	err = extractErr(ctx.Eval("test.js", qjs.Code(`capture(7, "x", true, 1.5, 128)`)))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "overflows")
}

type registryArg struct {
	Name string
}

func TestRegistryValueArgumentStillResolves(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	want := &registryArg{Name: "keep"}
	jsVal := must(qjs.ToJsValue(ctx, want))
	defer jsVal.Free()
	ctx.Global().SetPropertyStr("input", jsVal)

	called := false
	fn := must(qjs.FuncToJS(ctx, func(arg any) bool {
		called = true

		return arg == want
	}))
	defer fn.Free()
	ctx.Global().SetPropertyStr("same", fn)

	result := must(ctx.Eval("test.js", qjs.Code(`same(input)`)))
	defer result.Free()
	assert.True(t, called)
	assert.True(t, result.IsBool())
	assert.True(t, result.Bool())
}

type scalarNamedInt int16
type scalarNamedString string
type scalarNamedBool bool
type scalarNamedFloat float32

func callScalarArg[T any](t *testing.T, ctx *qjs.Context, jsArg string) (T, error) {
	t.Helper()

	var got T

	fn := must(qjs.FuncToJS(ctx, func(v T) {
		got = v
	}))
	defer fn.Free()

	ctx.Global().SetPropertyStr("captureScalar", fn)

	result, err := ctx.Eval("test.js", qjs.Code("captureScalar("+jsArg+")"))
	if err != nil {
		return got, err
	}

	result.Free()

	return got, nil
}

func assertScalarArg[T any](t *testing.T, ctx *qjs.Context, jsArg string, want T) {
	t.Helper()

	got, err := callScalarArg[T](t, ctx, jsArg)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func assertScalarArgError[T any](t *testing.T, ctx *qjs.Context, jsArg, contains string) {
	t.Helper()

	_, err := callScalarArg[T](t, ctx, jsArg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), contains)
}

func TestScalarArgumentDecoding(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, ctx *qjs.Context)
	}{
		{
			name: "int_from_number",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[int](t, ctx, "42", 42)
			},
		},
		{
			name: "int_from_fraction_truncates",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[int](t, ctx, "3.5", 3)
			},
		},
		{
			name: "int_from_negative_fraction_truncates",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[int](t, ctx, "-3.5", -3)
			},
		},
		{
			name: "int_from_string",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[int](t, ctx, `"42"`, 42)
			},
		},
		{
			name: "int_from_padded_string",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[int](t, ctx, `" 42 "`, 42)
			},
		},
		{
			name: "int_from_fractional_string",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[int](t, ctx, `"3.5"`, 3)
			},
		},
		{
			name: "int_from_invalid_string_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[int](t, ctx, `"abc"`, "cannot convert JS")
			},
		},
		{
			name: "int8_max",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[int8](t, ctx, "127", 127)
			},
		},
		{
			name: "int8_overflow_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[int8](t, ctx, "128", "overflows int8")
			},
		},
		{
			name: "uint8_max",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[uint8](t, ctx, "255", 255)
			},
		},
		{
			name: "uint8_overflow_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[uint8](t, ctx, "256", "overflows uint8")
			},
		},
		{
			name: "int_from_nan_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[int](t, ctx, "NaN", "NaN")
			},
		},
		{
			name: "int_from_infinity_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[int](t, ctx, "Infinity", "Infinity")
			},
		},
		{
			name: "float64_from_number",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[float64](t, ctx, "3.5", 3.5)
			},
		},
		{
			name: "float32_from_number",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[float32](t, ctx, "3.5", 3.5)
			},
		},
		{
			name: "uintptr_from_number",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[uintptr](t, ctx, "42", uintptr(42))
			},
		},
		{
			name: "named_int_from_number",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[scalarNamedInt](t, ctx, "7", scalarNamedInt(7))
			},
		},
		{
			name: "named_int_from_string",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[scalarNamedInt](t, ctx, `"7"`, scalarNamedInt(7))
			},
		},
		{
			name: "named_float_from_number",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[scalarNamedFloat](t, ctx, "1.25", scalarNamedFloat(1.25))
			},
		},
		{
			name: "string_from_string",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[string](t, ctx, `"hello"`, "hello")
			},
		},
		{
			name: "named_string_from_string",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[scalarNamedString](t, ctx, `"hello"`, scalarNamedString("hello"))
			},
		},
		{
			name: "bool_from_bool_true",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[bool](t, ctx, "true", true)
			},
		},
		{
			name: "bool_from_bool_false",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[bool](t, ctx, "false", false)
			},
		},
		{
			name: "named_bool_from_bool",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[scalarNamedBool](t, ctx, "true", scalarNamedBool(true))
			},
		},
		{
			name: "bool_from_nonempty_string",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[bool](t, ctx, `"false"`, true)
			},
		},
		{
			name: "bool_from_empty_string",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArg[bool](t, ctx, `""`, false)
			},
		},
		{
			name: "number_to_bool_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[bool](t, ctx, "42", "numeric type")
			},
		},
		{
			name: "number_to_string_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[string](t, ctx, "42", "numeric type")
			},
		},
		{
			name: "bigint_to_int_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[int64](t, ctx, "1n", "big.Int")
			},
		},
		{
			name: "null_to_int_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[int](t, ctx, "null", "expected GO type")
			},
		},
		{
			name: "undefined_to_int_errors",
			run: func(t *testing.T, ctx *qjs.Context) {
				assertScalarArgError[int](t, ctx, "undefined", "expected GO type")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt, ctx := setupTestContext(t)
			defer rt.Close()
			tt.run(t, ctx)
		})
	}
}

func TestImmediateValueConstructors(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	tests := []struct {
		name  string
		value func(*qjs.Context) *qjs.Value
		expr  string
	}{
		{name: "true", value: func(c *qjs.Context) *qjs.Value { return c.NewBool(true) }, expr: "v === true"},
		{name: "false", value: func(c *qjs.Context) *qjs.Value { return c.NewBool(false) }, expr: "v === false"},
		{name: "null", value: func(c *qjs.Context) *qjs.Value { return c.NewNull() }, expr: "v === null"},
		{name: "undefined", value: func(c *qjs.Context) *qjs.Value { return c.NewUndefined() }, expr: `typeof v === "undefined"`},
		{name: "int32_max", value: func(c *qjs.Context) *qjs.Value { return c.NewInt32(2147483647) }, expr: "v === 2147483647"},
		{name: "int32_min", value: func(c *qjs.Context) *qjs.Value { return c.NewInt32(-2147483648) }, expr: "v === -2147483648"},
		{name: "int64_above_int32", value: func(c *qjs.Context) *qjs.Value { return c.NewInt64(2147483648) }, expr: "v === 2147483648"},
		{name: "int64_below_int32", value: func(c *qjs.Context) *qjs.Value { return c.NewInt64(-2147483649) }, expr: "v === -2147483649"},
		{name: "uint32_above_int32", value: func(c *qjs.Context) *qjs.Value { return c.NewUint32(4294967295) }, expr: "v === 4294967295"},
		{name: "uint32_below_int32", value: func(c *qjs.Context) *qjs.Value { return c.NewUint32(7) }, expr: "v === 7"},
		{name: "float", value: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(3.5) }, expr: "v === 3.5"},
		{name: "negative_zero", value: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(math.Copysign(0, -1)) }, expr: "Object.is(v, -0)"},
		{name: "positive_infinity", value: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(math.Inf(1)) }, expr: "v === Infinity"},
		{name: "negative_infinity", value: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(math.Inf(-1)) }, expr: "v === -Infinity"},
		{name: "nan", value: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(math.NaN()) }, expr: "Number.isNaN(v)"},
		{name: "large_float", value: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(1e308) }, expr: "v === 1e308"},
		{name: "subnormal_float", value: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(5e-324) }, expr: "v === 5e-324"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val := tt.value(ctx)
			ctx.Global().SetPropertyStr("v", val)
			val.Free()

			result := evalValue(t, ctx, tt.expr)
			assert.True(t, result.IsBool())
			assert.True(t, result.Bool())
		})
	}
}

func TestImmediateValueCloneSurvivesOriginalFree(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	original := ctx.NewInt32(7)
	clone := original.Clone()
	original.Free()

	assert.Equal(t, int32(7), clone.Int32())
	clone.Free()
}

func TestThisPromiseDefaultsToUndefinedOnSyncFunction(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	var (
		same      bool
		undefined bool
	)

	ctx.SetFunc("checkThis", func(this *qjs.This) (*qjs.Value, error) {
		first := this.Promise()
		second := this.Promise()
		same = first == second
		undefined = first.IsUndefined()

		return this.Context().NewUndefined(), nil
	})

	result := evalValue(t, ctx, "checkThis()")
	assert.True(t, result.IsUndefined())
	assert.True(t, same)
	assert.True(t, undefined)
}

func TestConstructorsMatchQuickJSEncoding(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	tests := []struct {
		name   string
		code   string
		create func(*qjs.Context) *qjs.Value
	}{
		{name: "int32", code: "42", create: func(c *qjs.Context) *qjs.Value { return c.NewInt32(42) }},
		{name: "negative_int32", code: "-7", create: func(c *qjs.Context) *qjs.Value { return c.NewInt32(-7) }},
		{name: "int64_float", code: "2147483648", create: func(c *qjs.Context) *qjs.Value { return c.NewInt64(2147483648) }},
		{name: "uint32_float", code: "4294967295", create: func(c *qjs.Context) *qjs.Value { return c.NewUint32(4294967295) }},
		{name: "float", code: "3.5", create: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(3.5) }},
		{name: "negative_zero", code: "-0", create: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(math.Copysign(0, -1)) }},
		{name: "nan", code: "NaN", create: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(math.NaN()) }},
		{name: "positive_infinity", code: "Infinity", create: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(math.Inf(1)) }},
		{name: "negative_infinity", code: "-Infinity", create: func(c *qjs.Context) *qjs.Value { return c.NewFloat64(math.Inf(-1)) }},
		{name: "bool_true", code: "true", create: func(c *qjs.Context) *qjs.Value { return c.NewBool(true) }},
		{name: "bool_false", code: "false", create: func(c *qjs.Context) *qjs.Value { return c.NewBool(false) }},
		{name: "null", code: "null", create: func(c *qjs.Context) *qjs.Value { return c.NewNull() }},
		{name: "undefined", code: "undefined", create: func(c *qjs.Context) *qjs.Value { return c.NewUndefined() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsVal := evalValue(t, ctx, tt.code)
			created := tt.create(ctx)
			defer created.Free()

			assert.Equal(t, jsVal.Raw(), created.Raw())
		})
	}
}

func TestRefCountedCloneSurvivesOriginalFree(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	stringValue := evalValue(t, ctx, `"hello"`)
	stringClone := stringValue.Clone()
	stringValue.Free()
	assert.Equal(t, "hello", stringClone.String())
	stringClone.Free()

	objectValue := evalValue(t, ctx, `({ value: 7 })`)
	objectClone := objectValue.Clone()
	objectValue.Free()
	prop := objectClone.GetPropertyStr("value")
	assert.Equal(t, int32(7), prop.Int32())
	prop.Free()
	objectClone.Free()
}
