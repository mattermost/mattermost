// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testModules = map[string]string{
	"github.com/mattermost/mattermost/server/v8": "server",
	"github.com/mattermost/enterprise":           "enterprise",
}

const testProfile = `mode: atomic
github.com/mattermost/mattermost/server/v8/channels/app/authpolicy/eval.go:10.2,12.3 2 1
github.com/mattermost/mattermost/server/v8/channels/app/authpolicy/eval.go:14.2,15.3 2 0
github.com/mattermost/mattermost/server/v8/channels/app/login.go:100.2,101.3 1 5
github.com/mattermost/mattermost/server/v8/channels/app/login.go:103.2,104.3 1 0
github.com/mattermost/enterprise/oauth/openid/openid.go:5.2,6.3 1 1
github.com/other/module/x.go:1.1,2.2 1 1
`

func testCoverage(t *testing.T, profiles ...string) coverage {
	t.Helper()
	cov := coverage{}
	for _, p := range profiles {
		require.NoError(t, cov.add(strings.NewReader(p), testModules))
	}
	return cov
}

func TestRepoPath(t *testing.T) {
	for in, want := range map[string]string{
		"github.com/mattermost/mattermost/server/v8/channels/app/login.go": "server/channels/app/login.go",
		"github.com/mattermost/enterprise/saml/saml.go":                    "enterprise/saml/saml.go",
	} {
		got, ok := repoPath(in, testModules)
		require.True(t, ok)
		assert.Equal(t, want, got)
	}
	_, ok := repoPath("github.com/mattermost/enterprisex/a.go", testModules)
	assert.False(t, ok)
}

func TestCoverageMerge(t *testing.T) {
	second := "mode: atomic\ngithub.com/mattermost/mattermost/server/v8/channels/app/login.go:103.2,104.3 1 3\n"
	cov := testCoverage(t, testProfile, second)
	assert.Equal(t, pct{covered: 2, total: 2}, cov.file("server/channels/app/login.go"), "a block run in any shard is covered")
	assert.NotContains(t, cov, "x.go")

	err := cov.add(strings.NewReader("garbage\n"), testModules)
	assert.Error(t, err)
}

func TestParseDiff(t *testing.T) {
	diff := `diff --git a/server/channels/app/login.go b/server/channels/app/login.go
--- a/server/channels/app/login.go
+++ b/server/channels/app/login.go
@@ -99,0 +100,2 @@ func x()
+a
+b
@@ -120 +123 @@ func y()
-c
+d
diff --git a/gone.go b/gone.go
--- a/gone.go
+++ /dev/null
@@ -1,2 +0,0 @@
-x
-y
`
	changed, err := parseDiff(strings.NewReader(diff))
	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"server/channels/app/login.go": {100, 101, 123}}, changed)

	_, err = parseDiff(strings.NewReader("+++ b/a.go\n@@ nonsense @@\n"))
	assert.Error(t, err)
}

func TestCheck(t *testing.T) {
	cov := testCoverage(t, testProfile)
	cfg := config{
		NewPackages:   []string{"server/channels/app/authpolicy"},
		NewPackageMin: 95,
		LegacyFiles:   []string{"server/channels/app/login.go"},
		LegacyFileMin: new(float64(90)),
		PatchPaths:    []string{"server/channels/app/"},
		PatchMin:      95,
	}

	t.Run("below every threshold", func(t *testing.T) {
		var out bytes.Buffer
		failures := check(cfg, cov, map[string][]int{"server/channels/app/login.go": {100, 103}}, &out)
		assert.Len(t, failures, 3)
		assert.Contains(t, out.String(), "FAIL package")
		assert.Contains(t, out.String(), "FAIL file")
		assert.Contains(t, out.String(), "FAIL patch")
	})

	t.Run("passes when thresholds are met", func(t *testing.T) {
		lenient := cfg
		lenient.NewPackageMin, lenient.LegacyFileMin = 50, new(float64(50))
		var out bytes.Buffer
		failures := check(lenient, cov, map[string][]int{"server/channels/app/login.go": {100, 102}}, &out)
		assert.Empty(t, failures, out.String())
	})

	t.Run("untouched legacy files and non-statement lines don't count", func(t *testing.T) {
		lenient := cfg
		lenient.NewPackageMin = 0
		var out bytes.Buffer
		failures := check(lenient, cov, map[string][]int{"server/channels/app/other.go": {1}, "server/channels/app/login_test.go": {1}}, &out)
		assert.Empty(t, failures)
		assert.NotContains(t, out.String(), "login.go")
	})

	t.Run("a new package with code and no coverage fails", func(t *testing.T) {
		orig := hasGoSource
		t.Cleanup(func() { hasGoSource = orig })
		hasGoSource = func(string) bool { return true }
		missing := cfg
		missing.NewPackages = []string{"server/channels/app/untested"}
		missing.PatchMin = 0
		failures := check(missing, cov, nil, &bytes.Buffer{})
		assert.Equal(t, []string{"package server/channels/app/untested: no coverage data"}, failures)
	})

	t.Run("a listed package that doesn't exist yet is skipped", func(t *testing.T) {
		notYet := cfg
		notYet.NewPackages = []string{"server/channels/app/not_yet"}
		notYet.PatchMin = 0
		assert.Empty(t, check(notYet, cov, nil, &bytes.Buffer{}))
	})

	t.Run("without a legacy minimum, legacy files are reported but never fail", func(t *testing.T) {
		reportOnly := cfg
		reportOnly.NewPackageMin, reportOnly.LegacyFileMin = 0, nil
		var out bytes.Buffer
		failures := check(reportOnly, cov, map[string][]int{"server/channels/app/login.go": {100, 103}}, &out)
		assert.Equal(t, []string{"patch changed authentication lines: 50.0% < 95%"}, failures)
		assert.Contains(t, out.String(), "info file       50.0% (1/2, report only) server/channels/app/login.go")
	})
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
		return p
	}
	profile := write("cover.out", testProfile)
	diff := write("change.diff", "+++ b/server/channels/app/login.go\n@@ -1 +100 @@\n+x\n")
	cfgPath := write("gate.json", `{"modules":{"github.com/mattermost/mattermost/server/v8":"server"},
		"legacy_files":["server/channels/app/login.go"],"legacy_file_min":40,
		"patch_paths":["server/channels/app"],"patch_min":95}`)

	var out bytes.Buffer
	require.NoError(t, run([]string{"-config", cfgPath, "-profiles", profile, "-diff", diff}, &out))
	assert.Contains(t, out.String(), "ok   patch")

	strict := write("strict.json", `{"modules":{"github.com/mattermost/mattermost/server/v8":"server"},
		"legacy_files":["server/channels/app/login.go"],"legacy_file_min":90}`)
	err := run([]string{"-config", strict, "-profiles", profile, "-diff", diff}, &bytes.Buffer{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "file server/channels/app/login.go: 50.0% < 90%")

	reportOnly := write("report-only.json", `{"modules":{"github.com/mattermost/mattermost/server/v8":"server"},
		"legacy_files":["server/channels/app/login.go"],"legacy_file_min":null}`)
	out.Reset()
	require.NoError(t, run([]string{"-config", reportOnly, "-profiles", profile, "-diff", diff}, &out))
	assert.Contains(t, out.String(), "report only")

	assert.Error(t, run([]string{"-config", cfgPath}, &bytes.Buffer{}))
	assert.Error(t, run([]string{"-config", write("bad.json", "{"), "-profiles", profile}, &bytes.Buffer{}))
	assert.Error(t, run([]string{"-config", cfgPath, "-profiles", filepath.Join(dir, "missing.out")}, &bytes.Buffer{}))
}
