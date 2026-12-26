# Security self-assessment

Written by the project. It is not an independent audit.

## Metadata

| | |
|---|---|
| Software | https://github.com/vedadiyan/vedio |
| Language | Go |
| Security provider | No. Vedio is a library for creating and sharing objects |
| Dependencies | `go.mod`. An SBOM is attached to each release |

## Overview

Vedio creates the objects of an application and passes them to each other. It runs inside the process of the application, with the same permissions, and handles no input from outside.

### Actors

- **The application** registers and resolves types and is trusted.

### Goals

- A type is only resolved under the type and name it was registered for.
- A name cannot be registered twice for a type, unless `AllowDuplicateRegistration` is set.

### Non-goals

- Isolation between parts of an application. Every package can use the container.

## Security functions

- The container can be used from several goroutines.
- The type of an instance is checked before it is returned.

## Known risks

- `AllowReadWithNoLock` causes data races if types are registered at the same time.
- `AllowDuplicateRegistration` lets any package replace a registered type.
- Panics in an `Init` method or a generator are not recovered.

## Development practices

Pull requests are tested with the race detector, vetted, and scanned with `govulncheck` and CodeQL. Dependabot proposes updates. CI actions are pinned to commits. Releases have a signed provenance attestation.

## Security issues

See [SECURITY.md](../SECURITY.md).
