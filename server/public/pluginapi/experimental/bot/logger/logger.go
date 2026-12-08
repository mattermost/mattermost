package logger

import (
	"maps"
	"time"
)

const (
	timed   = "__since"
	elapsed = "Elapsed"

	ErrorKey = "error"
)

// LogLevel defines the level of log messages
type LogLevel string

const (
	// LogLevelDebug denotes debug messages
	LogLevelDebug = "debug"
	// LogLevelInfo denotes info messages
	LogLevelInfo = "info"
	// LogLevelWarn denotes warn messages
	LogLevelWarn = "warn"
	// LogLevelError denotes error messages
	LogLevelError = "error"
)

// LogContext defines the context for the logs.
type LogContext map[string]any

// Logger defines an object able to log messages.
type Logger interface {
	// With adds a logContext to the logger.
	With(LogContext) Logger
	// WithError adds an Error to the logger.
	WithError(error) Logger
	// Context returns the current context
	Context() LogContext
	// Timed add a timed log context.
	Timed() Logger
	// Debugf logs a formatted string as a debug message.
	Debugf(format string, args ...any)
	// Errorf logs a formatted string as an error message.
	Errorf(format string, args ...any)
	// Infof logs a formatted string as an info message.
	Infof(format string, args ...any)
	// Warnf logs a formatted string as an warning message.
	Warnf(format string, args ...any)
}

// measure returns a copy of lc in which the start time set by Timed is
// replaced by the time elapsed since then. It never modifies lc, so loggers
// stay safe to use from several goroutines.
func measure(lc LogContext) LogContext {
	out := maps.Clone(lc)
	if started, ok := out[timed].(time.Time); ok {
		out[elapsed] = time.Since(started).String()
		delete(out, timed)
	}
	return out
}

// merge returns a new context with the entries of base and then extra.
func merge(base, extra LogContext) LogContext {
	out := make(LogContext, len(base)+len(extra))
	maps.Copy(out, base)
	maps.Copy(out, extra)
	return out
}

// Level assigns an integer to the LogLevel string
func Level(l LogLevel) int {
	switch l {
	case LogLevelDebug:
		return 4
	case LogLevelInfo:
		return 3
	case LogLevelWarn:
		return 2
	case LogLevelError:
		return 1
	}
	return 0
}

func toKeyValuePairs(in map[string]any) (out []any) {
	for k, v := range in {
		out = append(out, k, v)
	}
	return out
}
