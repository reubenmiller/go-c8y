package operations

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// ErrFailed matches the [WaitError] of an operation which ended FAILED:
// errors.Is(err, operations.ErrFailed).
var ErrFailed = errors.New("operations: operation failed")

// WaitOptions are the options of [Service.Wait].
type WaitOptions struct {
	// Status lists the statuses to wait for. Empty means SUCCESSFUL. PENDING and
	// EXECUTING are allowed, for example to wait until the device has picked the
	// operation up.
	Status []types.OperationStatus

	// Interval is the first wait between two reads (default 1 second). It doubles
	// after each read, up to MaxInterval.
	Interval time.Duration

	// MaxInterval is the longest wait between two reads (default 10 seconds).
	MaxInterval time.Duration
}

// WaitError is the error of [Service.Wait] when the operation reached a
// terminal status which is not in [WaitOptions.Status]. The operation is also
// the Data of the result.
type WaitError struct {
	// Operation is the operation as it was read last.
	Operation jsonmodels.Operation
	// Status is its terminal status.
	Status types.OperationStatus
	// FailureReason is the failure reason of the operation, if it has one.
	FailureReason string
}

// Error describes the operation, its status and its failure reason.
func (e *WaitError) Error() string {
	msg := fmt.Sprintf("operations: operation %s ended %s", e.Operation.ID(), e.Status)
	if e.FailureReason != "" {
		msg += ": " + e.FailureReason
	}
	return msg
}

// Is reports true for [ErrFailed] when the status is FAILED.
func (e *WaitError) Is(target error) bool {
	return target == ErrFailed && e.Status == types.OperationStatusFailed
}

// Wait reads the operation until its status is one of opt.Status (SUCCESSFUL
// when empty) and returns the last read, with its Status, Request and Response.
//
// When the operation reaches a terminal status (SUCCESSFUL or FAILED) which is
// not wanted, the result has the operation in Data and a *[WaitError] in Err;
// with the default Status, a FAILED operation gives an error which matches
// [ErrFailed], and errors.As gives the failure reason.
//
// A read which fails with a temporary error (see core.IsTemporary) is repeated
// at the next interval; any other read error ends the wait with that error.
// Each read is a Get, so the client's own retry applies to it as usual. There
// is no timeout option: when ctx ends, the result holds the last operation read
// and the error of ctx. In dry-run mode Wait does one Get and returns its
// result, because there is no status to wait for. Under deferred execution
// (api.WithDeferredExecution) Wait sends nothing: the result holds the request
// of the first Get, and Execute runs the wait.
//
//	created := client.Operations.Create(ctx, opt)
//	done := client.Operations.Wait(ctx, created.Data.ID(), operations.WaitOptions{})
//	if errors.Is(done.Err, operations.ErrFailed) { log.Println("the operation failed") }
//
// There is no timeout option, so give each operation its own deadline with
// context.WithTimeout. To wait for several operations, one after the other,
// with five minutes for each:
//
//	for _, id := range ids {
//		waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
//		done := client.Operations.Wait(waitCtx, id, operations.WaitOptions{})
//		cancel()
//		switch {
//		case errors.Is(done.Err, context.DeadlineExceeded):
//			log.Printf("operation %s: still %s after 5 minutes", id, done.Data.Status())
//		case done.Err != nil:
//			log.Printf("operation %s: %v", id, done.Err)
//		}
//	}
func (s *Service) Wait(ctx context.Context, id string, opt WaitOptions) op.Result[jsonmodels.Operation] {
	if ctxhelpers.IsDeferredExecution(ctx) {
		// The prepared first Get shows the request; Execute runs the whole wait.
		return op.WithExecutor(s.Get(ctx, id, GetOptions{}), func(execCtx context.Context) op.Result[jsonmodels.Operation] {
			return s.Wait(execCtx, id, opt)
		})
	}
	wanted := opt.Status
	if len(wanted) == 0 {
		wanted = []types.OperationStatus{types.OperationStatusSuccessful}
	}
	var last op.Result[jsonmodels.Operation] // the last read which worked
	var failed *op.Result[jsonmodels.Operation]
	pollErr := httpcore.PollUntil(ctx, opt.Interval, opt.MaxInterval, func(ctx context.Context) (bool, error) {
		read := s.Get(ctx, id, GetOptions{})
		if read.Err != nil {
			if ctx.Err() == nil && core.IsTemporary(read.Err) {
				return false, nil
			}
			failed = &read
			return false, read.Err
		}
		last = read
		if read.DryRun || ctxhelpers.IsDryRun(ctx) {
			return true, nil
		}
		status := read.Data.Status()
		switch {
		case slices.Contains(wanted, status):
			return true, nil
		case status.IsTerminal():
			return false, &WaitError{Operation: read.Data, Status: status, FailureReason: read.Data.FailureReason()}
		}
		return false, nil
	})
	switch {
	case pollErr == nil:
		return last
	case failed != nil && ctx.Err() == nil:
		// A read error which is not temporary: its own result.
		return *failed
	}
	// The wait ended with an error of ctx or a WaitError: the operation read
	// last is the Data.
	if failed != nil {
		pollErr = ctx.Err() // the read was cut short by ctx
	}
	last.Err = pollErr
	last.Status = op.StatusFailed
	return last
}
