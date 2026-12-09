package contexthelpers

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

type lastAttemptKey struct{}

// LastAttempt remembers the error of the last failed attempt of a request
// which the client sent again, so the error of a request whose context ended
// during the wait before a retry can say why it was retried.
type LastAttempt struct {
	mu  sync.Mutex
	err error
}

// WithLastAttempt returns a context which carries a LastAttempt, and the
// LastAttempt itself.
func WithLastAttempt(ctx context.Context) (context.Context, *LastAttempt) {
	l := &LastAttempt{}
	return context.WithValue(ctx, lastAttemptKey{}, l), l
}

// RecordLastAttempt stores err as the error of the last attempt of the request
// whose context is ctx. It does nothing when the context carries no
// LastAttempt or err is nil.
func RecordLastAttempt(ctx context.Context, err error) {
	if err == nil || ctx == nil {
		return
	}
	if l, ok := ctx.Value(lastAttemptKey{}).(*LastAttempt); ok {
		l.mu.Lock()
		l.err = err
		l.mu.Unlock()
	}
}

// Wrap returns err with the error of the last attempt added when the context
// ended (err is a context error of ctx) after the request was sent again:
//
//	context deadline exceeded (last attempt: dial tcp ...: connection refused)
//
// errors.Is matches both errors. err is returned unchanged in every other case,
// for example when the context ended during the first attempt.
func (l *LastAttempt) Wrap(ctx context.Context, err error) error {
	if l == nil || err == nil || ctx == nil || ctx.Err() == nil {
		return err
	}
	l.mu.Lock()
	last := l.err
	l.mu.Unlock()
	if last == nil || !errors.Is(err, ctx.Err()) {
		return err
	}
	return fmt.Errorf("%w (last attempt: %w)", ctx.Err(), last)
}
