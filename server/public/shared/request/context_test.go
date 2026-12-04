// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package request

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContext_CarriesLocalAdminCaller(t *testing.T) {
	rctx := TestContext(t)
	id, ok := model.CallerIDFromContext(rctx.Context())
	require.True(t, ok)
	assert.Equal(t, model.CallerIDLocalAdmin, id)
}

func TestContext_WithConnectionId(t *testing.T) {
	t.Run("returns new context with connection id", func(t *testing.T) {
		originalCtx := TestContext(t)
		connectionId := "test-connection-id-123"

		newCtx := originalCtx.WithConnectionId(connectionId)

		require.NotNil(t, newCtx)
		assert.NotSame(t, originalCtx, newCtx, "should return a new context instance")
		assert.Equal(t, connectionId, newCtx.ConnectionId())
		assert.Empty(t, originalCtx.ConnectionId(), "original context should remain unchanged")
	})

	t.Run("returns new context with empty connection id", func(t *testing.T) {
		originalCtx := TestContext(t)
		originalCtx = originalCtx.WithConnectionId("existing-id").(*Context)

		newCtx := originalCtx.WithConnectionId("")

		require.NotNil(t, newCtx)
		assert.NotSame(t, originalCtx, newCtx, "should return a new context instance")
		assert.Empty(t, newCtx.ConnectionId())
		assert.Equal(t, "existing-id", originalCtx.ConnectionId(), "original context should remain unchanged")
	})
}

func TestContext_WithSession(t *testing.T) {
	t.Run("returns new context with empty session when session is nil", func(t *testing.T) {
		originalCtx := TestContext(t)

		newCtx := originalCtx.WithSession(nil)

		require.NotNil(t, newCtx)
		assert.NotSame(t, originalCtx, newCtx, "should return a new context instance")
		assert.Empty(t, newCtx.Session().Id)
		assert.Empty(t, newCtx.Session().UserId)
		assert.Empty(t, newCtx.Session().Token)
	})

	t.Run("returns new context when session is provided", func(t *testing.T) {
		originalCtx := TestContext(t)
		session := &model.Session{
			Id:     "session-id",
			UserId: "user-id",
			Token:  "token",
		}

		newCtx := originalCtx.WithSession(session)

		require.NotNil(t, newCtx)
		assert.NotSame(t, originalCtx, newCtx, "should return a new context instance")

		assert.Equal(t, "session-id", newCtx.Session().Id)
		assert.Equal(t, "user-id", newCtx.Session().UserId)
		assert.Equal(t, "token", newCtx.Session().Token)

		assert.Empty(t, originalCtx.Session().Id)
	})
}

func TestContext_WithSubject(t *testing.T) {
	t.Run("returns new context with subject", func(t *testing.T) {
		originalCtx := TestContext(t)
		require.Nil(t, originalCtx.Subject())

		subj := &model.Subject{
			ID:   "user-1",
			Type: "user",
			Role: model.SystemUserRoleId,
		}
		newCtx := originalCtx.WithSubject(subj)

		require.NotNil(t, newCtx)
		assert.NotSame(t, originalCtx, newCtx)
		assert.Equal(t, subj, newCtx.Subject())
		assert.NotSame(t, subj, newCtx.Subject())
		assert.Nil(t, originalCtx.Subject())
	})

	t.Run("returns new context with nil subject", func(t *testing.T) {
		subj := &model.Subject{
			ID:   "user-1",
			Type: "user",
		}
		originalCtx := TestContext(t).WithSubject(subj).(*Context)

		newCtx := originalCtx.WithSubject(nil)

		require.NotNil(t, newCtx)
		assert.NotSame(t, originalCtx, newCtx)
		assert.Nil(t, newCtx.Subject())
		assert.Equal(t, subj, originalCtx.Subject())
	})

	t.Run("subject is immutable after initiating on context", func(t *testing.T) {
		subj := &model.Subject{
			ID:   "user-1",
			Type: "user",
			Role: model.SystemUserRoleId,
			ScopedRoles: []model.ScopedRole{
				{Scope: model.AccessControlSubjectScopeSystem, Role: model.SystemUserRoleId},
			},
			Attributes: map[string]any{
				"department": "security",
				"tags":       []any{"blue", "green"},
			},
			Session: map[string]any{
				"mdm_enrolled": true,
			},
		}
		ctx := TestContext(t).WithSubject(subj)

		// Mutating the input subject after WithSubject must not affect the context.
		subj.Role = model.SystemAdminRoleId
		subj.SetScopedRole(model.AccessControlSubjectScopeChannel, model.ChannelAdminRoleId)
		subj.Attributes["department"] = "hr"
		subj.Attributes["tags"].([]any)[0] = "red"
		subj.Session["mdm_enrolled"] = false

		// Mutating the Subject returned by Subject() must not affect subsequent reads.
		got := ctx.Subject()
		got.Role = model.SystemAdminRoleId
		got.SetScopedRole(model.AccessControlSubjectScopeChannel, model.ChannelAdminRoleId)
		got.Attributes["department"] = "sales"
		got.Attributes["tags"].([]any)[1] = "yellow"
		got.Session["mdm_enrolled"] = false

		unchanged := ctx.Subject()
		assert.Equal(t, model.SystemUserRoleId, unchanged.Role)
		assert.Equal(t, "", unchanged.RoleForScope(model.AccessControlSubjectScopeChannel))
		assert.Equal(t, "security", unchanged.Attributes["department"])
		assert.Equal(t, []any{"blue", "green"}, unchanged.Attributes["tags"])
		assert.Equal(t, true, unchanged.Session["mdm_enrolled"])
	})
}
