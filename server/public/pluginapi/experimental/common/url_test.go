// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package common

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/mattermost/mattermost/server/public/pluginapi"
)

func TestGetPluginURL(t *testing.T) {
	bundlePath := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bundlePath, "plugin.json"), []byte(`{"id": "com.example.plugin"}`), 0600))

	for name, tc := range map[string]struct {
		siteURL  *string
		expected string
	}{
		"nil site URL":           {siteURL: nil, expected: ""},
		"empty site URL":         {siteURL: model.NewPointer(""), expected: "/plugins/com.example.plugin"},
		"host only":              {siteURL: model.NewPointer("http://localhost:8065"), expected: "http://localhost:8065/plugins/com.example.plugin"},
		"trailing slash":         {siteURL: model.NewPointer("https://example.com/"), expected: "https://example.com/plugins/com.example.plugin"},
		"subpath":                {siteURL: model.NewPointer("https://example.com/mm"), expected: "https://example.com/mm/plugins/com.example.plugin"},
		"subpath with slashes":   {siteURL: model.NewPointer("https://example.com/mm//"), expected: "https://example.com/mm/plugins/com.example.plugin"},
		"unparseable site URL":   {siteURL: model.NewPointer("http://[::1"), expected: ""},
		"query stays after path": {siteURL: model.NewPointer("https://example.com/mm?a=b"), expected: "https://example.com/mm/plugins/com.example.plugin?a=b"},
	} {
		t.Run(name, func(t *testing.T) {
			api := &plugintest.API{}
			defer api.AssertExpectations(t)

			config := &model.Config{}
			config.ServiceSettings.SiteURL = tc.siteURL
			api.On("GetConfig").Return(config)
			if tc.expected != "" {
				api.On("GetBundlePath").Return(bundlePath, nil)
			}

			assert.Equal(t, tc.expected, GetPluginURL(pluginapi.NewClient(api, nil)))
		})
	}
}
