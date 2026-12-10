// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadFromURL(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	app := th.App
	app.Config().PluginSettings.AllowInsecureDownloadURL = new(true)

	// To keep track of how many times an endpoint is retried. This needs to be reset
	// for each test run.
	retries := 0

	mux := http.NewServeMux()
	mux.HandleFunc("/succeeds-after-retry", func(w http.ResponseWriter, r *http.Request) {
		if retries < 2 {
			http.Error(w, "Request Timed out", http.StatusGatewayTimeout)
			retries++
			return
		}

		_, _ = w.Write([]byte("Your request is successful."))
	})

	mux.HandleFunc("/fails-forever", func(w http.ResponseWriter, r *http.Request) {
		retries++
		http.Error(w, "This would fail forever", http.StatusInternalServerError)
	})

	mux.HandleFunc("/not-found", func(w http.ResponseWriter, r *http.Request) {
		retries++
		http.NotFound(w, r)
	})

	mux.HandleFunc("/rate-limited-then-succeeds", func(w http.ResponseWriter, r *http.Request) {
		if retries < 1 {
			retries++
			http.Error(w, "Slow down", http.StatusTooManyRequests)
			return
		}

		_, _ = w.Write([]byte("Your request is successful."))
	})

	testServer := httptest.NewServer(mux)

	tests := []struct {
		name            string
		downloadURL     string
		wantErr         bool
		expectedRetries int
	}{
		{
			name:            "Should succeed after two retries",
			downloadURL:     fmt.Sprintf("%s/succeeds-after-retry", testServer.URL),
			wantErr:         false,
			expectedRetries: 2,
		},
		{
			name:            "Should not retry forever",
			downloadURL:     fmt.Sprintf("%s/fails-forever", testServer.URL),
			wantErr:         true,
			expectedRetries: 6,
		},
		{
			name:            "Should not retry a client error",
			downloadURL:     fmt.Sprintf("%s/not-found", testServer.URL),
			wantErr:         true,
			expectedRetries: 1,
		},
		{
			name:            "Should retry when rate limited",
			downloadURL:     fmt.Sprintf("%s/rate-limited-then-succeeds", testServer.URL),
			wantErr:         false,
			expectedRetries: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			retries = 0 // reset the retires
			_, err := th.App.DownloadFromURL(tt.downloadURL)

			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.expectedRetries, retries)
		})
	}
}
