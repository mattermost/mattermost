// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package hashers

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

// MaxRequestWait bounds how long a password hash made for an HTTP request
// waits for a free slot.
const MaxRequestWait = 5 * time.Second

// ErrBusy is returned instead of hashing when no slot frees up in time, or the
// caller stops waiting for one.
var ErrBusy = errors.New("hashers: too many concurrent password hashes")

type limiter chan struct{}

// run waits for a free slot, then runs fn. It returns an error wrapping ErrBusy
// without running fn if ctx is done or maxWait passes before a slot frees up.
func (l limiter) run(ctx context.Context, maxWait time.Duration, fn func()) error {
	select {
	case l <- struct{}{}:
	default:
		if err := l.wait(ctx, maxWait); err != nil {
			return err
		}
	}
	defer func() { <-l }()

	fn()
	return nil
}

func (l limiter) wait(ctx context.Context, maxWait time.Duration) error {
	var timeout <-chan time.Time
	if maxWait > 0 {
		timer := time.NewTimer(maxWait)
		defer timer.Stop()
		timeout = timer.C
	}

	select {
	case l <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ErrBusy, context.Cause(ctx))
	case <-timeout:
		return fmt.Errorf("%w: no slot free after %s", ErrBusy, maxWait)
	}
}

var slots = make(limiter, max(2, runtime.NumCPU()/2))

type requestContextKey struct{}

// WithRequestContext returns a copy of ctx that marks the work as done for the
// HTTP request with context reqCtx. Waits for a hashing slot under the returned
// context give up after MaxRequestWait, or as soon as reqCtx is done. Nothing
// else observes reqCtx.
func WithRequestContext(ctx, reqCtx context.Context) context.Context {
	return context.WithValue(ctx, requestContextKey{}, reqCtx)
}

// Run runs fn, which must hash or compare a password, while holding one of the
// slots shared by every password hash on this server. If every slot is in use,
// it waits for one: until ctx is done and, under WithRequestContext, at most
// MaxRequestWait or until the request's context is done. When the wait gives up,
// Run returns an error wrapping ErrBusy without running fn.
func Run(ctx context.Context, fn func()) error {
	reqCtx, ok := ctx.Value(requestContextKey{}).(context.Context)
	if !ok {
		return slots.run(ctx, 0, fn)
	}

	waitCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stop := context.AfterFunc(reqCtx, func() { cancel(context.Cause(reqCtx)) })
	defer stop()

	return slots.run(waitCtx, MaxRequestWait, fn)
}

// HashContext hashes password with the latest hashing method, waiting for a
// slot as Run does.
func HashContext(ctx context.Context, password string) (string, error) {
	var hash string
	var err error
	if runErr := Run(ctx, func() { hash, err = Hash(password) }); runErr != nil {
		return "", runErr
	}
	return hash, err
}

type contextHasher struct {
	ctx context.Context
}

func (h contextHasher) Hash(password string) (string, error) {
	return HashContext(h.ctx, password)
}

// LatestHasherContext returns a hasher that hashes with HashContext.
func LatestHasherContext(ctx context.Context) model.UserPasswordHasher {
	return contextHasher{ctx: ctx}
}
