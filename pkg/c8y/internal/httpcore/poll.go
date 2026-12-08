package httpcore

import (
	"context"
	"time"
)

// PollUntil calls read until it reports done or returns an error, and waits
// between two calls: interval first, doubling up to maxInterval. A zero
// interval is 1 second and a zero maxInterval is 10 seconds. It returns the
// error of read, or the error of ctx when ctx ends during a wait (a context
// which has ended before the first call returns its error without a call).
//
// It is not generic: callers keep their typed result in the closure.
func PollUntil(ctx context.Context, interval, maxInterval time.Duration, read func(context.Context) (done bool, err error)) error {
	if interval <= 0 {
		interval = time.Second
	}
	if maxInterval <= 0 {
		maxInterval = 10 * time.Second
	}
	maxInterval = max(maxInterval, interval)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		done, err := read(ctx)
		if done || err != nil {
			return err
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		interval = min(interval*2, maxInterval)
	}
}
