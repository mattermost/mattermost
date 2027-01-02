// Copyright (c) 2019-present Mattermost, Inc. All Rights Reserved.
// See License for license information.

package logger

import (
	"fmt"
	"time"

	"github.com/mattermost/mattermost/server/public/pluginapi/experimental/common"
)

type defaultLogger struct {
	logContext LogContext
	logAPI     common.LogAPI
}

/*
New creates a new logger.

- api: LogAPI implementation
*/
func New(api common.LogAPI) Logger {
	l := &defaultLogger{
		logAPI: api,
	}
	return l
}

func (l *defaultLogger) With(logContext LogContext) Logger {
	newLogger := *l
	newLogger.logContext = merge(l.logContext, logContext)
	return &newLogger
}

func (l *defaultLogger) WithError(err error) Logger {
	if err == nil {
		return l
	}
	return l.With(LogContext{ErrorKey: err.Error()})
}

// Context returns a copy of the logger context. Changes to it do not affect the logger.
func (l *defaultLogger) Context() LogContext {
	return measure(l.logContext)
}

func (l *defaultLogger) Timed() Logger {
	return l.With(LogContext{
		timed: time.Now(),
	})
}

func (l *defaultLogger) Debugf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	l.logAPI.LogDebug(message, toKeyValuePairs(l.Context())...)
}

func (l *defaultLogger) Errorf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	l.logAPI.LogError(message, toKeyValuePairs(l.Context())...)
}

func (l *defaultLogger) Infof(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	l.logAPI.LogInfo(message, toKeyValuePairs(l.Context())...)
}

func (l *defaultLogger) Warnf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	l.logAPI.LogWarn(message, toKeyValuePairs(l.Context())...)
}
