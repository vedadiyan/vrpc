package vrpc

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/vedadiyan/vedio"
)

type recursive struct {
	Next *recursive
}

type otherRecursive struct {
	Next *otherRecursive
}

func TestCreateProxyRejectsInvalidServices(t *testing.T) {
	registerService(t, "invalid-kind", 1)
	registerService(t, "invalid-inputs", func() (int, error) { return 0, nil })
	registerService(t, "invalid-two-inputs", func(int, int) (int, error) { return 0, nil })
	registerService(t, "invalid-variadic", func(...int) (int, error) { return 0, nil })
	registerService(t, "invalid-outputs", func(int) error { return nil })
	registerService(t, "invalid-error", func(int) (int, int) { return 0, 0 })
	registerService[func(int) (int, error)](t, "invalid-nil", nil)
	registerService(t, "invalid-input-type", func(chan int) (int, error) { return 0, nil })
	registerService(t, "invalid-output-type", func(int) (chan int, error) { return nil, nil })
	registerService(t, "invalid-recursive", func(recursive) (int, error) { return 0, nil })

	tests := []struct {
		name  string
		input reflect.Type
		want  string
	}{
		{"unknown", reflect.TypeFor[int](), "cannot resolve"},
		{"invalid-kind", reflect.TypeFor[int](), "expected function"},
		{"invalid-inputs", reflect.TypeFor[int](), "expected exactly 1 input"},
		{"invalid-two-inputs", reflect.TypeFor[int](), "expected exactly 1 input"},
		{"invalid-variadic", reflect.TypeFor[int](), "fixed number"},
		{"invalid-outputs", reflect.TypeFor[int](), "expected exactly 2 output"},
		{"invalid-error", reflect.TypeFor[int](), "to be error"},
		{"invalid-nil", reflect.TypeFor[int](), "function is nil"},
		{"invalid-input-type", reflect.TypeFor[int](), "input: cannot map"},
		{"invalid-output-type", reflect.TypeFor[int](), "output: cannot map"},
		{"invalid-recursive", reflect.TypeFor[otherRecursive](), "recursive"},
	}
	for _, tt := range tests {
		if _, err := CreateProxy(tt.name, tt.input, reflect.TypeFor[int]()); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error = %v, want %q", tt.name, err, tt.want)
		}
	}
	if _, err := CreateProxy("unknown", nil, nil); !errors.Is(err, vedio.ErrTypeNotFound) {
		t.Errorf("error = %v", err)
	}
}

func TestProxy(t *testing.T) {
	registerService(t, "proxy", func(in **recursive) (*recursive, error) { return *in, nil })
	px, err := CreateProxy("proxy", reflect.TypeFor[recursive](), reflect.TypeFor[*recursive]())
	if err != nil {
		t.Fatal(err)
	}

	in := &recursive{Next: &recursive{}}
	for _, value := range []any{*in, in, &in} {
		out, err := px(context.Background(), value)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := out.(*recursive); !ok || got.Next == nil {
			t.Fatalf("out = %#v", out)
		}
	}
	for _, value := range []any{nil, (*recursive)(nil)} {
		if _, err := px(context.Background(), value); !errors.Is(err, ErrNilInput) {
			t.Fatalf("error = %v", err)
		}
	}
}
