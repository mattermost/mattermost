// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package i18n embeds the server's translations for tools that run without a server.
package i18n

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/mattermost/go-i18n/i18n/bundle"

	"github.com/mattermost/mattermost/server/public/shared/i18n"
)

const defaultLocale = "en"

//go:embed *.json
var catalogs embed.FS

// English is the contents of en.json.
var English = mustReadCatalog(defaultLocale)

func mustReadCatalog(locale string) []byte {
	b, err := catalogs.ReadFile(locale + ".json")
	if err != nil {
		panic(err)
	}
	return b
}

// Locales returns the code of every embedded locale, such as en, de and pt-BR, sorted.
func Locales() []string {
	names, _ := fs.Glob(catalogs, "*.json")
	codes := make([]string, 0, len(names))
	for _, name := range names {
		codes = append(codes, strings.TrimSuffix(name, ".json"))
	}
	slices.Sort(codes)
	return codes
}

// MatchLocale returns the embedded locale code matches, ignoring case and accepting _ for -, so
// pt_br returns pt-BR.
func MatchLocale(code string) (string, bool) {
	code = strings.ReplaceAll(code, "_", "-")
	for _, locale := range Locales() {
		if strings.EqualFold(locale, code) {
			return locale, true
		}
	}
	return "", false
}

// Translations returns a function that translates into locale, an embedded locale code. Like
// the server, it falls back to English for each string the locale doesn't translate.
func Translations(locale string) (i18n.TranslateFunc, error) {
	return translations(catalogs, locale)
}

func translations(fsys fs.FS, locale string) (i18n.TranslateFunc, error) {
	b := bundle.New()
	for _, l := range slices.Compact([]string{defaultLocale, locale}) {
		name := l + ".json"
		buf, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("no translations for locale %q: %w", l, err)
		}
		if err := b.ParseTranslationFileBytes(name, buf); err != nil {
			return nil, fmt.Errorf("failed to parse %s: %w", name, err)
		}
	}

	translate, err := b.Tfunc(locale)
	if err != nil {
		return nil, err
	}
	english, err := b.Tfunc(defaultLocale)
	if err != nil {
		return nil, err
	}
	return func(translationID string, args ...any) string {
		if translated := translate(translationID, args...); translated != translationID {
			return translated
		}
		return english(translationID, args...)
	}, nil
}
