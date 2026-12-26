# Security self-assessment

Written by the project. It is not an independent audit.

## Metadata

| | |
|---|---|
| Software | https://github.com/vedadiyan/vrpc |
| Language | Go |
| Security provider | No. vRPC is a library for calling functions remotely |
| Dependencies | `go.mod`. An SBOM is attached to each release |

## Overview

vRPC receives requests through Vapor, decodes them, and calls functions of the application. It runs inside the process of the application, with the same permissions.

### Actors

- **Clients** send requests and are not trusted.
- **The application** provides services and configuration and is trusted.

### Goals

- Only functions that were registered with a handler can be called.
- Input that cannot be decoded does not reach a service.
- Internal errors are not shown to clients.

### Non-goals

- Authentication and authorization. Applications add them as Vapor middleware.
- Validation of values. Services do this themselves.

## Security functions

- Clients cannot choose the type that a body is decoded to.
- The types of the API can differ from those of the service, so internal fields are not exposed.
- Decoders that panic because of invalid input are answered with status 400.
- TLS, timeouts and panic recovery are provided by Vapor.

## Known risks

- Bodies are read into memory. HTTP has no size limit unless `WithMaxBodyBytes` is used.
- The messages of errors that are mapped with `WithErrorCode` are sent to the client.
- Errors in a body are described to the client, which can include the names of fields.
- The decoders for protobuf and TOON are not widely used and have not been audited.

## Development practices

Pull requests are tested with the race detector, vetted, and scanned with `govulncheck` and CodeQL. Dependabot proposes updates. CI actions are pinned to commits. Releases have a signed provenance attestation.

## Security issues

See [SECURITY.md](../SECURITY.md).
