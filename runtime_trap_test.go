package qjs_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluespada/qjs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeeplyNestedExpressions(t *testing.T) {
	t.Run("WithinStackReturnsValue", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		for _, depth := range []int{100, 1000, 5000} {
			code := strings.Repeat("(", depth) + "1" + strings.Repeat(")", depth)
			val, err := ctx.Eval("nested.js", qjs.Code(code))
			require.NoError(t, err, "depth %d", depth)
			assert.Equal(t, int32(1), val.Int32(), "depth %d", depth)
			val.Free()
		}
	})

	t.Run("BeyondQuickJSStackReturnsRangeError", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		code := strings.Repeat("(", 20000) + "1" + strings.Repeat(")", 20000)
		val, err := ctx.Eval("nested.js", qjs.Code(code))
		require.Error(t, err)
		assert.Nil(t, val)
		assert.Contains(t, err.Error(), "Maximum call stack size exceeded")

		// The JS stack check was hit, not a wasm trap, so the runtime stays usable.
		after, err := ctx.Eval("after.js", qjs.Code("1"))
		require.NoError(t, err)
		assert.Equal(t, int32(1), after.Int32())
		after.Free()
	})
}

func TestWasmTrapBecomesErrorAndPoisonsRuntime(t *testing.T) {
	// Keep QuickJS's own JS stack guard out of the way so the parser recursion
	// physically exhausts the wasm stack and produces a wasm trap.
	rt, err := qjs.New(qjs.Option{MaxStackSize: 64 << 20, MemoryLimit: 1 << 30})
	require.NoError(t, err)
	defer rt.Close()
	ctx := rt.Context()

	fnVal := must(ctx.Eval("setup.js", qjs.Code(`(function f() { return 1; })`)))
	defer fnVal.Free()
	objVal := must(ctx.Eval("setup.js", qjs.Code(`({ m() { return 1; } })`)))
	defer objVal.Free()
	promiseVal := must(ctx.Eval("setup.js", qjs.Code(`new Promise((resolve) => resolve(1))`)))
	defer promiseVal.Free()
	ctorVal := must(ctx.Eval("setup.js", qjs.Code(`class C {}; C`)))
	defer ctorVal.Free()

	code := strings.Repeat("(", 50000) + "1" + strings.Repeat(")", 50000)
	_, err = ctx.Eval("nested.js", qjs.Code(code))
	require.Error(t, err)
	assert.True(t, errors.Is(err, qjs.ErrWasmTrap), "got %v", err)

	t.Run("LaterEntryPointsReturnPoisonedError", func(t *testing.T) {
		_, err := ctx.Eval("after.js", qjs.Code("1"))
		assert.True(t, errors.Is(err, qjs.ErrRuntimePoisoned), "Eval: %v", err)

		_, err = ctx.Load("after.js", qjs.Code("export default 1"))
		assert.True(t, errors.Is(err, qjs.ErrRuntimePoisoned), "Load: %v", err)

		_, err = ctx.Compile("after.js", qjs.Code("1"))
		assert.True(t, errors.Is(err, qjs.ErrRuntimePoisoned), "Compile: %v", err)

		_, err = ctx.Invoke(fnVal, objVal)
		assert.True(t, errors.Is(err, qjs.ErrRuntimePoisoned), "Context.Invoke: %v", err)

		_, err = objVal.Invoke("m")
		assert.True(t, errors.Is(err, qjs.ErrRuntimePoisoned), "Value.Invoke: %v", err)

		_, err = objVal.InvokeJS("m")
		assert.True(t, errors.Is(err, qjs.ErrRuntimePoisoned), "Value.InvokeJS: %v", err)

		_, err = promiseVal.Await()
		assert.True(t, errors.Is(err, qjs.ErrRuntimePoisoned), "Await: %v", err)

		result := ctorVal.CallConstructor()
		require.NotNil(t, result)
		assert.True(t, result.IsError())
		assert.True(t, errors.Is(result.Exception(), qjs.ErrRuntimePoisoned))
		result.Free()
	})

	assert.NotPanics(t, rt.Close)
}

func newTrapRuntime(t *testing.T) (*qjs.Runtime, *qjs.Context) {
	t.Helper()

	rt, err := qjs.New(qjs.Option{MaxStackSize: 64 << 20, MemoryLimit: 1 << 30})
	require.NoError(t, err)
	t.Cleanup(rt.Close)

	return rt, rt.Context()
}

func deepNestingSource() string {
	return strings.Repeat("(", 50000) + "1" + strings.Repeat(")", 50000)
}

func requireTrapPoisoned(t *testing.T, rt *qjs.Runtime, err error) {
	t.Helper()
	require.Error(t, err)
	require.True(t, errors.Is(err, qjs.ErrWasmTrap), "got %v", err)

	_, afterErr := rt.Context().Eval("after.js", qjs.Code("1"))
	require.Error(t, afterErr)
	assert.True(t, errors.Is(afterErr, qjs.ErrRuntimePoisoned), "after: %v", afterErr)
	assert.NotPanics(t, rt.Close)
}

func TestWasmTrapIsRecoveredByEachEntryPoint(t *testing.T) {
	defineRecurse := `globalThis.recurse = function recurse() { return recurse(); };`

	t.Run("Eval", func(t *testing.T) {
		rt, ctx := newTrapRuntime(t)
		_, err := ctx.Eval("nested.js", qjs.Code(deepNestingSource()))
		requireTrapPoisoned(t, rt, err)
	})

	t.Run("Load", func(t *testing.T) {
		rt, ctx := newTrapRuntime(t)
		_, err := ctx.Load("nested.js", qjs.Code(deepNestingSource()))
		requireTrapPoisoned(t, rt, err)
	})

	t.Run("Compile", func(t *testing.T) {
		rt, ctx := newTrapRuntime(t)
		_, err := ctx.Compile("nested.js", qjs.Code(deepNestingSource()))
		requireTrapPoisoned(t, rt, err)
	})

	t.Run("ContextInvoke", func(t *testing.T) {
		rt, ctx := newTrapRuntime(t)
		setup := must(ctx.Eval("setup.js", qjs.Code(defineRecurse)))
		setup.Free()
		fn := must(ctx.Eval("fn.js", qjs.Code(`recurse`)))
		defer fn.Free()
		thisVal := ctx.NewObject()
		defer thisVal.Free()

		_, err := ctx.Invoke(fn, thisVal)
		requireTrapPoisoned(t, rt, err)
	})

	t.Run("ValueInvoke", func(t *testing.T) {
		rt, ctx := newTrapRuntime(t)
		setup := must(ctx.Eval("setup.js", qjs.Code(defineRecurse)))
		setup.Free()

		_, err := ctx.Global().Invoke("recurse")
		requireTrapPoisoned(t, rt, err)
	})

	t.Run("ValueInvokeJS", func(t *testing.T) {
		rt, ctx := newTrapRuntime(t)
		setup := must(ctx.Eval("setup.js", qjs.Code(defineRecurse)))
		setup.Free()

		_, err := ctx.Global().InvokeJS("recurse")
		requireTrapPoisoned(t, rt, err)
	})

	t.Run("Await", func(t *testing.T) {
		rt, ctx := newTrapRuntime(t)
		setup := must(ctx.Eval("setup.js", qjs.Code(`
			globalThis.recurse = function recurse() { return recurse(); };
			globalThis.gate = new Promise((resolve) => { globalThis.open = resolve; });
			globalThis.pending = globalThis.gate.then(() => recurse());
			1
		`)))
		setup.Free()

		open := ctx.Global().GetPropertyStr("open")
		defer open.Free()
		released, err := ctx.Invoke(open, ctx.Global())
		require.NoError(t, err)
		released.Free()

		pending := ctx.Global().GetPropertyStr("pending")
		defer pending.Free()
		_, err = pending.Await()
		requireTrapPoisoned(t, rt, err)
	})

	t.Run("CallConstructor", func(t *testing.T) {
		rt, ctx := newTrapRuntime(t)
		setup := must(ctx.Eval("setup.js", qjs.Code(`
			globalThis.recurse = function recurse() { return recurse(); };
			class TrapCtor { constructor() { return recurse(); } }
			TrapCtor
		`)))
		setup.Free()
		ctor := must(ctx.Eval("ctor.js", qjs.Code(`TrapCtor`)))
		defer ctor.Free()

		result := ctor.CallConstructor()
		require.NotNil(t, result)
		defer result.Free()
		require.True(t, result.IsError())
		trapErr := result.Exception()
		require.Error(t, trapErr)
		require.True(t, errors.Is(trapErr, qjs.ErrWasmTrap), "got %v", trapErr)
		assert.False(t, result.IsNumber())

		clone := result.Clone()
		defer clone.Free()
		assert.True(t, clone.IsError())
		assert.True(t, errors.Is(clone.Exception(), qjs.ErrWasmTrap))

		prop := result.GetPropertyStr("message")
		defer prop.Free()
		assert.True(t, prop.IsError())
		assert.True(t, errors.Is(prop.Exception(), qjs.ErrWasmTrap))

		_, afterErr := ctx.Eval("after.js", qjs.Code("1"))
		require.Error(t, afterErr)
		assert.True(t, errors.Is(afterErr, qjs.ErrRuntimePoisoned))
		assert.NotPanics(t, rt.Close)
	})
}

func TestPoolPutDropsPoisonedRuntime(t *testing.T) {
	rt, ctx := newTrapRuntime(t)
	_, err := ctx.Eval("nested.js", qjs.Code(deepNestingSource()))
	require.Error(t, err)
	require.True(t, errors.Is(err, qjs.ErrWasmTrap))

	pool := qjs.NewPool(1, qjs.Option{})
	pool.Put(rt)

	fresh, err := pool.Get()
	require.NoError(t, err)
	defer pool.Put(fresh)
	assert.NotSame(t, rt, fresh)

	val, err := fresh.Context().Eval("after.js", qjs.Code("2"))
	require.NoError(t, err)
	defer val.Free()
	assert.Equal(t, int32(2), val.Int32())
}
