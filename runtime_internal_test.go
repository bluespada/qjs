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
			calls := 0
			proxy := JsFunctionProxy(func(
				_ context.Context,
				_ api.Module,
				_ uint32,
				_ uint64,
				_ uint32,
				_ uint32,
			) uint64 {
				calls++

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

			result, err := ctx.Eval("test.js", Code("proxied()"))
			require.NoError(t, err)
			defer result.Free()

			assert.True(t, result.IsUndefined())
			assert.Equal(t, 1, calls)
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
