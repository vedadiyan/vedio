# Architecture

Vedio keeps one container for the whole program. It maps a type and a name to a resolver, which is a function that returns an instance.

| File | Content |
|---|---|
| `vedio.go` | The container, options, life cycles and scopes |

## Registration

`RegisterFor` checks that the implementation fits the interface and has an `Init` method or a generator. It then creates the resolver for the life cycle:

- `SINGLETON` creates the instance on the first use and keeps it, or the error.
- `TRANSIENT` creates an instance each time.
- `SCOPED` keeps one instance for each scope, until the scope is closed.

## Resolution

`Resolve` looks up the resolver and calls it. For an `Init` method, each parameter is resolved from the container first, by its type and the default name. A parameter of type `Named[T, N]` is resolved with the name of the type `N`.

Before the first instance is created, the parameters of all `Init` methods that it leads to are checked. If they lead back to the type, `ErrCircularDependency` is returned.

Services registered with `RegisterAnnonymous` are only identified by their name.

## Concurrency

The container is protected by a lock. It can be used from several goroutines, and so can a scope. `AllowReadWithNoLock` removes the lock for reading, which is only safe after all registrations.
