package qjs_test

import (
	"testing"

	"github.com/bluespada/qjs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModuleNamespaceOption(t *testing.T) {
	t.Run("NamedExportsReturnUndefinedByDefault", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		val, err := ctx.Eval("mod.js", qjs.Code(`export const value = 7; export const add = (a, b) => a + b;`), qjs.TypeModule())
		require.NoError(t, err)
		defer val.Free()

		assert.True(t, val.IsUndefined())
	})

	t.Run("NamedExportsReturnNamespaceWhenRequested", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		ns, err := ctx.Eval("mod.js", qjs.Code(`export const value = 7; export const add = (a, b) => a + b;`), qjs.TypeModule(), qjs.ModuleNamespace())
		require.NoError(t, err)
		defer ns.Free()

		require.True(t, ns.IsObject())
		value := ns.GetPropertyStr("value")
		defer value.Free()
		assert.Equal(t, int32(7), value.Int32())

		add := ns.GetPropertyStr("add")
		defer add.Free()
		require.True(t, add.IsFunction())

		a := ctx.NewInt32(2)
		defer a.Free()
		b := ctx.NewInt32(5)
		defer b.Free()
		sum, err := ctx.Invoke(add, ns, a, b)
		require.NoError(t, err)
		defer sum.Free()
		assert.Equal(t, int32(7), sum.Int32())
	})

	t.Run("DefaultExportUnchangedWithoutOption", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		val, err := ctx.Eval("mod.js", qjs.Code(`export default 42; export const named = 3;`), qjs.TypeModule())
		require.NoError(t, err)
		defer val.Free()

		assert.Equal(t, int32(42), val.Int32())
	})

	t.Run("DefaultExportPresentInNamespaceWhenRequested", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		ns, err := ctx.Eval("mod.js", qjs.Code(`export default 42; export const named = 3;`), qjs.TypeModule(), qjs.ModuleNamespace())
		require.NoError(t, err)
		defer ns.Free()

		require.True(t, ns.IsObject())
		defaultVal := ns.GetPropertyStr("default")
		defer defaultVal.Free()
		assert.Equal(t, int32(42), defaultVal.Int32())

		namedVal := ns.GetPropertyStr("named")
		defer namedVal.Free()
		assert.Equal(t, int32(3), namedVal.Int32())
	})

	t.Run("BytecodeModuleEvalReturnsNamespace", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		bytecode, err := ctx.Compile("mod.js", qjs.Code(`export const multiply = (a, b) => a * b; export default 9;`), qjs.TypeModule())
		require.NoError(t, err)
		require.NotEmpty(t, bytecode)

		ns, err := ctx.Eval("mod.js", qjs.Bytecode(bytecode), qjs.TypeModule(), qjs.ModuleNamespace())
		require.NoError(t, err)
		defer ns.Free()

		require.True(t, ns.IsObject())
		defaultVal := ns.GetPropertyStr("default")
		defer defaultVal.Free()
		assert.Equal(t, int32(9), defaultVal.Int32())

		multiply := ns.GetPropertyStr("multiply")
		defer multiply.Free()
		require.True(t, multiply.IsFunction())

		a := ctx.NewInt32(3)
		defer a.Free()
		b := ctx.NewInt32(4)
		defer b.Free()
		product, err := ctx.Invoke(multiply, ns, a, b)
		require.NoError(t, err)
		defer product.Free()
		assert.Equal(t, int32(12), product.Int32())
	})

	t.Run("CompileFlagDoesNotAffectEvalWithoutFlag", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		bytecode, err := ctx.Compile("mod.js", qjs.Code(`export const value = 5; export default 9;`), qjs.TypeModule(), qjs.ModuleNamespace())
		require.NoError(t, err)
		require.NotEmpty(t, bytecode)

		val, err := ctx.Eval("mod.js", qjs.Bytecode(bytecode), qjs.TypeModule())
		require.NoError(t, err)
		defer val.Free()
		assert.Equal(t, int32(9), val.Int32())
	})

	t.Run("GlobalEvalIgnoresOption", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		val, err := ctx.Eval("global.js", qjs.Code("1 + 1"), qjs.ModuleNamespace())
		require.NoError(t, err)
		defer val.Free()
		assert.Equal(t, int32(2), val.Int32())
	})
}
