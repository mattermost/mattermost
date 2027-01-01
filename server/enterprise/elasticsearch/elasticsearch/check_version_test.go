// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package elasticsearch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	elastic "github.com/elastic/go-elasticsearch/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/search"
)

func newTestClient(t *testing.T, handler http.Handler) *elastic.TypedClient {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	client, err := elastic.NewTypedClient(elastic.Config{
		Addresses: []string{ts.URL},
	})
	require.NoError(t, err)
	return client
}

func infoHandler(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		fmt.Fprintf(w, `{"cluster_name":"test","version":{"number":%q,"build_flavor":"default","build_hash":"abc","build_date":"2024-01-01","build_snapshot":false,"build_type":"docker","lucene_version":"9.0.0","minimum_wire_compatibility_version":"7.0.0","minimum_index_compatibility_version":"7.0.0"}}`, version)
	}
}

func TestCheckVersion(t *testing.T) {
	tests := []struct {
		name            string
		version         string
		wantVersion     string
		wantMajor       int
		wantErrID       string
		wantUnsupported bool
	}{
		{
			name:        "ES 8 is supported",
			version:     "8.9.0",
			wantVersion: "8.9.0",
			wantMajor:   8,
		},
		{
			name:        "ES 9 is supported",
			version:     "9.0.0",
			wantVersion: "9.0.0",
			wantMajor:   9,
		},
		{
			name:            "ES 7 is too old, but allowed",
			version:         "7.17.0",
			wantVersion:     "7.17.0",
			wantMajor:       7,
			wantUnsupported: true,
		},
		{
			name:            "ES 10 is too new, but allowed",
			version:         "10.0.0",
			wantVersion:     "10.0.0",
			wantMajor:       10,
			wantUnsupported: true,
		},
		{
			name:      "invalid version string",
			version:   "invalid",
			wantErrID: "ent.elasticsearch.start.parse_server_version.app_error",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			logger := mlog.CreateConsoleTestLogger(t)
			var buf mlog.Buffer
			require.NoError(t, mlog.AddWriterTarget(logger, &buf, true, mlog.LvlError))

			client := newTestClient(t, infoHandler(tc.version))
			version, major, appErr := checkVersion(context.Background(), client, logger)
			require.NoError(t, logger.Flush())

			if tc.wantErrID != "" {
				require.NotNil(t, appErr)
				assert.Equal(t, tc.wantErrID, appErr.Id)
				return
			}

			require.Nil(t, appErr)
			assert.Equal(t, tc.wantVersion, version)
			assert.Equal(t, tc.wantMajor, major)
			if tc.wantUnsupported {
				assert.Contains(t, buf.String(), "Unsupported Elasticsearch version")
				assert.Contains(t, buf.String(), fmt.Sprintf(`"version":%q`, tc.wantVersion))
				assert.Contains(t, buf.String(), `"min_version":8`)
				assert.Contains(t, buf.String(), `"max_version":9`)
			} else {
				assert.Empty(t, buf.String())
			}
		})
	}
}

func TestCheckVersionConnectionError(t *testing.T) {
	ts := httptest.NewServer(http.NotFoundHandler())
	ts.Close() // close immediately to force connection error

	client, err := elastic.NewTypedClient(elastic.Config{
		Addresses:  []string{ts.URL},
		MaxRetries: 0,
	})
	require.NoError(t, err)

	_, _, appErr := checkVersion(context.Background(), client, mlog.CreateConsoleTestLogger(t))
	require.NotNil(t, appErr)
	assert.Equal(t, "ent.elasticsearch.start.get_server_version.app_error", appErr.Id)
}

// The health check judges support packets by its own copy of each release's range. Master reports
// the last branched release until its version is bumped, so a later release's entry also matches.
func TestVersionRangeMatchesHealthCheck(t *testing.T) {
	assert.Contains(t, search.SupportedMajors(model.ElasticsearchSettingsESBackend, model.CurrentVersion),
		search.MajorRange{Min: elasticsearchMinVersion, Max: elasticsearchMaxVersion},
		"add a searchSupportTable entry in platform/shared/healthcheck/rules/search for the release that ships this range")
}
