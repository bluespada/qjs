package qjs

import (
	"context"
	"errors"
	"fmt"
)

func contextErrorFromPanic(r any) error {
	err, ok := r.(error)
	if !ok {
		return nil
	}

	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}

	return nil
}

func load(c *Context, file string, flags ...EvalOptionFunc) (value *Value, err error) {
	if file == "" {
		return nil, ErrInvalidFileName
	}

	defer func() {
		if r := recover(); r != nil {
			if trap := trapErrorFromPanic(r); trap != nil {
				value = nil
				err = fmt.Errorf("failed to load %s: %w", file, trap)

				return
			}

			if ctxErr := contextErrorFromPanic(r); ctxErr != nil {
				value = nil
				err = fmt.Errorf("failed to load %s: %w", file, ctxErr)

				return
			}

			panic(r)
		}
	}()

	if err := c.runtime.beginExecution(); err != nil {
		return nil, fmt.Errorf("failed to load %s: %w", file, err)
	}
	defer c.runtime.endExecution()

	// Module: Force TypeModule() since load only works with modules
	flags = append(flags, TypeModule())
	option := createEvalOption(c, file, flags...)

	defer option.Free()

	evalOptions := option.Handle()
	result := c.Call("QJS_Load", c.Raw(), evalOptions)

	return normalizeJsValue(c, result)
}

func eval(c *Context, file string, flags ...EvalOptionFunc) (value *Value, err error) {
	if file == "" {
		return nil, ErrInvalidFileName
	}

	defer func() {
		if r := recover(); r != nil {
			if trap := trapErrorFromPanic(r); trap != nil {
				value = nil
				err = fmt.Errorf("failed to evaluate %s: %w", file, trap)

				return
			}

			if ctxErr := contextErrorFromPanic(r); ctxErr != nil {
				value = nil
				err = fmt.Errorf("failed to evaluate %s: %w", file, ctxErr)

				return
			}

			panic(r)
		}
	}()

	if err := c.runtime.beginExecution(); err != nil {
		return nil, fmt.Errorf("failed to evaluate %s: %w", file, err)
	}
	defer c.runtime.endExecution()

	option := createEvalOption(c, file, flags...)

	defer option.Free()

	evalOptions := option.Handle()
	result := c.Call("QJS_Eval", c.Raw(), evalOptions)

	return normalizeJsValue(c, result)
}

func compile(c *Context, file string, flags ...EvalOptionFunc) (out []byte, err error) {
	if file == "" {
		return nil, ErrInvalidFileName
	}

	defer func() {
		if r := recover(); r != nil {
			if trap := trapErrorFromPanic(r); trap != nil {
				out = nil
				err = fmt.Errorf("failed to compile %s: %w", file, trap)

				return
			}

			if ctxErr := contextErrorFromPanic(r); ctxErr != nil {
				out = nil
				err = fmt.Errorf("failed to compile %s: %w", file, ctxErr)

				return
			}

			panic(r)
		}
	}()

	if err := c.runtime.beginExecution(); err != nil {
		return nil, fmt.Errorf("failed to compile %s: %w", file, err)
	}
	defer c.runtime.endExecution()

	option := createEvalOption(c, file, flags...)

	defer option.Free()

	evalOptions := option.Handle()
	packed, err := normalizePackedResult(c, c.Call("QJS_Compile2", c.Raw(), evalOptions))
	if err != nil {
		return nil, err
	}

	bytecodeBytes := packed.BytesOwned()

	// Bytecode: Create independent copy to avoid memory corruption
	bytes := make([]byte, len(bytecodeBytes))
	copy(bytes, bytecodeBytes)

	return bytes, nil
}

// normalizePackedResult handles helpers that return a packed pointer (uint64_t *)
// instead of a JSValue, and hands back the raw handle so the type keeps it from
// being used as a JSValue. Freeing such a pointer with JS_FreeValue corrupts the
// heap; release it with Handle.Free or one of the *Owned readers.
func normalizePackedResult(c *Context, value *Value) (*Handle, error) {
	if err := c.runtime.executionError(); err != nil {
		if c.HasException() {
			_ = c.Exception()
		}
		value.handle.Free()

		return nil, err
	}

	if c.HasException() {
		value.handle.Free()

		return nil, c.takeException()
	}

	if value.Raw() == 0 {
		return nil, errors.New("packed helper returned no data")
	}

	return value.handle, nil
}

// takeException reads and clears the pending JS exception. When the execution
// window was interrupted or its deadline/context expired, that error is
// returned instead so callers can match it with errors.Is.
func (c *Context) takeException() error {
	err := c.Exception()
	if c.runtime != nil {
		if execErr := c.runtime.executionError(); execErr != nil {
			return execErr
		}
	}

	return err
}

func normalizeJsValue(c *Context, value *Value) (*Value, error) {
	if err := c.runtime.executionError(); err != nil {
		if c.HasException() {
			_ = c.Exception()
		}
		value.Free()

		return nil, err
	}

	if c.HasException() {
		value.Free()

		return nil, c.takeException()
	}

	if value.IsError() {
		defer value.Free()

		return nil, value.Exception()
	}

	return value, nil
}
