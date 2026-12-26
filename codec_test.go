package vrpc

import (
	"errors"
	"strings"
	"testing"

	"github.com/vedadiyan/protolizer/benchmarks/staticcodec"
)

func TestCodecs(t *testing.T) {
	in := &staticcodec.SimplePerson{Name: "ann", Age: 42, Id: 7}
	for _, contentType := range []string{
		"application/json",
		"Application/JSON; charset=utf-8",
		"application/problem+json",
		"application/protobuf",
		"application/vnd.google.protobuf",
		"text/toon",
	} {
		data, err := Encode(contentType, in)
		if err != nil {
			t.Fatalf("%s: %v", contentType, err)
		}
		out := &staticcodec.SimplePerson{}
		if err := Decode(contentType, data, out); err != nil {
			t.Fatalf("%s: %v", contentType, err)
		}
		if *out != *in {
			t.Errorf("%s: out = %+v, want %+v", contentType, out, in)
		}
	}
}

func TestCodecErrors(t *testing.T) {
	for contentType, want := range map[string]error{
		"":                     ErrContentTypeUnspecified,
		"application/xml":      ErrContentTypeUnsupported,
		"application/protobuf": ErrIncompatibleCodec,
	} {
		value := 1
		if _, err := Encode(contentType, value); !errors.Is(err, want) {
			t.Errorf("Encode(%q) = %v, want %v", contentType, err, want)
		}
		if err := Decode(contentType, nil, &value); !errors.Is(err, want) {
			t.Errorf("Decode(%q) = %v, want %v", contentType, err, want)
		}
	}
	if !strings.Contains(ErrContentTypeUnsupported.Error(), "unsupported") {
		t.Error("unexpected message")
	}
}

func TestNegotiate(t *testing.T) {
	tests := []struct {
		accept      string
		contentType string
		want        string
	}{
		{"", "", "application/json"},
		{"", "text/toon", "text/toon"},
		{"", "image/png", "application/json"},
		{"*/*", "application/x-protobuf", "application/x-protobuf"},
		{"application/json", "text/toon", "application/json"},
		{"text/html, application/xhtml+xml, application/xml;q=0.9, */*;q=0.8", "", "application/json"},
		{"application/json;q=0.5, text/toon", "", "text/toon"},
		{"application/json;q=0, text/toon;q=0.1", "", "text/toon"},
		{"application/*", "text/toon", "application/json"},
		{"application/*", "application/protobuf", "application/protobuf"},
		{"text/*", "", "text/toon"},
		{"application/json;q=x, text/toon", "", "text/toon"},
		{";;, application/json", "", "application/json"},
		{"image/*", "", ""},
		{"image/png", "", ""},
		{"application/json;q=0", "", ""},
	}
	for _, tt := range tests {
		got, err := Negotiate(tt.accept, tt.contentType)
		if got != tt.want || (tt.want == "") != errors.Is(err, ErrNotAcceptable) {
			t.Errorf("Negotiate(%q, %q) = %q, %v, want %q", tt.accept, tt.contentType, got, err, tt.want)
		}
	}
}
