//go:build qjs_external_wasm

package qjs_test

import (
	"os"
	"testing"

	"github.com/bluespada/qjs"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	data, err := os.ReadFile("qjs.wasm")
	if err != nil {
		panic(err)
	}
	qjs.SetDefaultWasmBytes(data)
	os.Exit(m.Run())
}

func TestExternalWasmRequired(t *testing.T) {
	data, err := os.ReadFile("qjs.wasm")
	require.NoError(t, err)
	qjs.SetDefaultWasmBytes(nil)
	defer qjs.SetDefaultWasmBytes(data)

	_, err = qjs.New()
	require.ErrorIs(t, err, qjs.ErrNoWasmBytes)

	rt, err := qjs.New(qjs.Option{QuickJSWasmBytes: data})
	require.NoError(t, err)
	defer rt.Close()

	val, err := rt.Eval("test.js", qjs.Code("40+2"))
	require.NoError(t, err)
	defer val.Free()
	require.Equal(t, int32(42), val.Int32())
}
