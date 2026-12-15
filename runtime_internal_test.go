package qjs

import (
	"context"
	"errors"
	"testing"

	"github.com/tetratelabs/wazero/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuntimeCloseReleasesDedicatedWazeroRuntime(t *testing.T) {
	rt, err := New(Option{DisableBuildCache: true})
	require.NoError(t, err)

	wrt := rt.wrt
	require.NotNil(t, wrt.Module("wasi_snapshot_preview1"))

	rt.Close()

	assert.Nil(t, wrt.Module("wasi_snapshot_preview1"))
}

func TestRuntimeCloseLeavesSharedWazeroRuntimeOpen(t *testing.T) {
	rt, err := New()
	require.NoError(t, err)

	wrt := rt.wrt
	rt.Close()

	assert.NotNil(t, wrt.Module("wasi_snapshot_preview1"))
}

func TestRuntimeSharesWazeroRuntimeByConfig(t *testing.T) {
	first, err := New()
	require.NoError(t, err)
	defer first.Close()

	second, err := New()
	require.NoError(t, err)
	defer second.Close()

	closeFirst, err := New(Option{CloseOnContextDone: true})
	require.NoError(t, err)
	defer closeFirst.Close()

	closeSecond, err := New(Option{CloseOnContextDone: true})
	require.NoError(t, err)
	defer closeSecond.Close()

	assert.Same(t, first.wrt, second.wrt)
	assert.Same(t, closeFirst.wrt, closeSecond.wrt)
	assert.NotSame(t, first.wrt, closeFirst.wrt)
}

func TestCustomProxyFunctionRunsForSharedAndDedicatedRuntimes(t *testing.T) {
	tests := []struct {
		name   string
		option Option
	}{
		{name: "shared", option: Option{}},
		{name: "dedicated", option: Option{DisableBuildCache: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				calls     int
				readOK    = true
				seenCtx   uint32
				seenThis  uint64
				seenArgc  uint32
				seenWords []uint64
			)

			proxy := JsFunctionProxy(func(
				_ context.Context,
				module api.Module,
				jsCtx uint32,
				thisVal uint64,
				argc uint32,
				argv uint32,
			) uint64 {
				calls++
				seenCtx = jsCtx
				seenThis = thisVal
				seenArgc = argc
				seenWords = make([]uint64, argc)

				for i := range argc {
					word, ok := module.Memory().ReadUint64Le(argv + uint32(i)*8)
					if !ok {
						readOK = false

						break
					}

					seenWords[i] = word
				}

				return jsMKVal(jsTagUndefined, 0)
			})
			option := tt.option
			option.ProxyFunction = proxy

			rt, err := New(option)
			require.NoError(t, err)
			defer rt.Close()

			ctx := rt.Context()
			ctx.SetFunc("proxied", func(*This) (*Value, error) {
				return nil, errors.New("unreachable")
			})

			_, err = ctx.Eval("test.js", Code("globalThis.receiver = {}"))
			require.NoError(t, err)
			receiver, err := ctx.Eval("test.js", Code("receiver"))
			require.NoError(t, err)
			defer receiver.Free()

			result, err := ctx.Eval("test.js", Code("proxied.call(receiver, 3)"))
			require.NoError(t, err)
			defer result.Free()

			assert.True(t, result.IsUndefined())
			assert.Equal(t, 1, calls)
			assert.True(t, readOK)
			assert.Equal(t, uint32(rt.context.Raw()), seenCtx)
			assert.Equal(t, receiver.Raw(), seenThis)
			assert.Equal(t, uint32(5), seenArgc)
			require.Len(t, seenWords, 5)
			assert.NotZero(t, seenWords[0])
			assert.NotZero(t, seenWords[1])
			assert.Zero(t, seenWords[2])
			assert.Equal(t, jsMKVal(jsTagUndefined, 0), seenWords[3])
			assert.Equal(t, uint64(3), seenWords[4])
		})
	}
}

func TestProxyParsingPanicBecomesJSException(t *testing.T) {
	rt, err := New()
	require.NoError(t, err)
	defer rt.Close()

	proxy := createFuncProxyWithRegistry(rt.registry)
	result := proxy(
		context.Background(),
		rt.module,
		uint32(rt.context.Raw()),
		0,
		4,
		0xFFFFFFF0,
	)

	assert.NotZero(t, result)
	require.True(t, rt.context.HasException())

	exception := rt.context.Exception()
	require.Error(t, exception)
	assert.Contains(t, exception.Error(), "out of bounds")
}

func TestProxyParsingPanicFallsBackToSoleContext(t *testing.T) {
	rt, err := New()
	require.NoError(t, err)
	defer rt.Close()

	proxy := createFuncProxyWithRegistry(rt.registry)
	result := proxy(
		context.Background(),
		rt.module,
		uint32(rt.context.Raw())+4,
		0,
		4,
		0xFFFFFFF0,
	)

	assert.NotZero(t, result)
	require.True(t, rt.context.HasException())

	exception := rt.context.Exception()
	require.Error(t, exception)
	assert.Contains(t, exception.Error(), "out of bounds")
}

func TestProxyPanicWithoutContextReturnsUndefined(t *testing.T) {
	rt, err := New()
	require.NoError(t, err)
	defer rt.Close()

	proxy := createFuncProxyWithRegistry(NewProxyRegistry())
	result := proxy(
		context.Background(),
		rt.module,
		0,
		0,
		4,
		0xFFFFFFF0,
	)

	assert.Equal(t, jsMKVal(jsTagUndefined, 0), result)
}

func TestRecoverProxyPanicFailsClosedWhenThrowPanics(t *testing.T) {
	result := recoverProxyPanic(
		NewProxyRegistry(),
		0,
		&This{context: &Context{}},
		errors.New("boom"),
	)

	assert.Equal(t, jsMKVal(jsTagUndefined, 0), result)
}

func TestProxyRegistryContextFallback(t *testing.T) {
	registry := NewProxyRegistry()

	_, ok := registry.contextByPointer(1)
	assert.False(t, ok)

	first := &Context{}
	registry.registerContext(10, first)

	got, ok := registry.contextByPointer(10)
	require.True(t, ok)
	assert.Same(t, first, got)

	got, ok = registry.contextByPointer(99)
	require.True(t, ok)
	assert.Same(t, first, got)

	second := &Context{}
	registry.registerContext(20, second)

	_, ok = registry.contextByPointer(99)
	assert.False(t, ok)

	got, ok = registry.contextByPointer(20)
	require.True(t, ok)
	assert.Same(t, second, got)
}

func TestProbeJSValueMissingExport(t *testing.T) {
	rt, err := New()
	require.NoError(t, err)
	defer rt.Close()

	_, err = rt.probeJSValue("QJS_Missing_Export")
	require.ErrorIs(t, err, ErrIncompatibleJSValueLayout)
	assert.Contains(t, err.Error(), "missing export")
}

func TestValidateJSValueLayout(t *testing.T) {
	rt, err := New()
	require.NoError(t, err)
	defer rt.Close()

	require.NoError(t, rt.validateJSValueLayout())

	zeroContext := &Runtime{context: &Context{handle: &Handle{}}}
	err = zeroContext.validateJSValueLayout()
	require.ErrorIs(t, err, ErrIncompatibleJSValueLayout)
	assert.Contains(t, err.Error(), "returned zero")
}

func TestNewPropagatesLayoutValidationError(t *testing.T) {
	original := validateRuntimeJSValueLayout
	t.Cleanup(func() {
		validateRuntimeJSValueLayout = original
	})

	validateRuntimeJSValueLayout = func(*Runtime) error {
		return ErrIncompatibleJSValueLayout
	}

	tests := []struct {
		name   string
		option Option
	}{
		{name: "shared", option: Option{}},
		{name: "dedicated", option: Option{DisableBuildCache: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt, err := New(tt.option)
			require.Nil(t, rt)
			require.ErrorIs(t, err, ErrIncompatibleJSValueLayout)
			assert.Contains(t, err.Error(), "failed to initialize runtime")
		})
	}

	validateRuntimeJSValueLayout = original

	rt, err := New()
	require.NoError(t, err)
	assert.NotNil(t, rt)
	rt.Close()
}

func TestCheckJSValueLayout(t *testing.T) {
	const (
		goodInt   = uint64(42)
		goodFloat = uint64(0xc013fff600000000)
	)

	require.NoError(t, checkJSValueLayout(goodInt, goodFloat))

	err := checkJSValueLayout(goodInt+1, goodFloat)
	require.ErrorIs(t, err, ErrIncompatibleJSValueLayout)
	assert.Contains(t, err.Error(), "QJS_NewInt32")

	err = checkJSValueLayout(goodInt, goodFloat+1)
	require.ErrorIs(t, err, ErrIncompatibleJSValueLayout)
	assert.Contains(t, err.Error(), "QJS_NewFloat64")
}
