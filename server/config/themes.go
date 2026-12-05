// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"net/http"
	"slices"
	"strings"
	"unicode"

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
		switch key {
		case "denim", "sapphire", "quartz", "indigo", "onyx":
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
	// The webapp receives one comma-separated list and trims each entry with
	// String.trim(), which treats the BOM, but not NEXT LINE, as whitespace.
	var keys []string
	for name := range strings.SplitSeq(strings.Join(themes, ","), ",") {
		name = strings.TrimFunc(name, func(r rune) bool {
			return r == '\uFEFF' || (r != '\u0085' && unicode.IsSpace(r))
		})
		if name != "" {
			keys = append(keys, strings.Map(lowerASCII, name))
		}
	}
	return keys
}

func lowerASCII(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}
