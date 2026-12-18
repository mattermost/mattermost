// Copyright (c) 2016-present Mattermost, Inc. All Rights Reserved.
// See License.txt for license information.

package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// extractCommand builds a command carrying the same flags init() registers on
// ExtractCmd, pointed at dir and with the optional source trees left absent.
func extractCommand(dir string) *cobra.Command {
	cmd := &cobra.Command{RunE: extractCmdF}
	cmd.Flags().Bool("skip-dynamic", true, "")
	cmd.Flags().String("portal-dir", "", "")
	cmd.Flags().String("enterprise-dir", filepath.Join(dir, "absent-enterprise"), "")
	cmd.Flags().String("server-dir", dir, "")
	cmd.Flags().String("model-dir", filepath.Join(dir, "absent-model"), "")
	cmd.Flags().String("plugin-dir", filepath.Join(dir, "absent-plugin"), "")
	cmd.Flags().Bool("contributor", false, "")
	cmd.Flags().String("upstream", "", "")

	return cmd
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	require.NoError(t, err, string(out))
}

func writeSource(t *testing.T, dir string, translations []Translation) {
	t.Helper()
	raw, err := json.MarshalIndent(translations, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "i18n", "en.json"), raw, 0600))
}

func readDescriptions(t *testing.T, dir string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "i18n", "en.json"))
	require.NoError(t, err)
	var got []Translation
	require.NoError(t, json.Unmarshal(raw, &got))
	descriptions := map[string]string{}
	for _, translation := range got {
		descriptions[translation.Id] = translation.Description
	}
	return descriptions
}

// A description written for English that has since been reworded may no longer
// fit, so extraction empties it for the author to write again, as the webapp's
// does. The English it was written for is the merge base's, since the server's
// en.json is edited by hand and holds only the new English.
func TestExtractEmptiesDescriptionsOfRewordedStrings(t *testing.T) {
	t.Parallel()

	const description = "Written for the English at the merge base."
	plural := func(one, other string) map[string]any { return map[string]any{"one": one, "other": other} }

	cases := []struct {
		name        string
		base        any
		head        any
		description string
		want        string
	}{
		{name: "unchanged", base: "Channel settings", head: "Channel settings", description: description, want: description},
		{name: "reworded", base: "%v added to the channel by %v.", head: "%v was added to the channel by %v.", description: description, want: ""},
		{name: "case only", base: "Server Connection Address:", head: "Server connection address:", description: description, want: description},
		{name: "punctuation only", base: "Must specify the team ID.", head: "Must specify the team ID", description: description, want: description},
		{name: "whitespace only", base: "Try again later", head: "Try  again later ", description: description, want: description},
		{name: "description already rewritten", base: "Delete the post", head: "Delete the message", description: "Written for the new English.", want: "Written for the new English."},
		{name: "plural form reworded", base: plural("{{.Count}} item", "{{.Count}} items"), head: plural("{{.Count}} entry", "{{.Count}} entries"), description: description, want: ""},
		{name: "plural case only", base: plural("{{.Count}} item", "{{.Count}} items"), head: plural("{{.Count}} Item", "{{.Count}} Items"), description: description, want: description},
	}

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "i18n"), 0700))
	git(t, dir, "init", "-q", "-b", "master")
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test")

	var src strings.Builder
	src.WriteString("package fixture\n\nfunc f() {\n")
	base := make([]Translation, 0, len(cases))
	head := make([]Translation, 0, len(cases)+1)
	for i, c := range cases {
		id := fmt.Sprintf("id.%02d", i)
		fmt.Fprintf(&src, "\ti18n.T(%q)\n", id)
		base = append(base, Translation{Id: id, Translation: c.base, Description: description})
		head = append(head, Translation{Id: id, Translation: c.head, Description: c.description})
	}
	src.WriteString("\ti18n.T(\"added.id\")\n}\n")
	head = append(head, Translation{Id: "added.id", Translation: "New", Description: "Written for a new string."})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "fixture.go"), []byte(src.String()), 0600))

	writeSource(t, dir, base)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	git(t, dir, "checkout", "-q", "-b", "feature")
	writeSource(t, dir, head)

	cmd := extractCommand(dir)
	require.NoError(t, cmd.Flags().Set("upstream", "master"))
	require.NoError(t, extractCmdF(cmd, nil))

	got := readDescriptions(t, dir)
	for i, c := range cases {
		gotDescription, ok := got[fmt.Sprintf("id.%02d", i)]
		require.True(t, ok, c.name)
		assert.Equal(t, c.want, gotDescription, c.name)
	}
	assert.Equal(t, "Written for a new string.", got["added.id"])

	// Extracting again changes nothing: an emptied description stays empty, and
	// the rest are kept.
	require.NoError(t, extractCmdF(cmd, nil))
	assert.Equal(t, got, readDescriptions(t, dir))
}

// Extraction still works where the upstream cannot be found, such as outside a
// git checkout: it says so, and leaves every description as it is.
func TestExtractWarnsWithoutUpstream(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "i18n"), 0700))
	writeSource(t, dir, []Translation{{Id: "kept.id", Translation: "Reworded", Description: "Kept."}})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "fixture.go"), []byte("package fixture\n\nfunc f() { i18n.T(\"kept.id\") }\n"), 0600))

	cmd := extractCommand(dir)
	require.NoError(t, cmd.Flags().Set("upstream", "origin/master"))
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	require.NoError(t, extractCmdF(cmd, nil))

	assert.Contains(t, stderr.String(), "warning: descriptions of reworded strings were left as they are: cannot find where HEAD leaves origin/master")
	assert.Equal(t, map[string]string{"kept.id": "Kept."}, readDescriptions(t, dir))
}

// The description is the whole reason a person edits en.json by hand, so
// extraction has to carry it across rather than rewrite it away. An id the
// source no longer references goes, and a newly referenced one arrives with an
// empty description to fill in.
func TestExtractPreservesDescriptions(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "i18n"), 0700))

	const en = `[
  {
    "id": "dropped.id",
    "translation": "Gone",
    "description": "No longer referenced by any source file."
  },
  {
    "id": "kept.id",
    "translation": "Kept",
    "description": "Where this string appears and how it is used."
  }
]
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "i18n", "en.json"), []byte(en), 0600))

	const src = `package fixture

func f() {
	i18n.T("kept.id")
	i18n.T("added.id")
}
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "fixture.go"), []byte(src), 0600))

	require.NoError(t, extractCmdF(extractCommand(dir), nil))

	raw, err := os.ReadFile(filepath.Join(dir, "i18n", "en.json"))
	require.NoError(t, err)

	var got []Translation
	require.NoError(t, json.Unmarshal(raw, &got))

	descriptions := map[string]string{}
	for _, translation := range got {
		descriptions[translation.Id] = translation.Description
	}

	assert.Equal(t, map[string]string{
		"added.id": "",
		"kept.id":  "Where this string appears and how it is used.",
	}, descriptions)
}

// A description is metadata for translators, so it belongs in en.json and
// nowhere else. Emitting it into a locale file would hand Weblate a field it
// would then have to round-trip.
func TestExtractWritesDescriptionForEveryID(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "i18n"), 0700))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "i18n", "en.json"), []byte("[]\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "fixture.go"), []byte("package fixture\n\nfunc f() { i18n.T(\"added.id\") }\n"), 0600))

	require.NoError(t, extractCmdF(extractCommand(dir), nil))

	raw, err := os.ReadFile(filepath.Join(dir, "i18n", "en.json"))
	require.NoError(t, err)

	assert.JSONEq(t, `[{"id":"added.id","translation":"","description":""}]`, string(raw))
}
