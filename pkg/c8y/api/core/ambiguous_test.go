package core

import (
	"errors"
	"fmt"
	"testing"
)

func TestAmbiguousErrorDefaultText(t *testing.T) {
	err := NewAmbiguousError("user", "admin*", []string{"1", "2", "3"}, "")
	if want := `ambiguous user "admin*": 3 matches (1, 2, 3)`; err.Error() != want {
		t.Errorf("text = %q, want %q", err.Error(), want)
	}

	many := NewAmbiguousError("user", "a*", []string{"1", "2", "3", "4", "5", "6", "7"}, "")
	if want := `ambiguous user "a*": 7 matches (1, 2, 3, 4, 5, ...)`; many.Error() != want {
		t.Errorf("text = %q, want %q", many.Error(), want)
	}
	if len(many.Matches) != 7 {
		t.Errorf("Matches holds %d ids, want all 7", len(many.Matches))
	}
}

func TestAmbiguousErrorCustomText(t *testing.T) {
	err := NewAmbiguousError("asset", "name:hall", []string{"1", "2"}, "asset reference matches more than one asset: %s", "name:hall")
	if want := "asset reference matches more than one asset: name:hall"; err.Error() != want {
		t.Errorf("text = %q, want %q", err.Error(), want)
	}
}

func TestAmbiguousErrorMatching(t *testing.T) {
	inner := NewAmbiguousError("user", "admin*", []string{"1", "2"}, "")
	wrapped := WrapLookup("user", "admin*", fmt.Errorf("lookup: %w", inner))

	if !errors.Is(wrapped, ErrAmbiguous) || !IsAmbiguous(wrapped) {
		t.Errorf("wrapped error does not match ErrAmbiguous: %v", wrapped)
	}
	if !IsLookupError(wrapped) {
		t.Errorf("IsLookupError is false for %v", wrapped)
	}
	var got *AmbiguousError
	if !errors.As(wrapped, &got) || got != inner {
		t.Errorf("errors.As found %v, want the inner error", got)
	}
	if IsAmbiguous(ErrNameNotFound) || IsAmbiguous(nil) {
		t.Error("IsAmbiguous is true for an unrelated error")
	}
}
