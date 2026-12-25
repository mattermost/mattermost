package pluginapi

import (
	"fmt"
	"io"

	"github.com/sirupsen/logrus"
)

// LogrusHook is a logrus.Hook for emitting plugin logs through the RPC API for inclusion in the
// server logs.
//
// To configure the default Logrus logger for use with plugin logging, simply invoke:
//
//	pluginapi.ConfigureLogrus(logrus.StandardLogger(), pluginAPIClient)
//
// Alternatively, construct your own logger to pass to pluginapi.ConfigureLogrus.
//
// Field values that are errors, including the one set by WithError, are logged as their
// message plus a "<key>_origin" field with the file and line where a github.com/pkg/errors
// error was created, not as a full stack trace. To log the stack for a rare error, format it
// into a string field yourself; the server cuts each field to LogSettings.MaxFieldSize:
//
//	logrus.WithError(err).WithField("stack", fmt.Sprintf("%+v", err)).Error("failed to get run")
type LogrusHook struct {
	log LogService
}

// NewLogrusHook creates a new instance of LogrusHook.
func NewLogrusHook(log LogService) *LogrusHook {
	return &LogrusHook{
		log: log,
	}
}

// Levels allows LogrusHook to process any log level.
func (lh *LogrusHook) Levels() []logrus.Level {
	return logrus.AllLevels
}

// Fire proxies logrus entries through the plugin API at the appropriate level.
func (lh *LogrusHook) Fire(entry *logrus.Entry) error {
	fields := []any{}
	for key, value := range entry.Data {
		if err, ok := value.(error); ok {
			fields = append(fields, key, err)
			continue
		}
		fields = append(fields, key, fmt.Sprintf("%+v", value))
	}

	if entry.Caller != nil {
		fields = append(fields, "plugin_caller", fmt.Sprintf("%s:%d", entry.Caller.File, entry.Caller.Line))
	}

	switch entry.Level {
	case logrus.PanicLevel, logrus.FatalLevel, logrus.ErrorLevel:
		lh.log.Error(entry.Message, fields...)
	case logrus.WarnLevel:
		lh.log.Warn(entry.Message, fields...)
	case logrus.InfoLevel:
		lh.log.Info(entry.Message, fields...)
	case logrus.DebugLevel, logrus.TraceLevel:
		lh.log.Debug(entry.Message, fields...)
	}

	return nil
}

// ConfigureLogrus configures the given logrus logger with a hook to proxy through the RPC API,
// discarding the default output to avoid duplicating the events across the standard STDOUT proxy.
func ConfigureLogrus(logger *logrus.Logger, client *Client) {
	hook := NewLogrusHook(client.Log)

	// AddHook (not Hooks.Add) takes the logger mutex, so registering the hook is
	// safe against goroutines logging through the same logger concurrently.
	logger.AddHook(hook)
	logger.SetOutput(io.Discard)

	logger.SetReportCaller(true)

	// By default, log everything to the server, and let it decide what gets through.
	logger.SetLevel(logrus.TraceLevel)
}
