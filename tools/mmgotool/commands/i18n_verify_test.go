// Copyright (c) 2016-present Mattermost, Inc. All Rights Reserved.
// See License.txt for license information.

package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeCatalog writes one locale file into dir and returns its path.
func writeCatalog(t *testing.T, dir, name, body string) string {
	t.Helper()

	p := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(p, []byte(body), 0600))

	return p
}

// canonical re-encodes a catalog body as JSONMarshal writes it, so a case can be
// written compactly and still pass the canonical-form check. A body that does
// not decode is returned unchanged, for the cases that test exactly that.
func canonical(t *testing.T, body string) string {
	t.Helper()

	var list []Item
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		return body
	}
	out, err := JSONMarshal(list)
	require.NoError(t, err)

	return string(out)
}

// source parses an en.json body into the items a catalog is checked against.
func source(t *testing.T, en string) map[string]Item {
	t.Helper()

	items, err := loadItems([]byte(en))
	require.NoError(t, err)

	return items
}

func TestVerifyLocale(t *testing.T) {
	t.Parallel()

	// A pluralized source and a plain source, so each case can pick the shape
	// it needs without restating the catalog.
	const enPlural = `[{"id":"a.b","translation":{"one":"{{.User}} is here","other":"{{.User}} are here"}}]`
	const enPlain = `[{"id":"a.b","translation":"{{.User}} is here"}]`

	testCases := []struct {
		name           string
		localeName     string
		en             string
		locale         string
		warnMissingIDs bool
		problem        string // substring expected in problems, "" for none
		warning        string // substring expected in warnings, "" for none
	}{
		{
			name:       "clean plain catalog",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":"{{.User}} est ici"}]`,
		},
		{
			name:       "clean pluralized catalog",
			localeName: "fr.json",
			en:         enPlural,
			locale:     `[{"id":"a.b","translation":{"one":"{{.User}} est ici","other":"{{.User}} sont ici"}}]`,
		},

		// The runtime loader is the first gate: whatever it rejects at server
		// startup has to be rejected here.
		{
			name:       "loader rejects invalid JSON",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b",`,
			problem:    "rejected by the runtime translation loader",
		},
		{
			name:       "loader rejects an unparseable template",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":"{{.User est ici"}]`,
			problem:    "rejected by the runtime translation loader",
		},

		// Id parity.
		{
			name:       "missing id is an error by default",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[]`,
			problem:    "a.b: missing id",
		},
		{
			name:           "missing id is a warning under warn-missing-ids",
			localeName:     "fr.json",
			en:             enPlain,
			locale:         `[]`,
			warnMissingIDs: true,
			warning:        "a.b: missing id",
		},
		{
			name:       "extra id not in en.json is a warning",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":"{{.User}} est ici"},{"id":"z.z","translation":"orphelin"}]`,
			warning:    "z.z: extra id not in en.json",
		},

		// Right-to-left locales.
		{
			name:       "horizontal arrow in a right-to-left locale is a warning",
			localeName: "fa.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":"{{.User}} → اینجاست"}]`,
			warning:    "a.b: horizontal arrow in a right-to-left locale",
		},
		{
			name:       "horizontal arrow in a plural form of a right-to-left locale is a warning",
			localeName: "fa.json",
			en:         `[{"id":"a.b","translation":{"one":"{{.Count}} item","other":"{{.Count}} items"}}]`,
			locale:     `[{"id":"a.b","translation":{"one":"{{.Count}} مورد ←","other":"{{.Count}} مورد"}}]`,
			warning:    "a.b: horizontal arrow in a right-to-left locale",
		},
		{
			name:       "horizontal arrow in a left-to-right locale is fine",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":"{{.User}} → ici"}]`,
		},
		{
			name:       "vertical arrow in a right-to-left locale is fine",
			localeName: "fa.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":"{{.User}} ↑ اینجاست"}]`,
		},

		// Template tokens. An unknown one renders "<no value>"; a dropped one
		// quietly loses the value it was meant to show.
		{
			name:       "unknown template token",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":"{{.User}} est ici, {{.Extra}}"}]`,
			problem:    `unknown template token {{.Extra}} not present in source`,
		},
		{
			name:       "dropped template token",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":"quelqu'un est ici"}]`,
			problem:    `source template token {{.User}} is missing from the translation`,
		},
		{
			name:       "a token in any plural form counts as present",
			localeName: "fr.json",
			en:         enPlural,
			locale:     `[{"id":"a.b","translation":{"one":"{{.User}} est ici","other":"ils sont ici"}}]`,
		},

		// Plural shape against en.json.
		{
			name:       "demoting a pluralized source to a single string",
			localeName: "fr.json",
			en:         enPlural,
			locale:     `[{"id":"a.b","translation":"{{.User}} sont ici"}]`,
			problem:    "en.json pluralises this id but the translation is a single string",
		},
		{
			name:       "promoting a plain source to a plural is allowed",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":{"one":"{{.User}} est ici","other":"{{.User}} sont ici"}}]`,
		},
		{
			name:       "categories are checked on a promoted plural too",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":{"one":"{{.User}} est ici","many":"x","other":"{{.User}} sont ici"}}]`,
			problem:    `plural category "many" is not used by this locale`,
		},

		// CLDR categories for the locale.
		{
			name:       "missing a category the locale requires",
			localeName: "ro.json",
			en:         enPlural,
			locale:     `[{"id":"a.b","translation":{"one":"{{.User}} e aici","other":"{{.User}} sunt aici"}}]`,
			problem:    `missing plural category "few"`,
		},
		{
			name:       "a category the locale does not use",
			localeName: "ja.json",
			en:         enPlural,
			locale:     `[{"id":"a.b","translation":{"one":"{{.User}}","other":"{{.User}}"}}]`,
			problem:    `plural category "one" is not used by this locale`,
		},

		// An empty translation renders the raw translation id, exactly as a
		// missing id does, so it is reported for the same reason and under the
		// same flag.
		{
			name:       "empty translation is an error by default",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":""}]`,
			problem:    "a.b: empty translation",
		},
		{
			name:           "empty translation is still an error under warn-missing-ids",
			localeName:     "fr.json",
			en:             enPlain,
			locale:         `[{"id":"a.b","translation":""}]`,
			warnMissingIDs: true,
			problem:        "a.b: empty translation",
		},
		{
			name:       "whitespace-only translation is an error by default",
			localeName: "fr.json",
			en:         enPlain,
			locale:     `[{"id":"a.b","translation":" "}]`,
			problem:    "a.b: empty translation",
		},

		// An empty form renders the raw translation id, so it is worse than no
		// translation at all.
		{
			name:       "empty plural form",
			localeName: "fr.json",
			en:         enPlural,
			locale:     `[{"id":"a.b","translation":{"one":"{{.User}} est ici","other":""}}]`,
			problem:    `plural category "other" is empty, which renders the raw translation id`,
		},
		{
			name:       "whitespace-only plural form",
			localeName: "fr.json",
			en:         enPlural,
			locale:     `[{"id":"a.b","translation":{"one":"{{.User}} est ici","other":"   "}}]`,
			problem:    `plural category "other" is empty, which renders the raw translation id`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			problems, warnings := verifyLocale(tc.localeName, []byte(canonical(t, tc.locale)), source(t, tc.en), tc.warnMissingIDs)

			if tc.problem == "" {
				assert.Empty(t, problems, "expected no problems")
			} else {
				assert.Contains(t, strings.Join(problems, "\n"), tc.problem)
			}

			if tc.warning == "" {
				assert.Empty(t, warnings, "expected no warnings")
			} else {
				assert.Contains(t, strings.Join(warnings, "\n"), tc.warning)
			}
		})
	}
}

// The runtime loader rejects these before any of the catalog checks run, which
// is what makes the "no CLDR plural spec" branch unreachable: it derives the
// language with language.Parse, which only yields one when a plural spec exists
// for the same tag.
func TestVerifyLocaleUnknownLocale(t *testing.T) {
	t.Parallel()

	const catalog = `[{"id":"a.b","translation":"hi"}]`

	for _, name := range []string{"xx.json", "notes.json", "README.json"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			problems, _ := verifyLocale(name, []byte(catalog), source(t, catalog), false)
			assert.Contains(t, strings.Join(problems, "\n"), "rejected by the runtime translation loader")
		})
	}
}

func TestVerifyLocaleDuplicateID(t *testing.T) {
	t.Parallel()

	body := canonical(t, `[{"id":"a.b","translation":"Un"},{"id":"a.b","translation":"Un"}]`)
	problems, _ := verifyLocale("fr.json", []byte(body), source(t, `[{"id":"a.b","translation":"One"}]`), false)
	assert.Contains(t, problems, "fr.json: a.b: duplicate id; the loader keeps only one")
}

func TestVerifyLocaleCanonicalForm(t *testing.T) {
	t.Parallel()

	const compact = `[{"id":"a.b","translation":"Bonjour"}]`
	items := source(t, `[{"id":"a.b","translation":"Hello"}]`)

	for name, body := range map[string]string{
		"compact":             compact,
		"four-space indent":   "[\n    {\n        \"id\": \"a.b\",\n        \"translation\": \"Bonjour\"\n    }\n]\n",
		"no trailing newline": strings.TrimSuffix(canonical(t, compact), "\n"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			problems, _ := verifyLocale("fr.json", []byte(body), items, false)
			assert.Contains(t, strings.Join(problems, "\n"), "fr.json: not in canonical form")
		})
	}

	t.Run("canonical", func(t *testing.T) {
		t.Parallel()

		problems, _ := verifyLocale("fr.json", []byte(canonical(t, compact)), items, false)
		assert.Empty(t, problems)
	})
}

// Each file is loaded into its own bundle, so a defect in one locale can never
// be masked by another having already been loaded, in either order.
func TestVerifyLocaleIsOrderIndependent(t *testing.T) {
	t.Parallel()

	const en = `[{"id":"a.b","translation":{"one":"{{.User}} is here","other":"{{.User}} are here"}}]`
	const good = `[{"id":"a.b","translation":{"one":"{{.User}} ist da","other":"{{.User}} sind da"}}]`
	const bad = `[{"id":"a.b","translation":{"one":"{{.User}} est ici","other":""}}]`

	items := source(t, en)

	badFirst, _ := verifyLocale("fr.json", []byte(bad), items, false)
	_, _ = verifyLocale("de.json", []byte(good), items, false)
	badSecond, _ := verifyLocale("fr.json", []byte(bad), items, false)

	assert.NotEmpty(t, badFirst)
	assert.Equal(t, badFirst, badSecond, "the same file must report the same problems regardless of what was checked before it")
}

func TestVerifyCmd(t *testing.T) {
	t.Parallel()

	// setup builds a server-dir whose i18n/ holds en.json, one locale, and the
	// entries the walk is meant to ignore.
	setup := func(t *testing.T, locale string) string {
		t.Helper()

		serverDir := t.TempDir()
		dir := filepath.Join(serverDir, "i18n")
		require.NoError(t, os.MkdirAll(dir, 0700))
		writeCatalog(t, dir, "en.json", `[{"id":"a.b","translation":"{{.User}} is here"}]`)
		writeCatalog(t, dir, "fr.json", canonical(t, locale))

		// Neither of these is a locale catalog, and neither may be walked.
		writeCatalog(t, dir, "README.md", "not a catalog")
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "nested"), 0700))
		writeCatalog(t, filepath.Join(dir, "nested"), "de.json", `[{"id":"nope","translation":"x"}]`)

		return serverDir
	}

	run := func(t *testing.T, serverDir string, args ...string) error {
		t.Helper()

		cmd := *VerifyCmd
		cmd.SetArgs(args)
		cmd.SetOut(os.NewFile(0, os.DevNull))
		return verifyCmdF(&cmd, nil)
	}

	t.Run("a clean catalog passes, and non-catalog entries are skipped", func(t *testing.T) {
		t.Parallel()

		serverDir := setup(t, `[{"id":"a.b","translation":"{{.User}} est ici"}]`)
		require.NoError(t, VerifyCmd.Flags().Set("server-dir", serverDir))
		require.NoError(t, VerifyCmd.Flags().Set("warn-missing-ids", "false"))

		// A walked README.md or nested/de.json would surface as an extra id.
		assert.NoError(t, run(t, serverDir))
	})

	t.Run("a defect fails the command", func(t *testing.T) {
		serverDir := setup(t, `[{"id":"a.b","translation":"{{.Nope}} est ici"}]`)
		require.NoError(t, VerifyCmd.Flags().Set("server-dir", serverDir))
		require.NoError(t, VerifyCmd.Flags().Set("warn-missing-ids", "false"))

		err := run(t, serverDir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error(s) across 1 locale files")
	})

	t.Run("a stray json file is reported", func(t *testing.T) {
		serverDir := setup(t, `[{"id":"a.b","translation":"{{.User}} est ici"}]`)
		writeCatalog(t, filepath.Join(serverDir, "i18n"), "notes.json", "{not even json")
		require.NoError(t, VerifyCmd.Flags().Set("server-dir", serverDir))
		require.NoError(t, VerifyCmd.Flags().Set("warn-missing-ids", "false"))

		err := run(t, serverDir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error(s) across 2 locale files")
	})

	t.Run("a source catalog the loader rejects fails the command", func(t *testing.T) {
		serverDir := t.TempDir()
		dir := filepath.Join(serverDir, "i18n")
		require.NoError(t, os.MkdirAll(dir, 0700))
		writeCatalog(t, dir, "en.json", `[{"id":"a.b","translation":"{{.User is here"}]`)
		writeCatalog(t, dir, "fr.json", `[{"id":"a.b","translation":"{{.User}} est ici"}]`)
		require.NoError(t, VerifyCmd.Flags().Set("server-dir", serverDir))
		require.NoError(t, VerifyCmd.Flags().Set("warn-missing-ids", "false"))

		err := run(t, serverDir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "rejected by the runtime translation loader")
	})

	t.Run("source-only skips the locale catalogs but still loads the source", func(t *testing.T) {
		serverDir := setup(t, `[{"id":"a.b","translation":"{{.Nope}} est ici"}]`)
		require.NoError(t, VerifyCmd.Flags().Set("server-dir", serverDir))
		require.NoError(t, VerifyCmd.Flags().Set("warn-missing-ids", "false"))
		require.NoError(t, VerifyCmd.Flags().Set("source-only", "true"))
		t.Cleanup(func() {
			require.NoError(t, VerifyCmd.Flags().Set("source-only", "false"))
		})

		assert.NoError(t, run(t, serverDir))

		writeCatalog(t, filepath.Join(serverDir, "i18n"), "en.json", `[{"id":"a.b","translation":"{{.User is here"}]`)
		err := run(t, serverDir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "rejected by the runtime translation loader")
	})

	// The symlink target is a loadable catalog, so root is the only thing that
	// can fail this.
	t.Run("a catalog symlinked out of the translation directory is refused", func(t *testing.T) {
		serverDir := setup(t, `[{"id":"a.b","translation":"{{.User}} est ici"}]`)
		outside := writeCatalog(t, t.TempDir(), "de.json", `[{"id":"a.b","translation":"{{.User}} ist da"}]`)
		require.NoError(t, os.Symlink(outside, filepath.Join(serverDir, "i18n", "de.json")))
		require.NoError(t, VerifyCmd.Flags().Set("server-dir", serverDir))
		require.NoError(t, VerifyCmd.Flags().Set("warn-missing-ids", "false"))

		err := run(t, serverDir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error(s) across 2 locale files")
	})

	t.Run("a missing translation directory is reported against the path", func(t *testing.T) {
		require.NoError(t, VerifyCmd.Flags().Set("server-dir", filepath.Join(t.TempDir(), "nope")))
		require.NoError(t, VerifyCmd.Flags().Set("warn-missing-ids", "false"))

		err := run(t, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to open translation directory")
	})
}

func TestRemoveEmptyTranslations(t *testing.T) {
	items := []Item{
		{ID: "empty", Translation: json.RawMessage(`""`)},
		{ID: "space", Translation: json.RawMessage(`" "`)},
		{ID: "whitespace", Translation: json.RawMessage(`"\n\t "`)},
		{ID: "text", Translation: json.RawMessage(`"Bonjour"`)},
		{ID: "plural", Translation: json.RawMessage(`{"one":"","other":"x"}`)},
	}

	kept, count := removeEmptyTranslations(items)

	assert.Equal(t, 3, count)
	ids := make([]string, 0, len(kept))
	for _, item := range kept {
		ids = append(ids, item.ID)
	}
	assert.Equal(t, []string{"text", "plural"}, ids)
}

// The translation pipeline checks server plural maps in Node, against its own
// copy of go-i18n's table, i18n/scripts/lib/server_plurals.json. The copy has
// to say what go-i18n says for every server locale.
func TestServerPluralTableMatchesGoI18n(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "i18n", "scripts", "lib", "server_plurals.json"))
	require.NoError(t, err)
	var table map[string][]string
	require.NoError(t, json.Unmarshal(raw, &table))

	files, err := filepath.Glob(filepath.Join(root, "server", "i18n", "*.json"))
	require.NoError(t, err)
	locales := map[string]bool{}
	for _, f := range files {
		locale := strings.TrimSuffix(filepath.Base(f), ".json")
		if locale == "en" {
			continue
		}
		locales[locale] = true

		var want []string
		for c := range pluralCategories(locale) {
			want = append(want, string(c))
		}
		assert.ElementsMatch(t, want, table[locale], "server_plurals.json: %s", locale)
	}
	for locale := range table {
		assert.True(t, locales[locale], "server_plurals.json: %s has no server catalog", locale)
	}
}
