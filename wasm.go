package qjs

import "sync"

var (
	wasmBytesMu sync.RWMutex
	wasmBytes   = initialWasmBytes()
)

// SetDefaultWasmBytes sets the wasm used when Option.QuickJSWasmBytes is nil.
// Call it during init before creating runtimes. qjs_external_wasm builds require
// it unless every New call passes QuickJSWasmBytes.
func SetDefaultWasmBytes(b []byte) {
	wasmBytesMu.Lock()
	wasmBytes = b
	wasmBytesMu.Unlock()
}

func defaultWasmBytes() []byte {
	wasmBytesMu.RLock()
	b := wasmBytes
	wasmBytesMu.RUnlock()

	return b
}

func resolveWasmBytes(option Option) ([]byte, error) {
	if len(option.QuickJSWasmBytes) > 0 {
		return option.QuickJSWasmBytes, nil
	}

	b := defaultWasmBytes()
	if len(b) == 0 {
		return nil, ErrNoWasmBytes
	}

	return b, nil
}
