package qjs

import (
	"reflect"
)

type Op struct {
	Name     string
	Function Function
}

func (c *Context) RegisterOp(op Op) error {
	if op.Name == "" {
		return ErrEmptyOpName
	}

	if op.Function == nil {
		return ErrNilOpFunction
	}

	c.SetFunc(op.Name, op.Function)

	return nil
}

func (c *Context) RegisterOps(ops ...Op) error {
	for _, op := range ops {
		if op.Name == "" {
			return ErrEmptyOpName
		}

		if op.Function == nil {
			return ErrNilOpFunction
		}
	}

	for _, op := range ops {
		c.SetFunc(op.Name, op.Function)
	}

	return nil
}

type opArgCodec struct {
	targetType reflect.Type
	decoder    scalarArgDecoder
}

func newOpArgCodec[T any]() opArgCodec {
	targetType := reflect.TypeOf((*T)(nil)).Elem()
	codec := opArgCodec{targetType: targetType}

	if isScalarArgKind(targetType.Kind()) {
		codec.decoder = scalarArgDecoder{targetType: targetType, kind: targetType.Kind()}
	}

	return codec
}

func (codec opArgCodec) decode[T any](args []*Value, index int) (T, error) {
	var zero T

	if index >= len(args) {
		return zero, nil
	}

	jsArg := args[index]
	if rv, ok := codec.decoder.decode(jsArg); ok {
		if value, ok := rv.Interface().(T); ok {
			return value, nil
		}
	}

	rv, err := JsArgToGo(jsArg, codec.targetType)
	if err != nil {
		return zero, newArgConversionErr(index, err)
	}

	if !rv.IsValid() {
		return zero, nil
	}

	value, ok := rv.Interface().(T)
	if !ok {
		return zero, newArgConversionErr(index, newInvalidGoTypeErr(codec.targetType.String(), rv.Interface()))
	}

	return value, nil
}

func opResultIsError[R any]() bool {
	return reflect.TypeOf((*R)(nil)).Elem().Implements(errorRType)
}

func opResult[R any](this *This, result R, resultIsError bool) (*Value, error) {
	if resultIsError {
		if err := optionalError(any(result)); err != nil {
			return nil, err
		}

		return nil, nil
	}

	return ToJsValue(this.Context(), any(result))
}

func optionalError(value any) error {
	if value == nil {
		return nil
	}

	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if rv.IsNil() {
			return nil
		}
	}

	err, _ := value.(error)

	return err
}

func NewOp0[R any](name string, fn func() R) Op {
	if fn == nil {
		return Op{Name: name}
	}

	resultIsError := opResultIsError[R]()

	return Op{Name: name, Function: func(this *This) (*Value, error) {
		return opResult(this, fn(), resultIsError)
	}}
}

func NewOp1[A, R any](name string, fn func(A) R) Op {
	if fn == nil {
		return Op{Name: name}
	}

	codecA := newOpArgCodec[A]()
	resultIsError := opResultIsError[R]()

	return Op{Name: name, Function: func(this *This) (*Value, error) {
		a, err := codecA.decode[A](this.Args(), 0)
		if err != nil {
			return nil, err
		}

		return opResult(this, fn(a), resultIsError)
	}}
}

func NewOp2[A, B, R any](name string, fn func(A, B) R) Op {
	if fn == nil {
		return Op{Name: name}
	}

	codecA := newOpArgCodec[A]()
	codecB := newOpArgCodec[B]()
	resultIsError := opResultIsError[R]()

	return Op{Name: name, Function: func(this *This) (*Value, error) {
		args := this.Args()

		a, err := codecA.decode[A](args, 0)
		if err != nil {
			return nil, err
		}

		b, err := codecB.decode[B](args, 1)
		if err != nil {
			return nil, err
		}

		return opResult(this, fn(a, b), resultIsError)
	}}
}

func NewOp3[A, B, C, R any](name string, fn func(A, B, C) R) Op {
	if fn == nil {
		return Op{Name: name}
	}

	codecA := newOpArgCodec[A]()
	codecB := newOpArgCodec[B]()
	codecC := newOpArgCodec[C]()
	resultIsError := opResultIsError[R]()

	return Op{Name: name, Function: func(this *This) (*Value, error) {
		args := this.Args()

		a, err := codecA.decode[A](args, 0)
		if err != nil {
			return nil, err
		}

		b, err := codecB.decode[B](args, 1)
		if err != nil {
			return nil, err
		}

		c, err := codecC.decode[C](args, 2)
		if err != nil {
			return nil, err
		}

		return opResult(this, fn(a, b, c), resultIsError)
	}}
}

func NewOp0E[R any](name string, fn func() (R, error)) Op {
	if fn == nil {
		return Op{Name: name}
	}

	return Op{Name: name, Function: func(this *This) (*Value, error) {
		result, err := fn()
		if optionalError(err) != nil {
			return nil, err
		}

		return ToJsValue(this.Context(), any(result))
	}}
}

func NewOp1E[A, R any](name string, fn func(A) (R, error)) Op {
	if fn == nil {
		return Op{Name: name}
	}

	codecA := newOpArgCodec[A]()

	return Op{Name: name, Function: func(this *This) (*Value, error) {
		a, err := codecA.decode[A](this.Args(), 0)
		if err != nil {
			return nil, err
		}

		result, err := fn(a)
		if optionalError(err) != nil {
			return nil, err
		}

		return ToJsValue(this.Context(), any(result))
	}}
}

func NewOp2E[A, B, R any](name string, fn func(A, B) (R, error)) Op {
	if fn == nil {
		return Op{Name: name}
	}

	codecA := newOpArgCodec[A]()
	codecB := newOpArgCodec[B]()

	return Op{Name: name, Function: func(this *This) (*Value, error) {
		args := this.Args()

		a, err := codecA.decode[A](args, 0)
		if err != nil {
			return nil, err
		}

		b, err := codecB.decode[B](args, 1)
		if err != nil {
			return nil, err
		}

		result, err := fn(a, b)
		if optionalError(err) != nil {
			return nil, err
		}

		return ToJsValue(this.Context(), any(result))
	}}
}

func NewOp3E[A, B, C, R any](name string, fn func(A, B, C) (R, error)) Op {
	if fn == nil {
		return Op{Name: name}
	}

	codecA := newOpArgCodec[A]()
	codecB := newOpArgCodec[B]()
	codecC := newOpArgCodec[C]()

	return Op{Name: name, Function: func(this *This) (*Value, error) {
		args := this.Args()

		a, err := codecA.decode[A](args, 0)
		if err != nil {
			return nil, err
		}

		b, err := codecB.decode[B](args, 1)
		if err != nil {
			return nil, err
		}

		c, err := codecC.decode[C](args, 2)
		if err != nil {
			return nil, err
		}

		result, err := fn(a, b, c)
		if optionalError(err) != nil {
			return nil, err
		}

		return ToJsValue(this.Context(), any(result))
	}}
}
