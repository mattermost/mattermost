// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	psqlHeaderRe     = regexp.MustCompile(`(?m)^--.*\n|^\\set ON_ERROR_STOP on\n`)
	settingsInsertRe = regexp.MustCompile(`(?s)INSERT INTO mm_provision\.settings \(ns_mode, fixed_ns, core_role\).*?;`)
)

func normalizeGatekeeperSQL(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = psqlHeaderRe.ReplaceAllString(s, "")
	s = settingsInsertRe.ReplaceAllString(s, "INSERT INTO mm_provision.settings (<parameterized>);")
	return strings.TrimSpace(s)
}

// TestBootstrapSQLMatchesProvisionSQL fails if server/scripts/plugin-v2/mm_provision_bootstrap.sql
// diverges from dbprov.ProductionMMProvisionSQL outside the psql header and settings INSERT variables.
func TestBootstrapSQLMatchesProvisionSQL(t *testing.T) {
	bootstrapPath := filepath.Join("..", "..", "..", "..", "scripts", "plugin-v2", "mm_provision_bootstrap.sql")
	raw, err := os.ReadFile(bootstrapPath)
	require.NoError(t, err, "read %s", bootstrapPath)

	got := normalizeGatekeeperSQL(string(raw))
	want := normalizeGatekeeperSQL(ProductionMMProvisionSQL)
	require.Equal(t, want, got, "mm_provision_bootstrap.sql diverged from dbprov/provision_sql.go")
}
