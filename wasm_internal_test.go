package qjs

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveWasmBytes(t *testing.T) {
	custom := []byte{1, 2, 3}
	got, err := resolveWasmBytes(Option{QuickJSWasmBytes: custom})
	require.NoError(t, err)
	require.Equal(t, custom, got)

	got, err = resolveWasmBytes(Option{})
	require.NoError(t, err)
	require.NotEmpty(t, got)
}
