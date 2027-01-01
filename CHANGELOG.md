# Changelog

## Unreleased

### Removed

- **Breaking:** parameters of a pattern are no longer copied to the request. The body is the whole request. Read them from the request of Vapor.

## 1.0.0 - 2026-12-27

### Added

- Services can take a `context.Context`.
- `WithErrorCode` and `NewError`, which map errors to statuses.
- `Bind`, which returns errors instead of panicking.
- Parameters of a pattern are copied to the request.
- Content negotiation with `Accept`, and more names for JSON and protobuf, including `application/grpc`.
- Documentation, tests, CI and project documents.

### Changed

- `CreateProxy` returns a function that takes a context.
- Unexpected errors are logged, and clients receive the message "internal error".
- Requests without a content type are decoded as JSON.
- Invalid requests are answered with status 400, 406, 413 or 415 instead of 500.
- Streaming options are rejected, because they had no effect.

### Fixed

- Several handlers for one service were registered, but only the first was served.
- Types that cannot be mapped, and services with pointer inputs, caused panics during requests.
- A service that returned a nil pointer caused a panic.
- Responses had no content type.
