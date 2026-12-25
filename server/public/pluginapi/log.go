package pluginapi

import (
	"sync"

	"github.com/Masterminds/semver/v3"

	"github.com/mattermost/mattermost/server/public/plugin"
)

var logTraceMinServerVersion = semver.MustParse("12.4.0")

// LogService exposes methods to log to the Mattermost server log.
//
// Note that standard error is automatically sent to the Mattermost server log, and standard
// output is redirected to standard error. This service enables optional structured logging.
type LogService struct {
	api plugin.API

	// Shared by copies of the service, so the server version is fetched at most once.
	traceSupport *logTraceSupport
}

type logTraceSupport struct {
	once      sync.Once
	supported bool
}

func newLogService(api plugin.API) LogService {
	return LogService{api: api, traceSupport: &logTraceSupport{}}
}

// Error logs an error message, optionally structured with alternating key, value parameters.
func (l *LogService) Error(message string, keyValuePairs ...any) {
	l.api.LogError(message, keyValuePairs...)
}

// Warn logs an error message, optionally structured with alternating key, value parameters.
func (l *LogService) Warn(message string, keyValuePairs ...any) {
	l.api.LogWarn(message, keyValuePairs...)
}

// Info logs an error message, optionally structured with alternating key, value parameters.
func (l *LogService) Info(message string, keyValuePairs ...any) {
	l.api.LogInfo(message, keyValuePairs...)
}

// Debug logs an error message, optionally structured with alternating key, value parameters.
func (l *LogService) Debug(message string, keyValuePairs ...any) {
	l.api.LogDebug(message, keyValuePairs...)
}

// Trace logs a trace message, optionally structured with alternating key, value parameters.
//
// Servers older than 12.4 have no trace level for plugins, so there the message is logged at
// debug instead.
func (l *LogService) Trace(message string, keyValuePairs ...any) {
	if l.serverSupportsTrace() {
		l.api.LogTrace(message, keyValuePairs...)
		return
	}
	l.api.LogDebug(message, keyValuePairs...)
}

func (l *LogService) serverSupportsTrace() bool {
	if l.traceSupport == nil {
		return false
	}
	l.traceSupport.once.Do(func() {
		version, err := semver.NewVersion(l.api.GetServerVersion())
		l.traceSupport.supported = err == nil && !version.LessThan(logTraceMinServerVersion)
	})
	return l.traceSupport.supported
}
