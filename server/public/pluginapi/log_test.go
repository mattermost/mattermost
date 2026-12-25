package pluginapi_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/mattermost/mattermost/server/public/pluginapi"
)

func TestLogServiceTrace(t *testing.T) {
	testCases := []struct {
		name          string
		serverVersion string
		expectedCall  string
	}{
		{"server 12.4 logs at trace", "12.4.0", "LogTrace"},
		{"newer server logs at trace", "13.0.1", "LogTrace"},
		{"older server falls back to debug", "12.3.0", "LogDebug"},
		{"unparseable server version falls back to debug", "", "LogDebug"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			api := &plugintest.API{}
			defer api.AssertExpectations(t)
			api.On("GetServerVersion").Return(tc.serverVersion).Once()
			api.On(tc.expectedCall, "message", "key", "value").Times(3)
			client := pluginapi.NewClient(api, &plugintest.Driver{})

			for range 3 {
				client.Log.Trace("message", "key", "value")
			}
		})
	}

	t.Run("concurrent calls fetch the server version once", func(t *testing.T) {
		api := &plugintest.API{}
		defer api.AssertExpectations(t)
		api.On("GetServerVersion").Return("12.4.0").Once()
		api.On("LogTrace", "message").Times(40)
		client := pluginapi.NewClient(api, &plugintest.Driver{})

		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				for range 10 {
					client.Log.Trace("message")
				}
			})
		}
		wg.Wait()

		api.AssertNotCalled(t, "LogDebug", mock.Anything)
	})
}
