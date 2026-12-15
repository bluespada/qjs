package qjs_test

import (
	"testing"

	"github.com/bluespada/qjs"
)

type scalarCallMode int

const (
	scalarCallReflect scalarCallMode = iota
	scalarCallTyped
	scalarCallOp
)

func newScalarCallBench(b *testing.B, mode scalarCallMode) (*qjs.Context, *qjs.Value, *qjs.Value, *qjs.Value) {
	b.Helper()

	rt := newBenchRuntime(b)
	ctx := rt.Context()

	switch mode {
	case scalarCallTyped:
		ctx.SetFunc("goAdd", func(this *qjs.This) (*qjs.Value, error) {
			args := this.Args()

			return this.Context().NewInt64(args[0].Int64() + args[1].Int64()), nil
		})
	case scalarCallOp:
		if err := ctx.RegisterOp(qjs.NewOp2("goAdd", func(a, b int64) int64 { return a + b })); err != nil {
			b.Fatal(err)
		}
	default:
		fn, err := qjs.FuncToJS(ctx, func(a, b int64) int64 { return a + b })
		if err != nil {
			b.Fatal(err)
		}

		ctx.Global().SetPropertyStr("goAdd", fn)
	}

	run, err := ctx.Eval("bench.js", qjs.Code(`(function(n) {
		let sum = 0;
		for (let i = 0; i < n; i++) sum += goAdd(1, 2);
		return sum;
	})`))
	if err != nil {
		b.Fatal(err)
	}

	b.Cleanup(run.Free)

	count := ctx.NewInt32(500)
	b.Cleanup(count.Free)

	undef := ctx.NewUndefined()
	b.Cleanup(undef.Free)

	warmArg := ctx.NewInt32(1)
	warm, err := ctx.Invoke(run, undef, warmArg)
	warmArg.Free()
	if err != nil {
		b.Fatal(err)
	}

	warm.Free()

	return ctx, run, count, undef
}

func BenchmarkFuncToJSScalarArgs(b *testing.B) {
	ctx, run, count, undef := newScalarCallBench(b, scalarCallReflect)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		res, err := ctx.Invoke(run, undef, count)
		if err != nil {
			b.Fatal(err)
		}

		res.Free()
	}
}

func BenchmarkTypedScalarArgs(b *testing.B) {
	ctx, run, count, undef := newScalarCallBench(b, scalarCallTyped)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		res, err := ctx.Invoke(run, undef, count)
		if err != nil {
			b.Fatal(err)
		}

		res.Free()
	}
}

func BenchmarkRegisterOpScalarArgs(b *testing.B) {
	ctx, run, count, undef := newScalarCallBench(b, scalarCallOp)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		res, err := ctx.Invoke(run, undef, count)
		if err != nil {
			b.Fatal(err)
		}

		res.Free()
	}
}

func BenchmarkToJsValueScalar(b *testing.B) {
	rt := newBenchRuntime(b)
	ctx := rt.Context()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		v, err := qjs.ToJsValue(ctx, int64(42))
		if err != nil {
			b.Fatal(err)
		}

		v.Free()
	}
}
