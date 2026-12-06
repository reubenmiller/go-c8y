// Package lib is a fixture for the closure check of TestCompiledFunctionBudget:
// generic types, with value (Box) and pointer (PtrBox) receivers, each with
// one closure-returning method that is //go:noinline (Good) and one that is
// not (Bad).
package lib

import "iter"

// Box holds a value.
type Box[T any] struct{ V []T }

// Bad returns a closure and has no directive, so the inlined shape body brings
// its own copy of the closure into the wrapper of every instantiation.
func (b Box[T]) Bad() iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, v := range b.V {
			if !yield(v) {
				return
			}
		}
	}
}

// Good returns a closure and is not inlined, so its closure exists once per
// shape.
//
//go:noinline
func (b Box[T]) Good() iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, v := range b.V {
			if !yield(v) {
				return
			}
		}
	}
}

// PtrBox is Box with pointer receivers: the symbols of its methods have the
// form "lib.(*PtrBox[T]).Bad", which the check has to match too.
type PtrBox[T any] struct{ V []T }

// Bad returns a closure and has no directive.
func (b *PtrBox[T]) Bad() iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, v := range b.V {
			if !yield(v) {
				return
			}
		}
	}
}

// Good returns a closure and is not inlined.
//
//go:noinline
func (b *PtrBox[T]) Good() iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, v := range b.V {
			if !yield(v) {
				return
			}
		}
	}
}
