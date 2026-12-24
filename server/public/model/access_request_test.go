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

func TestAccessDecisionNeedsStrongerSignIn(t *testing.T) {
	tests := []struct {
		name     string
		decision AccessDecision
		want     bool
	}{
		{name: "stronger sign-in deny", decision: NewStrongerSignInAccessDecision(), want: true},
		{name: "plain deny", decision: AccessDecision{Decision: false}},
		{name: "error deny", decision: NewErrorAccessDecision(nil)},
		{
			name: "contradictory allow",
			decision: AccessDecision{
				Decision: true,
				Context:  map[string]any{AccessDecisionContextKeyReason: string(AccessDecisionReasonStrongerSignIn)},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.decision.NeedsStrongerSignIn())
		})
	}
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
		Roles:      []string{SystemUserRoleId},
		Groups:     []string{"group-1"},
	}

	cloned := orig.Clone()
	require.Equal(t, orig, cloned)
	require.NotSame(t, orig, cloned)

	cloned.Role = SystemAdminRoleId
	cloned.ScopedRoles[0].Role = SystemAdminRoleId
	cloned.Attributes["department"] = "hr"
	cloned.Session["mdm_enrolled"] = false
	cloned.Roles[0] = SystemAdminRoleId
	cloned.Groups[0] = "group-2"

	require.Equal(t, []string{SystemUserRoleId}, orig.Roles)
	require.Equal(t, []string{"group-1"}, orig.Groups)
	require.Equal(t, SystemUserRoleId, orig.Role)
	require.Equal(t, SystemUserRoleId, orig.ScopedRoles[0].Role)
	require.Equal(t, "security", orig.Attributes["department"])
	require.Equal(t, true, orig.Session["mdm_enrolled"])
}

func TestEmailDomain(t *testing.T) {
	for email, want := range map[string]string{
		"user@Example.COM":           "example.com",
		"a@b@sub.example.org":        "sub.example.org",
		"no-at-sign":                 "",
		"":                           "",
		"trailing@":                  "",
		"user@xn--bcher-kva.example": "xn--bcher-kva.example",
	} {
		require.Equal(t, want, EmailDomain(email), email)
	}
}
