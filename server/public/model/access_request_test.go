// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"errors"
	"net/http"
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

	t.Run("AppError and typed-nil AppError", func(t *testing.T) {
		appErr := NewAppError("AccessEvaluation", "app.access.error", nil, "boom", http.StatusInternalServerError)
		d := NewErrorAccessDecision(appErr)
		require.False(t, d.Decision)
		require.True(t, d.IsError())
		require.Contains(t, d.Context[AccessDecisionContextKeyError], "boom")

		var nilAppErr *AppError
		dNil := NewErrorAccessDecision(nilAppErr)
		require.False(t, dNil.Decision)
		require.True(t, dNil.IsError())
		require.NotContains(t, dNil.Context, AccessDecisionContextKeyError)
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

func TestSubjectWithResourceScope(t *testing.T) {
	caller := Subject{
		ID:            "user-1",
		Type:          "user",
		Role:          SystemUserRoleId,
		ScopedRoles:   []ScopedRole{{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId}},
		Attributes:    map[string]any{"department": "security"},
		Session:       map[string]any{"props": map[string]any{"os": "linux"}},
		Email:         "user@example.com",
		EmailVerified: true,
		IsBot:         false,
		CreateAt:      12345,
	}

	scoped := Subject{
		ID:   "other-user",
		Type: "user",
		Role: SystemAdminRoleId,
		ScopedRoles: []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemAdminRoleId},
			{Scope: AccessControlSubjectScopeChannel, Role: ChannelAdminRoleId},
			{Scope: "", Role: "ignored"},
		},
		Attributes: map[string]any{"department": "tampered"},
	}

	merged := caller.WithResourceScope(scoped)
	require.Equal(t, "user-1", merged.ID)
	require.Equal(t, SystemUserRoleId, merged.Role)
	require.Equal(t, SystemUserRoleId, merged.RoleForScope(AccessControlSubjectScopeSystem))
	require.Equal(t, ChannelAdminRoleId, merged.RoleForScope(AccessControlSubjectScopeChannel))
	require.Equal(t, map[string]any{"department": "security"}, merged.Attributes)
	require.Equal(t, "user@example.com", merged.Email)
	require.True(t, merged.EmailVerified)
	require.EqualValues(t, 12345, merged.CreateAt)

	// Caller's original ScopedRoles slice must remain untouched.
	require.Empty(t, caller.RoleForScope(AccessControlSubjectScopeChannel))
	merged.ScopedRoles[0].Role = SystemAdminRoleId
	require.Equal(t, SystemUserRoleId, caller.RoleForScope(AccessControlSubjectScopeSystem))
}
