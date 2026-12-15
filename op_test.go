package qjs_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/bluespada/qjs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type opScore int32
type opLabel string
type opPoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}
type opFailure struct{}

func (opFailure) Error() string {
	return "op failure"
}

func TestRegisterOpScalar(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	require.NoError(t, ctx.RegisterOp(qjs.NewOp1("double", func(v int64) int64 {
		return v * 2
	})))
	require.NoError(t, ctx.RegisterOp(qjs.NewOp2("describe", func(score opScore, label opLabel) opLabel {
		return opLabel(fmt.Sprintf("%s:%d", label, score))
	})))

	result := evalValue(t, ctx, "double(21)")
	assert.Equal(t, int64(42), result.Int64())

	described := evalValue(t, ctx, `describe(7, "x")`)
	assert.Equal(t, "x:7", described.String())
}

func TestRegisterOpArities(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	require.NoError(t, ctx.RegisterOps(
		qjs.NewOp0("answer", func() int { return 42 }),
		qjs.NewOp2("add", func(a, b int) int { return a + b }),
		qjs.NewOp2("withDefaults", func(a int, s string) string {
			return fmt.Sprintf("%d:%s", a, s)
		}),
		qjs.NewOp3("join", func(a, b, c string) string { return a + b + c }),
	))

	assert.Equal(t, int64(42), evalValue(t, ctx, "answer()").Int64())
	assert.Equal(t, int64(9), evalValue(t, ctx, "add(4, 5)").Int64())
	assert.Equal(t, "5:", evalValue(t, ctx, "withDefaults(5)").String())
	assert.Equal(t, "5:x", evalValue(t, ctx, `withDefaults(5, "x", "ignored")`).String())
	assert.Equal(t, "abc", evalValue(t, ctx, `join("a", "b", "c")`).String())
}

func TestRegisterOpErrorVariants(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	require.NoError(t, ctx.RegisterOps(
		qjs.NewOp0E("zeroE", func() (int, error) { return 1, nil }),
		qjs.NewOp1E("incE", func(a int) (int, error) { return a + 1, nil }),
		qjs.NewOp2E("divide", func(a, b int) (int, error) {
			if b == 0 {
				return 0, errors.New("division by zero")
			}

			return a / b, nil
		}),
		qjs.NewOp2E("sumE", func(a, b int) (int, error) { return a + b, nil }),
		qjs.NewOp3E("concatE", func(a, b, c string) (string, error) { return a + b + c, nil }),
	))

	assert.Equal(t, int64(1), evalValue(t, ctx, "zeroE()").Int64())
	assert.Equal(t, int64(5), evalValue(t, ctx, "incE(4)").Int64())
	assert.Equal(t, int64(5), evalValue(t, ctx, "divide(10, 2)").Int64())
	assert.Equal(t, int64(7), evalValue(t, ctx, "sumE(3, 4)").Int64())
	assert.Equal(t, "xyz", evalValue(t, ctx, `concatE("x", "y", "z")`).String())

	err := extractErr(ctx.Eval("test.js", qjs.Code("divide(1, 0)")))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "division by zero")
}

func TestRegisterOpPlainErrorResult(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	require.NoError(t, ctx.RegisterOps(
		qjs.NewOp1("check", func(v int) error {
			if v < 0 {
				return errors.New("negative value")
			}

			return nil
		}),
		qjs.NewOp0("fail", func() opFailure { return opFailure{} }),
		qjs.NewOp0("point", func() opPoint { return opPoint{X: 3, Y: 4} }),
	))

	assert.True(t, evalValue(t, ctx, "check(1)").IsUndefined())

	err := extractErr(ctx.Eval("test.js", qjs.Code("check(-1)")))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "negative value")

	err = extractErr(ctx.Eval("test.js", qjs.Code("fail()")))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "op failure")

	point := evalValue(t, ctx, "point().x")
	assert.Equal(t, int64(3), point.Int64())
}

func TestRegisterOpFallbackTypes(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	require.NoError(t, ctx.RegisterOps(
		qjs.NewOp1("sumPoint", func(p opPoint) int { return p.X + p.Y }),
		qjs.NewOp1("sumSlice", func(values []int) int {
			total := 0
			for _, value := range values {
				total += value
			}

			return total
		}),
		qjs.NewOp1("deref", func(p *int) int {
			if p == nil {
				return -1
			}

			return *p
		}),
		qjs.NewOp1("kind", func(v any) string { return fmt.Sprintf("%T:%v", v, v) }),
	))

	assert.Equal(t, int64(7), evalValue(t, ctx, "sumPoint({x: 3, y: 4})").Int64())
	assert.Equal(t, int64(6), evalValue(t, ctx, "sumSlice([1, 2, 3])").Int64())
	assert.Equal(t, int64(42), evalValue(t, ctx, "deref(42)").Int64())
	assert.Equal(t, int64(-1), evalValue(t, ctx, "deref(null)").Int64())
	assert.Equal(t, "int64:42", evalValue(t, ctx, "kind(42)").String())
	assert.Equal(t, "string:hi", evalValue(t, ctx, `kind("hi")`).String())
}

func TestRegisterOpArgumentErrors(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	require.NoError(t, ctx.RegisterOp(qjs.NewOp1("small", func(v int8) int8 { return v })))

	err := extractErr(ctx.Eval("test.js", qjs.Code("small(128)")))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "overflows int8")

	err = extractErr(ctx.Eval("test.js", qjs.Code(`small("abc")`)))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot convert JS")
}

func TestRegisterOpValidation(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	err := ctx.RegisterOp(qjs.Op{Name: "", Function: func(*qjs.This) (*qjs.Value, error) { return nil, nil }})
	require.ErrorIs(t, err, qjs.ErrEmptyOpName)

	err = ctx.RegisterOp(qjs.NewOp1[string, int]("missing", nil))
	require.ErrorIs(t, err, qjs.ErrNilOpFunction)

	good := qjs.NewOp0("goodOp", func() int { return 1 })
	bad := qjs.NewOp0("", func() int { return 2 })

	err = ctx.RegisterOps(good, bad)
	require.ErrorIs(t, err, qjs.ErrEmptyOpName)

	check := evalValue(t, ctx, "typeof goodOp")
	assert.Equal(t, "undefined", check.String())

	require.NoError(t, ctx.RegisterOps(good))
	assert.Equal(t, int64(1), evalValue(t, ctx, "goodOp()").Int64())
}

type opPointerError struct{}

func (*opPointerError) Error() string {
	return "pointer op error"
}

func TestRegisterOpTypedNilPointerError(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	require.NoError(t, ctx.RegisterOp(qjs.NewOp1("maybeFail", func(v int) *opPointerError {
		if v < 0 {
			return &opPointerError{}
		}

		return nil
	})))

	assert.True(t, evalValue(t, ctx, "maybeFail(1)").IsUndefined())

	err := extractErr(ctx.Eval("test.js", qjs.Code("maybeFail(-1)")))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pointer op error")
}

type opTypedNilError struct{}

func (*opTypedNilError) Error() string {
	return "typed nil E error"
}

func TestRegisterOpErrorVariantsTypedNilError(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	require.NoError(t, ctx.RegisterOps(
		qjs.NewOp0E("nilE0", func() (int, error) {
			var err *opTypedNilError

			return 1, err
		}),
		qjs.NewOp1E("nilE1", func(a int) (int, error) {
			var err *opTypedNilError

			return a + 1, err
		}),
		qjs.NewOp2E("nilE2", func(a, b int) (int, error) {
			var err *opTypedNilError

			return a + b, err
		}),
		qjs.NewOp3E("nilE3", func(a, b, c int) (int, error) {
			var err *opTypedNilError

			return a + b + c, err
		}),
	))

	assert.Equal(t, int64(1), evalValue(t, ctx, "nilE0()").Int64())
	assert.Equal(t, int64(2), evalValue(t, ctx, "nilE1(1)").Int64())
	assert.Equal(t, int64(3), evalValue(t, ctx, "nilE2(1, 2)").Int64())
	assert.Equal(t, int64(6), evalValue(t, ctx, "nilE3(1, 2, 3)").Int64())
}
