// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccessDecisionJSON(t *testing.T) {
	t.Run("bare decision omits the context", func(t *testing.T) {
		data, err := json.Marshal(AccessDecision{Decision: true})
		require.NoError(t, err)
		require.JSONEq(t, `{"decision":true}`, string(data))
	})

	t.Run("no-policy decision round-trips", func(t *testing.T) {
		in := NewNoPolicyAccessDecision()
		data, err := json.Marshal(in)
		require.NoError(t, err)
		require.JSONEq(t, `{"decision":true,"context":{"reason":"no_policy"}}`, string(data))

		var out AccessDecision
		require.NoError(t, json.Unmarshal(data, &out))
		require.Equal(t, in, out)
		require.True(t, out.IsNoPolicy())
	})
}

func TestAccessDecisionIsNoPolicy(t *testing.T) {
	tests := []struct {
		name     string
		decision AccessDecision
		want     bool
	}{
		{"no context", AccessDecision{Decision: true}, false},
		{"no reason key", AccessDecision{Decision: true, Context: map[string]any{"other": "x"}}, false},
		{"non-string reason", AccessDecision{Decision: true, Context: map[string]any{AccessDecisionContextKeyReason: 1}}, false},
		{"unrelated reason", AccessDecision{Decision: true, Context: map[string]any{AccessDecisionContextKeyReason: "whatever"}}, false},
		{"no_policy reason", NewNoPolicyAccessDecision(), true},
		// A deny must never be classified as an unregulated request, however
		// the context labels it.
		{
			"deny contradicting the no_policy reason",
			AccessDecision{Decision: false, Context: map[string]any{AccessDecisionContextKeyReason: string(AccessDecisionReasonNoPolicy)}},
			false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.decision.IsNoPolicy())
		})
	}
}

func TestAccessDecisionError(t *testing.T) {
	t.Run("plain error", func(t *testing.T) {
		d := NewErrorAccessDecision(errors.New("store unavailable"))
		require.False(t, d.Decision)
		require.True(t, d.IsError())
		require.False(t, d.IsNoPolicy())
		require.Equal(t, AccessDecisionReasonError, d.Reason())
		require.Equal(t, "store unavailable", d.Context[AccessDecisionContextKeyError])
	})

	t.Run("nil error and contradictory allow", func(t *testing.T) {
		d := NewErrorAccessDecision(nil)
		require.False(t, d.Decision)
		require.True(t, d.IsError())
		require.NotContains(t, d.Context, AccessDecisionContextKeyError)

		contradictory := AccessDecision{
			Decision: true,
			Context:  map[string]any{AccessDecisionContextKeyReason: string(AccessDecisionReasonError)},
		}
		require.False(t, contradictory.IsError())
	})
}

func TestSubjectClone(t *testing.T) {
	var nilSubj *Subject
	require.Nil(t, nilSubj.Clone())

	orig := &Subject{
		ID:   "user-1",
		Type: "user",
		Role: SystemUserRoleId,
		ScopedRoles: []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
		},
		Attributes: map[string]any{"department": "security"},
		Session:    map[string]any{"mdm_enrolled": true},
		Email:      "user@example.com",
	}

	cloned := orig.Clone()
	require.Equal(t, orig, cloned)
	require.NotSame(t, orig, cloned)

	cloned.Role = SystemAdminRoleId
	cloned.ScopedRoles[0].Role = SystemAdminRoleId
	cloned.Attributes["department"] = "hr"
	cloned.Session["mdm_enrolled"] = false

	require.Equal(t, SystemUserRoleId, orig.Role)
	require.Equal(t, SystemUserRoleId, orig.ScopedRoles[0].Role)
	require.Equal(t, "security", orig.Attributes["department"])
	require.Equal(t, true, orig.Session["mdm_enrolled"])
}

func TestAccessDecisionIsMember(t *testing.T) {
	isMember, ok := (AccessDecision{Decision: true}).IsMember()
	require.False(t, ok)
	require.False(t, isMember)

	isMember, ok = (AccessDecision{
		Decision: false,
		Context:  map[string]any{AccessDecisionContextKeyIsMember: true},
	}).IsMember()
	require.True(t, ok)
	require.True(t, isMember)

	isMember, ok = (AccessDecision{
		Decision: true,
		Context:  map[string]any{AccessDecisionContextKeyIsMember: "not-a-bool"},
	}).IsMember()
	require.False(t, ok)
	require.False(t, isMember)
}

func TestAccessDecisionWithMembership(t *testing.T) {
	t.Run("other without membership leaves decision unchanged", func(t *testing.T) {
		origCtx := map[string]any{AccessDecisionContextKeyReason: string(AccessDecisionReasonNoPolicy)}
		base := AccessDecision{Decision: true, Context: origCtx}

		require.Equal(t, AccessDecision{Decision: false}, (AccessDecision{Decision: false}).WithMembership(AccessDecision{Decision: true}))
		require.Equal(t, base, base.WithMembership(AccessDecision{Decision: true}))
		require.Equal(t, base, base.WithMembership(AccessDecision{
			Decision: true,
			Context:  map[string]any{AccessDecisionContextKeyIsMember: "not-a-bool"},
		}))
	})

	t.Run("nil context initializes context with membership", func(t *testing.T) {
		got := (AccessDecision{Decision: false}).WithMembership(AccessDecision{
			Decision: true,
			Context:  map[string]any{AccessDecisionContextKeyIsMember: true},
		})
		require.Equal(t, AccessDecision{
			Decision: false,
			Context:  map[string]any{AccessDecisionContextKeyIsMember: true},
		}, got)
	})

	t.Run("non-nil context clones map without mutating original", func(t *testing.T) {
		origCtx := map[string]any{
			AccessDecisionContextKeyReason:   string(AccessDecisionReasonError),
			AccessDecisionContextKeyIsMember: true,
		}
		orig := AccessDecision{Decision: false, Context: origCtx}
		other := AccessDecision{
			Decision: false,
			Context:  map[string]any{AccessDecisionContextKeyIsMember: false},
		}

		got := orig.WithMembership(other)
		require.Equal(t, AccessDecision{
			Decision: false,
			Context: map[string]any{
				AccessDecisionContextKeyReason:   string(AccessDecisionReasonError),
				AccessDecisionContextKeyIsMember: false,
			},
		}, got)
		require.Equal(t, true, origCtx[AccessDecisionContextKeyIsMember])

		got.Context["extra"] = "mutated"
		require.NotContains(t, orig.Context, "extra")
		require.NotContains(t, other.Context, "extra")
	})
}

func TestSubjectWithResourceScope(t *testing.T) {
	base := Subject{
		ID:         "user-1",
		Type:       "user",
		Role:       SystemUserRoleId,
		Attributes: map[string]any{"department": "security"},
		Session:    map[string]any{"device_managed": true},
		ScopedRoles: []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
		},
	}

	scoped := Subject{
		ID:         "spoofed-user",
		Role:       SystemAdminRoleId,
		Attributes: map[string]any{"department": "spoofed"},
		Session:    map[string]any{"device_managed": false},
		ScopedRoles: []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemAdminRoleId},
			{Scope: AccessControlSubjectScopeChannel, Role: ChannelAdminRoleId},
		},
	}

	roles := scoped.ResourceScopedRoles()
	require.Equal(t, map[string]string{AccessControlSubjectScopeChannel: ChannelAdminRoleId}, roles)
	require.Nil(t, base.ResourceScopedRoles())

	merged := base.WithResourceScope(roles)
	require.Equal(t, "user-1", merged.ID)
	require.Equal(t, SystemUserRoleId, merged.Role)
	require.Equal(t, SystemUserRoleId, merged.RoleForScope(AccessControlSubjectScopeSystem))
	require.Equal(t, ChannelAdminRoleId, merged.RoleForScope(AccessControlSubjectScopeChannel))
	require.Equal(t, "security", merged.Attributes["department"])
	require.Equal(t, true, merged.Session["device_managed"])
	require.Empty(t, base.RoleForScope(AccessControlSubjectScopeChannel))

	dup := Subject{
		ScopedRoles: []ScopedRole{
			{Scope: AccessControlSubjectScopeChannel, Role: ChannelUserRoleId},
			{Scope: AccessControlSubjectScopeChannel, Role: ChannelAdminRoleId},
		},
	}
	dupMerged := base.WithResourceScope(dup.ResourceScopedRoles())
	require.Equal(t, ChannelUserRoleId, dup.RoleForScope(AccessControlSubjectScopeChannel))
	require.Equal(t, map[string]string{AccessControlSubjectScopeChannel: ChannelUserRoleId}, dup.ResourceScopedRoles())
	require.Equal(t, ChannelUserRoleId, dupMerged.RoleForScope(AccessControlSubjectScopeChannel))
}
