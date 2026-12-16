package qjs_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/bluespada/qjs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func recoveredError(fn func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = qjs.AnyToError(r)
		}
	}()

	fn()

	return nil
}

func cancelAfter(t *testing.T, cancel context.CancelFunc, d time.Duration) {
	t.Helper()

	go func() {
		time.Sleep(d)
		cancel()
	}()
}

// TestInvokeReturnsErrorWhenContextCanceled pins that cancellation during
// Context.Invoke surfaces as an error instead of a panic.
func TestInvokeReturnsErrorWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt, err := qjs.New(qjs.Option{Context: ctx, CloseOnContextDone: true})
	require.NoError(t, err)
	defer rt.Close()

	v, err := rt.Context().Eval("spin.js", qjs.Code(`globalThis.spin = () => { while (true) {} }`))
	require.NoError(t, err)
	v.Free()

	spin := rt.Context().Global().GetPropertyStr("spin")
	cancelAfter(t, cancel, 100*time.Millisecond)

	result, err := rt.Context().Invoke(spin, rt.Context().Global())
	assert.Nil(t, result)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.NotPanics(t, func() { rt.Close() })
}

// TestValueInvokeJSReturnsErrorWhenContextCanceled pins that cancellation during
// Value.InvokeJS surfaces as an error instead of a panic.
func TestValueInvokeJSReturnsErrorWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt, err := qjs.New(qjs.Option{Context: ctx, CloseOnContextDone: true})
	require.NoError(t, err)
	defer rt.Close()

	obj, err := rt.Context().Eval("obj.js", qjs.Code(`({ spin() { while (true) {} } })`))
	require.NoError(t, err)

	cancelAfter(t, cancel, 100*time.Millisecond)

	result, err := obj.InvokeJS("spin")
	assert.Nil(t, result)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.NotPanics(t, func() { rt.Close() })
}

// TestValueInvokeReturnsErrorWhenContextCanceled pins that cancellation during
// Value.Invoke surfaces as an error instead of a panic.
func TestValueInvokeReturnsErrorWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt, err := qjs.New(qjs.Option{Context: ctx, CloseOnContextDone: true})
	require.NoError(t, err)
	defer rt.Close()

	obj, err := rt.Context().Eval("obj.js", qjs.Code(`({ spin() { while (true) {} } })`))
	require.NoError(t, err)

	cancelAfter(t, cancel, 100*time.Millisecond)

	result, err := obj.Invoke("spin")
	assert.Nil(t, result)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.NotPanics(t, func() { rt.Close() })
}

// TestEvalReturnsErrExecutionTimeoutWhenMaxExecutionTimeExceeded pins that a
// long-running script is interrupted with ErrExecutionTimeout on both the
// shared and dedicated runtime paths.
func TestEvalReturnsErrExecutionTimeoutWhenMaxExecutionTimeExceeded(t *testing.T) {
	tests := []struct {
		name    string
		disable bool
	}{
		{name: "shared"},
		{name: "dedicated", disable: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt, err := qjs.New(qjs.Option{MaxExecutionTime: 100, DisableBuildCache: tt.disable})
			require.NoError(t, err)
			defer rt.Close()

			start := time.Now()
			v, err := rt.Context().Eval("loop.js", qjs.Code("while (true) {}"))
			assert.Nil(t, v)
			require.Error(t, err)
			assert.ErrorIs(t, err, qjs.ErrExecutionTimeout)
			assert.Less(t, time.Since(start), 2*time.Second)

			v2, err := rt.Context().Eval("ok.js", qjs.Code("1 + 1"))
			require.NoError(t, err)
			defer v2.Free()
			assert.Equal(t, int32(2), v2.Int32())
		})
	}
}

// TestContextDeadlineInterruptsWithMaxExecutionTime pins that the interrupt
// handler reports a canceled runtime context even when wazero's
// CloseOnContextDone is off.
func TestContextDeadlineInterruptsWithMaxExecutionTime(t *testing.T) {
	warm, err := qjs.New()
	require.NoError(t, err)
	defer warm.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	rt, err := qjs.New(qjs.Option{Context: ctx, MaxExecutionTime: 5000})
	require.NoError(t, err)
	defer rt.Close()

	v, err := rt.Context().Eval("loop.js", qjs.Code("while (true) {}"))
	assert.Nil(t, v)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.NotPanics(t, func() { rt.Close() })
}

// TestInvokeReturnsErrExecutionTimeout pins that Context.Invoke is bounded by
// MaxExecutionTime too.
func TestInvokeReturnsErrExecutionTimeout(t *testing.T) {
	rt, err := qjs.New(qjs.Option{MaxExecutionTime: 100})
	require.NoError(t, err)
	defer rt.Close()

	v, err := rt.Context().Eval("spin.js", qjs.Code(`globalThis.spin = () => { while (true) {} }`))
	require.NoError(t, err)
	v.Free()

	spin := rt.Context().Global().GetPropertyStr("spin")
	defer spin.Free()

	start := time.Now()
	result, err := rt.Context().Invoke(spin, rt.Context().Global())
	assert.Nil(t, result)
	require.Error(t, err)
	assert.ErrorIs(t, err, qjs.ErrExecutionTimeout)
	assert.Less(t, time.Since(start), 2*time.Second)
}

// TestValueInvokeJSReturnsErrExecutionTimeout pins that Value.InvokeJS is
// bounded by MaxExecutionTime too.
func TestValueInvokeJSReturnsErrExecutionTimeout(t *testing.T) {
	rt, err := qjs.New(qjs.Option{MaxExecutionTime: 100})
	require.NoError(t, err)
	defer rt.Close()

	obj, err := rt.Context().Eval("obj.js", qjs.Code(`({ spin() { while (true) {} } })`))
	require.NoError(t, err)
	defer obj.Free()

	result, err := obj.InvokeJS("spin")
	assert.Nil(t, result)
	require.Error(t, err)
	assert.ErrorIs(t, err, qjs.ErrExecutionTimeout)
}

// TestMaxExecutionTimeResetsPerCall pins that every top-level call gets a
// fresh MaxExecutionTime budget.
func TestMaxExecutionTimeResetsPerCall(t *testing.T) {
	rt, err := qjs.New(qjs.Option{MaxExecutionTime: 500})
	require.NoError(t, err)
	defer rt.Close()

	script := qjs.Code("{ const start = Date.now(); while (Date.now() - start < 50) {} }")
	for range 3 {
		v, err := rt.Context().Eval("busy.js", script)
		require.NoError(t, err)
		v.Free()
	}
}

// TestMaxExecutionTimeBoundsLowLevelJSEntryPoints pins that MaxExecutionTime
// also bounds JavaScript invoked through constructors, getters, conversions,
// and promise waiting, not only Eval and Invoke.
func TestMaxExecutionTimeBoundsLowLevelJSEntryPoints(t *testing.T) {
	t.Run("GetPropertyStr", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{MaxExecutionTime: 100})
		require.NoError(t, err)
		defer rt.Close()

		obj, err := rt.Context().Eval("obj.js", qjs.Code(`({ get trap() { while (true) {} } })`))
		require.NoError(t, err)
		defer obj.Free()

		start := time.Now()
		val := obj.GetPropertyStr("trap")
		assert.Less(t, time.Since(start), 2*time.Second)
		if val != nil {
			val.Free()
		}
	})

	t.Run("String", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{MaxExecutionTime: 100})
		require.NoError(t, err)
		defer rt.Close()

		obj, err := rt.Context().Eval("obj.js", qjs.Code(`({ toString() { while (true) {} } })`))
		require.NoError(t, err)
		defer obj.Free()

		start := time.Now()
		err = recoveredError(func() { _ = obj.String() })
		assert.Less(t, time.Since(start), 2*time.Second)
		require.Error(t, err)
		assert.ErrorIs(t, err, qjs.ErrExecutionTimeout)
	})

	t.Run("JSONStringify", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{MaxExecutionTime: 100})
		require.NoError(t, err)
		defer rt.Close()

		obj, err := rt.Context().Eval("obj.js", qjs.Code(`({ toJSON() { while (true) {} } })`))
		require.NoError(t, err)
		defer obj.Free()

		start := time.Now()
		_, err = obj.JSONStringify()
		assert.Less(t, time.Since(start), 2*time.Second)
		require.Error(t, err)
		assert.ErrorIs(t, err, qjs.ErrExecutionTimeout)
	})

	t.Run("Await", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{MaxExecutionTime: 100})
		require.NoError(t, err)
		defer rt.Close()

		_, err = rt.Context().Eval("await.js", qjs.Code(`
			globalThis.gate = new Promise((resolve) => { globalThis.open = resolve; });
			globalThis.pending = (async () => {
				await globalThis.gate;
				while (true) {}
			})();
			globalThis.release = () => { globalThis.open(); };
			1
		`))
		require.NoError(t, err)

		pending := rt.Context().Global().GetPropertyStr("pending")
		defer pending.Free()
		release := rt.Context().Global().GetPropertyStr("release")
		defer release.Free()

		released, err := rt.Context().Invoke(release, rt.Context().Global())
		require.NoError(t, err)
		released.Free()

		start := time.Now()
		_, err = pending.Await()
		assert.Less(t, time.Since(start), 2*time.Second)
		require.Error(t, err)
		assert.ErrorIs(t, err, qjs.ErrExecutionTimeout)
	})

	t.Run("CallConstructor", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{MaxExecutionTime: 100})
		require.NoError(t, err)
		defer rt.Close()

		ctor, err := rt.Context().Eval("ctor.js", qjs.Code(`class C { constructor() { while (true) {} } }; C`))
		require.NoError(t, err)
		defer ctor.Free()

		start := time.Now()
		result := ctor.CallConstructor()
		assert.Less(t, time.Since(start), 2*time.Second)
		require.NotNil(t, result)
		defer result.Free()
		assert.True(t, result.IsError())
		assert.Contains(t, result.Exception().Error(), "execution timed out")
	})
}

// TestExecutionRejectsCanceledContextBeforeCall pins that Eval, Load, Compile,
// Invoke, and InvokeJS reject an already-canceled context before entering wasm.
func TestExecutionRejectsCanceledContextBeforeCall(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	rt, err := qjs.New(qjs.Option{Context: ctx, MaxExecutionTime: 100})
	require.NoError(t, err)
	defer rt.Close()

	v, err := rt.Context().Eval("setup.js", qjs.Code(`globalThis.spin = () => 1; globalThis.obj = { spin() { return 1 } }`))
	require.NoError(t, err)
	v.Free()

	spin := rt.Context().Global().GetPropertyStr("spin")
	defer spin.Free()
	obj := rt.Context().Global().GetPropertyStr("obj")
	defer obj.Free()

	cancel()

	cases := []struct {
		name string
		run  func() error
	}{
		{
			name: "Eval",
			run: func() error {
				_, err := rt.Context().Eval("x.js", qjs.Code("1 + 1"))
				return err
			},
		},
		{
			name: "Load",
			run: func() error {
				_, err := rt.Context().Load("x.js", qjs.Code("1 + 1"))
				return err
			},
		},
		{
			name: "Compile",
			run: func() error {
				_, err := rt.Context().Compile("x.js", qjs.Code("1 + 1"))
				return err
			},
		},
		{
			name: "Invoke",
			run: func() error {
				_, err := rt.Context().Invoke(spin, rt.Context().Global())
				return err
			},
		},
		{
			name: "InvokeJS",
			run: func() error {
				_, err := obj.InvokeJS("spin")
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var callErr error
			assert.NotPanics(t, func() { callErr = tc.run() })
			require.Error(t, callErr)
			assert.ErrorIs(t, callErr, context.Canceled)
		})
	}
}

// TestContextCancellationInterruptsWithoutMaxExecutionTime pins that a
// cancelable context stops execution even when MaxExecutionTime and
// CloseOnContextDone are not configured.
func TestContextCancellationInterruptsWithoutMaxExecutionTime(t *testing.T) {
	t.Run("BeforeCall", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		rt, err := qjs.New(qjs.Option{Context: ctx})
		require.NoError(t, err)
		defer rt.Close()

		cancel()

		v, err := rt.Context().Eval("x.js", qjs.Code("1 + 1"))
		assert.Nil(t, v)
		require.Error(t, err)
		assert.ErrorIs(t, err, context.Canceled)
	})

	t.Run("DuringLoop", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		rt, err := qjs.New(qjs.Option{Context: ctx})
		require.NoError(t, err)
		defer rt.Close()

		cancelAfter(t, cancel, 100*time.Millisecond)

		start := time.Now()
		v, err := rt.Context().Eval("loop.js", qjs.Code("while (true) {}"))
		assert.Nil(t, v)
		require.Error(t, err)
		assert.ErrorIs(t, err, context.Canceled)
		assert.Less(t, time.Since(start), 2*time.Second)
	})
}

// TestNestedTimeoutPropagatesToOuterCall pins that a timeout in a nested
// invocation cannot be swallowed by the Go callback that made the call.
func TestNestedTimeoutPropagatesToOuterCall(t *testing.T) {
	rt, err := qjs.New(qjs.Option{MaxExecutionTime: 200})
	require.NoError(t, err)
	defer rt.Close()

	v, err := rt.Context().Eval("setup.js", qjs.Code(`globalThis.spin = () => { while (true) {} }; globalThis.ok = () => 42; 1`))
	require.NoError(t, err)
	v.Free()

	spin := rt.Context().Global().GetPropertyStr("spin")
	defer spin.Free()
	ok := rt.Context().Global().GetPropertyStr("ok")
	defer ok.Free()

	var innerErr, afterErr error
	host := rt.Context().Function(func(this *qjs.This) (*qjs.Value, error) {
		_, innerErr = rt.Context().Invoke(spin, rt.Context().Global())
		result, err := rt.Context().Invoke(ok, rt.Context().Global())
		if result != nil {
			result.Free()
		}
		afterErr = err

		return this.Context().NewUndefined(), nil
	})
	defer host.Free()

	start := time.Now()
	result, outerErr := rt.Context().Invoke(host, rt.Context().Global())
	if result != nil {
		result.Free()
	}
	assert.Less(t, time.Since(start), 2*time.Second)
	require.Error(t, outerErr)
	assert.ErrorIs(t, outerErr, qjs.ErrExecutionTimeout)
	assert.ErrorIs(t, innerErr, qjs.ErrExecutionTimeout)
	assert.ErrorIs(t, afterErr, qjs.ErrExecutionTimeout)
}

// TestMaxExecutionTimeIsolatedAcrossConcurrentRuntimes pins that timeout state
// stays per-runtime when shared runtimes execute concurrently.
func TestMaxExecutionTimeIsolatedAcrossConcurrentRuntimes(t *testing.T) {
	const count = 4

	errs := make(chan error, count)
	for range count {
		go func() {
			var err error
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("panic: %v", r)
				}
				errs <- err
			}()

			rt, newErr := qjs.New(qjs.Option{MaxExecutionTime: 100})
			if newErr != nil {
				err = newErr
				return
			}
			defer rt.Close()

			_, err = rt.Context().Eval("loop.js", qjs.Code("while (true) {}"))
		}()
	}

	for range count {
		err := <-errs
		require.Error(t, err)
		assert.ErrorIs(t, err, qjs.ErrExecutionTimeout)
	}
}
