package qjs

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/tetratelabs/wazero"
)

const (
	// JsEvalTypeGlobal evaluates code in global scope (default).
	JsEvalTypeGlobal = (0 << 0)
	// JsEvalTypeModule evaluates code as ES6 module.
	JsEvalTypeModule = (1 << 0)
	// JsEvalTypeDirect performs direct call (internal use).
	JsEvalTypeDirect = (2 << 0)
	// JsEvalTypeInDirect performs indirect call (internal use).
	JsEvalTypeInDirect = (3 << 0)
	// JsEvalTypeMask masks the eval type bits.
	JsEvalTypeMask = (3 << 0)
	// JsEvalFlagStrict forces strict mode execution.
	JsEvalFlagStrict = (1 << 3)
	// JsEvalFlagUnUsed is reserved for future use.
	JsEvalFlagUnUsed = (1 << 4)
	// JsEvalFlagCompileOnly returns a JS bytecode/module for JS_EvalFunction().
	JsEvalFlagCompileOnly = (1 << 5)
	// JsEvalFlagBackTraceBarrier prevents the stack frames before this eval in the Error() backtraces.
	JsEvalFlagBackTraceBarrier = (1 << 6)
	// JsEvalFlagAsync enables top-level await (global scope only).
	JsEvalFlagAsync = (1 << 7)
	// JsEvalFlagModuleNamespace returns the module namespace instead of the default export.
	JsEvalFlagModuleNamespace = (1 << 8)
)

type Option struct {
	CWD               string
	StartFunctionName string
	Context           context.Context
	// Enabling this option significantly increases evaluation time
	// because every operation must check the done context, which introduces additional overhead.
	CloseOnContextDone bool
	DisableBuildCache  bool
	CacheDir           string
	MemoryLimit        int
	MaxStackSize       int
	// MaxExecutionTime is the per-call JavaScript execution budget in
	// milliseconds. 0 disables it. Custom QuickJSWasmBytes must export
	// QJS_EnableInterruptHandler.
	MaxExecutionTime int
	GCThreshold      int
	QuickJSWasmBytes []byte
	ProxyFunction    any
	Stdout           io.Writer
	Stderr           io.Writer
	// RandSource supplies WASI random_get bytes for modules that import it.
	RandSource io.Reader
	// FS mounts a read-only filesystem at "/" in place of CWD. DisableFS removes
	// filesystem access and wins over FS and CWD. DisableClock drops the wall
	// clock, monotonic clock, and sleep host functions.
	FS           fs.FS
	DisableFS    bool
	DisableClock bool
	// ConfigureModule customizes the wazero module config after qjs defaults.
	// It runs for shared and dedicated runtimes; do not change the module name
	// in shared runtimes. Returning nil keeps the previous configuration.
	ConfigureModule func(wazero.ModuleConfig) wazero.ModuleConfig
}

// EvalOption configures JavaScript evaluation behavior in QuickJS context.
type EvalOption struct {
	c           *Context
	file        string
	code        string
	bytecode    []byte
	bytecodeLen int
	flags       uint64

	// Raw WebAssembly buffers, not JSValues: released with FreeHandle.
	fileValue     *Handle
	codeValue     *Handle
	byteCodeValue *Handle

	// optsHandle is the QJSEvalOptions struct that QJS_CreateEvalOption mallocs.
	// It is a libc allocation, so it is released with FreeHandle.
	optsHandle uint64
}

// EvalOptionFunc configures evaluation behavior using functional option pattern.
type EvalOptionFunc func(*EvalOption)

// createEvalOption initializes default option with global scope and strict mode.
func createEvalOption(c *Context, file string, flags ...EvalOptionFunc) *EvalOption {
	evalOption := &EvalOption{
		c:     c,
		file:  file,
		flags: JsEvalTypeGlobal | JsEvalFlagStrict,
	}

	for _, flag := range flags {
		flag(evalOption)
	}

	return evalOption
}

// Code sets the JavaScript source code to evaluate.
func Code(code string) EvalOptionFunc {
	return func(o *EvalOption) {
		o.code = code
	}
}

// Bytecode sets precompiled JavaScript bytecode to execute.
func Bytecode(buf []byte) EvalOptionFunc {
	return func(o *EvalOption) {
		o.bytecode = buf
		o.bytecodeLen = len(buf)
	}
}

// TypeGlobal sets evaluation to run in global scope (default behavior).
func TypeGlobal() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalTypeGlobal
	}
}

// TypeModule sets evaluation to run as ES6 module.
func TypeModule() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalTypeModule
	}
}

// ModuleNamespace returns the module namespace object instead of the default
// export during module evaluation (TypeModule). Global evaluation, Load, and
// compile-only evaluation ignore it.
func ModuleNamespace() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalFlagModuleNamespace
	}
}

// FlagAsync enables top-level await in global scripts.
// Returns a promise from JS_Eval(). Only valid with TypeGlobal.
func FlagAsync() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalFlagAsync
	}
}

// FlagStrict forces strict mode execution.
func FlagStrict() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalFlagStrict
	}
}

// FlagCompileOnly compiles code without execution.
// Returns bytecode object for later execution with JS_EvalFunction().
func FlagCompileOnly() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalFlagCompileOnly
	}
}

// TypeDirect sets direct call mode (internal QuickJS use).
func TypeDirect() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalTypeDirect
	}
}

// TypeIndirect sets indirect call mode (internal QuickJS use).
func TypeIndirect() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalTypeInDirect
	}
}

// TypeMask applies eval type mask (internal QuickJS use).
func TypeMask() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalTypeMask
	}
}

// FlagUnused is reserved for future QuickJS features.
func FlagUnused() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalFlagUnUsed
	}
}

// FlagBacktraceBarrier excludes stack frames before this eval from error backtraces.
func FlagBacktraceBarrier() EvalOptionFunc {
	return func(o *EvalOption) {
		o.flags |= JsEvalFlagBackTraceBarrier
	}
}

// Handle creates QuickJS evaluation option handle for WASM function calls.
func (o *EvalOption) Handle() (handle uint64) {
	// Release everything a previous call allocated, so a repeated call cannot
	// strand the old argument buffers or options struct.
	o.fileValue.Free()
	o.codeValue.Free()
	o.byteCodeValue.Free()

	if o.optsHandle != 0 {
		o.c.FreeHandle(o.optsHandle)
		o.optsHandle = 0
	}

	codeHandle := uint64(0)
	byteCodeHandle := uint64(0)
	o.fileValue = o.c.NewStringHandle(o.file)

	if o.code != "" {
		o.codeValue = o.c.NewStringHandle(o.code)
		codeHandle = o.codeValue.Raw()
	}

	if o.bytecode != nil {
		o.byteCodeValue = o.c.NewBytes(o.bytecode)
		byteCodeHandle = o.byteCodeValue.Raw()
	}

	// Create QuickJS option struct via WASM call
	option := o.c.Call(
		"QJS_CreateEvalOption",
		codeHandle,
		byteCodeHandle,
		uint64(o.bytecodeLen),
		o.fileValue.Raw(),
		o.flags,
	)

	o.optsHandle = option.Raw()

	return o.optsHandle
}

// Free releases everything Handle allocated: the three argument buffers and the
// QJSEvalOptions struct itself. All of them are libc allocations, so they are
// released with FreeHandle and never with JS_FreeValue.
func (o *EvalOption) Free() {
	o.fileValue.Free()
	o.codeValue.Free()
	o.byteCodeValue.Free()

	if o.optsHandle != 0 {
		o.c.FreeHandle(o.optsHandle)
		o.optsHandle = 0
	}
}

func getRuntimeOption(registry *ProxyRegistry, options ...Option) (option Option, err error) {
	if len(options) == 0 {
		option = Option{}
	} else {
		option = options[0]
	}

	if option.CWD == "" {
		if option.CWD, err = os.Getwd(); err != nil {
			return Option{}, fmt.Errorf("cannot get current working directory: %w", err)
		}
	}

	if option.Context == nil {
		option.Context = context.Background()
	}

	if option.ProxyFunction == nil {
		option.ProxyFunction = createFuncProxyWithRegistry(registry)
	}

	if option.Stdout == nil {
		option.Stdout = os.Stdout
	}

	if option.Stderr == nil {
		option.Stderr = os.Stderr
	}

	return option, nil
}
