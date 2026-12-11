// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package i18n

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocales(t *testing.T) {
	locales := Locales()

	assert.True(t, slices.IsSorted(locales))
	for _, locale := range []string{"en", "de", "ja", "pt-BR", "zh-CN"} {
		assert.Contains(t, locales, locale)
	}
	assert.NotContains(t, locales, "embed")
}

func TestMatchLocale(t *testing.T) {
	for code, want := range map[string]string{
		"en":    "en",
		"de":    "de",
		"DE":    "de",
		"pt-BR": "pt-BR",
		"pt_BR": "pt-BR",
		"pt-br": "pt-BR",
		"zh_cn": "zh-CN",
		"pt":    "pt",
	} {
		got, ok := MatchLocale(code)
		assert.True(t, ok, code)
		assert.Equal(t, want, got, code)
	}

	for _, code := range []string{"", "xx", "de-DE", "en.json", "../en"} {
		_, ok := MatchLocale(code)
		assert.False(t, ok, code)
	}
}

func TestTranslations(t *testing.T) {
	fsys := fstest.MapFS{
		"en.json": {Data: []byte(`[
			{"id": "both", "translation": "English both"},
			{"id": "english_only", "translation": "English only {{.Name}}"},
			{"id": "empty", "translation": "English empty"},
			{"id": "count", "translation": {"one": "{{.Count}} finding", "other": "{{.Count}} findings"}}
		]`)},
		"de.json": {Data: []byte(`[
			{"id": "both", "translation": "Deutsch beide"},
			{"id": "empty", "translation": ""},
			{"id": "count", "translation": {"one": "{{.Count}} Befund", "other": "{{.Count}} Befunde"}}
		]`)},
	}

	t.Run("falls back to English one string at a time", func(t *testing.T) {
		T, err := translations(fsys, "de")
		require.NoError(t, err)

		assert.Equal(t, "Deutsch beide", T("both"))
		assert.Equal(t, "English only Ada", T("english_only", map[string]any{"Name": "Ada"}))
		assert.Equal(t, "English empty", T("empty"))
		assert.Equal(t, "1 Befund", T("count", 1))
		assert.Equal(t, "3 Befunde", T("count", 3))
		assert.Equal(t, "unknown.id", T("unknown.id"))
	})

	t.Run("English", func(t *testing.T) {
		T, err := translations(fsys, "en")
		require.NoError(t, err)

		assert.Equal(t, "English both", T("both"))
		assert.Equal(t, "2 findings", T("count", 2))
	})

	t.Run("a locale with no catalog is an error", func(t *testing.T) {
		_, err := translations(fsys, "fr")
		assert.ErrorContains(t, err, `no translations for locale "fr"`)
	})
}

func TestEveryEmbeddedCatalogLoads(t *testing.T) {
	for _, locale := range Locales() {
		T, err := Translations(locale)
		require.NoError(t, err, locale)
		assert.NotEqual(t, "health.report.title", T("health.report.title"), locale)
	}
}
