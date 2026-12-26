# Vedio

Vedio is a lightweight dependency injection container for Go. You register implementations for interfaces, and Vedio creates them, passes them to each other, and shares them for as long as you choose.

## Installation

    go get github.com/vedadiyan/vedio

## Example

    type (
        Clock   interface{ Now() string }
        Greeter interface{ Greet() string }

        fixedClock     struct{}
        englishGreeter struct{ clock Clock }
    )

    func (*fixedClock) Init() error { return nil }

    func (*fixedClock) Now() string { return "noon" }

    // Init receives its parameters from the container.
    func (g *englishGreeter) Init(clock Clock) error {
        g.clock = clock
        return nil
    }

    func (g *englishGreeter) Greet() string { return "Hello, it is " + g.clock.Now() }

    func main() {
        if err := vedio.RegisterFor[Clock, fixedClock](); err != nil {
            log.Fatal(err)
        }
        if err := vedio.RegisterFor[Greeter, englishGreeter](); err != nil {
            log.Fatal(err)
        }

        greeter, err := vedio.Resolve[Greeter]()
        if err != nil {
            log.Fatal(err)
        }
        fmt.Println(greeter.Greet())
    }

## Creating instances

An implementation needs an `Init` method that returns an error. Its parameters are resolved from the container.

Use a generator for types without one:

    err := vedio.Register[*sql.DB](vedio.WithGenerator(func() (*sql.DB, error) {
        return sql.Open("postgres", address)
    }))

## Life cycles

| Life cycle | Instances |
|---|---|
| `SINGLETON` | One for the program. This is the default |
| `TRANSIENT` | A new one each time |
| `SCOPED` | One for each scope |

    err := vedio.RegisterFor[Greeter, englishGreeter](vedio.WithLifeCycle(vedio.TRANSIENT))

A scoped type is resolved with a scope:

    scope := vedio.NewScope()
    defer scope.Close()

    greeter, err := vedio.Resolve[Greeter](vedio.WithScope(scope))

`scope.OnClose` adds a function that is called when the scope is closed.

## Names

`WithName` registers several implementations of one interface:

    vedio.RegisterFor[Greeter, englishGreeter](vedio.WithName("english"))
    vedio.Resolve[Greeter](vedio.WithName("english"))

An `Init` method asks for a named implementation with `Named`. The name is the name of a type:

    type english string

    func (s *service) Init(greeter vedio.Named[Greeter, english]) error {
        s.greeter = greeter.Value
        return nil
    }

`RegisterAnnonymous`, `ResolveAnnonymous` and `ResolveAnnonymousTo` identify a service only by its name, whatever its type is.

## Settings

| Variable | Effect |
|---|---|
| `AllowDuplicateRegistration` | A registration can replace an earlier one, for example in tests |
| `AllowReadWithNoLock` | Resolves without a lock. Only safe if nothing is registered any more |

## Limitations

- There is one container for the whole program.
- Generators that resolve types that need each other are not detected. For `Init` methods, `ErrCircularDependency` is returned.

## Documentation

- [Architecture](docs/architecture.md)
- [Changelog](CHANGELOG.md) and [roadmap](ROADMAP.md)
- [Contributing](CONTRIBUTING.md), [Code of Conduct](CODE_OF_CONDUCT.md), [governance](GOVERNANCE.md), [maintainers](MAINTAINERS.md) and [adopters](ADOPTERS.md)
- [Security](SECURITY.md) and [releases](RELEASE.md)

## License

Vedio is licensed under the Apache License 2.0. See [LICENSE](LICENSE).
