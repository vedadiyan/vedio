package vedio

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type (
	errorService interface{ Do() string }
	errorImpl    struct{ name string }
	failingInit  struct{}
	needsMissing struct{}
	missing      interface{ Missing() }
	namedService string
)

func (e *errorImpl) Init() error { return nil }

func (e *errorImpl) Do() string { return e.name }

func (f *failingInit) Init() error { return errors.New("init failed") }

func (f *failingInit) Do() string { return "" }

func (n *needsMissing) Init(missing) error { return nil }

func (n *needsMissing) Do() string { return "" }

func TestOptionTypes(t *testing.T) {
	registration, resolution := &registrationContext{}, &resolutionContext{}
	for _, tt := range []struct {
		setter OptionSetter
		key    string
	}{
		{registration, "name"}, {registration, "lifecyle"}, {registration, "generator"},
		{resolution, "name"}, {resolution, "scope"},
	} {
		if err := tt.setter.Set(tt.key, struct{}{}); !errors.Is(err, ErrTypeMismatch) {
			t.Errorf("%T.Set(%s) = %v", tt.setter, tt.key, err)
		}
	}
	if ErrTypeMismatch.Error() != "type mismatch" {
		t.Errorf("Error() = %q", ErrTypeMismatch.Error())
	}
}

func TestRegisterForItself(t *testing.T) {
	allowed := AllowDuplicateRegistration
	AllowDuplicateRegistration = true
	defer func() { AllowDuplicateRegistration = allowed }()

	if err := Register[*errorImpl](WithNameFor[namedService](), WithGenerator(func() (*errorImpl, error) {
		return &errorImpl{name: "self"}, nil
	})); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve[*errorImpl](WithName("namedService"))
	if err != nil || got.Do() != "self" {
		t.Fatalf("got %v, %v", got, err)
	}
	AllowDuplicateRegistration = false
	if err := Register[*errorImpl](WithNameFor[namedService](), WithGenerator(func() (*errorImpl, error) {
		return nil, nil
	})); !errors.Is(err, ErrDuplicateType) {
		t.Fatalf("second registration: %v", err)
	}
}

func TestResolutionErrors(t *testing.T) {
	if err := RegisterFor[errorService, failingInit](WithName("failing")); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve[errorService](WithName("failing")); err == nil || err.Error() != "init failed" {
		t.Errorf("failing Init: %v", err)
	}
	if err := RegisterFor[errorService, needsMissing](WithName("dependency")); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve[errorService](WithName("dependency")); !errors.Is(err, ErrTypeNotFound) {
		t.Errorf("missing dependency: %v", err)
	}

	if err := RegisterFor[errorService, errorImpl](WithName("scoped"), WithLifeCycle(SCOPED)); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve[errorService](WithName("scoped")); !errors.Is(err, ErrInvalidOperation) {
		t.Errorf("without a scope: %v", err)
	}
	scope := NewScope()
	closed := 0
	scope.OnClose(func() { closed++ })
	scope.Close()
	scope.Close()
	scope.OnClose(func() { closed++ })
	if closed != 1 {
		t.Errorf("functions of the scope were called %d times", closed)
	}
	if _, err := Resolve[errorService](WithName("scoped"), WithScope(scope)); !errors.Is(err, ErrClosedScope) {
		t.Errorf("closed scope: %v", err)
	}
}

func TestAnnonymousErrors(t *testing.T) {
	if _, err := ResolveAnnonymousTo[string](WithName("nothing")); !errors.Is(err, ErrTypeNotFound) {
		t.Errorf("not registered: %v", err)
	}
	if err := RegisterAnnonymous[int](WithName("number"), WithGenerator(func() (int, error) { return 1, nil })); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveAnnonymousTo[string](WithName("number")); !errors.Is(err, ErrTypeMismatch) {
		t.Errorf("wrong type: %v", err)
	}
}

type (
	circleA  interface{ A() }
	circleB  interface{ B() }
	circleC  interface{ C() }
	backName string

	circleAImpl struct{}
	circleBImpl struct{}
	circleCImpl struct{}
	outsideImpl struct{}
	leafImpl    struct{}
)

func (*circleAImpl) Init(circleB) error { return nil }

func (*circleAImpl) A() {}

func (*circleBImpl) Init(circleC) error { return nil }

func (*circleBImpl) B() {}

func (*circleCImpl) Init(Named[circleA, backName]) error { return nil }

func (*circleCImpl) C() {}

func (*outsideImpl) Init(circleB) error { return nil }

func (*leafImpl) Init() error { return nil }

func (*leafImpl) A() {}

// Types that need each other must lead to an error, also if several goroutines
// start at different types.
func TestCircularDependencies(t *testing.T) {
	allowed := AllowDuplicateRegistration
	AllowDuplicateRegistration = true
	defer func() { AllowDuplicateRegistration = allowed }()

	for _, lifeCycle := range []LifeCycle{SINGLETON, TRANSIENT, SCOPED} {
		for _, err := range []error{
			RegisterFor[circleA, circleAImpl](WithNameFor[backName](), WithLifeCycle(lifeCycle)),
			RegisterFor[circleB, circleBImpl](WithLifeCycle(lifeCycle)),
			RegisterFor[circleC, circleCImpl](WithLifeCycle(lifeCycle)),
			RegisterFor[*outsideImpl, *outsideImpl](WithLifeCycle(lifeCycle)),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
		errs := make(chan error, 40)
		resolve := func(fn func(Option) error) {
			scope := NewScope()
			defer scope.Close()
			errs <- fn(WithScope(scope))
		}
		for range 10 {
			go resolve(func(scope Option) error { _, err := Resolve[circleA](WithNameFor[backName](), scope); return err })
			go resolve(func(scope Option) error { _, err := Resolve[circleB](scope); return err })
			go resolve(func(scope Option) error { _, err := Resolve[circleC](scope); return err })
			go resolve(func(scope Option) error { _, err := Resolve[*outsideImpl](scope); return err })
		}
		for range cap(errs) {
			select {
			case err := <-errs:
				if !errors.Is(err, ErrCircularDependency) {
					t.Errorf("life cycle %d: %v", lifeCycle, err)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("life cycle %d: resolving does not end", lifeCycle)
			}
		}
	}

	// The circle is gone after one of the types is replaced.
	for _, err := range []error{
		RegisterFor[circleA, leafImpl](WithNameFor[backName](), WithLifeCycle(TRANSIENT)),
		RegisterFor[circleB, circleBImpl](WithLifeCycle(TRANSIENT)),
		RegisterFor[circleC, circleCImpl](WithLifeCycle(TRANSIENT)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := Resolve[circleB](); err != nil {
			t.Error(err)
		}
	}
}

type (
	scopedOne   struct{}
	scopedTwo   struct{}
	scopedThree struct{}
	scopedFour  struct{}
)

// Every function must be called exactly once, also if it is added while others are
// added or the scope is closed.
func TestScopeConcurrency(t *testing.T) {
	const goroutines = 8
	for range 200 {
		scope := NewScope()
		var added, called atomic.Int32
		var group sync.WaitGroup
		for range goroutines {
			group.Add(1)
			go func() {
				defer group.Done()
				scope.OnClose(func() { called.Add(1) })
				added.Add(1)
			}()
		}
		group.Wait()
		for range 2 {
			group.Add(1)
			go func() {
				defer group.Done()
				scope.Close()
			}()
		}
		group.Wait()
		if added.Load() != goroutines || called.Load() != goroutines {
			t.Fatalf("%d of %d functions were called", called.Load(), goroutines)
		}
	}
}

// Instances must be created once for a scope, and be removed when it is closed.
func TestScopedInstancesAreRemoved(t *testing.T) {
	registrations := make([]resolver, 0, 4)
	for _, typ := range []func() (*registrationContext, error){
		func() (*registrationContext, error) { return scopedRegistration[*scopedOne]() },
		func() (*registrationContext, error) { return scopedRegistration[*scopedTwo]() },
		func() (*registrationContext, error) { return scopedRegistration[*scopedThree]() },
		func() (*registrationContext, error) { return scopedRegistration[*scopedFour]() },
	} {
		registration, err := typ()
		if err != nil {
			t.Fatal(err)
		}
		registrations = append(registrations, registration.createScoped())
	}

	for i := range 300 {
		scope := &countingScope{Scoped: NewScope()}
		var group sync.WaitGroup
		for _, resolve := range registrations {
			for range 2 {
				group.Add(1)
				go func() {
					defer group.Done()
					if _, err := resolve(&resolutionContext{scope: scope}); err != nil && !errors.Is(err, ErrClosedScope) {
						t.Error(err)
					}
				}()
			}
		}
		if i%2 == 0 {
			group.Wait()
		}
		scope.Close()
		group.Wait()
		if created := scope.created.Load(); i%2 == 0 && created != int32(len(registrations)) {
			t.Fatalf("%d instances were created, want %d", created, len(registrations))
		}
		for _, resolve := range registrations {
			if _, err := resolve(&resolutionContext{scope: scope}); !errors.Is(err, ErrClosedScope) {
				t.Fatalf("closed scope: %v", err)
			}
		}
	}
}

// countingScope counts the instances that are created for it.
type countingScope struct {
	Scoped
	created atomic.Int32
}

func (c *countingScope) OnClose(fn func()) {
	c.created.Add(1)
	c.Scoped.OnClose(fn)
}

func scopedRegistration[T any]() (*registrationContext, error) {
	return newRegistrationContext[T, T](WithLifeCycle(SCOPED), WithGenerator(func() (T, error) { return Zero[T](), nil }))
}

// lateScope is closed between the first check and OnClose.
type lateScope struct{ Scoped }

func (l lateScope) OnClose(fn func()) {
	l.Close()
	l.Scoped.OnClose(fn)
}

func TestScopeClosedWhileResolving(t *testing.T) {
	registration, err := scopedRegistration[*scopedOne]()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registration.createScoped()(&resolutionContext{scope: lateScope{NewScope()}}); !errors.Is(err, ErrClosedScope) {
		t.Fatalf("got %v", err)
	}
}

func TestScopedGeneratorPanics(t *testing.T) {
	registration, err := newRegistrationContext[*scopedOne, *scopedOne](WithLifeCycle(SCOPED), WithGenerator(func() (*scopedOne, error) {
		panic("generator failed")
	}))
	if err != nil {
		t.Fatal(err)
	}
	resolve, rc := registration.createScoped(), &resolutionContext{scope: NewScope()}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic was hidden")
			}
		}()
		_, _ = resolve(rc)
	}()
	if _, err := resolve(rc); !errors.Is(err, ErrExpectationFailed) {
		t.Errorf("second call: %v", err)
	}
}
