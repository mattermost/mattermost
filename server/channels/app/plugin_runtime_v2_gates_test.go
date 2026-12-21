// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func TestRegisterCommand_UndeclaredTriggerDeniedWithoutDynamicScope(t *testing.T) {
	auth := contract.NewActorTokenAuthority("k1", []byte("cluster-secret-key-0123456789abcdef"))
	consent := contract.NewConsentEvaluator()
	scoped := contract.NewScopedGateway(auth, consent, nil, nil)
	b := &PluginV2GatewayBackend{
		scoped:    scoped,
		manifests: make(map[string]*model.Manifest),
	}

	b.SetManifest(&model.Manifest{
		Id: "com.example.github",
		Permissions: &model.ManifestPermissions{
			APIScopes:               []string{"commands:write"},
			DeclaredCommandTriggers: []string{"github"},
		},
	})
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: "com.example.github",
		Scopes:   map[string]struct{}{"commands:write": {}},
	})

	// Declared trigger is allowed.
	require.NoError(t, b.checkCommandTriggerAllowed("com.example.github", "github"))
	require.NoError(t, b.checkCommandTriggerAllowed("com.example.github", "/github"))

	// Undeclared trigger is denied without commands:register_dynamic.
	err := b.checkCommandTriggerAllowed("com.example.github", "rogue")
	require.ErrorIs(t, err, contract.ErrScopeDenied)

	// With commands:register_dynamic granted, dynamic trigger is allowed.
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: "com.example.github",
		Scopes:   map[string]struct{}{"commands:write": {}, "commands:register_dynamic": {}},
	})
	require.NoError(t, b.checkCommandTriggerAllowed("com.example.github", "rogue"))
}
