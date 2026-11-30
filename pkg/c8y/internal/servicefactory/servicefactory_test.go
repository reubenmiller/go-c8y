package servicefactory

import (
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
)

type plainService struct{ common *httpcore.Service }

type dependency struct{ name string }

type dependentService struct {
	common *httpcore.Service
	dep    *dependency
}

type unregisteredService struct{}

type twiceService struct{}

func init() {
	Register(func(common *httpcore.Service) *plainService { return &plainService{common: common} })
	Register1(func(common *httpcore.Service, dep *dependency) *dependentService {
		return &dependentService{common: common, dep: dep}
	})
	Register(func(*httpcore.Service) *twiceService { return &twiceService{} })
}

func mustPanic(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic")
		}
	}()
	fn()
}

func TestNewBuildsTheRegisteredService(t *testing.T) {
	common := &httpcore.Service{}
	got := New[*plainService](common)
	if got == nil || got.common != common {
		t.Fatalf("New returned %+v, want a service built from common", got)
	}
}

func TestNew1PassesTheDependency(t *testing.T) {
	common := &httpcore.Service{}
	dep := &dependency{name: "managedobjects"}
	got := New1[*dependentService](common, dep)
	if got == nil || got.common != common || got.dep != dep {
		t.Fatalf("New1 returned %+v, want a service built from common and dep", got)
	}
}

func TestNewPanicsWithoutRegistration(t *testing.T) {
	mustPanic(t, func() { New[*unregisteredService](&httpcore.Service{}) })
	// A Register1 constructor is not found by New (and the reverse).
	mustPanic(t, func() { New[*dependentService](&httpcore.Service{}) })
	mustPanic(t, func() { New1[*plainService](&httpcore.Service{}, &dependency{}) })
}

func TestRegisterTwicePanics(t *testing.T) {
	mustPanic(t, func() {
		Register(func(*httpcore.Service) *twiceService { return &twiceService{} })
	})
}
