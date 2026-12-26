# Changelog

## 1.1.0 - 2026-12-27

### Added

- More tests, examples, CI and project documents.

### Changed

- Resolving scoped instances is faster and allocates less.

### Fixed

- The README used options that do not exist.
- Several goroutines can create scoped instances in the same scope. Before, this was a data race, and some instances could stay in memory after the scope was closed.
- Types whose `Init` methods need each other lead to `ErrCircularDependency`. Before, resolving them never ended.

## 1.0.0 - 2026-12-27

### Added

- Documentation comments.

### Fixed

- Types registered with `WithGenerator` could not be resolved.
