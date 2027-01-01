# vRPC

vRPC exposes Go functions as remote procedures over HTTP, NATS, gRPC and WebSockets.

You register a function in the [vedio](https://github.com/vedadiyan/vedio) container and connect it to a pattern. vRPC decodes the request, maps it to the types of the function with [automapper](https://github.com/vedadiyan/automapper), and encodes the result. [Vapor](https://github.com/vedadiyan/vapor) provides the transports.

## Installation

    go get github.com/vedadiyan/vrpc

## Example

    type GetUserRequest struct {
        ID int `json:"id"`
    }

    type User struct {
        ID   int    `json:"id"`
        Name string `json:"name"`
    }

    type GetUser = func(context.Context, GetUserRequest) (*User, error)

    func main() {
        err := vedio.RegisterAnnonymous[GetUser](
            vedio.WithName("get-user"),
            vedio.WithGenerator(func() (GetUser, error) { return getUser, nil }),
        )
        if err != nil {
            log.Fatal(err)
        }

        err = vrpc.RegisterHandler[GetUserRequest, User](
            "get-user",
            "POST /users/get",
            vrpc.WithErrorCode("not_found", 404),
        )
        if err != nil {
            log.Fatal(err)
        }

        server := http.New()
        if err := vrpc.Bind(server); err != nil {
            log.Fatal(err)
        }

        app := vapor.NewApp()
        app.Add(server, ":8080")
        if err := app.Run(context.Background()); err != nil {
            log.Fatal(err)
        }
    }

    func getUser(ctx context.Context, in GetUserRequest) (*User, error) {
        if in.ID != 42 {
            return nil, vrpc.NewError("not_found", "no such user")
        }
        return &User{ID: in.ID, Name: "Ann"}, nil
    }

`http` is the package `github.com/vedadiyan/vapor/http`. Bind the same handlers to `nats.New()`, `grpc.New()` or `websocket.New()` to serve them over another protocol.

## Services

A service is a function with one input, and an output followed by an error. A `context.Context` can come first:

    func(In) (Out, error)
    func(context.Context, In) (Out, error)

`In` and `Out` can be pointers. The context carries the deadline, the trace and the values set by Vapor middleware.

The types given to `RegisterHandler` describe the request and the response. They can differ from the types of the service, which keeps internal fields out of the API. automapper copies the fields with the same name. `RegisterHandler` returns an error if the types cannot be mapped or the function has another form.

A service that returns a nil pointer and no error is answered with status 204.

### Several handlers for one service

`WithMethod` gives each handler of a service its own name:

    vrpc.RegisterHandler[In, Out]("users", "POST /users/get", vrpc.WithMethod("get"))
    vrpc.RegisterHandler[In, Out]("users", "POST /users/admin/get", vrpc.WithMethod("admin"))

The method in the pattern decides which requests are accepted.

## Path and query string

The body is the whole request. vRPC does not copy parameters of the pattern or values of the query string to it. They are in the request of Vapor, where whoever creates the server can read them with `Params` and `QueryString`.

If a service needs such a value, pass it on in the context with middleware:

    func WithUser(next vapor.Handler) vapor.Handler {
        return func(r vapor.Request) vapor.Response {
            ctx := context.WithValue(r.Context(), userKey{}, r.Params()["id"])
            return next(vapor.WithRequestContext(r, ctx))
        }
    }

    server := vapor.Use(http.New(), WithUser)

## Content types

| Content type | Format |
|---|---|
| `application/json`, `text/json`, `application/*+json` | JSON |
| `application/protobuf`, `application/x-protobuf`, `application/vnd.google.protobuf`, `application/grpc` | Protobuf, for types generated for [protolizer](https://github.com/vedadiyan/protolizer) |
| `text/toon` | [TOON](https://github.com/toon-format/toon-go) |

`Content-Type` selects the format of the request. JSON is used if it is missing. `Accept` selects the format of the response, including wildcards and quality values. If it is missing, the response has the format of the request.

## Errors

| Cause | Status |
|---|---|
| The error has a pattern set with `WithErrorCode` | The given status, with the message of the error |
| The body is invalid | 400 |
| `Accept` allows no supported format | 406 |
| The body is larger than the server allows | 413 |
| The content type is not supported | 415 |
| The deadline was exceeded | 504 |
| Any other error | 500, with the message "internal error" |

Create an error with a pattern with `NewError`, or implement `ErrorPattern`. Unexpected errors are logged with `log/slog` and not sent to the client, because they can contain internal details.

## Limitations

- Streaming is not supported. `WithClientStreaming` and `WithServerStreaming` make `RegisterHandler` return an error.
- Services are registered in the global container of vedio, and handlers in a global registry.
- A gRPC server needs patterns with at least two segments, as in `/service/method`.

## Documentation

- [Running on Kubernetes](docs/kubernetes.md)
- [Architecture](docs/architecture.md)
- [Changelog](CHANGELOG.md) and [roadmap](ROADMAP.md)
- [Contributing](CONTRIBUTING.md), [Code of Conduct](CODE_OF_CONDUCT.md), [governance](GOVERNANCE.md), [maintainers](MAINTAINERS.md) and [adopters](ADOPTERS.md)
- [Security](SECURITY.md) and [releases](RELEASE.md)

## License

vRPC is licensed under the Apache License 2.0. See [LICENSE](LICENSE).
