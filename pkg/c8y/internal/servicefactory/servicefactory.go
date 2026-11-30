// Package servicefactory lets the packages of pkg/c8y/api construct each
// other's services without exporting their constructors.
//
// A service is built from the client's internal *httpcore.Service, which
// outside code cannot create, so the constructors are not part of the public
// API. Go has no way to call an unexported function of another package, so
// each service package registers its unexported constructor here in an init
// function, and the packages which compose services (the api package for the
// Client, a parent service for its sub-services) call New or New1 with the
// type they need. A package whose type appears in a type argument is
// imported, so its init has already run when New is called.
package servicefactory

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
)

type key struct{ service, dependency reflect.Type }

var (
	mu        sync.RWMutex
	factories = map[key]any{}
)

func register(k key, build any) {
	mu.Lock()
	defer mu.Unlock()
	if _, exists := factories[k]; exists {
		panic(fmt.Sprintf("servicefactory: constructor of %v registered twice", k.service))
	}
	factories[k] = build
}

func lookup[F any](k key) F {
	mu.RLock()
	build, ok := factories[k]
	mu.RUnlock()
	if !ok {
		panic(fmt.Sprintf("servicefactory: no constructor registered for %v (dependency %v)", k.service, k.dependency))
	}
	return build.(F)
}

// Register records the constructor of the service type T. Call it from the
// init function of the package which declares T.
func Register[T any](build func(*httpcore.Service) T) {
	register(key{service: reflect.TypeFor[T]()}, build)
}

// Register1 records a constructor of T which also takes another service D
// (for example the managed objects service used to resolve device references).
func Register1[T, D any](build func(*httpcore.Service, D) T) {
	register(key{service: reflect.TypeFor[T](), dependency: reflect.TypeFor[D]()}, build)
}

// New builds the service T registered with Register. It panics when T has no
// registered constructor, which means the package of T was not imported.
func New[T any](common *httpcore.Service) T {
	return lookup[func(*httpcore.Service) T](key{service: reflect.TypeFor[T]()})(common)
}

// New1 builds the service T registered with Register1 and the dependency dep.
func New1[T, D any](common *httpcore.Service, dep D) T {
	return lookup[func(*httpcore.Service, D) T](key{service: reflect.TypeFor[T](), dependency: reflect.TypeFor[D]()})(common, dep)
}
