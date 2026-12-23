// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

type goldenVector struct {
	Name        string              `json:"name"`
	Permissions ManifestPermissions `json:"permissions"`
	SHA256      string              `json:"sha256"`
}

func TestPermissionsSHA256GoldenVectors(t *testing.T) {
	data, err := os.ReadFile("testdata/golden_vectors.json")
	require.NoError(t, err)

	var vectors []goldenVector
	require.NoError(t, json.Unmarshal(data, &vectors))
	require.NotEmpty(t, vectors)

	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			got := v.Permissions.PermissionsSHA256()
			require.Equal(t, v.SHA256, got)
		})
	}
}

func TestCheckDatabaseAccess(t *testing.T) {
	require.NoError(t, CheckDatabaseAccess(""))
	require.NoError(t, CheckDatabaseAccess(DatabaseAccessAllTables))
	require.ErrorContains(t, CheckDatabaseAccess("own_tables"), "not supported yet")
	require.ErrorContains(t, CheckDatabaseAccess("none"), "invalid database_access")
}

func TestPermissionsSHA256CoversPrefixesAndTriggersAndNormalization(t *testing.T) {
	base := ManifestPermissions{
		PluginID:                 "com.example.demo",
		Scopes:                   []string{"posts:read", "config:site", "posts:read", ScopeKVOwn},
		IsolationLevel:           IsolationNone,
		StaticHooks:              []string{"MessageHasBeenPosted", "ExecuteCommand"},
		AllowedFilestorePrefixes: []string{"plugins/com.example.demo/b", "plugins/com.example.demo/a"},
		DeclaredCommandTriggers:  []string{"demo", "alpha"},
	}
	reordered := ManifestPermissions{
		PluginID:                 "com.example.demo",
		Scopes:                   []string{"config:site", "posts:read"},
		IsolationLevel:           "",
		StaticHooks:              []string{"ExecuteCommand", "MessageHasBeenPosted"},
		AllowedFilestorePrefixes: []string{"plugins/com.example.demo/a", "plugins/com.example.demo/b"},
		DeclaredCommandTriggers:  []string{"alpha", "demo"},
	}
	require.Equal(t, base.PermissionsSHA256(), reordered.PermissionsSHA256())

	withExtraPrefix := base
	withExtraPrefix.AllowedFilestorePrefixes = append([]string(nil), base.AllowedFilestorePrefixes...)
	withExtraPrefix.AllowedFilestorePrefixes = append(withExtraPrefix.AllowedFilestorePrefixes, "plugins/com.example.demo/c")
	require.NotEqual(t, base.PermissionsSHA256(), withExtraPrefix.PermissionsSHA256())

	withExtraTrigger := base
	withExtraTrigger.DeclaredCommandTriggers = append([]string(nil), base.DeclaredCommandTriggers...)
	withExtraTrigger.DeclaredCommandTriggers = append(withExtraTrigger.DeclaredCommandTriggers, "beta")
	require.NotEqual(t, base.PermissionsSHA256(), withExtraTrigger.PermissionsSHA256())
}
