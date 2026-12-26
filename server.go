// Package vrpc exposes functions as remote procedures on the transports of
// Vapor.
//
// A service is a function that is registered under a name in the vedio
// container. RegisterHandler connects it to a pattern, and Bind adds all
// registered handlers to a server. Requests and responses are encoded as JSON,
// protobuf or TOON, depending on the headers of the request, and are mapped to
// the types of the service with automapper.
package vrpc

import (
	"errors"
	"fmt"

	"github.com/vedadiyan/vapor"
)

// Bind adds all registered handlers to server. It continues after a handler that
// the server does not accept, and returns the errors of all of them.
func Bind(server vapor.Server) error {
	errs := make([]error, 0)
	handlers.Range(func(key, value any) bool {
		fn, ok := value.(RegisterFunc)
		if !ok {
			return true
		}
		if err := server.HandleFunc(fn()); err != nil {
			errs = append(errs, fmt.Errorf("cannot bind service %q: %w", key, err))
		}
		return true
	})
	return errors.Join(errs...)
}

// InitServer is Bind for programs that cannot continue without all handlers. It
// panics if a handler is not accepted.
func InitServer(server vapor.Server) {
	if err := Bind(server); err != nil {
		panic(err)
	}
}
