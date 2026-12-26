// Package vedio is a dependency injection container.
//
// Types are registered with a name and a life cycle, and resolved by the
// interface or type they were registered for. A type is created by calling its
// Init method, whose parameters are resolved from the container, or by a
// generator. There is one container for the whole program, and it is safe for
// concurrent use.
package vedio

import (
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"
)

type (
	// Annonymous is the type under which services are registered that are only
	// identified by their name.
	Annonymous struct{}
	// pkgReference is used to find the path of this package.
	pkgReference any
	// resolver returns an instance of a registered type.
	resolver func(*resolutionContext) (any, error)
	// registrationContext collects the settings of a registration.
	registrationContext struct {
		typ          reflect.Type
		name         string
		lifeCycle    LifeCycle
		generator    resolver
		dependencies []dependency
	}
	// dependency is a parameter of an Init method, given by its type and name in the
	// container.
	dependency struct {
		typ  reflect.Type
		name string
	}
	// scopedInstance is the instance of a scope, or the error of creating it.
	scopedInstance struct {
		once sync.Once
		val  any
		err  error
	}
	// resolutionContext collects the settings for resolving a type.
	resolutionContext struct {
		scope Scoped
		name  string
	}
	// LifeCycle determines how long an instance is reused.
	LifeCycle int
	// Option configures a registration or a resolution. An option that does not
	// apply to the operation is ignored.
	Option func(OptionSetter)
	// Scoped is a scope that shares instances with the SCOPED life cycle.
	Scoped interface {
		// ID returns the unique ID of the scope.
		ID() string
		// OnClose adds a function that is called when the scope is closed.
		OnClose(func())
		// Closed returns whether the scope was closed.
		Closed() bool
		// Close ends the scope and forgets its instances.
		Close()
	}
	// Scope is the implementation of Scoped returned by NewScope.
	Scope struct {
		id        string
		callBacks []func()
		state     atomic.Uint32
	}
	// VedioError is a constant error of this package.
	VedioError string
	// Named is a parameter of an Init method that requests the T registered under a
	// certain name. The name is the name of the type N.
	Named[T any, N ~string] struct {
		// Value is the resolved instance.
		Value T
		alias N
	}
	// OptionSetter receives the values of options.
	OptionSetter interface {
		// Set stores value under key. It returns ErrTypeMismatch if value has the wrong
		// type, and ignores unknown keys.
		Set(key string, value any) error
	}
)

const (
	// SINGLETON creates one instance and always returns it. An error is kept in the
	// same way. It is the default.
	SINGLETON LifeCycle = iota
	// TRANSIENT creates a new instance each time.
	TRANSIENT
	// SCOPED creates one instance for each scope. The type can only be resolved
	// with WithScope.
	SCOPED

	// ErrTypeNotFound is returned if nothing is registered for a type and a name.
	ErrTypeNotFound VedioError = "type could not be found"
	// ErrNilType is returned if a type is nil.
	ErrNilType VedioError = "nil type detected"
	// ErrExpectationFailed is returned if a type cannot be used as intended, such
	// as an interface as an implementation.
	ErrExpectationFailed VedioError = "expectation failed"
	// ErrInvalidOperation is returned if a scoped type is resolved without a scope.
	ErrInvalidOperation VedioError = "invalid operation"
	// ErrDuplicateType is returned if the name is already registered for the type.
	ErrDuplicateType VedioError = "duplicate type registration"
	// ErrTypeMismatch is returned if an instance or implementation does not have
	// the requested type.
	ErrTypeMismatch VedioError = "type mismatch"
	// ErrUnsupportedType is returned if a type has neither an Init method nor a
	// generator.
	ErrUnsupportedType VedioError = "type does not implement `Init` method"
	// ErrCircularDependency is returned if the parameters of an Init method lead back
	// to the type it belongs to.
	ErrCircularDependency VedioError = "circular dependency"
	// ErrClosedScope is returned if a type is resolved with a closed scope.
	ErrClosedScope VedioError = "attempt to resolve type on a closed scope"

	// scopeOpen is the state of a scope that can be used.
	scopeOpen uint32 = 0
	// scopeBusy is the state of a scope while a function is added.
	scopeBusy uint32 = 1
	// scopeClosed is the state of a scope that was closed.
	scopeClosed uint32 = 2

	// Default is the name used if none is given.
	Default string = "default"
)

var (
	// AllowDuplicateRegistration lets a registration replace an earlier one with
	// the same type and name. Set it before the container is used.
	AllowDuplicateRegistration = false
	// AllowReadWithNoLock resolves types without locking the container. This is
	// only safe if nothing is registered any more once types are resolved.
	AllowReadWithNoLock = false

	// container maps types and names to their resolvers.
	container map[reflect.Type]map[string]resolver
	// dependencies holds the parameters of the Init methods in the container.
	dependencies map[dependency][]dependency
	// version is the number of registrations.
	version atomic.Uint64
	// mut protects container and dependencies.
	mut sync.RWMutex

	// pkgPath is the path of this package.
	pkgPath = reflect.TypeFor[pkgReference]().PkgPath()
	// annonymousType is the type of Annonymous.
	annonymousType = reflect.TypeFor[Annonymous]()
)

// init creates the container.
func init() {
	container = make(map[reflect.Type]map[string]resolver)
	dependencies = make(map[dependency][]dependency)
}

// Error returns the message.
func (err VedioError) Error() string {
	return string(err)
}

// Set stores an option of a registration.
func (o *registrationContext) Set(key string, value any) error {
	switch key {
	case "name":
		{
			val, ok := value.(string)
			if !ok {
				return ErrTypeMismatch
			}
			o.name = val
		}
	case "lifecyle":
		{
			val, ok := value.(LifeCycle)
			if !ok {
				return ErrTypeMismatch
			}
			o.lifeCycle = val

		}
	case "generator":
		{
			val, ok := value.(resolver)
			if !ok {
				return ErrTypeMismatch
			}
			o.generator = val

		}
	}
	return nil
}

// Set stores an option of a resolution.
func (o *resolutionContext) Set(key string, value any) error {
	switch key {
	case "name":
		{
			val, ok := value.(string)
			if !ok {
				return ErrTypeMismatch
			}
			o.name = val
		}
	case "scope":
		{
			val, ok := value.(Scoped)
			if !ok {
				return ErrTypeMismatch
			}
			o.scope = val
		}
	}
	return nil
}

// WithLifeCycle sets the life cycle of a registration.
func WithLifeCycle(lifeCycle LifeCycle) Option {
	return func(os OptionSetter) {
		os.Set("lifecyle", lifeCycle)
	}
}

// WithGenerator creates instances by calling generator instead of an Init
// method.
func WithGenerator[T any](generator func() (T, error)) Option {
	return func(os OptionSetter) {
		os.Set("generator", resolver(func(*resolutionContext) (any, error) {
			return generator()
		}))
	}
}

// WithName sets the name to register or resolve.
func WithName(name string) Option {
	return func(os OptionSetter) {
		os.Set("name", name)
	}
}

// WithNameFor uses the name of the type T, as Named does.
func WithNameFor[T any]() Option {
	return func(os OptionSetter) {
		os.Set("name", reflect.TypeFor[T]().Name())
	}
}

// WithScope sets the scope for resolving a type with the SCOPED life cycle.
func WithScope(scope Scoped) Option {
	return func(os OptionSetter) {
		os.Set("scope", scope)
	}
}

// assertTypeMatch returns an error if implementationType cannot be registered
// for interfaceType. Every type can be registered for Annonymous.
func assertTypeMatch(interfaceType reflect.Type, implementationType reflect.Type) error {
	if interfaceType == annonymousType {
		return nil
	}
	if interfaceType == nil || implementationType == nil {
		return ErrNilType
	}
	if implementationType.Kind() == reflect.Interface {
		return ErrExpectationFailed
	}
	if interfaceType.Kind() == reflect.Interface && !implementationType.Implements(interfaceType) {
		if !reflect.PointerTo(implementationType).Implements(interfaceType) {
			return ErrTypeMismatch
		}
	}
	if interfaceType.Kind() != reflect.Interface && interfaceType != implementationType {
		return ErrTypeMismatch
	}
	return nil
}

// newRegistrationContext returns the settings for registering T for I. Without
// a generator, it finds the Init method of T.
func newRegistrationContext[I any, T any](opts ...Option) (*registrationContext, error) {
	iType := reflect.TypeFor[I]()
	tType := reflect.TypeFor[T]()
	if err := assertTypeMatch(iType, tType); err != nil {
		return nil, err
	}

	out := &registrationContext{
		typ:       iType,
		lifeCycle: SINGLETON,
		name:      Default,
	}

	for _, opt := range opts {
		opt(out)
	}

	if out.generator == nil {
		fn, ok := tType.MethodByName("Init")
		if !ok {
			fn, ok = reflect.PointerTo(tType).MethodByName("Init")
			if !ok {
				return nil, ErrUnsupportedType
			}
		}
		out.dependencies = dependenciesOf(fn.Type)
		out.generator = func(rc *resolutionContext) (any, error) {
			return instantiate(fn, rc)
		}
	}

	return out, nil
}

// createSingleton returns a resolver for the SINGLETON life cycle.
func (r *registrationContext) createSingleton() resolver {
	var (
		once sync.Once
		val  any
		err  error
	)
	return func(rc *resolutionContext) (any, error) {
		once.Do(func() {
			if err = r.checkDependencies(); err != nil {
				return
			}
			val, err = r.generator(rc)
		})
		return val, err
	}
}

// createTransient returns a resolver for the TRANSIENT life cycle.
func (r *registrationContext) createTransient() resolver {
	if len(r.dependencies) == 0 {
		return func(rc *resolutionContext) (any, error) {
			return r.generator(rc)
		}
	}

	// The dependencies only have to be checked again after a registration.
	var checked atomic.Uint64
	return func(rc *resolutionContext) (any, error) {
		if current := version.Load(); checked.Load() != current {
			if err := r.checkDependencies(); err != nil {
				return nil, err
			}
			checked.Store(current)
		}
		return r.generator(rc)
	}
}

// createScoped returns a resolver for the SCOPED life cycle.
func (r *registrationContext) createScoped() resolver {
	instances := new(sync.Map)
	return func(rc *resolutionContext) (any, error) {
		if rc == nil || rc.scope == nil {
			return nil, ErrInvalidOperation
		}
		if rc.scope.Closed() {
			return nil, ErrClosedScope
		}

		var id any = rc.scope.ID()
		val, ok := instances.Load(id)
		if !ok {
			val, _ = instances.LoadOrStore(id, new(scopedInstance))
		}
		instance, ok := val.(*scopedInstance)
		if !ok {
			return nil, ErrExpectationFailed
		}
		instance.once.Do(func() {
			// This is the result of later calls if the generator panics.
			instance.err = ErrExpectationFailed
			instance.val, instance.err = r.createInScope(rc, instances, id)
		})
		return instance.val, instance.err
	}
}

// createInScope creates the instance of a scope, and removes it from instances when
// the scope is closed.
func (r *registrationContext) createInScope(rc *resolutionContext, instances *sync.Map, id any) (any, error) {
	rc.scope.OnClose(func() {
		instances.Delete(id)
	})
	if rc.scope.Closed() {
		// The scope may have been closed before the function was added.
		instances.Delete(id)
		return nil, ErrClosedScope
	}
	if err := r.checkDependencies(); err != nil {
		return nil, err
	}
	return r.generator(rc)
}

// checkDependencies returns ErrCircularDependency if the type depends on itself.
// This is checked before the instance is created, because it would never end.
func (r *registrationContext) checkDependencies() error {
	if len(r.dependencies) == 0 {
		return nil
	}

	mut.RLock()
	defer mut.RUnlock()
	self := dependency{typ: r.typ, name: r.name}
	visited := make(map[dependency]bool)
	pending := slices.Clone(r.dependencies)
	for len(pending) != 0 {
		next := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if next == self {
			return ErrCircularDependency
		}
		if visited[next] {
			continue
		}
		visited[next] = true
		pending = append(pending, dependencies[next]...)
	}
	return nil
}

// register adds the registration to the container.
func (r *registrationContext) register() error {
	switch r.lifeCycle {
	case SINGLETON:
		{
			return set(r.typ, r.name, r.createSingleton(), r.dependencies)
		}
	case TRANSIENT:
		{
			return set(r.typ, r.name, r.createTransient(), r.dependencies)
		}
	case SCOPED:
		{
			return set(r.typ, r.name, r.createScoped(), r.dependencies)
		}
	}
	return nil
}

// NewScope returns an open scope. Close it when it is no longer needed.
func NewScope() Scoped {
	return &Scope{
		id: uuid.New().String(),
	}
}

// ID returns the unique ID of the scope.
func (scope *Scope) ID() string {
	return scope.id
}

// leaveOpen changes the state of an open scope. It waits while another goroutine
// adds a function, and returns false if the scope is closed.
func (scope *Scope) leaveOpen(state uint32) bool {
	for !scope.state.CompareAndSwap(scopeOpen, state) {
		if scope.Closed() {
			return false
		}
		runtime.Gosched()
	}
	return true
}

// OnClose adds a function that is called when the scope is closed. It does
// nothing if the scope is already closed.
func (scope *Scope) OnClose(fn func()) {
	if !scope.state.CompareAndSwap(scopeOpen, scopeBusy) && !scope.leaveOpen(scopeBusy) {
		return
	}
	scope.callBacks = append(scope.callBacks, fn)
	scope.state.Store(scopeOpen)
}

// Close ends the scope and calls the functions added with OnClose. Further
// calls do nothing.
func (scope *Scope) Close() {
	if !scope.state.CompareAndSwap(scopeOpen, scopeClosed) && !scope.leaveOpen(scopeClosed) {
		return
	}
	for _, cb := range scope.callBacks {
		cb()
	}
	scope.callBacks = nil
}

// Closed returns whether the scope was closed.
func (scope *Scope) Closed() bool {
	return scope.state.Load() == scopeClosed
}

// dependenciesOf returns the parameters of an Init method that are resolved from
// the container.
func dependenciesOf(typ reflect.Type) []dependency {
	var out []dependency
	for i := 1; i < typ.NumIn(); i++ {
		in := typ.In(i)
		if !isNamedParam(in) {
			out = append(out, dependency{typ: in, name: Default})
			continue
		}
		value, _ := in.FieldByName("Value")
		alias, _ := in.FieldByName("alias")
		out = append(out, dependency{typ: value.Type, name: alias.Type.Name()})
	}
	return out
}

// instantiate creates a value and calls its Init method with parameters from
// the container. If the last result of Init is an error, it is returned.
func instantiate(method reflect.Method, rc *resolutionContext) (any, error) {
	typ := method.Type
	errN := -1
	if typ.NumOut() > 0 {
		pos := typ.NumOut() - 1
		if typ.Out(pos).AssignableTo(reflect.TypeFor[error]()) {
			errN = pos
		}
	}

	inN := typ.NumIn()
	if inN == 0 {
		return nil, ErrExpectationFailed
	}
	args := make([]reflect.Value, inN)
	arg0 := typ.In(0)
	isPtr := arg0.Kind() == reflect.Pointer
	if isPtr {
		arg0 = arg0.Elem()
	}
	val := reflect.New(arg0)
	if !isPtr {
		val = val.Elem()
	}
	args[0] = val
	for i := 1; i < inN; i++ {
		in := typ.In(i)
		if isNamedParam(in) {
			val, err := resolveNamedParam(in, rc)
			if err != nil {
				return nil, err
			}
			args[i] = *val
			continue
		}
		val, err := resolveDefault(in, rc)
		if err != nil {
			return nil, err
		}
		args[i] = reflect.ValueOf(val)
	}

	out := method.Func.Call(args)

	if errN != -1 {
		if err := out[errN].Interface(); err != nil {
			return nil, err.(error)
		}
	}
	return val.Interface(), nil
}

// resolve returns the instance registered for typ and name.
func resolve(typ reflect.Type, name string, rc *resolutionContext) (any, error) {
	fn, ok := get(typ, name)
	if !ok {
		return nil, ErrTypeNotFound
	}
	val, err := fn(rc)
	if err != nil {
		return nil, err
	}
	return val, nil
}

// resolveDefault returns the instance registered for typ under the default
// name.
func resolveDefault(typ reflect.Type, rc *resolutionContext) (any, error) {
	return resolve(typ, Default, rc)
}

// resolveNamedParam returns a Named parameter with its value.
func resolveNamedParam(typp reflect.Type, rc *resolutionContext) (*reflect.Value, error) {
	const valueFieldName = "Value"
	const aliasFieldName = "alias"
	typField, ok := typp.FieldByName(valueFieldName)
	if !ok {
		return nil, ErrExpectationFailed
	}
	typ := typField.Type
	aliasField, ok := typp.FieldByName(aliasFieldName)
	if !ok {
		return nil, ErrExpectationFailed
	}
	val, err := resolve(typ, aliasField.Type.Name(), rc)
	if err != nil {
		return nil, err
	}
	out := reflect.New(typp)
	out.Elem().FieldByName(valueFieldName).Set(reflect.ValueOf(val))
	elem := out.Elem()
	return &elem, nil
}

// RegisterFor registers R as the implementation of T. R needs an Init method,
// unless a generator is given.
func RegisterFor[T any, R any](opts ...Option) error {
	r, err := newRegistrationContext[T, R](opts...)
	if err != nil {
		return err
	}
	return r.register()
}

// Register registers T for itself.
func Register[T any](opts ...Option) error {
	return RegisterFor[T, T](opts...)
}

// RegisterAnnonymous registers T by its name only. Resolve it with
// ResolveAnnonymous or ResolveAnnonymousTo.
func RegisterAnnonymous[T any](opts ...Option) error {
	return RegisterFor[Annonymous, T](opts...)
}

// Resolve returns the instance registered for T.
func Resolve[T any](opts ...Option) (T, error) {
	rc := &resolutionContext{}
	rc.name = Default
	for _, opt := range opts {
		opt(rc)
	}
	typ := reflect.TypeFor[T]()
	val, err := resolve(typ, rc.name, rc)
	if err != nil {
		return Zero[T](), err
	}
	if out, ok := val.(T); ok {
		return out, nil
	}
	return Zero[T](), ErrTypeMismatch
}

// ResolveAnnonymousTo returns the instance registered with RegisterAnnonymous.
// It returns ErrTypeMismatch if it is not a T.
func ResolveAnnonymousTo[T any](opts ...Option) (T, error) {
	rc := &resolutionContext{}
	rc.name = Default
	for _, opt := range opts {
		opt(rc)
	}
	val, err := resolve(annonymousType, rc.name, rc)
	if err != nil {
		return Zero[T](), err
	}
	if out, ok := val.(T); ok {
		return out, nil
	}
	return Zero[T](), ErrTypeMismatch
}

// ResolveAnnonymous returns the instance registered with RegisterAnnonymous,
// whatever its type is.
func ResolveAnnonymous(opts ...Option) (any, error) {
	rc := &resolutionContext{}
	rc.name = Default
	for _, opt := range opts {
		opt(rc)
	}
	val, err := resolve(annonymousType, rc.name, rc)
	if err != nil {
		return nil, err
	}
	return val, nil
}

// get returns the resolver for typ and name.
func get(typ reflect.Type, name string) (resolver, bool) {
	if !AllowReadWithNoLock {
		mut.RLock()
		defer mut.RUnlock()
	}
	base, ok := container[typ]
	if !ok {
		return nil, false
	}

	out, ok := base[name]
	return out, ok
}

// set stores the resolver for typ and name, and the parameters of its Init method.
func set(typ reflect.Type, name string, rslvr resolver, params []dependency) error {
	mut.Lock()
	defer mut.Unlock()
	val, ok := container[typ]
	if !ok {
		val = make(map[string]resolver)
		container[typ] = val
	}
	if !AllowDuplicateRegistration {
		if _, ok := val[name]; ok {
			return ErrDuplicateType
		}
	}
	val[name] = rslvr
	dependencies[dependency{typ: typ, name: name}] = params
	version.Add(1)
	return nil
}

// isNamedParam returns whether typ is an instance of Named.
func isNamedParam(typ reflect.Type) bool {
	return typ.PkgPath() == pkgPath && strings.HasPrefix(typ.Name(), "Named[")
}

// Zero returns the zero value of T.
func Zero[T any]() T {
	var zero T
	return zero
}
