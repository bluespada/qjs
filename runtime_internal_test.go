package qjs

import (
	"testing"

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
