// Package use instantiates lib.Box and lib.PtrBox for several types of one shape.
package use

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/compilecost/testdata/fixture/lib"

// T0 is a named type; every T0 has the shape of struct{ s string }.
type T0 struct{ s string }

// T1 is a named type; every T1 has the shape of struct{ s string }.
type T1 struct{ s string }

// T2 is a named type; every T2 has the shape of struct{ s string }.
type T2 struct{ s string }

// T3 is a named type; every T3 has the shape of struct{ s string }.
type T3 struct{ s string }

// T4 is a named type; every T4 has the shape of struct{ s string }.
type T4 struct{ s string }

// T5 is a named type; every T5 has the shape of struct{ s string }.
type T5 struct{ s string }

// T6 is a named type; every T6 has the shape of struct{ s string }.
type T6 struct{ s string }

// T7 is a named type; every T7 has the shape of struct{ s string }.
type T7 struct{ s string }

// Boxes names every instantiation, which makes the compiler read their method sets.
type Boxes struct {
	B0 lib.Box[T0]
	B1 lib.Box[T1]
	B2 lib.Box[T2]
	B3 lib.Box[T3]
	B4 lib.Box[T4]
	B5 lib.Box[T5]
	B6 lib.Box[T6]
	B7 lib.Box[T7]
	P0 *lib.PtrBox[T0]
	P1 *lib.PtrBox[T1]
	P2 *lib.PtrBox[T2]
	P3 *lib.PtrBox[T3]
	P4 *lib.PtrBox[T4]
	P5 *lib.PtrBox[T5]
	P6 *lib.PtrBox[T6]
	P7 *lib.PtrBox[T7]
}
