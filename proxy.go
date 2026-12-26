package vrpc

import (
	"context"
	"fmt"
	"reflect"

	"github.com/vedadiyan/automapper"
	"github.com/vedadiyan/vedio"
)

type (
	// Proxy calls a service with a value of the input type, or a pointer to one. It
	// returns a pointer to a value of the output type, or nil if the service returned
	// a nil pointer.
	Proxy = func(ctx context.Context, in any) (any, error)
)

const (
	// ErrNilInput is returned by a Proxy that is called without a value.
	ErrNilInput Error = "nil input detected"
)

// CreateProxy returns a function that calls the service registered in the vedio
// container under name.
//
// The service must be a function with one input, optionally after a
// context.Context, and an output followed by an error. Its types can differ from
// inputType and outputType if automapper can map them. Otherwise CreateProxy
// returns an error.
func CreateProxy(name string, inputType reflect.Type, outputType reflect.Type) (Proxy, error) {
	service, err := vedio.ResolveAnnonymous(vedio.WithName(name))
	if err != nil {
		return nil, fmt.Errorf("cannot resolve service %q: %w", name, err)
	}
	typ := reflect.TypeOf(service)
	withContext, err := checkService(typ)
	if err != nil {
		return nil, fmt.Errorf("service %q: %w", name, err)
	}
	val := reflect.ValueOf(service)
	if val.IsNil() {
		return nil, fmt.Errorf("service %q: function is nil", name)
	}

	inTarget := automapper.TypeFrom(typ.In(typ.NumIn() - 1))
	outTarget := automapper.TypeFrom(outputType).ConcreteType()

	inCodec, err := createCodec(automapper.TypeFrom(inputType), inTarget)
	if err != nil {
		return nil, fmt.Errorf("service %q: input: %w", name, err)
	}
	outCodec, err := createCodec(automapper.TypeFrom(typ.Out(0)), outTarget)
	if err != nil {
		return nil, fmt.Errorf("service %q: output: %w", name, err)
	}

	return func(ctx context.Context, in any) (any, error) {
		inSource := automapper.ValueOf(in).ConcreteValue()
		if !inSource.IsValid() {
			return nil, ErrNilInput
		}
		inValue := automapper.New(inTarget.ConcreteType()).ConcreteValue()
		if err := inCodec(inSource, inValue); err != nil {
			return nil, err
		}

		args := make([]reflect.Value, 0, 2)
		if withContext {
			args = append(args, reflect.ValueOf(ctx))
		}
		args = append(args, inValue.Reference(inTarget.PointerCount()).Value)

		out := val.Call(args)
		if !out[1].IsNil() {
			return nil, out[1].Interface().(error)
		}
		outSource := automapper.ValueFrom(out[0]).ConcreteValue()
		if !outSource.IsValid() {
			return nil, nil
		}
		outValue := automapper.New(outTarget)
		if err := outCodec(outSource, outValue.ConcreteValue()); err != nil {
			return nil, err
		}
		return outValue.Interface(), nil
	}, nil
}

// checkService returns an error if typ is not the type of a service. Otherwise
// it returns whether the service takes a context.
func checkService(typ reflect.Type) (bool, error) {
	if typ == nil || typ.Kind() != reflect.Func {
		return false, fmt.Errorf("expected function but got %v", typ)
	}
	if typ.IsVariadic() {
		return false, fmt.Errorf("expected a fixed number of input args but got %v", typ)
	}
	withContext := typ.NumIn() == 2 && typ.In(0) == reflect.TypeFor[context.Context]()
	if typ.NumIn() != 1 && !withContext {
		return false, fmt.Errorf("expected exactly 1 input arg, optionally after a context, but got %v", typ)
	}
	if typ.NumOut() != 2 {
		return false, fmt.Errorf("expected exactly 2 output args but got %d", typ.NumOut())
	}
	if typ.Out(1) != reflect.TypeFor[error]() {
		return false, fmt.Errorf("expected the last output arg to be error but got %v", typ.Out(1))
	}
	return withContext, nil
}

// createCodec returns the automapper codec between the concrete types of source
// and target, or an error if there is none.
func createCodec(source automapper.RType, target automapper.RType) (automapper.Codec, error) {
	source, target = source.ConcreteType(), target.ConcreteType()
	if source.Type != target.Type && (source.DetectCycleLoop() || target.DetectCycleLoop()) {
		return nil, fmt.Errorf("cannot map recursive type %v to %v", source.Type, target.Type)
	}
	codec := automapper.CreateCodec(source, target)
	if codec == nil {
		return nil, fmt.Errorf("cannot map %v to %v", source.Type, target.Type)
	}
	return codec, nil
}
