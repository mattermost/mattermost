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

func TestValidateDefaultSchemeThemesChange(t *testing.T) {
	active := &model.Config{ThemeSettings: model.ThemeSettings{DefaultLightTheme: new("onyx"), DefaultDarkTheme: new("legacy")}}
	require.Nil(t, ValidateDefaultSchemeThemesChange(active, nil))

	for _, tc := range []struct {
		name  string
		light *string
		dark  *string
		errID string
	}{
		{"unset", new(""), new(""), ""},
		{"absent from a patch", nil, nil, ""},
		{"light and dark presets", new("quartz"), new("indigo"), ""},
		{"names are case-insensitive", new(" Sapphire "), new("ONYX"), ""},
		{"unchanged invalid values still save", new("onyx"), new("legacy"), ""},
		{"dark preset as the light default", new("indigo"), new("onyx"), "app.save_config.default_light_theme.app_error"},
		{"light preset as the dark default", new("denim"), new("quartz"), "app.save_config.default_dark_theme.app_error"},
		{"unknown light theme", new("default"), nil, "app.save_config.default_light_theme.app_error"},
		{"unknown dark theme", nil, new("mattermost dark"), "app.save_config.default_dark_theme.app_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &model.Config{ThemeSettings: model.ThemeSettings{DefaultLightTheme: tc.light, DefaultDarkTheme: tc.dark}}
			err := ValidateDefaultSchemeThemesChange(active, cfg)
			if tc.errID == "" {
				require.Nil(t, err)
				return
			}
			require.NotNil(t, err)
			require.Equal(t, tc.errID, err.Id)
			require.Equal(t, http.StatusBadRequest, err.StatusCode)
		})
	}

	require.Nil(t, ValidateDefaultSchemeThemesChange(nil, &model.Config{ThemeSettings: model.ThemeSettings{DefaultLightTheme: new("denim")}}))
}
