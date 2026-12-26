package vedio_test

import (
	"fmt"

	"github.com/vedadiyan/vedio"
)

type (
	Clock   interface{ Now() string }
	Greeter interface{ Greet() string }

	fixedClock     struct{}
	englishGreeter struct{ clock Clock }
	session        struct{ id string }
)

func (*fixedClock) Init() error { return nil }

func (*fixedClock) Now() string { return "noon" }

// Init receives its parameters from the container.
func (g *englishGreeter) Init(clock Clock) error {
	g.clock = clock
	return nil
}

func (g *englishGreeter) Greet() string { return "Hello, it is " + g.clock.Now() }

func Example() {
	if err := vedio.RegisterFor[Clock, fixedClock](); err != nil {
		panic(err)
	}
	if err := vedio.RegisterFor[Greeter, englishGreeter](); err != nil {
		panic(err)
	}

	greeter, err := vedio.Resolve[Greeter]()
	if err != nil {
		panic(err)
	}
	fmt.Println(greeter.Greet())
	// Output: Hello, it is noon
}

func ExampleWithScope() {
	count := 0
	err := vedio.Register[*session](
		vedio.WithLifeCycle(vedio.SCOPED),
		vedio.WithGenerator(func() (*session, error) {
			count++
			return &session{id: fmt.Sprint("session ", count)}, nil
		}),
	)
	if err != nil {
		panic(err)
	}

	for range 2 {
		scope := vedio.NewScope()
		for range 2 {
			s, err := vedio.Resolve[*session](vedio.WithScope(scope))
			if err != nil {
				panic(err)
			}
			fmt.Println(s.id)
		}
		scope.Close()
	}
	// Output:
	// session 1
	// session 1
	// session 2
	// session 2
}

func ExampleRegisterAnnonymous() {
	type greet = func(string) (string, error)
	err := vedio.RegisterAnnonymous[greet](
		vedio.WithName("greet"),
		vedio.WithGenerator(func() (greet, error) {
			return func(name string) (string, error) { return "Hello " + name, nil }, nil
		}),
	)
	if err != nil {
		panic(err)
	}

	fn, err := vedio.ResolveAnnonymousTo[greet](vedio.WithName("greet"))
	if err != nil {
		panic(err)
	}
	fmt.Println(fn("Ann"))
	// Output: Hello Ann <nil>
}
