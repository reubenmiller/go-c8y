// Package exampletests holds the offline tests of the examples and of the code
// blocks of the docs which are separate programs: an example with its own
// go.mod cannot be imported, so a test builds and runs it as a process against
// the in-process fake server. The package has no code of its own.
package exampletests
