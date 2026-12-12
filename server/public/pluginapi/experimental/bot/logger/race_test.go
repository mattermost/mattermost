package logger

import (
	"errors"
	"sync"
	"testing"
	"time"
)

type nopLogAPI struct{}

func (nopLogAPI) LogDebug(string, ...any) {}
func (nopLogAPI) LogInfo(string, ...any)  {}
func (nopLogAPI) LogWarn(string, ...any)  {}
func (nopLogAPI) LogError(string, ...any) {}

func TestDerivedLoggersDoNotShareContext(t *testing.T) {
	base := New(nopLogAPI{}).With(LogContext{"userid": "u1"})
	timedBase := base.Timed()

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() { base.WithError(errors.New("x")).With(LogContext{"k": 1}).Warnf("w") })
		wg.Go(func() { timedBase.Infof("i") })
	}
	wg.Wait()

	if got := base.Context(); len(got) != 1 || got["userid"] != "u1" {
		t.Fatalf("derived loggers changed the parent context: %v", got)
	}

	// Timed must keep its start time, so each message gets its own elapsed value.
	l := timedBase.(*defaultLogger)
	if _, ok := l.logContext[timed].(time.Time); !ok {
		t.Fatal("logging removed the start time from a Timed logger")
	}
	if _, ok := timedBase.Context()[elapsed]; !ok {
		t.Fatal("Context of a Timed logger has no elapsed time")
	}
}

func TestContextReturnsCopy(t *testing.T) {
	l := New(nopLogAPI{}).With(LogContext{"a": 1})
	l.Context()["b"] = 2
	if _, ok := l.Context()["b"]; ok {
		t.Fatal("changes to Context() leaked into the logger")
	}
}

func TestWithErrorNil(t *testing.T) {
	l := New(nopLogAPI{})
	if got := l.WithError(nil); got != l {
		t.Fatal("WithError(nil) must return the same logger")
	}
}
