package logger

import (
	"fmt"
	"testing"
	"time"
)

type testLogger struct {
	testing.TB
	logContext LogContext
}

// NewTestLogger creates a logger for testing purposes.
func NewTestLogger() Logger {
	return &testLogger{}
}

func (l *testLogger) With(logContext LogContext) Logger {
	newl := *l
	newl.logContext = merge(l.logContext, logContext)
	return &newl
}

func (l *testLogger) WithError(err error) Logger {
	if err == nil {
		return l
	}
	return l.With(LogContext{ErrorKey: err.Error()})
}

func (l *testLogger) Context() LogContext {
	return measure(l.logContext)
}

func (l *testLogger) Timed() Logger {
	return l.With(LogContext{
		timed: time.Now(),
	})
}

func (l *testLogger) logf(prefix, format string, args ...any) {
	out := fmt.Sprintf(prefix+": "+format, args...)
	if c := l.Context(); len(c) > 0 {
		out += fmt.Sprintf(" -- %+v", c)
	}
	l.TB.Log(out)
}

func (l *testLogger) Debugf(format string, args ...any) { l.logf("DEBUG", format, args...) }
func (l *testLogger) Errorf(format string, args ...any) { l.logf("ERROR", format, args...) }
func (l *testLogger) Infof(format string, args ...any)  { l.logf("INFO", format, args...) }
func (l *testLogger) Warnf(format string, args ...any)  { l.logf("WARN", format, args...) }
