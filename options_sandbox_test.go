package qjs_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/bluespada/qjs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tetratelabs/wazero"
)

type writableFS struct {
	dir string
}

func (w writableFS) Open(name string) (fs.File, error) {
	path := filepath.Join(w.dir, filepath.FromSlash(name))

	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return os.Open(path)
	}

	return file, nil
}

func TestRuntimeSandboxIsolation(t *testing.T) {
	t.Run("ClockIsolationBetweenRuntimes", func(t *testing.T) {
		fake, err := qjs.New(qjs.Option{DisableClock: true})
		require.NoError(t, err)
		defer fake.Close()

		real, err := qjs.New()
		require.NoError(t, err)
		defer real.Close()

		fakeVal, err := fake.Context().Eval("clock.js", qjs.Code("Date.now()"))
		require.NoError(t, err)
		defer fakeVal.Free()
		assert.GreaterOrEqual(t, fakeVal.Int64(), int64(1640995200000))
		assert.Less(t, fakeVal.Int64(), int64(1640995201000))

		realVal, err := real.Context().Eval("clock.js", qjs.Code("Date.now()"))
		require.NoError(t, err)
		defer realVal.Free()
		assert.Greater(t, realVal.Int64(), int64(1640995201000))

		fakeAgain, err := fake.Context().Eval("clock.js", qjs.Code("Date.now()"))
		require.NoError(t, err)
		defer fakeAgain.Free()
		assert.GreaterOrEqual(t, fakeAgain.Int64(), int64(1640995200000))
		assert.Less(t, fakeAgain.Int64(), int64(1640995300000))
	})

	t.Run("FilesystemIsolationBetweenRuntimes", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "probe.txt"), []byte("cwd-probe"), 0o600))

		mounted, err := qjs.New(qjs.Option{FS: os.DirFS("testdata")})
		require.NoError(t, err)
		defer mounted.Close()

		cwd, err := qjs.New(qjs.Option{CWD: dir})
		require.NoError(t, err)
		defer cwd.Close()

		mountedFile, err := mounted.Context().Eval("fs.js", qjs.Code(`std.loadFile("01_global/04_result_number.js")`))
		require.NoError(t, err)
		defer mountedFile.Free()
		assert.Equal(t, "1 + 2;\n", mountedFile.String())

		cwdOutside, err := cwd.Context().Eval("fs.js", qjs.Code(`std.loadFile("01_global/04_result_number.js")`))
		require.NoError(t, err)
		defer cwdOutside.Free()
		assert.True(t, cwdOutside.IsNull())

		cwdFile, err := cwd.Context().Eval("fs.js", qjs.Code(`std.loadFile("probe.txt")`))
		require.NoError(t, err)
		defer cwdFile.Free()
		assert.Equal(t, "cwd-probe", cwdFile.String())

		mountedOutside, err := mounted.Context().Eval("fs.js", qjs.Code(`std.loadFile("probe.txt")`))
		require.NoError(t, err)
		defer mountedOutside.Free()
		assert.True(t, mountedOutside.IsNull())
	})

	t.Run("FSMountBlocksWritesToWritableFS", func(t *testing.T) {
		dir := t.TempDir()
		probe := filepath.Join(dir, "probe.txt")
		require.NoError(t, os.WriteFile(probe, []byte("original"), 0o600))

		rt, err := qjs.New(qjs.Option{FS: writableFS{dir: dir}})
		require.NoError(t, err)
		defer rt.Close()

		val, err := rt.Context().Eval("fs.js", qjs.Code(`(() => {
			const f = std.open("probe.txt", "w");
			if (f !== null) {
				try { f.puts("changed"); } catch (e) {}
				f.close();
			}
			return std.loadFile("probe.txt");
		})()`))
		require.NoError(t, err)
		defer val.Free()
		assert.Equal(t, "original", val.String())

		contents, err := os.ReadFile(probe)
		require.NoError(t, err)
		assert.Equal(t, "original", string(contents))
	})
}

func TestConfigureModuleHook(t *testing.T) {
	envHook := func(value string) func(wazero.ModuleConfig) wazero.ModuleConfig {
		return func(config wazero.ModuleConfig) wazero.ModuleConfig {
			return config.WithEnv("QJS_HOOK_ENV", value)
		}
	}

	const readEnv = `std.getenv("QJS_HOOK_ENV")`

	t.Run("SharedRuntimeAppliesHook", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{ConfigureModule: envHook("shared")})
		require.NoError(t, err)
		defer rt.Close()

		val, err := rt.Context().Eval("env.js", qjs.Code(readEnv))
		require.NoError(t, err)
		defer val.Free()
		assert.Equal(t, "shared", val.String())
	})

	t.Run("NilHookReturnKeepsDefaults", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{
			DisableClock: true,
			ConfigureModule: func(config wazero.ModuleConfig) wazero.ModuleConfig {
				_ = config.WithEnv("QJS_HOOK_ENV", "ignored")

				return nil
			},
		})
		require.NoError(t, err)
		defer rt.Close()

		envVal, err := rt.Context().Eval("env.js", qjs.Code(readEnv))
		require.NoError(t, err)
		defer envVal.Free()
		assert.True(t, envVal.IsUndefined())

		clockVal, err := rt.Context().Eval("clock.js", qjs.Code("Date.now()"))
		require.NoError(t, err)
		defer clockVal.Free()
		assert.GreaterOrEqual(t, clockVal.Int64(), int64(1640995200000))
		assert.Less(t, clockVal.Int64(), int64(1640995201000))
	})

	t.Run("DedicatedRuntimeAppliesHook", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{DisableBuildCache: true, ConfigureModule: envHook("dedicated")})
		require.NoError(t, err)
		defer rt.Close()

		val, err := rt.Context().Eval("env.js", qjs.Code(readEnv))
		require.NoError(t, err)
		defer val.Free()
		assert.Equal(t, "dedicated", val.String())
	})

	t.Run("DifferentHooksStayIsolated", func(t *testing.T) {
		rt1, err := qjs.New(qjs.Option{ConfigureModule: envHook("one")})
		require.NoError(t, err)
		defer rt1.Close()

		rt2, err := qjs.New(qjs.Option{ConfigureModule: envHook("two")})
		require.NoError(t, err)
		defer rt2.Close()

		v1, err := rt1.Context().Eval("env.js", qjs.Code(readEnv))
		require.NoError(t, err)
		defer v1.Free()
		assert.Equal(t, "one", v1.String())

		v2, err := rt2.Context().Eval("env.js", qjs.Code(readEnv))
		require.NoError(t, err)
		defer v2.Free()
		assert.Equal(t, "two", v2.String())
	})

	t.Run("ArgsReachScriptArgs", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{
			ConfigureModule: func(config wazero.ModuleConfig) wazero.ModuleConfig {
				return config.WithArgs("alpha", "beta")
			},
		})
		require.NoError(t, err)
		defer rt.Close()

		val, err := rt.Context().Eval("args.js", qjs.Code(`scriptArgs.join(",")`))
		require.NoError(t, err)
		defer val.Free()
		assert.Equal(t, "alpha,beta", val.String())
	})

	t.Run("DisableFSAndClockStillApplyWhenHookAddsEnv", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{
			DisableFS:       true,
			DisableClock:    true,
			ConfigureModule: envHook("kept"),
		})
		require.NoError(t, err)
		defer rt.Close()

		val, err := rt.Context().Eval("env.js", qjs.Code(readEnv))
		require.NoError(t, err)
		defer val.Free()
		assert.Equal(t, "kept", val.String())

		fileVal, err := rt.Context().Eval("fs.js", qjs.Code(`std.loadFile("go.mod")`))
		require.NoError(t, err)
		defer fileVal.Free()
		assert.True(t, fileVal.IsNull())

		clockVal, err := rt.Context().Eval("clock.js", qjs.Code("Date.now()"))
		require.NoError(t, err)
		defer clockVal.Free()
		assert.GreaterOrEqual(t, clockVal.Int64(), int64(1640995200000))
		assert.Less(t, clockVal.Int64(), int64(1640995201000))
	})

	t.Run("HookRunsAfterDisableClockDefault", func(t *testing.T) {
		rt, err := qjs.New(qjs.Option{
			DisableClock: true,
			ConfigureModule: func(config wazero.ModuleConfig) wazero.ModuleConfig {
				return config.WithSysWalltime().WithSysNanotime().WithSysNanosleep()
			},
		})
		require.NoError(t, err)
		defer rt.Close()

		clockVal, err := rt.Context().Eval("clock.js", qjs.Code("Date.now()"))
		require.NoError(t, err)
		defer clockVal.Free()
		assert.Greater(t, clockVal.Int64(), int64(1640995201000))
	})
}
