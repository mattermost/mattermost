// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestValidateAllowedThemesChange(t *testing.T) {
	active := &model.Config{ThemeSettings: model.ThemeSettings{AllowedThemes: []string{" legacy ", ""}}}
	require.Nil(t, ValidateAllowedThemesChange(active, nil))

	for _, tc := range []struct {
		name    string
		themes  []string
		invalid bool
	}{
		{"empty list", []string{}, false},
		{"only separators and whitespace", []string{"", " , \t", " "}, false},
		{"denim", []string{" Denim "}, false},
		{"sapphire", []string{"SAPPHIRE"}, false},
		{"quartz", []string{"quartz"}, false},
		{"indigo", []string{"indigo"}, false},
		{"mixed recognized and unknown", []string{"unknown", "  ONYX "}, false},
		{"comma-separated array entry", []string{"unknown, Sapphire"}, false},
		{"unchanged legacy list", []string{" legacy ", ""}, false},
		{"legacy list after console formatting", []string{"legacy"}, false},
		{"changed all-unknown list", []string{"default", "", "missing"}, true},
		{"dotted capital I is not ASCII I", []string{"İNDİGO"}, true},
		{"webapp trims a BOM", []string{"\uFEFFonyx"}, false},
		{"webapp does not trim NEXT LINE", []string{"\u0085onyx"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &model.Config{ThemeSettings: model.ThemeSettings{AllowedThemes: tc.themes}}
			err := ValidateAllowedThemesChange(active, cfg)
			if tc.invalid {
				require.NotNil(t, err)
				require.Equal(t, "app.save_config.allowed_themes.app_error", err.Id)
				require.Equal(t, http.StatusBadRequest, err.StatusCode)
			} else {
				require.Nil(t, err)
			}
		})
	}
}
