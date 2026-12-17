//go:build !qjs_external_wasm

package qjs

import _ "embed"

//go:embed qjs.wasm
var embeddedWasm []byte

func initialWasmBytes() []byte { return embeddedWasm }
