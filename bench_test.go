package qjs_test

import (
	"testing"

	"github.com/bluespada/qjs"
)

// Benchmarks in this file are deliberately limited to operations that also run on
// fastschema/qjs v0.0.6, so the two trees can be measured with identical code.
// Property setters, JSONStringify and ToByteArray are excluded: upstream's
// use-after-free and wrong-allocator frees make them crash or corrupt the heap there.

func newBenchRuntime(b *testing.B) *qjs.Runtime {
	b.Helper()

	rt, err := qjs.New()
	if err != nil {
		b.Fatal(err)
	}

	b.Cleanup(rt.Close)

	return rt
}

func BenchmarkRuntimeNew(b *testing.B) {
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		rt, err := qjs.New()
		if err != nil {
			b.Fatal(err)
		}

		rt.Close()
	}
}

func BenchmarkEvalExpression(b *testing.B) {
	rt := newBenchRuntime(b)
	ctx := rt.Context()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		v, err := ctx.Eval("bench.js", qjs.Code("1 + 1"))
		if err != nil {
			b.Fatal(err)
		}

		v.Free()
	}
}

func BenchmarkEvalScript(b *testing.B) {
	rt := newBenchRuntime(b)
	ctx := rt.Context()

	const script = `(function () {
		let sum = 0;
		for (let i = 0; i < 1000; i++) sum += i;
		return sum;
	})()`

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		v, err := ctx.Eval("bench.js", qjs.Code(script))
		if err != nil {
			b.Fatal(err)
		}

		v.Free()
	}
}

func BenchmarkCallJSFunction(b *testing.B) {
	rt := newBenchRuntime(b)
	ctx := rt.Context()

	if _, err := ctx.Eval("bench.js", qjs.Code("function add(a, b) { return a + b; }")); err != nil {
		b.Fatal(err)
	}

	global := ctx.Global()
	defer global.Free()

	a := ctx.NewInt32(1)
	defer a.Free()

	c := ctx.NewInt32(2)
	defer c.Free()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		res, err := global.InvokeJS("add", a, c)
		if err != nil {
			b.Fatal(err)
		}

		res.Free()
	}
}

func BenchmarkGoFuncFromJS(b *testing.B) {
	rt := newBenchRuntime(b)
	ctx := rt.Context()

	ctx.SetFunc("goValue", func(this *qjs.This) (*qjs.Value, error) {
		return this.Context().NewInt32(42), nil
	})

	const script = `(function () {
		let sum = 0;
		for (let i = 0; i < 100; i++) sum += goValue();
		return sum;
	})()`

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		v, err := ctx.Eval("bench.js", qjs.Code(script))
		if err != nil {
			b.Fatal(err)
		}

		v.Free()
	}
}

func BenchmarkValueString(b *testing.B) {
	rt := newBenchRuntime(b)
	ctx := rt.Context()

	v, err := ctx.Eval("bench.js", qjs.Code(`"hello world"`))
	if err != nil {
		b.Fatal(err)
	}

	defer v.Free()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if v.String() != "hello world" {
			b.Fatal("unexpected string value")
		}
	}
}

func BenchmarkGetPropertyStr(b *testing.B) {
	rt := newBenchRuntime(b)
	ctx := rt.Context()

	obj, err := ctx.Eval("bench.js", qjs.Code(`({ value: 42 })`))
	if err != nil {
		b.Fatal(err)
	}

	defer obj.Free()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		prop := obj.GetPropertyStr("value")
		if prop.Int32() != 42 {
			b.Fatal("unexpected property value")
		}

		prop.Free()
	}
}
