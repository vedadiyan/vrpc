# Architecture

vRPC connects four libraries and adds as little as possible itself:

| Library | Responsibility |
|---|---|
| [vedio](https://github.com/vedadiyan/vedio) | Holds services and handlers |
| [automapper](https://github.com/vedadiyan/automapper) | Maps between the types of the API and the types of the service |
| [protolizer](https://github.com/vedadiyan/protolizer) and [toon-go](https://github.com/toon-format/toon-go) | Encode protobuf and TOON |
| [Vapor](https://github.com/vedadiyan/vapor) | Transports, routing, middleware and the lifecycle of servers |

## Files

| File | Content |
|---|---|
| `handler.go` | Registration and the steps of a request |
| `proxy.go` | Calls a service with reflection |
| `codec.go` | Formats and content negotiation |
| `error.go` | Errors and their statuses |
| `server.go` | Adds the handlers to a server |

## Registration

`RegisterHandler` resolves the service, checks the form of the function, and creates the automapper codecs. Mistakes are found here rather than during a request. The handler is stored in vedio under the full service name, so it can be replaced there.

`Bind` adds every handler to a server. Several servers can share the same handlers.

## Request flow

1. The format of the response is negotiated.
2. The body is read and decoded to the request type.
3. automapper maps it to the input of the service, and the service is called.
4. The output is mapped to the response type and encoded.

An error at any step is converted by `ToError`. Panics in a service are recovered by Vapor and answered with status 500.

## Decisions

- vRPC only handles the body. The path and the query string belong to the request of Vapor.
- Services are plain functions without vRPC types, so they can be tested and used without it.
- Unexpected errors are hidden from clients. Only errors that are mapped on purpose are shown.
- Streaming options are rejected instead of ignored, because Vapor does not support streaming.
