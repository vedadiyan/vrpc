package vrpc

import (
	"context"
	"errors"
	"net/http"

	"github.com/vedadiyan/vapor"
)

type (
	// Error is a constant error of this package.
	Error string

	// ErrorPattern is implemented by errors that can be mapped to a status with
	// WithErrorCode.
	ErrorPattern interface {
		// Pattern returns the name that identifies the kind of error.
		Pattern() string
	}

	// patternError is the error returned by NewError.
	patternError struct {
		pattern string
		message string
	}

	// statusError is an error that already knows its status.
	statusError struct {
		status int
		err    error
	}
)

// internalErrorMessage is sent to clients instead of unexpected errors.
const internalErrorMessage = "internal error"

// Error returns the message.
func (e Error) Error() string {
	return string(e)
}

// NewError returns an error with a pattern, which WithErrorCode maps to a
// status. The message is sent to the client.
func NewError(pattern string, message string) error {
	return &patternError{pattern: pattern, message: message}
}

// Error returns the message.
func (e *patternError) Error() string {
	return e.message
}

// Pattern returns the name that identifies the kind of error.
func (e *patternError) Pattern() string {
	return e.pattern
}

// Error returns the message of the wrapped error.
func (e *statusError) Error() string {
	return e.err.Error()
}

// Unwrap returns the wrapped error.
func (e *statusError) Unwrap() error {
	return e.err
}

// ToError converts err to a response with a plain text message.
//
// An ErrorPattern found in errCodes is answered with its status and its own
// message. Errors in the request are answered with a status between 400 and 499,
// and an exceeded deadline with 504. Every other error is answered with status
// 500 and a general message, because its text can contain internal details.
func ToError(errCodes map[string]int, err error) vapor.Response {
	status, message := http.StatusInternalServerError, internalErrorMessage

	var errPattern ErrorPattern
	if errors.As(err, &errPattern) {
		if value, ok := errCodes[errPattern.Pattern()]; ok {
			status, message = value, errPattern.Pattern()
			if e, ok := errPattern.(error); ok {
				message = e.Error()
			}
			return newTextResponse(status, message)
		}
	}

	if e, ok := errors.AsType[*statusError](err); ok {
		return newTextResponse(e.status, e.Error())
	}
	if errors.Is(err, context.DeadlineExceeded) {
		status, message = http.StatusGatewayTimeout, "deadline exceeded"
	}
	return newTextResponse(status, message)
}

// newTextResponse returns a response with a plain text message.
func newTextResponse(status int, message string) vapor.Response {
	return vapor.NewResponse(
		status,
		vapor.WithHeaders(vapor.KeyValue{HeaderContentType: {MimeTypeTextPlain}}),
		vapor.WithContent([]byte(message)),
	)
}
