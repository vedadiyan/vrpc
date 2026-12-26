package vrpc

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"github.com/vedadiyan/vapor"
	"github.com/vedadiyan/vedio"
)

type (
	// handlerOptions holds the values set by HandlerOption.
	handlerOptions struct {
		method          string
		errCodes        map[string]int
		successCode     int
		clientStreaming bool
		serverStreaming bool
	}

	// HandlerOption configures a handler.
	HandlerOption func(*handlerOptions)

	// RegisterFunc returns a handler and its pattern.
	RegisterFunc func() (vapor.Pattern, func(vapor.Request) vapor.Response)

	// HandlerFunc is the type under which handlers are registered in the vedio
	// container.
	HandlerFunc = func(vapor.Request) vapor.Response
)

var (
	// handlers maps full service names to their RegisterFunc.
	handlers sync.Map
)

const (
	// HeaderContentType is the header with the content type of a body.
	HeaderContentType = "Content-Type"
	// HeaderAccept is the header with the content types a client accepts.
	HeaderAccept = "Accept"

	// MimeTypeTextPlain is the content type of error messages.
	MimeTypeTextPlain = "text/plain"

	// ErrStreamingUnsupported is returned for handlers that require streaming, which
	// Vapor does not support.
	ErrStreamingUnsupported Error = "streaming is not supported"
)

// WithMethod distinguishes several handlers of the same service. It becomes part
// of the full service name, but does not change the pattern: use a pattern such as
// "GET /users/:id" to accept only one method.
func WithMethod(method string) HandlerOption {
	return func(ho *handlerOptions) {
		ho.method = method
	}
}

// WithSuccessCode sets the status of successful responses. The default is 200.
func WithSuccessCode(successCode int) HandlerOption {
	return func(ho *handlerOptions) {
		ho.successCode = successCode
	}
}

// WithErrorCode sets the status for errors whose Pattern method returns pattern.
// The message of such an error is sent to the client.
func WithErrorCode(pattern string, code int) HandlerOption {
	return func(ho *handlerOptions) {
		if ho.errCodes == nil {
			ho.errCodes = make(map[string]int)
		}
		ho.errCodes[pattern] = code
	}
}

// WithClientStreaming marks a handler that receives a stream. It is not supported
// yet, and makes RegisterHandler return ErrStreamingUnsupported.
func WithClientStreaming() HandlerOption {
	return func(ho *handlerOptions) {
		ho.clientStreaming = true
	}
}

// WithServerStreaming marks a handler that sends a stream. It is not supported
// yet, and makes RegisterHandler return ErrStreamingUnsupported.
func WithServerStreaming() HandlerOption {
	return func(ho *handlerOptions) {
		ho.serverStreaming = true
	}
}

// RegisterHandler registers a handler that calls the service with the given name
// for requests that match pattern. Bind adds it to a server.
//
// T is the type of the request body and R the type of the response body. The
// parameters of the pattern are copied to the fields of T with the same name. A
// service that returns a nil pointer is answered with status 204.
//
// The service must already be registered in the vedio container. RegisterHandler
// returns an error if it cannot be called with T, does not return R, or already
// has a handler with the same method.
func RegisterHandler[T any, R any](serviceName string, pattern vapor.Pattern, opts ...HandlerOption) error {
	handlerOptions := &handlerOptions{
		successCode: http.StatusOK,
	}
	for _, opt := range opts {
		opt(handlerOptions)
	}

	fullServiceName := GetFullServiceName(serviceName, handlerOptions.method)
	if handlerOptions.clientStreaming || handlerOptions.serverStreaming {
		return fmt.Errorf("service %q: %w", fullServiceName, ErrStreamingUnsupported)
	}

	px, err := CreateProxy(serviceName, reflect.TypeFor[T](), reflect.TypeFor[R]())
	if err != nil {
		return err
	}

	generator := createGenerator[T](fullServiceName, px, handlerOptions)

	if err := vedio.Register[HandlerFunc](
		vedio.WithName(fullServiceName), vedio.WithGenerator(generator)); err != nil {
		return fmt.Errorf("service %q: %w", fullServiceName, err)
	}

	handlers.Store(fullServiceName, RegisterFunc(func() (vapor.Pattern, func(r vapor.Request) vapor.Response) {
		return pattern, func(r vapor.Request) vapor.Response {
			fn, err := vedio.Resolve[HandlerFunc](vedio.WithName(fullServiceName))
			if err != nil {
				return fail(r, fullServiceName, handlerOptions, err)
			}
			return fn(r)
		}
	}))

	return nil
}

// createGenerator returns the generator that creates the handler of a service for
// the vedio container.
func createGenerator[T any](fullServiceName string, px Proxy, handlerOptions *handlerOptions) func() (HandlerFunc, error) {
	typ := reflect.TypeFor[T]()
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	return func() (HandlerFunc, error) {
		return func(r vapor.Request) vapor.Response {
			contentType := r.Headers().Get(HeaderContentType)
			accept, err := Negotiate(r.Headers().Get(HeaderAccept), contentType)
			if err != nil {
				return fail(r, fullServiceName, handlerOptions, &statusError{status: http.StatusNotAcceptable, err: err})
			}

			in, err := readContent(r)
			if err != nil {
				return fail(r, fullServiceName, handlerOptions, err)
			}
			req := reflect.New(typ)
			if len(in) > 0 {
				if err := decodeRequest(contentType, in, req.Interface()); err != nil {
					return fail(r, fullServiceName, handlerOptions, err)
				}
			}
			if err := setParams(r.Params(), req.Elem()); err != nil {
				return fail(r, fullServiceName, handlerOptions, err)
			}

			res, err := px(r.Context(), req.Interface())
			if err != nil {
				return fail(r, fullServiceName, handlerOptions, err)
			}
			if res == nil {
				return vapor.NewResponse(http.StatusNoContent)
			}
			out, err := Encode(accept, res)
			if err != nil {
				if err == ErrIncompatibleCodec {
					err = &statusError{status: http.StatusNotAcceptable, err: err}
				}
				return fail(r, fullServiceName, handlerOptions, err)
			}
			return vapor.NewResponse(
				handlerOptions.successCode,
				vapor.WithHeaders(vapor.KeyValue{HeaderContentType: {accept}}),
				vapor.WithContent(out),
			)
		}, nil
	}
}

// readContent reads the body of a request.
func readContent(r vapor.Request) ([]byte, error) {
	content := r.Content()
	defer content.Close()

	out, err := io.ReadAll(content)
	if err == nil {
		return out, nil
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return nil, &statusError{status: http.StatusRequestEntityTooLarge, err: errors.New("request is too large")}
	}
	return nil, &statusError{status: http.StatusBadRequest, err: errors.New("cannot read request")}
}

// fail converts err to a response, and logs it if the client only receives a
// general message.
func fail(r vapor.Request, fullServiceName string, handlerOptions *handlerOptions, err error) vapor.Response {
	out := ToError(handlerOptions.errCodes, err)
	if out.Status() >= http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "service failed", "service", fullServiceName, "id", r.ID(), "status", out.Status(), "error", err)
	}
	return out
}

// GetFullServiceName returns the name of a handler in lowercase, which consists of
// the service name and, if there is one, the method.
func GetFullServiceName(serviceName string, method string) string {
	serviceName = strings.ToLower(serviceName)
	method = strings.ToLower(method)
	if len(method) == 0 {
		return serviceName
	}
	return fmt.Sprintf("%s.%s", serviceName, method)
}
