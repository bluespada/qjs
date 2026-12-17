package qjs

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tetratelabs/wazero/api"
)

const (
	interruptReasonNone int32 = iota
	interruptReasonContext
	interruptReasonTimeout
)

var (
	interruptSeq         atomic.Uint64
	interruptRuntimes    sync.Map // uint64 -> *Runtime
	interruptParamTypes  = []api.ValueType{api.ValueTypeI32}
	interruptResultTypes = []api.ValueType{api.ValueTypeI32}
)

// interruptHostFunction is the env.qjsInterruptCheck import called by the
// QuickJS instruction loop through JS_SetInterruptHandler when a runtime has
// MaxExecutionTime configured.
func interruptHostFunction(_ context.Context, _ api.Module, stack []uint64) {
	id := uint64(api.DecodeU32(stack[0]))

	var result uint32
	if loaded, ok := interruptRuntimes.Load(id); ok {
		if r, ok := loaded.(*Runtime); ok && r.checkInterrupt() {
			result = 1
		}
	}

	stack[0] = api.EncodeU32(result)
}

// resetExecutionWindow clears the interrupt state and arms the configured
// MaxExecutionTime deadline for a new top-level execution window.
func (r *Runtime) resetExecutionWindow() {
	r.interruptReason = interruptReasonNone
	if r.option.MaxExecutionTime > 0 {
		r.deadlineNanos = time.Now().
			Add(time.Duration(r.option.MaxExecutionTime) * time.Millisecond).
			UnixNano()
	} else {
		r.deadlineNanos = 0
	}
}

// beginExecution starts a top-level or nested execution window. Top-level
// calls reset the interrupt state and arm the MaxExecutionTime deadline.
// Nested calls keep the outer deadline and interrupt reason; if the outer
// window has already been interrupted or its deadline has passed,
// beginExecution returns the error without entering a new window.
func (r *Runtime) beginExecution() error {
	if err := r.trapError(); err != nil {
		return err
	}

	if r.execDepth == 0 {
		r.resetExecutionWindow()
	}

	if err := r.executionError(); err != nil {
		if r.execDepth == 0 {
			r.deadlineNanos = 0
		}

		return err
	}

	r.execDepth++

	return nil
}

// beginCall wraps a single wasm call that may invoke JavaScript without going
// through a higher-level entry point, such as a property getter, constructor,
// or conversion. It does not reject a canceled context because cleanup calls
// must still be able to run.
func (r *Runtime) beginCall() {
	if r.execDepth == 0 {
		r.resetExecutionWindow()
	}

	r.execDepth++
}

func (r *Runtime) endExecution() {
	if r.execDepth == 0 {
		return
	}

	r.execDepth--
	if r.execDepth == 0 {
		r.deadlineNanos = 0
	}
}

// executionError reports whether the active execution window has been
// interrupted, its deadline has passed, or its context was canceled.
func (r *Runtime) executionError() error {
	if r == nil {
		return nil
	}

	if r.interruptReason != interruptReasonNone {
		return r.interruptError()
	}

	if r.deadlineNanos != 0 && time.Now().UnixNano() >= r.deadlineNanos {
		r.interruptReason = interruptReasonTimeout

		return r.interruptError()
	}

	if r.option.Context != nil {
		if err := r.option.Context.Err(); err != nil {
			r.interruptReason = interruptReasonContext

			return r.interruptError()
		}
	}

	return nil
}

// needsInterruptHandler reports whether QuickJS must call the interrupt host
// function. A cancelable context needs it even without MaxExecutionTime so
// long-running scripts can observe cancellation.
func (r *Runtime) needsInterruptHandler() bool {
	if r.option.MaxExecutionTime > 0 {
		return true
	}

	return r.option.Context != nil && r.option.Context.Done() != nil
}

// checkInterrupt is called from the QuickJS interrupt handler every
// JS_INTERRUPT_COUNTER_INIT instructions. Returning true makes QuickJS raise
// an uncatchable "interrupted" InternalError.
func (r *Runtime) checkInterrupt() bool {
	if r == nil {
		return false
	}

	if r.interruptReason != interruptReasonNone {
		return true
	}

	return r.executionError() != nil
}

// interruptError reports why the last execution was interrupted, or nil when
// it was not.
func (r *Runtime) interruptError() error {
	if r == nil {
		return nil
	}

	switch r.interruptReason {
	case interruptReasonTimeout:
		return fmt.Errorf("JavaScript execution exceeded %dms: %w", r.option.MaxExecutionTime, ErrExecutionTimeout)
	case interruptReasonContext:
		if r.option.Context != nil {
			if err := r.option.Context.Err(); err != nil {
				return fmt.Errorf("context error: %w", err)
			}
		}

		return context.Canceled
	default:
		return nil
	}
}
