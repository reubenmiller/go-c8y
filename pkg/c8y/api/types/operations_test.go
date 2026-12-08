package types

import "testing"

func TestOperationStatusIsTerminal(t *testing.T) {
	for status, want := range map[OperationStatus]bool{
		OperationStatusPending:    false,
		OperationStatusExecuting:  false,
		OperationStatusSuccessful: true,
		OperationStatusFailed:     true,
		"":                        false,
	} {
		if got := status.IsTerminal(); got != want {
			t.Errorf("%q.IsTerminal() = %v, want %v", status, got, want)
		}
	}
}
