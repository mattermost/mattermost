// Package webhookretry provides a retry policy with explicit failure attribution
// for outgoing webhooks.
//
// Root cause of silent webhook loss: a failed delivery is usually retried with a
// flat timer (or not at all), and the error is logged as one opaque string. There
// is no way to tell a transient network blip from a permanently rejected payload,
// so retries are either wasted on 4xx or missing for 5xx/timeouts.
package webhookretry

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"
)

// Kind classifies a delivery failure so callers can decide whether to retry.
type Kind int

const (
	KindNone Kind = iota
	KindTransient  // timeout, connection reset, 429, 5xx
	KindPermanent  // 4xx other than 429: payload or auth is wrong
	KindCancelled  // caller gave up; never retry
)

func (k Kind) String() string {
	switch k {
	case KindTransient:
		return "transient"
	case KindPermanent:
		return "permanent"
	case KindCancelled:
		return "cancelled"
	default:
		return "none"
	}
}

// ErrPermanent marks a response that must not be retried. Transient responses
// must never wrap it: callers use errors.Is(err, ErrPermanent) to give up.
var ErrPermanent = errors.New("permanent webhook failure")

type Policy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

func DefaultPolicy() Policy {
	return Policy{MaxAttempts: 4, BaseDelay: 500 * time.Millisecond, MaxDelay: 30 * time.Second}
}

// Classify maps an HTTP response (or a transport error) to a retry decision.
//
// ctx is used to distinguish caller cancellation from an attempt timeout:
// http.Client.Timeout surfaces an error matching context.DeadlineExceeded while
// the caller's context is still live. That is a transient attempt timeout and
// should be retried, not classified as KindCancelled.
func Classify(ctx context.Context, err error, status int) (Kind, error) {
	// A delivery that already succeeded stays successful even if the caller
	// cancels before classification. Only failed attempts are subject to the
	// caller-cancellation check below.
	if err == nil && status >= 200 && status < 300 {
		return KindNone, nil
	}
	if ctx != nil && ctx.Err() != nil {
		return KindCancelled, ctx.Err()
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			if ctx != nil && ctx.Err() != nil {
				return KindCancelled, err
			}
			return KindTransient, err
		}
		return KindTransient, err
	}
	switch {
	case status >= 200 && status < 300:
		return KindNone, nil
	case status == http.StatusTooManyRequests, status >= 500:
		return KindTransient, fmt.Errorf("transient webhook failure: status %d", status)
	case status >= 400:
		return KindPermanent, fmt.Errorf("%w: status %d", ErrPermanent, status)
	default:
		return KindTransient, fmt.Errorf("unexpected status %d", status)
	}
}

// DelayFor returns an exponential backoff capped at MaxDelay.
func (p Policy) DelayFor(attempt int) time.Duration {
	if attempt < 1 {
		return 0
	}
	d := float64(p.BaseDelay) * math.Pow(2, float64(attempt-1))
	if d > float64(p.MaxDelay) {
		return p.MaxDelay
	}
	return time.Duration(d)
}

// ShouldRetry is the single decision point used by the delivery loop.
func (p Policy) ShouldRetry(kind Kind, attempt int) bool {
	return kind == KindTransient && attempt < p.MaxAttempts
}
