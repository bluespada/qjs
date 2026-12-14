package qjs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bluespada/qjs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvalOptions(t *testing.T) {
	t.Run("DefaultOptions", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		// Use Eval to test the default options (should be global with strict mode)
		val, err := runtime.Eval("test.js", qjs.Code("'use strict'; 'test'"))
		assert.NoError(t, err)
		assert.Equal(t, "test", val.String())
		val.Free()
	})

	t.Run("CWDOption", func(t *testing.T) {
		// Store original working directory to restore later
		originalCwd, err := os.Getwd()
		require.NoError(t, err)

		t.Cleanup(func() {
			_ = os.Chdir(originalCwd)
		})

		t.Run("default_cwd_from_os_getwd", func(t *testing.T) {
			runtime, err := qjs.New()
			require.NoError(t, err)
			runtime.Close()
		})

		t.Run("explicit_cwd_provided", func(t *testing.T) {
			tempDir := t.TempDir()
			runtime, err := qjs.New(qjs.Option{CWD: tempDir})
			require.NoError(t, err)
			runtime.Close()
		})

		t.Run("deleted_working_directory", func(t *testing.T) {
			// Create a temporary directory and change to it
			tempDir := t.TempDir()
			subDir := filepath.Join(tempDir, "workdir")
			err := os.Mkdir(subDir, 0755)
			require.NoError(t, err, "Failed to create subdirectory")

			// Change to the subdirectory
			err = os.Chdir(subDir)
			require.NoError(t, err)

			// Remove the current working directory while we're in it
			err = os.RemoveAll(subDir)
			require.NoError(t, err)

			_, err = qjs.New()
			_ = os.Chdir(originalCwd)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "failed to get runtime options")
		})
	})

	t.Run("CodeOption", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		val, err := runtime.Eval("test.js", qjs.Code("42"))
		assert.NoError(t, err)
		assert.Equal(t, int32(42), val.Int32())
		val.Free()
	})

	t.Run("TypeModuleOption", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		val, err := runtime.Eval("test.js",
			qjs.Code("export default 'module'"),
			qjs.TypeModule())
		assert.NoError(t, err)
		assert.Equal(t, "module", val.String())
		val.Free()
	})

	t.Run("BytecodeCompileAndEval", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		bytecode, err := runtime.Compile("test.js", qjs.Code("123 + 456"))
		assert.NoError(t, err)
		assert.NotEmpty(t, bytecode)

		val, err := runtime.Eval("test.js", qjs.Bytecode(bytecode))
		assert.NoError(t, err)
		assert.Equal(t, int32(579), val.Int32())
		val.Free()
	})

	t.Run("ModuleBytecodeCompileAndEval", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		bytecode, err := runtime.Compile(
			"test.js",
			qjs.Code("export default 'module bytecode'"),
			qjs.TypeModule())
		assert.NoError(t, err)
		assert.NotEmpty(t, bytecode)

		val, err := runtime.Eval("test.js",
			qjs.Bytecode(bytecode),
			qjs.TypeModule())
		assert.NoError(t, err)
		assert.Equal(t, "module bytecode", val.String())
		val.Free()
	})

	t.Run("FlagAsyncOption", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		// Test async flag with top-level await
		val, err := runtime.Eval("test.js",
			qjs.Code("await Promise.resolve(100)"),
			qjs.FlagAsync())
		assert.NoError(t, err)
		assert.Equal(t, int32(100), val.Int32())
		val.Free()
	})

	t.Run("FlagStrictOption", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		// In strict mode, using undeclared variables throws an error
		_, err := runtime.Eval("test.js",
			qjs.Code("undeclaredVar = 10"),
			qjs.FlagStrict())
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "ReferenceError")
	})

	t.Run("FlagCompileOnlyOption", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()
		ctx := runtime.Context()

		// We need to use Go API directly because runtime.Compile
		// already applies FlagCompileOnly
		val, err := ctx.Eval("test.js",
			qjs.Code("42"),
			qjs.FlagCompileOnly())
		assert.NoError(t, err)

		// The result should be bytecode, not the executed result
		assert.False(t, val.IsNumber())
		val.Free()
	})

	t.Run("FlagBacktraceBarrierOption", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		_, err := runtime.Eval("outer.js", qjs.Code(`
            function outer() {
                throw new Error("test error");
            }
        `))
		assert.NoError(t, err)

		_, err = runtime.Eval("without-barrier.js", qjs.Code(`outer()`))
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "outer.js")

		_, err = runtime.Eval("with-barrier.js",
			qjs.Code(`outer()`),
			qjs.FlagBacktraceBarrier())
		assert.Error(t, err)
	})

	t.Run("MultipleOptions", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		val, err := runtime.Eval("test.js",
			qjs.Code("export default await Promise.resolve('async module')"),
			qjs.TypeModule(),
			qjs.FlagStrict())
		assert.NoError(t, err)
		assert.Equal(t, "async module", val.String())
		val.Free()
	})

	t.Run("ExplicitTypeGlobal", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		val, err := runtime.Eval("test.js",
			qjs.Code("var x = 100; x;"),
			qjs.TypeGlobal())
		assert.NoError(t, err)
		assert.Equal(t, int32(100), val.Int32())
		val.Free()
	})

	t.Run("BytecodeWithModuleAndAsync", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		bytecode, err := runtime.Compile(
			"test.js",
			qjs.Code("export default await Promise.resolve(42)"),
			qjs.TypeModule())
		assert.NoError(t, err)
		assert.NotEmpty(t, bytecode)

		val, err := runtime.Eval("test.js",
			qjs.Bytecode(bytecode),
			qjs.TypeModule())
		assert.NoError(t, err)
		assert.Equal(t, int32(42), val.Int32())
		val.Free()
	})

	t.Run("ModuleWithStrictMode", func(t *testing.T) {
		runtime := must(qjs.New())
		defer runtime.Close()

		val, err := runtime.Eval("test.js",
			qjs.Code("export default 'strict module'"),
			qjs.TypeModule(),
			qjs.FlagStrict())
		assert.NoError(t, err)
		assert.Equal(t, "strict module", val.String())
		val.Free()

		_, err = runtime.Eval("test.js",
			qjs.Code("export default (function() { with({}) { return 'test'; } })()"),
			qjs.TypeModule(),
			qjs.FlagStrict())
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "SyntaxError")
	})
}

func TestInternalOptions(t *testing.T) {
	runtime := must(qjs.New())
	defer runtime.Close()

	_, err := runtime.Compile("test.js",
		qjs.Code("42"),
		qjs.TypeDirect())
	assert.NoError(t, err)

	_, err = runtime.Compile("test.js",
		qjs.Code("42"),
		qjs.TypeIndirect())
	assert.NoError(t, err)

	_, err = runtime.Compile("test.js",
		qjs.Code("42"),
		qjs.TypeMask())
	assert.NoError(t, err)

	_, err = runtime.Compile("test.js",
		qjs.Code("42"),
		qjs.FlagUnused())
	assert.NoError(t, err)
}

// TestEvalOptionDoesNotLeakWasmMemory pins that a repeated Eval releases the
// QJSEvalOptions struct that QJS_CreateEvalOption mallocs. That struct is 32 bytes,
// so leaving it unreleased forces a 64KiB linear-memory page growth within a few
// thousand calls, which is what this asserts against.
func TestEvalOptionDoesNotLeakWasmMemory(t *testing.T) {
	rt, ctx := setupTestContext(t)
	defer rt.Close()

	// Warm up first, so one-time allocations are not mistaken for a per-call leak.
	for i := 0; i < 200; i++ {
		_, err := ctx.Eval("warmup.js", qjs.Code("1"))
		require.NoError(t, err)
	}

	before := rt.Mem().Size()

	const iterations = 4000
	for i := 0; i < iterations; i++ {
		_, err := ctx.Eval("leak.js", qjs.Code("1"))
		require.NoError(t, err)
	}

	// One page of slack keeps this from turning red on an unrelated bump, while a
	// real per-eval leak of the 32-byte options struct adds two pages over this run.
	const pageSize = 64 * 1024
	growth := int64(rt.Mem().Size()) - int64(before)
	assert.LessOrEqual(t, growth, int64(pageSize),
		"%d evals may not add more than one wasm page", iterations)
}

func TestRuntimeFSAccess(t *testing.T) {
	t.Run("DefaultMountsCWD", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		v, err := ctx.Eval("fs.js", qjs.Code("std.loadFile('go.mod')"))
		require.NoError(t, err)
		defer v.Free()

		assert.Contains(t, v.String(), "module github.com/bluespada/qjs")
	})

	t.Run("DefaultCWDIsWritable", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{CWD: t.TempDir()})
		require.NoError(t, err)
		defer rt.Close()

		v, err := rt.Context().Eval("fs.js", qjs.Code(
			`(() => { const f = std.open('probe.txt', 'w'); if (f === null) return false; f.puts('ok'); f.close(); return std.loadFile('probe.txt') === 'ok'; })()`,
		))
		require.NoError(t, err)
		defer v.Free()

		assert.True(t, v.Bool())
	})

	t.Run("DisableFSBlocksCWD", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{DisableFS: true})
		require.NoError(t, err)
		defer rt.Close()

		v, err := rt.Context().Eval("fs.js", qjs.Code("std.loadFile('go.mod')"))
		require.NoError(t, err)
		defer v.Free()

		assert.True(t, v.IsNull())
	})

	t.Run("FSMountReplacesCWD", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{FS: os.DirFS("testdata")})
		require.NoError(t, err)
		defer rt.Close()

		ctx := rt.Context()

		v, err := ctx.Eval("fs.js", qjs.Code("std.loadFile('01_global/04_result_number.js')"))
		require.NoError(t, err)
		defer v.Free()
		assert.Equal(t, "1 + 2;\n", v.String())

		outside, err := ctx.Eval("fs.js", qjs.Code("std.loadFile('go.mod')"))
		require.NoError(t, err)
		defer outside.Free()
		assert.True(t, outside.IsNull())
	})

	t.Run("FSMountIsReadOnly", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{FS: os.DirFS("testdata")})
		require.NoError(t, err)
		defer rt.Close()

		v, err := rt.Context().Eval("fs.js", qjs.Code("std.open('write.txt', 'w') === null"))
		require.NoError(t, err)
		defer v.Free()

		assert.True(t, v.Bool())
	})
}

func TestRuntimeClockOption(t *testing.T) {
	t.Run("DisabledUsesFakeClock", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{DisableClock: true})
		require.NoError(t, err)
		defer rt.Close()

		v, err := rt.Context().Eval("clock.js", qjs.Code("Date.now()"))
		require.NoError(t, err)
		defer v.Free()

		assert.GreaterOrEqual(t, v.Int64(), int64(1640995200000))
		assert.Less(t, v.Int64(), int64(1640995201000))
	})

	t.Run("EnabledUsesWallClock", func(t *testing.T) {
		rt, ctx := setupTestContext(t)
		defer rt.Close()

		v, err := ctx.Eval("clock.js", qjs.Code("Date.now()"))
		require.NoError(t, err)
		defer v.Free()

		assert.Greater(t, v.Int64(), int64(1640995200000))
	})
}
