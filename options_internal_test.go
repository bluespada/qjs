package qjs

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tetratelabs/wazero"
	wsp1 "github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

func wasmString(s string) []byte {
	return append([]byte{byte(len(s))}, s...)
}

func wasmSection(id byte, payload []byte) []byte {
	return append([]byte{id, byte(len(payload))}, payload...)
}

// randomGetProbeWasm imports wasi_snapshot_preview1.random_get and exports run(),
// which fills 4 bytes of memory through random_get and returns them as an i32.
func randomGetProbeWasm() []byte {
	typeSection := []byte{
		0x02,
		0x60, 0x02, 0x7f, 0x7f, 0x01, 0x7f,
		0x60, 0x00, 0x01, 0x7f,
	}

	importSection := []byte{0x01}
	importSection = append(importSection, wasmString("wasi_snapshot_preview1")...)
	importSection = append(importSection, wasmString("random_get")...)
	importSection = append(importSection, 0x00, 0x00)

	funcSection := []byte{0x01, 0x01}
	memorySection := []byte{0x01, 0x00, 0x01}

	exportSection := []byte{0x02}
	exportSection = append(exportSection, wasmString("run")...)
	exportSection = append(exportSection, 0x00, 0x01)
	exportSection = append(exportSection, wasmString("memory")...)
	exportSection = append(exportSection, 0x02, 0x00)

	body := []byte{
		0x00,
		0x41, 0x00,
		0x41, 0x04,
		0x10, 0x00,
		0x1a,
		0x41, 0x00,
		0x28, 0x02, 0x00,
		0x0b,
	}
	codeSection := append([]byte{0x01, byte(len(body))}, body...)

	var wasm []byte
	wasm = append(wasm, 0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00)
	wasm = append(wasm, wasmSection(1, typeSection)...)
	wasm = append(wasm, wasmSection(2, importSection)...)
	wasm = append(wasm, wasmSection(3, funcSection)...)
	wasm = append(wasm, wasmSection(5, memorySection)...)
	wasm = append(wasm, wasmSection(7, exportSection)...)
	wasm = append(wasm, wasmSection(10, codeSection)...)
	return wasm
}

func TestModuleConfigRandSource(t *testing.T) {
	ctx := context.Background()
	wrt := wazero.NewRuntime(ctx)
	defer wrt.Close(ctx)

	_, err := wsp1.Instantiate(ctx, wrt)
	require.NoError(t, err)

	compiled, err := wrt.CompileModule(ctx, randomGetProbeWasm())
	require.NoError(t, err)
	defer compiled.Close(ctx)

	module, err := wrt.InstantiateModule(ctx, compiled, moduleConfig(Option{
		DisableFS:  true,
		RandSource: bytes.NewReader([]byte{0x11, 0x22, 0x33, 0x44}),
	}, ""))
	require.NoError(t, err)
	defer module.Close(ctx)

	results, err := module.ExportedFunction("run").Call(ctx)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, uint64(0x44332211), results[0])
}
