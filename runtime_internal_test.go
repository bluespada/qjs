package qjs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
