// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"net/http"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

// ValidateAllowedThemesChange rejects a new restriction with no built-in themes.
// It applies on save, not on load: older configurations may contain unknown names.
func ValidateAllowedThemesChange(active, proposed *model.Config) *model.AppError {
	if proposed == nil || len(proposed.ThemeSettings.AllowedThemes) == 0 {
		return nil
	}
	var previous []string
	if active != nil {
		previous = active.ThemeSettings.AllowedThemes
	}
	themes := proposed.ThemeSettings.AllowedThemes
	if slices.Equal(previous, themes) {
		return nil
	}
	keys := themeKeys(themes)
	for _, key := range keys {
		if slices.Contains(model.LightThemePresets, key) || slices.Contains(model.DarkThemePresets, key) {
			return nil
		}
	}
	// A blank list is unrestricted. A legacy list may also be resubmitted
	// with whitespace and empty entries removed by the System Console.
	if len(keys) == 0 || slices.Equal(keys, themeKeys(previous)) {
		return nil
	}
	return model.NewAppError("ValidateAllowedThemesChange", "app.save_config.allowed_themes.app_error", nil, "", http.StatusBadRequest)
}

func themeKeys(themes []string) []string {
	var keys []string
	for name := range strings.SplitSeq(strings.Join(themes, ","), ",") {
		if name = strings.TrimSpace(name); name != "" {
			keys = append(keys, strings.ToLower(name))
		}
	}
	return keys
}
