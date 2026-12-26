package vrpc

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/toon-format/toon-go"
	"github.com/vedadiyan/protolizer"
	"github.com/vedadiyan/protolizer/codecs"
)

const (
	// ErrIncompatibleCodec is returned when a type does not support protobuf.
	ErrIncompatibleCodec Error = "incompatible protobuffer codec detected"
	// ErrContentTypeUnspecified is returned when a content type is empty.
	ErrContentTypeUnspecified Error = "content type unspecified"
	// ErrContentTypeUnsupported is returned when there is no codec for a content
	// type.
	ErrContentTypeUnsupported Error = "content type unsupported"
	// ErrNotAcceptable is returned when there is no codec for any accepted content
	// type.
	ErrNotAcceptable Error = "none of the accepted content types is supported"
)

const (
	// MimeTypeApplicationJson is the content type of JSON.
	MimeTypeApplicationJson = "application/json"
	// MimeTypeApplicationProtobuf is the content type of protobuf messages.
	MimeTypeApplicationProtobuf = "application/protobuf"
	// MimeTypeTextToon is the content type of TOON.
	MimeTypeTextToon = "text/toon"
)

// aliases maps other names of the supported content types to the constants above.
var aliases = map[string]string{
	"application/x-protobuf":          MimeTypeApplicationProtobuf,
	"application/vnd.google.protobuf": MimeTypeApplicationProtobuf,
	"application/grpc":                MimeTypeApplicationProtobuf,
	"application/grpc+proto":          MimeTypeApplicationProtobuf,
	"text/json":                       MimeTypeApplicationJson,
}

// Decode decodes in to v, which must be a pointer. Protobuf also requires a type
// generated for protolizer.
func Decode(contentType string, in []byte, v any) error {
	switch toCodec(contentType) {
	case MimeTypeApplicationJson:
		{
			return json.Unmarshal(in, v)
		}
	case MimeTypeApplicationProtobuf:
		{
			r, ok := v.(codecs.Reflected)
			if !ok {
				return ErrIncompatibleCodec
			}
			return protolizer.StaticCodec().Unmarshal(in, r)
		}
	case MimeTypeTextToon:
		{
			return toon.Unmarshal(in, v)
		}
	case "":
		{
			return ErrContentTypeUnspecified
		}
	default:
		{
			return ErrContentTypeUnsupported
		}
	}
}

// Encode encodes in. Protobuf requires a type generated for protolizer.
func Encode(contentType string, in any) ([]byte, error) {
	switch toCodec(contentType) {
	case MimeTypeApplicationJson:
		{
			return json.Marshal(in)
		}
	case MimeTypeApplicationProtobuf:
		{
			r, ok := in.(codecs.Reflected)
			if !ok {
				return nil, ErrIncompatibleCodec
			}
			return protolizer.StaticCodec().Marshal(r)
		}
	case MimeTypeTextToon:
		{
			return toon.Marshal(in)
		}
	case "":
		{
			return nil, ErrContentTypeUnspecified
		}
	default:
		{
			return nil, ErrContentTypeUnsupported
		}
	}
}

// Negotiate returns the content type for a response.
//
// It returns the supported type that accept, the value of an Accept header,
// prefers. If accept is empty or allows any type, it returns the type of the
// request, or JSON if that is empty too.
func Negotiate(accept string, contentType string) (string, error) {
	fallback := GetMimeType(contentType)
	if !isSupported(fallback) {
		fallback = MimeTypeApplicationJson
	}
	if strings.TrimSpace(accept) == "" {
		return fallback, nil
	}

	out, best := "", 0.0
	for value := range strings.SplitSeq(accept, ",") {
		mimeType, params, err := mime.ParseMediaType(value)
		if err != nil {
			continue
		}
		quality := 1.0
		if q, ok := params["q"]; ok {
			if quality, err = strconv.ParseFloat(q, 64); err != nil {
				continue
			}
		}
		if quality <= best {
			continue
		}
		if match := matchAccept(mimeType, fallback); match != "" {
			out, best = match, quality
		}
	}
	if out == "" {
		return "", ErrNotAcceptable
	}
	return out, nil
}

// GetMimeType returns the content type in value in lowercase, without
// parameters.
func GetMimeType(value string) string {
	return strings.ToLower(strings.TrimSpace(strings.SplitN(value, ";", 2)[0]))
}

// matchAccept returns the supported type for one entry of an Accept header, or an
// empty string. A wildcard selects fallback if it matches.
func matchAccept(mimeType string, fallback string) string {
	prefix, ok := strings.CutSuffix(mimeType, "*")
	if !ok {
		if isSupported(mimeType) {
			return mimeType
		}
		return ""
	}
	if prefix == "*/" {
		return fallback
	}
	for _, candidate := range []string{fallback, MimeTypeApplicationJson, MimeTypeTextToon} {
		if strings.HasPrefix(candidate, prefix) {
			return candidate
		}
	}
	return ""
}

// isSupported returns whether there is a codec for contentType.
func isSupported(contentType string) bool {
	switch toCodec(contentType) {
	case MimeTypeApplicationJson, MimeTypeApplicationProtobuf, MimeTypeTextToon:
		{
			return true
		}
	default:
		{
			return false
		}
	}
}

// toCodec returns the content type that selects the codec for contentType.
func toCodec(contentType string) string {
	mimeType := GetMimeType(contentType)
	if alias, ok := aliases[mimeType]; ok {
		return alias
	}
	if strings.HasPrefix(mimeType, "application/") && strings.HasSuffix(mimeType, "+json") {
		return MimeTypeApplicationJson
	}
	return mimeType
}

// decodeRequest decodes a request body to v. Its errors have a status for the
// client. Decoders that panic because of the input are treated as if they had
// returned an error.
func decodeRequest(contentType string, in []byte, v any) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &statusError{status: http.StatusBadRequest, err: fmt.Errorf("cannot decode request")}
		}
	}()

	if GetMimeType(contentType) == "" {
		contentType = MimeTypeApplicationJson
	}
	if err := Decode(contentType, in, v); err != nil {
		if err == ErrContentTypeUnsupported || err == ErrIncompatibleCodec {
			return &statusError{status: http.StatusUnsupportedMediaType, err: err}
		}
		return &statusError{status: http.StatusBadRequest, err: fmt.Errorf("cannot decode request: %w", err)}
	}
	return nil
}
