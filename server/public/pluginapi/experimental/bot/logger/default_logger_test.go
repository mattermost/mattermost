package logger

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDerivedLoggerDoesNotMutateParentContext(t *testing.T) {
	for name, newLogger := range map[string]func() Logger{
		"default logger": func() Logger { return New(nil) },
		"test logger":    NewTestLogger,
	} {
		t.Run(name, func(t *testing.T) {
			base := newLogger().With(LogContext{"userid": "user1"})

			child := base.With(LogContext{"channelid": "channel1"})
			assert.Equal(t, LogContext{"userid": "user1"}, base.Context())
			assert.Equal(t, LogContext{"userid": "user1", "channelid": "channel1"}, child.Context())

			errorChild := base.WithError(errors.New("boom"))
			assert.Equal(t, LogContext{"userid": "user1"}, base.Context())
			assert.Equal(t, LogContext{"userid": "user1", ErrorKey: "boom"}, errorChild.Context())
		})
	}
}
