// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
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

func TestActorTokenForPostNeedsTheAuthorsSession(t *testing.T) {
	th := Setup(t).InitBasic(t)
	require.NoError(t, th.Server.ensurePluginV2Services())
	rt := NewV2PluginRuntime(th.Server.Channels(), nil)
	session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
	require.Nil(t, appErr)
	const pluginID = "com.example.listener"

	for name, tc := range map[string]struct {
		author string
		pctx   *plugin.Context
		minted bool
	}{
		"the author sent the post":    {th.BasicUser.Id, &plugin.Context{SessionId: session.Id}, true},
		"someone else edits the post": {th.BasicUser2.Id, &plugin.Context{SessionId: session.Id}, false},
		"a plugin wrote the post":     {th.BasicUser.Id, &plugin.Context{RequestId: "r1"}, false},
		"no context":                  {th.BasicUser.Id, nil, false},
		"an unknown session":          {th.BasicUser.Id, &plugin.Context{SessionId: model.NewId()}, false},
	} {
		t.Run(name, func(t *testing.T) {
			token := rt.mintActorTokenForPost(pluginID, &model.Post{UserId: tc.author}, tc.pctx)
			if !tc.minted {
				require.Empty(t, token)
				return
			}
			claims, err := th.Server.PluginV2ActorAuthority().Verify(token, pluginID)
			require.NoError(t, err)
			require.Equal(t, tc.author, claims.ActingUserID)
		})
	}
}
