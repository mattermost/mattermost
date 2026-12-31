// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccessPolicyVersionV0_1(t *testing.T) {
	t.Run("invalid type", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       "policy_id",
			Type:     "invalid_type",
			Name:     "Test Policy",
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for invalid type")
		require.Equal(t, "model.access_policy.is_valid.type.app_error", err.Id)
	})

	t.Run("invalid ID", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       "",
			Type:     AccessControlPolicyTypeParent,
			Name:     "Test Policy",
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for invalid ID")
		require.Equal(t, "model.access_policy.is_valid.id.app_error", err.Id)
	})

	t.Run("parent policy with empty name", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "",
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for empty name in parent policy")
		require.Equal(t, "model.access_policy.is_valid.name.app_error", err.Id)
	})

	t.Run("parent policy with too long name", func(t *testing.T) {
		var longName strings.Builder
		for i := 0; i <= MaxPolicyNameLength; i++ {
			longName.WriteString("a")
		}

		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     longName.String(),
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for too long name in parent policy")
		require.Equal(t, "model.access_policy.is_valid.name.app_error", err.Id)
	})

	t.Run("negative revision", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Test Policy",
			Revision: -1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for negative revision")
		require.Equal(t, "model.access_policy.is_valid.revision.app_error", err.Id)
	})

	t.Run("invalid version", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Test Policy",
			Revision: 1,
			Version:  "invalid-version",
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for invalid version")
		require.Equal(t, "model.access_policy.is_valid.version.app_error", err.Id)
	})

	t.Run("parent policy with no rules", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Test Policy",
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for parent policy with no rules")
		require.Equal(t, "model.access_policy.is_valid.rules.app_error", err.Id)
	})

	t.Run("parent policy with imports", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Test Policy",
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
			Imports:  []string{"some_import"},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for parent policy with imports")
		require.Equal(t, "model.access_policy.is_valid.imports.app_error", err.Id)
	})

	t.Run("channel policy with no rules", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Name:     "Test Policy",
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{},
			Imports:  []string{"parent_policy_id"},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for channel policy with no rules")
		require.Equal(t, "model.access_policy.is_valid.rules.app_error", err.Id)
	})

	t.Run("channel policy with no imports", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Name:     "Test Policy",
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
			Imports:  []string{},
		}

		err := policy.accessPolicyVersionV0_1()
		require.Nil(t, err, "Should not return error for channel policy with no imports")
	})

	t.Run("channel policy with multiple imports", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Name:     "Test Policy",
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
			Imports:  []string{"parent_policy_id1", "parent_policy_id2"},
		}

		err := policy.accessPolicyVersionV0_1()
		require.NotNil(t, err, "Should return error for channel policy with multiple imports")
		require.Equal(t, "model.access_policy.is_valid.imports.app_error", err.Id)
	})

	t.Run("valid parent policy", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Test Policy",
			Revision: 1,
			Version:  "v0.1",
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
		}

		err := policy.accessPolicyVersionV0_1()
		require.Nil(t, err, "Should not return error for valid parent policy")
	})

	t.Run("valid channel policy", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Name:     "Test Policy",
			Revision: 1,
			Version:  "v0.1",
			Rules:    []AccessControlPolicyRule{{Actions: []string{"read"}, Expression: "user.role == 'admin'"}},
			Imports:  []string{"parent_policy_id"},
		}

		err := policy.accessPolicyVersionV0_1()
		require.Nil(t, err, "Should not return error for valid channel policy")
	})
}

func TestAccessControlPolicyValidateScope(t *testing.T) {
	validPolicy := func() *AccessControlPolicy {
		return &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Test Policy",
			Revision: 1,
			Version:  AccessControlPolicyVersionV0_1,
			Rules:    []AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
		}
	}

	t.Run("no scope fields set — valid", func(t *testing.T) {
		p := validPolicy()
		require.Nil(t, p.IsValid())
	})

	t.Run("scope=team with valid scope_id — valid", func(t *testing.T) {
		p := validPolicy()
		p.Scope = AccessControlPolicyScopeTeam
		p.ScopeID = NewId()
		require.Nil(t, p.IsValid())
	})

	t.Run("scope_id set without scope — invalid", func(t *testing.T) {
		p := validPolicy()
		p.ScopeID = NewId()
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.scope_id_without_scope.app_error", err.Id)
	})

	t.Run("scope=team with empty scope_id — invalid", func(t *testing.T) {
		p := validPolicy()
		p.Scope = AccessControlPolicyScopeTeam
		p.ScopeID = ""
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.scope_id.app_error", err.Id)
	})

	t.Run("unknown scope value — invalid", func(t *testing.T) {
		p := validPolicy()
		p.Scope = "unknown"
		p.ScopeID = NewId()
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.scope.app_error", err.Id)
	})
}

func TestAccessPolicyVersionV0_3(t *testing.T) {
	validRule := AccessControlPolicyRule{
		Actions:    []string{AccessControlPolicyActionMembership},
		Expression: "user.properties.dept == \"eng\"",
	}

	t.Run("valid parent type", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions: []string{
					AccessControlPolicyActionMembership,
					AccessControlPolicyActionUploadFileAttachment,
					AccessControlPolicyActionDownloadFileAttachment,
				},
				Expression: "user.properties.dept == \"eng\"",
			}},
		}
		require.Nil(t, policy.accessPolicyVersionV0_3())
	})

	t.Run("valid channel type", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Imports:  []string{NewId()},
			Rules:    []AccessControlPolicyRule{validRule},
		}
		require.Nil(t, policy.accessPolicyVersionV0_3())
	})

	t.Run("valid permission type", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "Permission",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{"system_admin"},
			Rules:    []AccessControlPolicyRule{validRule},
		}
		require.Nil(t, policy.accessPolicyVersionV0_3())
	})

	t.Run("invalid type", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     "unknown",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules:    []AccessControlPolicyRule{validRule},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.type.app_error", err.Id)
	})

	t.Run("parent with no rules", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules:    []AccessControlPolicyRule{},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rules.app_error", err.Id)
	})

	t.Run("parent with non-empty imports", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules:    []AccessControlPolicyRule{validRule},
			Imports:  []string{NewId()},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.imports.app_error", err.Id)
	})

	t.Run("permission with empty roles", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "Permission",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{},
			Rules:    []AccessControlPolicyRule{validRule},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.roles.app_error", err.Id)
	})

	t.Run("permission with blank role string", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "Permission",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{""},
			Rules:    []AccessControlPolicyRule{validRule},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.roles.app_error", err.Id)
	})

	t.Run("permission with multiple roles", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "Permission",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{"system_admin", "system_user"},
			Rules:    []AccessControlPolicyRule{validRule},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.roles.app_error", err.Id)
	})

	t.Run("permission with imports", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "Permission",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{"system_admin"},
			Rules:    []AccessControlPolicyRule{validRule},
			Imports:  []string{NewId()},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.imports.app_error", err.Id)
	})

	t.Run("permission with empty name", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{"system_admin"},
			Rules:    []AccessControlPolicyRule{validRule},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.name.app_error", err.Id)
	})

	t.Run("permission with name exceeding max length", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     strings.Repeat("a", MaxPolicyNameLength+1),
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{"system_admin"},
			Rules:    []AccessControlPolicyRule{validRule},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.name.app_error", err.Id)
	})

	t.Run("unrecognized action", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{"not_a_real_action"},
				Expression: "true",
			}},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.actions.app_error", err.Id)
		require.Contains(t, err.DetailedError, "not_a_real_action")
	})

	t.Run("empty actions slice", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{},
				Expression: "true",
			}},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.actions.app_error", err.Id)
	})

	t.Run("channel with no rules and no imports", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rules_imports.app_error", err.Id)
	})

	t.Run("membership rule rejects session attribute reference", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "user.session.ip_address == \"10.0.0.1\"",
			}},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.session_attribute_on_membership.app_error", err.Id)
	})

	t.Run("permission rule allows session attribute reference", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "Permission",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{"system_user"},
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionUploadFileAttachment},
				Expression: "user.session.ip_address == \"10.0.0.1\"",
			}},
		}
		require.Nil(t, policy.accessPolicyVersionV0_3())
	})

	t.Run("mixed-action rule rejects session attribute reference", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions: []string{
					AccessControlPolicyActionMembership,
					AccessControlPolicyActionUploadFileAttachment,
				},
				Expression: "user.session.ip_address == \"10.0.0.1\"",
			}},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.session_attribute_on_membership.app_error", err.Id)
	})

	t.Run("membership rule without session reference is accepted", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "user.attributes.team == \"eng\"",
			}},
		}
		require.Nil(t, policy.accessPolicyVersionV0_3())
	})

	t.Run("membership rule rejects user.session inside string literal (lexical check)", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "user.attributes.note == \"see user.session for context\"",
			}},
		}
		err := policy.accessPolicyVersionV0_3()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.session_attribute_on_membership.app_error", err.Id)
	})
}

func TestAccessPolicyVersionV0_4(t *testing.T) {
	validMembership := AccessControlPolicyRule{
		Actions:    []string{AccessControlPolicyActionMembership},
		Expression: "user.attributes.dept == \"eng\"",
	}
	validPermission := func(name, role, action string) AccessControlPolicyRule {
		return AccessControlPolicyRule{
			Name:       name,
			Role:       role,
			Actions:    []string{action},
			Expression: "user.attributes.dept == \"eng\"",
		}
	}

	t.Run("valid channel policy with membership and permission rules", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{
				validMembership,
				validPermission("Block external uploads", ChannelUserRoleId, AccessControlPolicyActionUploadFileAttachment),
				validPermission("Admin overrides", ChannelAdminRoleId, AccessControlPolicyActionDownloadFileAttachment),
			},
		}
		require.Nil(t, policy.accessPolicyVersionV0_4())
	})

	t.Run("permission rule missing role rejected", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Name:       "Block external uploads",
				Actions:    []string{AccessControlPolicyActionUploadFileAttachment},
				Expression: "true",
			}},
		}
		err := policy.accessPolicyVersionV0_4()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_role.app_error", err.Id)
	})

	t.Run("permission rule with invalid role rejected", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Name:       "Block external uploads",
				Role:       SystemUserRoleId, // wrong scope: must be channel role
				Actions:    []string{AccessControlPolicyActionUploadFileAttachment},
				Expression: "true",
			}},
		}
		err := policy.accessPolicyVersionV0_4()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_role.app_error", err.Id)
	})

	t.Run("permission rule missing name rejected", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Role:       ChannelUserRoleId,
				Actions:    []string{AccessControlPolicyActionUploadFileAttachment},
				Expression: "true",
			}},
		}
		err := policy.accessPolicyVersionV0_4()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_name.app_error", err.Id)
	})

	t.Run("duplicate permission rule names rejected", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{
				validPermission("Block uploads", ChannelUserRoleId, AccessControlPolicyActionUploadFileAttachment),
				validPermission("Block uploads", ChannelAdminRoleId, AccessControlPolicyActionDownloadFileAttachment),
			},
		}
		err := policy.accessPolicyVersionV0_4()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_name_unique.app_error", err.Id)
	})

	t.Run("membership combined with permission action rejected", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Name:       "Combined",
				Role:       ChannelUserRoleId,
				Actions:    []string{AccessControlPolicyActionMembership, AccessControlPolicyActionUploadFileAttachment},
				Expression: "true",
			}},
		}
		err := policy.accessPolicyVersionV0_4()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.actions.membership_combined.app_error", err.Id)
	})

	t.Run("membership rule with role rejected", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Role:       ChannelUserRoleId,
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		err := policy.accessPolicyVersionV0_4()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_role.app_error", err.Id)
	})

	t.Run("permission rule on parent policy rejected", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{
				validPermission("Block uploads", ChannelUserRoleId, AccessControlPolicyActionUploadFileAttachment),
			},
		}
		err := policy.accessPolicyVersionV0_4()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.actions.permission_type.app_error", err.Id)
	})
}

func TestPermissionPolicyRoles(t *testing.T) {
	newPermissionPolicy := func(version string, roles []string) *AccessControlPolicy {
		return &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "Permission",
			Revision: 0,
			Version:  version,
			Roles:    roles,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "user.attributes.dept == \"eng\"",
			}},
		}
	}

	for _, version := range []string{AccessControlPolicyVersionV0_3, AccessControlPolicyVersionV0_4} {
		t.Run(version, func(t *testing.T) {
			for _, role := range []string{
				SystemAdminRoleId,
				SystemUserRoleId,
				SystemGuestRoleId,
				AccessControlPolicyRoleSystemBot,
				SystemManagerRoleId,
				"custom_role",
			} {
				t.Run("accepts "+role, func(t *testing.T) {
					require.Nil(t, newPermissionPolicy(version, []string{role}).IsValid())
				})
			}

			tests := []struct {
				name  string
				roles []string
			}{
				{"empty roles", []string{}},
				{"blank role", []string{""}},
				{"whitespace role", []string{"   "}},
				{"multiple roles", []string{SystemUserRoleId, AccessControlPolicyRoleSystemBot}},
			}
			for _, tc := range tests {
				t.Run(tc.name, func(t *testing.T) {
					err := newPermissionPolicy(version, tc.roles).IsValid()
					require.NotNil(t, err)
					require.Equal(t, "model.access_policy.is_valid.roles.app_error", err.Id)
				})
			}
		})
	}
}

func TestInheritV0_4(t *testing.T) {
	t.Run("v0.4 child can import v0.4 parent", func(t *testing.T) {
		// Same-version happy path: a v0.4 channel policy importing
		// another v0.4 parent should be accepted (Inherit only blocks
		// v0.4 children importing pre-v0.3 parents).
		parentID := NewId()
		parent := &AccessControlPolicy{
			ID:       parentID,
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent V04",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.Nil(t, err)
		require.Contains(t, child.Imports, parentID)
	})

	t.Run("v0.4 child can import v0.3 parent", func(t *testing.T) {
		parentID := NewId()
		parent := &AccessControlPolicy{
			ID:       parentID,
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.Nil(t, err)
		require.Contains(t, child.Imports, parentID)
	})

	t.Run("v0.4 child cannot import v0.1 parent", func(t *testing.T) {
		parent := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "V01 Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_1,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{"read"},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.inherit.version.app_error", err.Id)
	})

	t.Run("v0.4 child rejects permission-type parent", func(t *testing.T) {
		parent := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "Permission",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{"system_admin"},
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.inherit.permission.app_error", err.Id)
	})

	// v0.4 imports are strictly child-channel → parent-membership.
	// A channel→channel import would write a peer channel policy's ID
	// into Imports where the loader expects a membership parent — the
	// resulting evaluation would silently misroute. Reject up front.
	t.Run("v0.4 child rejects channel-type parent", func(t *testing.T) {
		parent := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.inherit.parent_type.app_error", err.Id)
		require.Empty(t, child.Imports, "rejected imports must not leak into the child's Imports slice")
	})
}

func TestSubjectRoleForScope(t *testing.T) {
	t.Run("scoped roles take precedence", func(t *testing.T) {
		s := &Subject{
			Role: SystemUserRoleId, // legacy field
			ScopedRoles: []ScopedRole{
				{Scope: AccessControlSubjectScopeSystem, Role: SystemAdminRoleId},
				{Scope: AccessControlSubjectScopeChannel, Role: ChannelAdminRoleId},
			},
		}
		require.Equal(t, SystemAdminRoleId, s.RoleForScope(AccessControlSubjectScopeSystem))
		require.Equal(t, ChannelAdminRoleId, s.RoleForScope(AccessControlSubjectScopeChannel))
	})

	t.Run("falls back to legacy Role for system scope when ScopedRoles empty", func(t *testing.T) {
		s := &Subject{Role: SystemAdminRoleId}
		require.Equal(t, SystemAdminRoleId, s.RoleForScope(AccessControlSubjectScopeSystem))
		require.Equal(t, "", s.RoleForScope(AccessControlSubjectScopeChannel))
	})

	t.Run("returns empty for unknown scope", func(t *testing.T) {
		s := &Subject{}
		require.Equal(t, "", s.RoleForScope("unknown"))
	})
}

func TestSubjectRolesForScope(t *testing.T) {
	t.Run("returns every entry matching the scope in order", func(t *testing.T) {
		s := &Subject{
			ScopedRoles: []ScopedRole{
				{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
				{Scope: AccessControlSubjectScopeChannel, Role: ChannelAdminRoleId},
				{Scope: AccessControlSubjectScopeSystem, Role: SystemAdminRoleId},
			},
		}
		require.Equal(t, []string{SystemUserRoleId, SystemAdminRoleId}, s.RolesForScope(AccessControlSubjectScopeSystem))
		require.Equal(t, []string{ChannelAdminRoleId}, s.RolesForScope(AccessControlSubjectScopeChannel))
	})

	t.Run("returns nil when no entry matches", func(t *testing.T) {
		s := &Subject{
			ScopedRoles: []ScopedRole{
				{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
			},
		}
		require.Nil(t, s.RolesForScope(AccessControlSubjectScopeChannel))
	})

	t.Run("does NOT fall back to legacy Role for system scope", func(t *testing.T) {
		s := &Subject{Role: SystemAdminRoleId}
		require.Nil(t, s.RolesForScope(AccessControlSubjectScopeSystem))
	})
}

func TestSubjectSetScopedRole(t *testing.T) {
	t.Run("appends when scope is absent", func(t *testing.T) {
		s := &Subject{}
		s.SetScopedRole(AccessControlSubjectScopeSystem, SystemUserRoleId)
		require.Equal(t, []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
		}, s.ScopedRoles)
	})

	t.Run("replaces in place when scope already exists", func(t *testing.T) {
		s := &Subject{
			ScopedRoles: []ScopedRole{
				{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
				{Scope: AccessControlSubjectScopeChannel, Role: ChannelUserRoleId},
			},
		}
		s.SetScopedRole(AccessControlSubjectScopeSystem, SystemAdminRoleId)
		require.Equal(t, []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemAdminRoleId},
			{Scope: AccessControlSubjectScopeChannel, Role: ChannelUserRoleId},
		}, s.ScopedRoles)
	})

	t.Run("collapses duplicate scope entries to one", func(t *testing.T) {
		s := &Subject{
			ScopedRoles: []ScopedRole{
				{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
				{Scope: AccessControlSubjectScopeChannel, Role: ChannelUserRoleId},
				{Scope: AccessControlSubjectScopeSystem, Role: SystemGuestRoleId},
			},
		}
		s.SetScopedRole(AccessControlSubjectScopeSystem, SystemAdminRoleId)
		require.Equal(t, []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemAdminRoleId},
			{Scope: AccessControlSubjectScopeChannel, Role: ChannelUserRoleId},
		}, s.ScopedRoles)
	})

	t.Run("empty role removes every entry for the scope", func(t *testing.T) {
		s := &Subject{
			ScopedRoles: []ScopedRole{
				{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
				{Scope: AccessControlSubjectScopeChannel, Role: ChannelUserRoleId},
				{Scope: AccessControlSubjectScopeSystem, Role: SystemGuestRoleId},
			},
		}
		s.SetScopedRole(AccessControlSubjectScopeSystem, "")
		require.Equal(t, []ScopedRole{
			{Scope: AccessControlSubjectScopeChannel, Role: ChannelUserRoleId},
		}, s.ScopedRoles)
	})

	t.Run("empty role on absent scope is a no-op", func(t *testing.T) {
		s := &Subject{
			ScopedRoles: []ScopedRole{
				{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
			},
		}
		s.SetScopedRole(AccessControlSubjectScopeChannel, "")
		require.Equal(t, []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
		}, s.ScopedRoles)
	})

	t.Run("empty scope is a no-op", func(t *testing.T) {
		original := []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
		}
		s := &Subject{ScopedRoles: original}
		s.SetScopedRole("", SystemAdminRoleId)
		require.Equal(t, original, s.ScopedRoles)
	})

	t.Run("does not mutate aliased backing array", func(t *testing.T) {
		// Mirrors the attachChannelScopedRole hot path: a cached Subject is
		// passed by value, its ScopedRoles slice header is copied but the
		// backing array is shared. SetScopedRole must allocate a fresh array
		// so the cached Subject's ScopedRoles is not corrupted.
		cached := Subject{
			ScopedRoles: []ScopedRole{
				{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
			},
		}
		copyOfCached := cached
		copyOfCached.SetScopedRole(AccessControlSubjectScopeChannel, ChannelAdminRoleId)
		require.Equal(t, []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
		}, cached.ScopedRoles, "cached Subject's ScopedRoles must not be mutated")
		require.Equal(t, []ScopedRole{
			{Scope: AccessControlSubjectScopeSystem, Role: SystemUserRoleId},
			{Scope: AccessControlSubjectScopeChannel, Role: ChannelAdminRoleId},
		}, copyOfCached.ScopedRoles)
	})
}

func TestInheritV0_3(t *testing.T) {
	t.Run("successful inherit", func(t *testing.T) {
		parentID := NewId()
		parent := &AccessControlPolicy{
			ID:       parentID,
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.Nil(t, err)
		require.Contains(t, child.Imports, parentID)
	})

	t.Run("duplicate import guard", func(t *testing.T) {
		parentID := NewId()
		parent := &AccessControlPolicy{
			ID:       parentID,
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Imports:  []string{parentID},
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.inherit.already_imported.app_error", err.Id)
	})

	t.Run("permission type child rejected", func(t *testing.T) {
		parent := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{"system_admin"},
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.inherit.permission.app_error", err.Id)
	})

	t.Run("permission type parent rejected", func(t *testing.T) {
		parent := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{"system_admin"},
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.inherit.permission.app_error", err.Id)
	})

	t.Run("non-v0.3 parent version rejected", func(t *testing.T) {
		parent := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "V01 Parent",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_1,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{"read"},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}

		err := child.Inherit(parent)
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.inherit.version.app_error", err.Id)
	})
}

func TestIsValidTeamType(t *testing.T) {
	validID := NewId()

	t.Run("team type with rules only is valid", func(t *testing.T) {
		p := &AccessControlPolicy{
			ID:       validID,
			Type:     AccessControlPolicyTypeTeam,
			Version:  AccessControlPolicyVersionV0_3,
			Revision: 0,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		require.Nil(t, p.IsValid())
	})

	t.Run("team type with imports only is valid", func(t *testing.T) {
		p := &AccessControlPolicy{
			ID:       validID,
			Type:     AccessControlPolicyTypeTeam,
			Version:  AccessControlPolicyVersionV0_3,
			Revision: 0,
			Imports:  []string{NewId()},
		}
		require.Nil(t, p.IsValid())
	})

	t.Run("team type with neither rules nor imports is invalid", func(t *testing.T) {
		p := &AccessControlPolicy{
			ID:       validID,
			Type:     AccessControlPolicyTypeTeam,
			Version:  AccessControlPolicyVersionV0_3,
			Revision: 0,
		}
		appErr := p.IsValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.access_policy.is_valid.rules_imports.app_error", appErr.Id)
	})
}

func TestInheritTeamType(t *testing.T) {
	makeParent := func() *AccessControlPolicy {
		return &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeParent,
			Name:     "TestParent",
			Version:  AccessControlPolicyVersionV0_3,
			Revision: 0,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
	}

	t.Run("team child inherits from parent is ok", func(t *testing.T) {
		parent := makeParent()
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeTeam,
			Version:  AccessControlPolicyVersionV0_3,
			Revision: 0,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		err := child.Inherit(parent)
		require.Nil(t, err)
		require.Contains(t, child.Imports, parent.ID)
	})

	t.Run("team child inheriting from team policy returns 400", func(t *testing.T) {
		teamParent := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeTeam,
			Version:  AccessControlPolicyVersionV0_3,
			Revision: 0,
			Imports:  []string{NewId()},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeTeam,
			Version:  AccessControlPolicyVersionV0_3,
			Revision: 0,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		err := child.Inherit(teamParent)
		require.NotNil(t, err)
		require.Equal(t, 400, err.StatusCode)
	})

	t.Run("team child inheriting from permission policy returns 400", func(t *testing.T) {
		permParent := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "PermParent",
			Version:  AccessControlPolicyVersionV0_3,
			Revision: 0,
			Roles:    []string{"system_admin"},
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		child := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeTeam,
			Version:  AccessControlPolicyVersionV0_3,
			Revision: 0,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		err := child.Inherit(permParent)
		require.NotNil(t, err)
		require.Equal(t, 400, err.StatusCode)
	})
}

func TestIsMembershipRule(t *testing.T) {
	t.Run("nil rule is not a membership rule", func(t *testing.T) {
		var rule *AccessControlPolicyRule
		require.False(t, rule.IsMembershipRule())
	})

	t.Run("named rule with membership action is not a membership rule", func(t *testing.T) {
		// v0.4 permission rules always carry a Name; treat a non-empty Name as a
		// permission rule even if its Actions happen to mention membership, so a
		// rename can't accidentally collide with the membership slot.
		rule := &AccessControlPolicyRule{
			Name:    "Custom",
			Actions: []string{AccessControlPolicyActionMembership},
		}
		require.False(t, rule.IsMembershipRule())
	})

	t.Run("unnamed rule without membership action is not a membership rule", func(t *testing.T) {
		// Anonymous non-membership rules can't be safely identified across the
		// submit boundary; mergeStoredPolicyExpressions deliberately skips them
		// rather than mispair, so this helper must report false too.
		rule := &AccessControlPolicyRule{
			Actions: []string{AccessControlPolicyActionUploadFileAttachment},
		}
		require.False(t, rule.IsMembershipRule())
	})

	t.Run("unnamed rule with membership action is a membership rule", func(t *testing.T) {
		rule := &AccessControlPolicyRule{
			Actions: []string{AccessControlPolicyActionMembership},
		}
		require.True(t, rule.IsMembershipRule())
	})

	t.Run("legacy wildcard action anchors the membership slot", func(t *testing.T) {
		rule := &AccessControlPolicyRule{Actions: []string{"*"}}
		require.True(t, rule.IsMembershipRule())
	})

	t.Run("unnamed rule with membership action among others is a membership rule", func(t *testing.T) {
		rule := &AccessControlPolicyRule{
			Actions: []string{
				AccessControlPolicyActionUploadFileAttachment,
				AccessControlPolicyActionMembership,
			},
		}
		require.True(t, rule.IsMembershipRule())
	})

	t.Run("empty actions list is not a membership rule", func(t *testing.T) {
		rule := &AccessControlPolicyRule{}
		require.False(t, rule.IsMembershipRule())
	})
}

func TestAccessControlPolicyRuleAutoAdd(t *testing.T) {
	t.Run("nil rule reports no mode", func(t *testing.T) {
		var rule *AccessControlPolicyRule
		require.Empty(t, rule.AutoAddMode())
		require.False(t, rule.AutoAdd())
		rule.SetAutoAddMode(AccessControlAutoAddAlways) // must not panic
	})

	t.Run("absent metadata reports no mode", func(t *testing.T) {
		rule := &AccessControlPolicyRule{Actions: []string{AccessControlPolicyActionMembership}}
		require.Empty(t, rule.AutoAddMode())
		require.False(t, rule.AutoAdd())
	})

	t.Run("setting a mode then clearing it leaves no residue", func(t *testing.T) {
		// The store filters on a jsonb containment predicate, so a lingering
		// empty auto_add would be inert but would leave rows inconsistent.
		rule := &AccessControlPolicyRule{Actions: []string{AccessControlPolicyActionMembership}}

		rule.SetAutoAddMode(AccessControlAutoAddAlways)
		require.Equal(t, AccessControlAutoAddAlways, rule.AutoAddMode())
		require.True(t, rule.AutoAdd())
		require.Equal(t, map[string]any{AccessControlRuleMetadataAutoAdd: AccessControlAutoAddAlways}, rule.Metadata)

		rule.SetAutoAddMode("")
		require.Empty(t, rule.AutoAddMode())
		require.Nil(t, rule.Metadata, "an emptied metadata bag must be dropped entirely")
	})

	t.Run("clearing the mode preserves other metadata keys", func(t *testing.T) {
		rule := &AccessControlPolicyRule{
			Actions:  []string{AccessControlPolicyActionMembership},
			Metadata: map[string]any{AccessControlRuleMetadataAutoAdd: AccessControlAutoAddAlways, "future_key": "v"},
		}
		rule.SetAutoAddMode("")
		require.Equal(t, map[string]any{"future_key": "v"}, rule.Metadata)
	})

	t.Run("unrecognized mode reads and writes as off", func(t *testing.T) {
		// Defensive: validation rejects these shapes on write, but a row from a
		// newer server or a hand edit must degrade to "off" rather than to a
		// mode this server cannot honour.
		rule := &AccessControlPolicyRule{
			Actions:  []string{AccessControlPolicyActionMembership},
			Metadata: map[string]any{AccessControlRuleMetadataAutoAdd: "some_future_mode"},
		}
		require.Empty(t, rule.AutoAddMode())
		require.False(t, rule.AutoAdd())

		rule.SetAutoAddMode("some_future_mode")
		require.Nil(t, rule.Metadata)
	})

	t.Run("non-string metadata value reports no mode", func(t *testing.T) {
		// The setting used to be a boolean; a row that predates the mode
		// migration must not read as on.
		rule := &AccessControlPolicyRule{
			Actions:  []string{AccessControlPolicyActionMembership},
			Metadata: map[string]any{AccessControlRuleMetadataAutoAdd: true},
		}
		require.Empty(t, rule.AutoAddMode())
		require.False(t, rule.AutoAdd())
	})
}

func TestAccessControlPolicyAutoAddMembers(t *testing.T) {
	t.Run("nil policy reports no mode", func(t *testing.T) {
		var policy *AccessControlPolicy
		require.Empty(t, policy.AutoAddMode())
		require.False(t, policy.AutoAddMembers())
		policy.SetAutoAddMode(AccessControlAutoAddAlways) // must not panic
	})

	t.Run("reads the existing membership rule", func(t *testing.T) {
		policy := &AccessControlPolicy{
			Rules: []AccessControlPolicyRule{
				{Name: "Uploads", Role: ChannelUserRoleId, Actions: []string{AccessControlPolicyActionUploadFileAttachment}, Expression: "true"},
				{Actions: []string{AccessControlPolicyActionMembership}, Expression: "true"},
			},
		}

		policy.SetAutoAddMode(AccessControlAutoAddAlways)
		require.Equal(t, AccessControlAutoAddAlways, policy.AutoAddMode())
		require.True(t, policy.AutoAddMembers())
		require.Len(t, policy.Rules, 2, "no carrier rule when a membership rule already exists")
		require.Nil(t, policy.Rules[0].Metadata, "permission rules must not gain metadata")
	})

	t.Run("import-only policy gains an expression-less carrier rule", func(t *testing.T) {
		// Children created by parent assignment carry no rules of their own, so
		// the carrier is the only place their setting can live.
		policy := &AccessControlPolicy{
			Type:    AccessControlPolicyTypeChannel,
			Imports: []string{NewId()},
		}

		policy.SetAutoAddMode(AccessControlAutoAddAlways)
		require.True(t, policy.AutoAddMembers())
		require.Len(t, policy.Rules, 1)
		require.Empty(t, policy.Rules[0].Expression)
		require.Equal(t, []string{AccessControlPolicyActionMembership}, policy.Rules[0].Actions)
	})

	t.Run("turning off on an import-only policy adds nothing", func(t *testing.T) {
		policy := &AccessControlPolicy{
			Type:    AccessControlPolicyTypeChannel,
			Imports: []string{NewId()},
		}

		policy.SetAutoAddMode("")
		require.False(t, policy.AutoAddMembers())
		require.Empty(t, policy.Rules, "off is the default; it needs no carrier")
	})

	t.Run("auto-add is not inherited from an imported parent", func(t *testing.T) {
		parent := &AccessControlPolicy{ID: NewId(), Type: AccessControlPolicyTypeParent}
		parent.SetAutoAddMode(AccessControlAutoAddAlways)

		child := &AccessControlPolicy{Type: AccessControlPolicyTypeChannel, Imports: []string{parent.ID}}
		require.Empty(t, child.AutoAddMode(), "the child owns its own setting")
	})
}

func TestPruneInertMembershipRule(t *testing.T) {
	membershipWithAutoAdd := func() AccessControlPolicyRule {
		rule := AccessControlPolicyRule{Actions: []string{AccessControlPolicyActionMembership}}
		rule.SetAutoAddMode(AccessControlAutoAddAlways)
		return rule
	}

	t.Run("nil policy does not panic", func(t *testing.T) {
		var policy *AccessControlPolicy
		policy.PruneInertMembershipRule()
	})

	t.Run("drops a membership rule with neither expression nor metadata", func(t *testing.T) {
		policy := &AccessControlPolicy{
			Rules: []AccessControlPolicyRule{
				{Actions: []string{AccessControlPolicyActionMembership}},
				{Name: "Uploads", Role: ChannelUserRoleId, Actions: []string{AccessControlPolicyActionUploadFileAttachment}, Expression: "true"},
			},
		}

		policy.PruneInertMembershipRule()
		require.Len(t, policy.Rules, 1)
		require.Equal(t, "Uploads", policy.Rules[0].Name)
	})

	t.Run("keeps a carrier rule that still holds metadata", func(t *testing.T) {
		policy := &AccessControlPolicy{Rules: []AccessControlPolicyRule{membershipWithAutoAdd()}}

		policy.PruneInertMembershipRule()
		require.Len(t, policy.Rules, 1)
		require.True(t, policy.AutoAddMembers())
	})

	t.Run("keeps a membership rule that has an expression", func(t *testing.T) {
		policy := &AccessControlPolicy{
			Rules: []AccessControlPolicyRule{{Actions: []string{AccessControlPolicyActionMembership}, Expression: "true"}},
		}

		policy.PruneInertMembershipRule()
		require.Len(t, policy.Rules, 1)
	})
}

func TestAccessControlPolicyRuleMetadataValidation(t *testing.T) {
	newPolicy := func(version string, rules ...AccessControlPolicyRule) *AccessControlPolicy {
		return &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Version:  version,
			Revision: 1,
			Rules:    rules,
		}
	}

	for _, version := range []string{AccessControlPolicyVersionV0_3, AccessControlPolicyVersionV0_4} {
		t.Run(version, func(t *testing.T) {
			t.Run("auto_add on a membership rule is valid", func(t *testing.T) {
				rule := AccessControlPolicyRule{Actions: []string{AccessControlPolicyActionMembership}, Expression: "true"}
				rule.SetAutoAddMode(AccessControlAutoAddAlways)
				require.Nil(t, newPolicy(version, rule).IsValid())
			})

			t.Run("expression-less membership carrier rule is valid", func(t *testing.T) {
				rule := AccessControlPolicyRule{Actions: []string{AccessControlPolicyActionMembership}}
				rule.SetAutoAddMode(AccessControlAutoAddAlways)
				require.Nil(t, newPolicy(version, rule).IsValid())
			})

			t.Run("an empty auto_add is accepted as off", func(t *testing.T) {
				// Clients turn the setting off by sending an empty mode; the
				// accessors canonicalize it away before it is stored.
				rule := AccessControlPolicyRule{
					Actions:    []string{AccessControlPolicyActionMembership},
					Expression: "true",
					Metadata:   map[string]any{AccessControlRuleMetadataAutoAdd: ""},
				}
				require.Nil(t, newPolicy(version, rule).IsValid())
			})

			t.Run("unknown metadata key is rejected", func(t *testing.T) {
				rule := AccessControlPolicyRule{
					Actions:    []string{AccessControlPolicyActionMembership},
					Expression: "true",
					Metadata:   map[string]any{"not_a_real_key": true},
				}
				appErr := newPolicy(version, rule).IsValid()
				require.NotNil(t, appErr)
				require.Equal(t, "model.access_policy.is_valid.rule_metadata_key.app_error", appErr.Id)
			})

			t.Run("non-string auto_add is rejected", func(t *testing.T) {
				rule := AccessControlPolicyRule{
					Actions:    []string{AccessControlPolicyActionMembership},
					Expression: "true",
					Metadata:   map[string]any{AccessControlRuleMetadataAutoAdd: true},
				}
				appErr := newPolicy(version, rule).IsValid()
				require.NotNil(t, appErr)
				require.Equal(t, "model.access_policy.is_valid.rule_metadata_auto_add_type.app_error", appErr.Id)
			})

			t.Run("unrecognized auto_add mode is rejected", func(t *testing.T) {
				rule := AccessControlPolicyRule{
					Actions:    []string{AccessControlPolicyActionMembership},
					Expression: "true",
					Metadata:   map[string]any{AccessControlRuleMetadataAutoAdd: "whenever"},
				}
				appErr := newPolicy(version, rule).IsValid()
				require.NotNil(t, appErr)
				require.Equal(t, "model.access_policy.is_valid.rule_metadata_auto_add_mode.app_error", appErr.Id)
			})

			t.Run("empty expression on a non-membership rule is rejected", func(t *testing.T) {
				rule := AccessControlPolicyRule{
					Name:    "Uploads",
					Role:    ChannelUserRoleId,
					Actions: []string{AccessControlPolicyActionUploadFileAttachment},
				}
				appErr := newPolicy(version, rule).IsValid()
				require.NotNil(t, appErr)
				require.Equal(t, "model.access_policy.is_valid.rule_expression.app_error", appErr.Id)
			})
		})
	}

	t.Run("auto_add on a permission rule is rejected", func(t *testing.T) {
		// Only v0.4 allows permission rules on a channel policy at all.
		rule := AccessControlPolicyRule{
			Name:       "Uploads",
			Role:       ChannelUserRoleId,
			Actions:    []string{AccessControlPolicyActionUploadFileAttachment},
			Expression: "true",
			Metadata:   map[string]any{AccessControlRuleMetadataAutoAdd: AccessControlAutoAddAlways},
		}
		appErr := newPolicy(AccessControlPolicyVersionV0_4, rule).IsValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.access_policy.is_valid.rule_metadata_auto_add.app_error", appErr.Id)
	})
}

// testPluginPolicyType is a well-formed plugin-owned policy type: the owning
// plugin ID, a colon, then the plugin's own resource-type name.
const testPluginPolicyType = "mattermost-ai:agent"

func TestAccessPolicyVersionV0_5(t *testing.T) {
	validPolicy := func(mutate func(p *AccessControlPolicy)) *AccessControlPolicy {
		p := &AccessControlPolicy{
			ID:       NewId(),
			Type:     testPluginPolicyType,
			Name:     "Agent policy",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_5,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{"use"},
				Expression: "user.attributes.dept == \"eng\"",
			}},
		}
		if mutate != nil {
			mutate(p)
		}
		return p
	}

	for _, pluginType := range []string{
		"mattermost-ai:agent",
		"mattermost-ai:service",
		"mattermost-ai:mcp",
		"com.example.plugin:widget",
	} {
		t.Run("valid policy for "+pluginType, func(t *testing.T) {
			p := validPolicy(func(p *AccessControlPolicy) { p.Type = pluginType })
			require.Nil(t, p.IsValid())
		})
	}

	t.Run("plugin-defined action accepted", func(t *testing.T) {
		p := validPolicy(func(p *AccessControlPolicy) { p.Rules[0].Actions = []string{"invoke_tool"} })
		require.Nil(t, p.IsValid())
	})

	t.Run("optional rule name accepted", func(t *testing.T) {
		p := validPolicy(func(p *AccessControlPolicy) { p.Rules[0].Name = "Named rule" })
		require.Nil(t, p.IsValid())
	})

	tests := []struct {
		name       string
		mutate     func(p *AccessControlPolicy)
		expectedID string
	}{
		{"legacy channel type rejected", func(p *AccessControlPolicy) { p.Type = AccessControlPolicyTypeChannel }, "model.access_policy.is_valid.plugin_type.app_error"},
		{"legacy parent type rejected", func(p *AccessControlPolicy) { p.Type = AccessControlPolicyTypeParent }, "model.access_policy.is_valid.plugin_type.app_error"},
		{"legacy permission type rejected", func(p *AccessControlPolicy) { p.Type = AccessControlPolicyTypePermission }, "model.access_policy.is_valid.plugin_type.app_error"},
		{"legacy team type rejected", func(p *AccessControlPolicy) { p.Type = AccessControlPolicyTypeTeam }, "model.access_policy.is_valid.plugin_type.app_error"},
		{"system_setting type rejected", func(p *AccessControlPolicy) { p.Type = AccessControlPolicyTypeSystemSetting }, "model.access_policy.is_valid.plugin_type.app_error"},
		{"unprefixed type rejected", func(p *AccessControlPolicy) { p.Type = "some-plugin.widget" }, "model.access_policy.is_valid.plugin_type.app_error"},
		{"empty resource-type segment rejected", func(p *AccessControlPolicy) { p.Type = "mattermost-ai:" }, "model.access_policy.is_valid.plugin_type.app_error"},
		{"empty plugin-ID segment rejected", func(p *AccessControlPolicy) { p.Type = ":agent" }, "model.access_policy.is_valid.plugin_type.app_error"},
		{"resource-type segment with a separator rejected", func(p *AccessControlPolicy) { p.Type = "mattermost-ai:agent:v2" }, "model.access_policy.is_valid.plugin_type.app_error"},
		{"oversized resource-type segment rejected", func(p *AccessControlPolicy) {
			p.Type = "mattermost-ai:" + strings.Repeat("a", MaxPluginResourceTypeLength+1)
		}, "model.access_policy.is_valid.plugin_type.app_error"},
		{"invalid id", func(p *AccessControlPolicy) { p.ID = "short" }, "model.access_policy.is_valid.id.app_error"},
		{"empty name", func(p *AccessControlPolicy) { p.Name = "" }, "model.access_policy.is_valid.name.app_error"},
		{"oversized name", func(p *AccessControlPolicy) { p.Name = strings.Repeat("a", MaxPolicyNameLength+1) }, "model.access_policy.is_valid.name.app_error"},
		{"negative revision", func(p *AccessControlPolicy) { p.Revision = -1 }, "model.access_policy.is_valid.revision.app_error"},
		{"zero rules", func(p *AccessControlPolicy) { p.Rules = nil }, "model.access_policy.is_valid.rules.app_error"},
		{"imports present", func(p *AccessControlPolicy) { p.Imports = []string{NewId()} }, "model.access_policy.is_valid.imports.app_error"},
		{"roles present", func(p *AccessControlPolicy) { p.Roles = []string{SystemUserRoleId} }, "model.access_policy.is_valid.roles.app_error"},
		{"empty actions", func(p *AccessControlPolicy) { p.Rules[0].Actions = nil }, "model.access_policy.is_valid.actions.app_error"},
		{"wildcard action rejected", func(p *AccessControlPolicy) { p.Rules[0].Actions = []string{"*"} }, "model.access_policy.is_valid.actions.app_error"},
		{"malformed action rejected", func(p *AccessControlPolicy) { p.Rules[0].Actions = []string{"Use It"} }, "model.access_policy.is_valid.actions.app_error"},
		{"rule role rejected", func(p *AccessControlPolicy) { p.Rules[0].Role = ChannelUserRoleId }, "model.access_policy.is_valid.rule_role.app_error"},
		{"oversized rule name", func(p *AccessControlPolicy) { p.Rules[0].Name = strings.Repeat("a", MaxPolicyNameLength+1) }, "model.access_policy.is_valid.rule_name.app_error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := validPolicy(tc.mutate)
			err := p.IsValid()
			require.NotNil(t, err)
			require.Equal(t, tc.expectedID, err.Id)
		})
	}

	// Scope rejections go through the top-level IsValid because
	// validateScope runs first for non-empty scopes.
	t.Run("team scope rejected", func(t *testing.T) {
		p := validPolicy(func(p *AccessControlPolicy) {
			p.Scope = AccessControlPolicyScopeTeam
			p.ScopeID = NewId()
		})
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.scope.app_error", err.Id)
	})

	t.Run("scope id without scope rejected", func(t *testing.T) {
		p := validPolicy(func(p *AccessControlPolicy) { p.ScopeID = NewId() })
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.scope_id_without_scope.app_error", err.Id)
	})

	t.Run("invalid semver rejected", func(t *testing.T) {
		// A bad semver can't reach the v0.5 validator through the IsValid
		// switch, so exercise the validator directly.
		p := validPolicy(nil)
		p.Version = "not-semver"
		err := p.accessPolicyVersionV0_5()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.version.app_error", err.Id)
	})
}

func TestSplitPluginAccessControlPolicyType(t *testing.T) {
	valid := []struct {
		policyType   string
		pluginID     string
		resourceType string
	}{
		{"mattermost-ai:agent", "mattermost-ai", "agent"},
		{"com.example.plugin:widget", "com.example.plugin", "widget"},
		{"my_plugin:some.nested-type", "my_plugin", "some.nested-type"},
		{"mattermost-ai:" + strings.Repeat("a", MaxPluginResourceTypeLength), "mattermost-ai", strings.Repeat("a", MaxPluginResourceTypeLength)},
		// Exactly the column width: a 63-char plugin ID + ":" + 64-char type.
		{
			strings.Repeat("p", MaxPolicyTypeLength-MaxPluginResourceTypeLength-1) + ":" + strings.Repeat("a", MaxPluginResourceTypeLength),
			strings.Repeat("p", MaxPolicyTypeLength-MaxPluginResourceTypeLength-1),
			strings.Repeat("a", MaxPluginResourceTypeLength),
		},
	}
	for _, tc := range valid {
		t.Run("valid "+tc.policyType, func(t *testing.T) {
			pluginID, resourceType, ok := SplitPluginAccessControlPolicyType(tc.policyType)
			require.True(t, ok)
			require.Equal(t, tc.pluginID, pluginID)
			require.Equal(t, tc.resourceType, resourceType)
			require.True(t, IsPluginAccessControlPolicyType(tc.policyType))
		})
	}

	invalid := []string{
		AccessControlPolicyTypeParent,
		AccessControlPolicyTypeChannel,
		AccessControlPolicyTypePermission,
		AccessControlPolicyTypeTeam,
		"mattermost-ai.agent",
		"mattermost-ai:",
		":agent",
		"ab:agent",                 // plugin ID shorter than MinIdLength
		"mattermost ai:agent",      // space is not a valid plugin-ID character
		"mattermost-ai:agent:v2",   // separator inside the resource type
		"mattermost-ai:agent type", // space inside the resource type
		"mattermost-ai:" + strings.Repeat("a", MaxPluginResourceTypeLength+1),
		// One over the column width, with both segments individually valid.
		strings.Repeat("p", MaxPolicyTypeLength-MaxPluginResourceTypeLength) + ":" + strings.Repeat("a", MaxPluginResourceTypeLength),
		"",
	}
	for _, policyType := range invalid {
		t.Run("invalid "+policyType, func(t *testing.T) {
			_, _, ok := SplitPluginAccessControlPolicyType(policyType)
			require.False(t, ok)
			require.False(t, IsPluginAccessControlPolicyType(policyType))
			require.False(t, PluginOwnsAccessControlPolicyType("mattermost-ai", policyType))
		})
	}
}

func TestPluginOwnsAccessControlPolicyType(t *testing.T) {
	tests := []struct {
		name       string
		pluginID   string
		policyType string
		want       bool
	}{
		{"owner matches", "mattermost-ai", "mattermost-ai:agent", true},
		{"foreign plugin", "other-plugin", "mattermost-ai:agent", false},
		{"empty plugin ID", "", "mattermost-ai:agent", false},
		{"core policy type", "mattermost-ai", AccessControlPolicyTypeChannel, false},
		// The stored type is matched byte-for-byte on delete and during
		// evaluation, so a case variant that could Get but never Delete would
		// be a trap.
		{"caller ID case mismatch", "Mattermost-AI", "mattermost-ai:agent", false},
		{"stored prefix case mismatch", "mattermost-ai", "Mattermost-AI:agent", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, PluginOwnsAccessControlPolicyType(tc.pluginID, tc.policyType))
		})
	}
}

func TestIsValidPolicyAction(t *testing.T) {
	for _, action := range []string{
		AccessControlPolicyActionMembership,
		AccessControlPolicyActionUploadFileAttachment,
		"use",
		"invoke_tool",
		"read2",
	} {
		require.True(t, IsValidPolicyAction(action), action)
	}

	for _, action := range []string{
		"",
		"*",
		"Use",
		"use it",
		"use-it",
		"_use",
		"use_",
		"use__it",
		strings.Repeat("a", MaxPolicyActionLength+1),
	} {
		require.False(t, IsValidPolicyAction(action), action)
	}
}

func TestInheritV0_5Rejected(t *testing.T) {
	parent := &AccessControlPolicy{
		ID:       NewId(),
		Type:     AccessControlPolicyTypeParent,
		Name:     "Parent",
		Version:  AccessControlPolicyVersionV0_3,
		Revision: 0,
		Rules: []AccessControlPolicyRule{{
			Actions:    []string{AccessControlPolicyActionMembership},
			Expression: "true",
		}},
	}
	child := &AccessControlPolicy{
		ID:       NewId(),
		Type:     testPluginPolicyType,
		Name:     "Agent policy",
		Version:  AccessControlPolicyVersionV0_5,
		Revision: 0,
		Rules: []AccessControlPolicyRule{{
			Actions:    []string{"use"},
			Expression: "true",
		}},
	}
	err := child.Inherit(parent)
	require.NotNil(t, err)
	require.Equal(t, "model.access_policy.inherit.version.app_error", err.Id)
	require.Empty(t, child.Imports)
}

// TestChannelReadAccessAction covers what is particular to channel_read_access. The
// generic permission-action rules are covered by TestAccessPolicyVersionV0_3 and
// TestAccessPolicyVersionV0_4; on top of them, v0.3 accepts channel_read_access only
// where the policy resolves to a channel.
func TestChannelReadAccessAction(t *testing.T) {
	t.Run("is registered as a permission action", func(t *testing.T) {
		require.True(t, IsPermissionAction(AccessControlPolicyActionChannelReadAccess))
		require.True(t, allowedActionsV0_3[AccessControlPolicyActionChannelReadAccess])

		// The action can be on any rule, not just the first.
		policy := &AccessControlPolicy{Rules: []AccessControlPolicyRule{
			{Actions: []string{AccessControlPolicyActionMembership}},
			{Actions: []string{AccessControlPolicyActionChannelReadAccess}},
		}}
		require.True(t, policy.HasPermissionRuleAction())
	})

	t.Run("is gated by the ChannelPermissionActions flag", func(t *testing.T) {
		require.True(t, IsChannelPermissionAction(AccessControlPolicyActionChannelReadAccess))
		require.True(t, IsChannelPermissionAction(AccessControlPolicyActionChannelWriteAccess))
		require.True(t, IsChannelPermissionAction(AccessControlPolicyActionChannelManagementAccess))
		require.False(t, IsChannelPermissionAction(AccessControlPolicyActionUploadFileAttachment))
		require.False(t, IsChannelPermissionAction(AccessControlPolicyActionMembership))

		policy := &AccessControlPolicy{Rules: []AccessControlPolicyRule{
			{Actions: []string{AccessControlPolicyActionMembership}},
			{Actions: []string{AccessControlPolicyActionChannelReadAccess}},
		}}
		require.True(t, policy.HasChannelPermissionAction())

		fileOnly := &AccessControlPolicy{Rules: []AccessControlPolicyRule{
			{Actions: []string{AccessControlPolicyActionUploadFileAttachment}},
		}}
		require.False(t, fileOnly.HasChannelPermissionAction())

		var nilPolicy *AccessControlPolicy
		require.False(t, nilPolicy.HasChannelPermissionAction())
	})

	t.Run("accepted on a v0.3 system permission policy", func(t *testing.T) {
		// Session attributes are allowed here, unlike on a membership rule.
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypePermission,
			Name:     "Restrict viewing",
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{SystemUserRoleId},
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionChannelReadAccess},
				Expression: `user.session.device_type == "desktop"`,
			}},
		}
		require.Nil(t, policy.IsValid())
	})

	t.Run("accepted on a v0.3 channel policy", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionChannelReadAccess},
				Expression: `user.attributes.dept == "eng"`,
			}},
		}
		require.Nil(t, policy.IsValid())
	})

	// v0.4 rejects every permission action outside channel policies, but the app layer
	// stamps every policy v0.3 and only bumps channel policies to v0.4, so v0.3 is the
	// version parent and team policies actually reach.
	t.Run("rejected on a v0.3 parent or team policy", func(t *testing.T) {
		for _, policyType := range []string{AccessControlPolicyTypeParent, AccessControlPolicyTypeTeam} {
			policy := &AccessControlPolicy{
				ID:       NewId(),
				Type:     policyType,
				Name:     "Not a channel",
				Revision: 0,
				Version:  AccessControlPolicyVersionV0_3,
				Rules: []AccessControlPolicyRule{{
					Actions:    []string{AccessControlPolicyActionChannelReadAccess},
					Expression: "true",
				}},
			}
			err := policy.IsValid()
			require.NotNil(t, err, policyType)
			require.Equal(t, "model.access_policy.is_valid.actions.channel_read_access_type.app_error", err.Id, policyType)
		}
	})

	t.Run("other permission actions are still allowed on a v0.3 parent or team policy", func(t *testing.T) {
		// The v0.3 guard must be scoped to channel_read_access. The file actions are
		// permission actions too, and v0.3 accepts them on these types.
		for _, policyType := range []string{AccessControlPolicyTypeParent, AccessControlPolicyTypeTeam} {
			policy := &AccessControlPolicy{
				ID:       NewId(),
				Type:     policyType,
				Name:     "Not a channel",
				Revision: 0,
				Version:  AccessControlPolicyVersionV0_3,
				Rules: []AccessControlPolicyRule{{
					Actions:    []string{AccessControlPolicyActionUploadFileAttachment},
					Expression: "true",
				}},
			}
			require.Nil(t, policy.IsValid(), policyType)
		}
	})
}

// TestChannelWriteAndManagementAccessActions covers how channel_write_access and
// channel_management_access validate. They share every rule: permission action,
// channel-role requirement on v0.4, channel-resolving policy types only.
func TestChannelWriteAndManagementAccessActions(t *testing.T) {
	for _, action := range []string{
		AccessControlPolicyActionChannelWriteAccess,
		AccessControlPolicyActionChannelManagementAccess,
	} {
		t.Run(action, func(t *testing.T) {
			t.Run("is a permission action", func(t *testing.T) {
				require.True(t, IsPermissionAction(action))
				require.True(t, allowedActionsV0_3[action])
			})

			t.Run("accepted on a v0.3 system permission policy with session attributes", func(t *testing.T) {
				policy := &AccessControlPolicy{
					ID:       NewId(),
					Type:     AccessControlPolicyTypePermission,
					Name:     "Managed devices only",
					Revision: 0,
					Version:  AccessControlPolicyVersionV0_3,
					Roles:    []string{SystemUserRoleId},
					Rules: []AccessControlPolicyRule{{
						Actions:    []string{action},
						Expression: `user.session.ip_address.inCIDR("10.0.0.0/8")`,
					}},
				}
				require.Nil(t, policy.IsValid())
			})

			t.Run("accepted on a v0.4 channel policy with name and channel role", func(t *testing.T) {
				policy := &AccessControlPolicy{
					ID:       NewId(),
					Type:     AccessControlPolicyTypeChannel,
					Revision: 0,
					Version:  AccessControlPolicyVersionV0_4,
					Rules: []AccessControlPolicyRule{{
						Name:       "Members only",
						Role:       ChannelUserRoleId,
						Actions:    []string{action},
						Expression: `user.attributes.dept == "eng"`,
					}},
				}
				require.Nil(t, policy.IsValid())
			})

			t.Run("v0.4 channel rule requires a channel-scoped role", func(t *testing.T) {
				policy := &AccessControlPolicy{
					ID:       NewId(),
					Type:     AccessControlPolicyTypeChannel,
					Revision: 0,
					Version:  AccessControlPolicyVersionV0_4,
					Rules: []AccessControlPolicyRule{{
						Name:       "No role",
						Actions:    []string{action},
						Expression: "true",
					}},
				}
				require.NotNil(t, policy.IsValid())
			})

			// Same reasoning as the read action: parent and team policies never resolve
			// to a channel, and v0.3 is the version those types actually reach.
			for _, policyType := range []string{AccessControlPolicyTypeParent, AccessControlPolicyTypeTeam} {
				t.Run("rejected on a v0.3 "+policyType+" policy", func(t *testing.T) {
					policy := &AccessControlPolicy{
						ID:       NewId(),
						Type:     policyType,
						Name:     "Not a channel",
						Revision: 0,
						Version:  AccessControlPolicyVersionV0_3,
						Rules: []AccessControlPolicyRule{{
							Actions:    []string{action},
							Expression: "true",
						}},
					}
					err := policy.IsValid()
					require.NotNil(t, err)
					require.Equal(t, "model.access_policy.is_valid.actions."+action+"_type.app_error", err.Id)
				})
			}
		})
	}

	t.Run("all channel-access actions and the file actions may share a rule", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Name: "Everything at once",
				Role: ChannelUserRoleId,
				Actions: []string{
					AccessControlPolicyActionChannelReadAccess,
					AccessControlPolicyActionChannelWriteAccess,
					AccessControlPolicyActionChannelManagementAccess,
					AccessControlPolicyActionUploadFileAttachment,
				},
				Expression: "true",
			}},
		}
		require.Nil(t, policy.IsValid())
	})
}

// A v0.3 system permission policy is resolved for system_admin, system_guest or
// system_user, or for system_bot ahead of those when the subject is a bot, and never
// with a channel role, so a channel-access rule shaped any other way would save but
// never apply.
func TestChannelAccessActionsOnPermissionPolicyRoles(t *testing.T) {
	permissionPolicy := func(role, ruleRole, action string) *AccessControlPolicy {
		return &AccessControlPolicy{
			ID:      NewId(),
			Type:    AccessControlPolicyTypePermission,
			Name:    "Channel access",
			Version: AccessControlPolicyVersionV0_3,
			Roles:   []string{role},
			Rules: []AccessControlPolicyRule{{
				Role:       ruleRole,
				Actions:    []string{action},
				Expression: `user.attributes.dept == "eng"`,
			}},
		}
	}

	for _, action := range []string{
		AccessControlPolicyActionChannelReadAccess,
		AccessControlPolicyActionChannelWriteAccess,
		AccessControlPolicyActionChannelManagementAccess,
	} {
		t.Run(action, func(t *testing.T) {
			for _, role := range []string{SystemUserRoleId, SystemGuestRoleId, SystemAdminRoleId, AccessControlPolicyRoleSystemBot} {
				t.Run("accepted for "+role, func(t *testing.T) {
					require.Nil(t, permissionPolicy(role, "", action).IsValid())
				})
			}

			t.Run("rejected for a custom system role", func(t *testing.T) {
				appErr := permissionPolicy("custom_auditor", "", action).IsValid()
				require.NotNil(t, appErr)
				require.Equal(t, "model.access_policy.is_valid.actions.channel_access_policy_role.app_error", appErr.Id)
			})

			for _, role := range []string{SystemUserRoleId, AccessControlPolicyRoleSystemBot} {
				t.Run("rejected for a rule carrying a role on "+role, func(t *testing.T) {
					appErr := permissionPolicy(role, ChannelUserRoleId, action).IsValid()
					require.NotNil(t, appErr)
					require.Equal(t, "model.access_policy.is_valid.actions.channel_access_rule_role.app_error", appErr.Id)
				})
			}
		})
	}

	t.Run("file actions on a custom system role are left as they were", func(t *testing.T) {
		require.Nil(t, permissionPolicy("custom_auditor", "", AccessControlPolicyActionUploadFileAttachment).IsValid())
	})
}

// TestCreateBurnOnReadPostAction covers how create_burn_on_read_post validates.
// It is a permission action, so a v0.4 channel policy needs a channel role and a
// unique rule name for it. A v0.3 system permission policy needs neither — its
// role comes from the policy-level Roles field.
func TestCreateBurnOnReadPostAction(t *testing.T) {
	t.Run("is a permission action", func(t *testing.T) {
		require.True(t, IsPermissionAction(AccessControlPolicyActionCreateBurnOnReadPost))
		require.True(t, allowedActionsV0_3[AccessControlPolicyActionCreateBurnOnReadPost])
	})

	t.Run("valid on a v0.3 system permission policy", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Name:     "Burn-on-read for engineering",
			Type:     AccessControlPolicyTypePermission,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_3,
			Roles:    []string{SystemUserRoleId},
			Rules: []AccessControlPolicyRule{{
				Actions:    []string{AccessControlPolicyActionCreateBurnOnReadPost},
				Expression: "user.attributes.dept == \"eng\"",
			}},
		}
		require.Nil(t, policy.accessPolicyVersionV0_3())
	})

	t.Run("valid on a v0.4 channel policy with a channel role and rule name", func(t *testing.T) {
		policy := &AccessControlPolicy{
			ID:       NewId(),
			Type:     AccessControlPolicyTypeChannel,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_4,
			Rules: []AccessControlPolicyRule{{
				Name:       "Burn-on-read for engineering",
				Role:       ChannelUserRoleId,
				Actions:    []string{AccessControlPolicyActionCreateBurnOnReadPost},
				Expression: "user.attributes.dept == \"eng\"",
			}},
		}
		require.Nil(t, policy.accessPolicyVersionV0_4())
	})
}

func TestAccessControlPolicyRuleValues(t *testing.T) {
	t.Run("nil rule reports nil values", func(t *testing.T) {
		var rule *AccessControlPolicyRule
		require.Nil(t, rule.Values())
		rule.SetValues(map[string]any{"MobileEnableBiometrics": true})
	})

	t.Run("absent or empty metadata reports nil values", func(t *testing.T) {
		rule := &AccessControlPolicyRule{Actions: []string{"MobileEnableBiometrics"}}
		require.Nil(t, rule.Values())

		rule.Metadata = map[string]any{AccessControlRuleMetadataValues: map[string]any{}}
		require.Nil(t, rule.Values())
	})

	t.Run("setting values then clearing leaves no residue", func(t *testing.T) {
		rule := &AccessControlPolicyRule{Actions: []string{"MobileEnableBiometrics"}}

		input := map[string]any{"MobileEnableBiometrics": true}
		rule.SetValues(input)
		// Mutating caller input or returned map must not mutate stored metadata.
		input["MobileEnableBiometrics"] = false
		require.Equal(t, map[string]any{"MobileEnableBiometrics": true}, rule.Values())

		got := rule.Values()
		got["MobileEnableBiometrics"] = false
		require.Equal(t, map[string]any{"MobileEnableBiometrics": true}, rule.Values())
		require.Equal(t, map[string]any{
			AccessControlRuleMetadataValues: map[string]any{"MobileEnableBiometrics": true},
		}, rule.Metadata)

		rule.SetValues(nil)
		require.Nil(t, rule.Values())
		require.Nil(t, rule.Metadata)
	})

	t.Run("clearing values preserves other metadata keys", func(t *testing.T) {
		rule := &AccessControlPolicyRule{
			Metadata: map[string]any{
				AccessControlRuleMetadataValues: map[string]any{"MobileEnableBiometrics": true},
				"future_key":                    "v",
			},
		}
		rule.SetValues(map[string]any{})
		require.Equal(t, map[string]any{"future_key": "v"}, rule.Metadata)
	})

	t.Run("non-map[string]any metadata values report nil", func(t *testing.T) {
		rule := &AccessControlPolicyRule{}
		for _, malformed := range []any{
			nil,
			"true",
			true,
			[]string{"true"},
			map[string]string{"MobileEnableBiometrics": "true"},
		} {
			rule.Metadata = map[string]any{AccessControlRuleMetadataValues: malformed}
			require.Nil(t, rule.Values())
		}
	})
}

func TestSystemSettingPolicyValidation(t *testing.T) {
	t.Run("default registry registers mobile security settings", func(t *testing.T) {
		for _, key := range []string{
			ClientConfigKeyMobileEnableBiometrics,
			ClientConfigKeyMobilePreventScreenCapture,
		} {
			def, ok := LookupSystemSettingDefinition(key)
			require.True(t, ok, "expected %s to be registered", key)
			require.NoError(t, def.ValidateValue(true))
			require.NoError(t, def.ValidateValue(false))
			require.Error(t, def.ValidateValue("true"))
			require.Error(t, def.ValidateValue(1))
			require.Error(t, def.ValidateValue(nil))

			formattedTrue, err := def.FormatClientValue(true)
			require.NoError(t, err)
			require.Equal(t, "true", formattedTrue)

			formattedFalse, err := def.FormatClientValue(false)
			require.NoError(t, err)
			require.Equal(t, "false", formattedFalse)
		}

		_, ok := LookupSystemSettingDefinition("UnknownSetting")
		require.False(t, ok)
	})

	t.Run("default feature flag is disabled", func(t *testing.T) {
		var flags FeatureFlags
		flags.SetDefaults()
		require.False(t, flags.SystemSettingPolicies)
	})

	const (
		testBoolKey   = "TestBoolSetting"
		testStringKey = "TestStringSetting"
		testNumberKey = "TestNumberSetting"
		testSelectKey = "TestSelectSetting"
	)

	testDefs := map[string]SystemSettingDefinition{
		testBoolKey: {
			Validate: func(val any) error {
				if _, ok := val.(bool); !ok {
					return errors.New("value must be a boolean")
				}
				return nil
			},
			Format: func(val any) string {
				return strconv.FormatBool(val.(bool))
			},
		},
		testStringKey: {
			Validate: func(val any) error {
				v, ok := val.(string)
				if !ok {
					return errors.New("value must be a string")
				}
				var cfg Config
				cfg.SetDefaults()
				cfg.TeamSettings.SiteName = &v
				if appErr := cfg.TeamSettings.isValid(); appErr != nil {
					return appErr
				}
				return nil
			},
			Format: func(val any) string {
				return val.(string)
			},
		},
		testNumberKey: {
			Validate: func(val any) error {
				var v int64
				switch n := val.(type) {
				case int:
					v = int64(n)
				case int64:
					v = n
				case float64:
					if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < -float64(1<<63) || n >= float64(1<<63) {
						return errors.New("value must be an integer")
					}
					v = int64(n)
				default:
					return errors.New("value must be an integer")
				}
				var cfg Config
				cfg.SetDefaults()
				cfg.TeamSettings.UserStatusAwayTimeout = &v
				if appErr := cfg.TeamSettings.isValid(); appErr != nil {
					return appErr
				}
				return nil
			},
			Format: func(val any) string {
				switch n := val.(type) {
				case int:
					return strconv.Itoa(n)
				case int64:
					return strconv.FormatInt(n, 10)
				default:
					return strconv.FormatInt(int64(val.(float64)), 10)
				}
			},
		},
		testSelectKey: {
			Validate: func(val any) error {
				v, ok := val.(string)
				if !ok {
					return errors.New("value must be a string")
				}
				var cfg Config
				cfg.SetDefaults()
				cfg.TeamSettings.TeammateNameDisplay = &v
				if appErr := cfg.TeamSettings.isValid(); appErr != nil {
					return appErr
				}
				return nil
			},
			Format: func(val any) string {
				return val.(string)
			},
		},
	}
	SetSystemSettingDefinitionsForTesting(t, testDefs)

	newRule := func(expr string, values map[string]any, actions ...string) AccessControlPolicyRule {
		r := AccessControlPolicyRule{
			Actions:    actions,
			Expression: expr,
		}
		r.SetValues(values)
		return r
	}

	validPolicy := func() *AccessControlPolicy {
		return &AccessControlPolicy{
			ID:       NewId(),
			Name:     "Scoped settings for Finance",
			Type:     AccessControlPolicyTypeSystemSetting,
			Revision: 0,
			Version:  AccessControlPolicyVersionV0_6,
			Roles:    []string{SystemUserRoleId},
			Rules: []AccessControlPolicyRule{
				newRule(`user.attributes.Department == "Finance"`, map[string]any{testBoolKey: true}, testBoolKey),
			},
		}
	}

	t.Run("LookupSystemSettingDefinition and ValidateValue run setting adapters", func(t *testing.T) {
		boolDef, ok := LookupSystemSettingDefinition(testBoolKey)
		require.True(t, ok)
		require.NoError(t, boolDef.ValidateValue(true))
		require.NoError(t, boolDef.ValidateValue(false))
		require.Error(t, boolDef.ValidateValue("true"))
		require.Error(t, boolDef.ValidateValue(1))
		require.Error(t, boolDef.ValidateValue(nil))

		numDef, ok := LookupSystemSettingDefinition(testNumberKey)
		require.True(t, ok)
		require.NoError(t, numDef.ValidateValue(42))
		require.NoError(t, numDef.ValidateValue(int64(300)))
		require.NoError(t, numDef.ValidateValue(float64(100)))
		require.Error(t, numDef.ValidateValue(0))
		require.Error(t, numDef.ValidateValue(-10))
		require.Error(t, numDef.ValidateValue(3.14))
		require.Error(t, numDef.ValidateValue(math.NaN()))
		require.Error(t, numDef.ValidateValue(math.Inf(1)))
		require.Error(t, numDef.ValidateValue(float64(1<<63)))
		require.Error(t, numDef.ValidateValue("42"))
		require.Error(t, numDef.ValidateValue(true))

		selectDef, ok := LookupSystemSettingDefinition(testSelectKey)
		require.True(t, ok)
		require.NoError(t, selectDef.ValidateValue(ShowUsername))
		require.NoError(t, selectDef.ValidateValue(ShowFullName))
		require.Error(t, selectDef.ValidateValue("invalid_display_mode"))
		require.Error(t, selectDef.ValidateValue(1))

		strDef, ok := LookupSystemSettingDefinition(testStringKey)
		require.True(t, ok)
		require.NoError(t, strDef.ValidateValue("Finance Workspace"))
		require.NoError(t, strDef.ValidateValue(""))
		require.Error(t, strDef.ValidateValue(strings.Repeat("a", SitenameMaxLength+1)))
		require.Error(t, strDef.ValidateValue(true))
		require.Error(t, strDef.ValidateValue(42))

		require.Error(t, (SystemSettingDefinition{}).ValidateValue("anything"))

		got, err := boolDef.FormatClientValue(true)
		require.NoError(t, err)
		require.Equal(t, "true", got)
		got, err = boolDef.FormatClientValue(false)
		require.NoError(t, err)
		require.Equal(t, "false", got)
		_, err = boolDef.FormatClientValue("true")
		require.Error(t, err)
		_, err = boolDef.FormatClientValue(nil)
		require.Error(t, err)

		got, err = numDef.FormatClientValue(42)
		require.NoError(t, err)
		require.Equal(t, "42", got)
		got, err = numDef.FormatClientValue(float64(100))
		require.NoError(t, err)
		require.Equal(t, "100", got)
		_, err = numDef.FormatClientValue(-10)
		require.Error(t, err)

		got, err = strDef.FormatClientValue("Finance Workspace")
		require.NoError(t, err)
		require.Equal(t, "Finance Workspace", got)

		_, err = (SystemSettingDefinition{Validate: boolDef.Validate}).FormatClientValue(true)
		require.Error(t, err)
		_, err = (SystemSettingDefinition{Format: boolDef.Format}).FormatClientValue(true)
		require.Error(t, err)
	})

	t.Run("valid multi-setting single rule and multi-rule policies round-trip JSON", func(t *testing.T) {
		expr := `user.attributes.Department == "Finance"`

		// Single rule configuring multiple settings via Actions + Metadata["values"]
		singleRulePolicy := validPolicy()
		singleRulePolicy.Rules = []AccessControlPolicyRule{{
			Name:       "Finance settings",
			Actions:    []string{testBoolKey, testStringKey, testNumberKey, testSelectKey},
			Expression: expr,
		}}
		singleRulePolicy.Rules[0].SetValues(map[string]any{
			testBoolKey:   false,
			testStringKey: "custom",
			testNumberKey: 100,
			testSelectKey: ShowFullName,
		})
		require.Nil(t, singleRulePolicy.IsValid())

		raw, marshalErr := json.Marshal(singleRulePolicy)
		require.NoError(t, marshalErr)
		var decoded AccessControlPolicy
		require.NoError(t, json.Unmarshal(raw, &decoded))
		require.Nil(t, decoded.IsValid())
		// JSON unmarshals numbers into float64 inside map[string]any.
		require.Equal(t, map[string]any{
			testBoolKey:   false,
			testStringKey: "custom",
			testNumberKey: float64(100),
			testSelectKey: ShowFullName,
		}, decoded.Rules[0].Values())

		// Multiple rules sharing the same expression across distinct settings
		multiRulePolicy := validPolicy()
		multiRulePolicy.Rules = []AccessControlPolicyRule{
			newRule(expr, map[string]any{testBoolKey: false}, testBoolKey),
			newRule(expr, map[string]any{testStringKey: "custom"}, testStringKey),
			newRule(expr, map[string]any{testNumberKey: 100}, testNumberKey),
			newRule(expr, map[string]any{testSelectKey: ShowFullName}, testSelectKey),
		}
		require.Nil(t, multiRulePolicy.IsValid())
	})

	t.Run("rejects system_setting type outside v0.6", func(t *testing.T) {
		for _, version := range []string{
			AccessControlPolicyVersionV0_1,
			AccessControlPolicyVersionV0_2,
			AccessControlPolicyVersionV0_3,
			AccessControlPolicyVersionV0_4,
		} {
			p := validPolicy()
			p.Version = version
			err := p.IsValid()
			require.NotNil(t, err, version)
			require.Equal(t, "model.access_policy.is_valid.type.app_error", err.Id, version)
		}

		p := validPolicy()
		p.Version = AccessControlPolicyVersionV0_5
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.plugin_type.app_error", err.Id)
	})

	t.Run("rejects non-system_setting types on v0.6", func(t *testing.T) {
		for _, policyType := range []string{
			AccessControlPolicyTypeChannel,
			AccessControlPolicyTypeParent,
			AccessControlPolicyTypeTeam,
			AccessControlPolicyTypePermission,
			testPluginPolicyType,
		} {
			p := validPolicy()
			p.Type = policyType
			err := p.IsValid()
			require.NotNil(t, err, policyType)
			require.Equal(t, "model.access_policy.is_valid.type.app_error", err.Id, policyType)
		}
	})

	t.Run("rejects invalid id, negative revision, and invalid semver on v0.6", func(t *testing.T) {
		p := validPolicy()
		p.ID = "short"
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.id.app_error", err.Id)

		p = validPolicy()
		p.Revision = -1
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.revision.app_error", err.Id)

		p = validPolicy()
		p.Version = "not-semver"
		err = p.accessPolicyVersionV0_6()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.version.app_error", err.Id)
	})

	t.Run("requires non-empty name within max length", func(t *testing.T) {
		p := validPolicy()
		p.Name = ""
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.name.app_error", err.Id)

		p.Name = strings.Repeat("a", MaxPolicyNameLength+1)
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.name.app_error", err.Id)
	})

	t.Run("requires at least one rule", func(t *testing.T) {
		p := validPolicy()
		p.Rules = nil
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rules.app_error", err.Id)
	})

	t.Run("requires single role", func(t *testing.T) {
		p := validPolicy()
		p.Roles = nil
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.roles.app_error", err.Id)

		p.Roles = []string{"   "}
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.roles.app_error", err.Id)

		p.Roles = []string{SystemUserRoleId, SystemAdminRoleId}
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.roles.app_error", err.Id)
	})

	t.Run("accepts only supported human system roles", func(t *testing.T) {
		for _, role := range []string{SystemUserRoleId, SystemAdminRoleId, SystemGuestRoleId} {
			p := validPolicy()
			p.Roles = []string{role}
			require.Nil(t, p.IsValid(), "expected role %q to be valid", role)
		}

		for _, badRole := range []string{AccessControlPolicyRoleSystemBot, SystemManagerRoleId, "custom_system_role", ChannelUserRoleId, TeamAdminRoleId} {
			p := validPolicy()
			p.Roles = []string{badRole}
			err := p.IsValid()
			require.NotNil(t, err, "expected role %q to be rejected", badRole)
			require.Equal(t, "model.access_policy.is_valid.system_setting_role.app_error", err.Id)
		}
	})

	t.Run("rejects imports and scope", func(t *testing.T) {
		p := validPolicy()
		p.Imports = []string{NewId()}
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.imports.app_error", err.Id)

		p = validPolicy()
		p.Scope = AccessControlPolicyScopeTeam
		p.ScopeID = NewId()
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.scope.app_error", err.Id)

		p = validPolicy()
		p.ScopeID = NewId()
		err = p.accessPolicyVersionV0_6()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.scope.app_error", err.Id)
	})

	t.Run("rejects empty actions", func(t *testing.T) {
		p := validPolicy()
		p.Rules[0].Actions = nil
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.actions.app_error", err.Id)
	})

	t.Run("rejects unknown setting key", func(t *testing.T) {
		p := validPolicy()
		p.Rules[0].Actions = []string{"SiteURL"}
		p.Rules[0].SetValues(map[string]any{"SiteURL": "https://example.com"})
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.system_setting_key.app_error", err.Id)
	})

	t.Run("rejects duplicate setting key within one rule or across rules", func(t *testing.T) {
		p := validPolicy()
		p.Rules[0].Actions = []string{testBoolKey, testBoolKey}
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.system_setting_duplicate_key.app_error", err.Id)

		p = validPolicy()
		p.Rules = append(p.Rules, newRule(p.Rules[0].Expression, map[string]any{testBoolKey: false}, testBoolKey))
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.system_setting_duplicate_key.app_error", err.Id)
	})

	t.Run("rejects missing, mismatched, or invalid setting values", func(t *testing.T) {
		p := validPolicy()
		p.Rules[0].Metadata = nil
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.system_setting_value.app_error", err.Id)

		for _, badVal := range []any{nil, "true", "false", 1, 0} {
			p = validPolicy()
			p.Rules[0].SetValues(map[string]any{testBoolKey: badVal})
			err = p.IsValid()
			require.NotNil(t, err, "expected error for value %#v", badVal)
			require.Equal(t, "model.access_policy.is_valid.system_setting_value.app_error", err.Id)
		}

		for _, badNum := range []any{"42", 3.14, 0, -5, true, nil} {
			p = validPolicy()
			p.Rules[0].Actions = []string{testNumberKey}
			p.Rules[0].SetValues(map[string]any{testNumberKey: badNum})
			err = p.IsValid()
			require.NotNil(t, err, "expected error for number value %#v", badNum)
			require.Equal(t, "model.access_policy.is_valid.system_setting_value.app_error", err.Id)
		}

		p = validPolicy()
		p.Rules[0].Actions = []string{testSelectKey}
		p.Rules[0].SetValues(map[string]any{testSelectKey: "opt_c"})
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.system_setting_value.app_error", err.Id)

		// Extra key in metadata.values that is not in rule.Actions
		p = validPolicy()
		p.Rules[0].SetValues(map[string]any{
			testBoolKey:   true,
			testStringKey: "unexpected",
		})
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_metadata_values_mismatch.app_error", err.Id)

		// Non-object metadata.values
		for _, badContainer := range []any{nil, "true", []any{true}, map[string]string{testBoolKey: "true"}} {
			p = validPolicy()
			p.Rules[0].Metadata = map[string]any{
				AccessControlRuleMetadataValues: badContainer,
			}
			err = p.IsValid()
			require.NotNil(t, err)
			require.Equal(t, "model.access_policy.is_valid.rule_metadata_values_type.app_error", err.Id)
		}
	})

	t.Run("rejects rule role, oversized rule name, empty expression, and invalid metadata", func(t *testing.T) {
		p := validPolicy()
		p.Rules[0].Role = ChannelUserRoleId
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_role.app_error", err.Id)

		p = validPolicy()
		p.Rules[0].Name = strings.Repeat("a", MaxPolicyNameLength+1)
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_name.app_error", err.Id)

		p = validPolicy()
		p.Rules[0].Expression = "   "
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_expression.app_error", err.Id)

		p = validPolicy()
		p.Rules[0].Metadata[AccessControlRuleMetadataAutoAdd] = AccessControlAutoAddAlways
		err = p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.rule_metadata_auto_add.app_error", err.Id)
	})

	t.Run("enforces shared expression across multiple rules", func(t *testing.T) {
		p := validPolicy()
		p.Rules = append(p.Rules, newRule(`user.attributes.Department == "Engineering"`, map[string]any{testStringKey: "allowed"}, testStringKey))
		err := p.IsValid()
		require.NotNil(t, err)
		require.Equal(t, "model.access_policy.is_valid.system_setting_expression_mismatch.app_error", err.Id)
	})

	t.Run("rejects metadata values on non-system_setting policies across v0.1 through v0.5", func(t *testing.T) {
		withValues := func(r AccessControlPolicyRule) AccessControlPolicyRule {
			r.SetValues(map[string]any{testBoolKey: true})
			return r
		}

		cases := []struct {
			name     string
			policy   *AccessControlPolicy
			validate func(p *AccessControlPolicy) *AppError
		}{
			{
				name: "v0.1",
				policy: &AccessControlPolicy{
					ID:      NewId(),
					Name:    "Parent v0.1",
					Type:    AccessControlPolicyTypeParent,
					Version: AccessControlPolicyVersionV0_1,
					Rules:   []AccessControlPolicyRule{withValues(AccessControlPolicyRule{Actions: []string{"*"}, Expression: "true"})},
				},
				validate: (*AccessControlPolicy).accessPolicyVersionV0_1,
			},
			{
				name: "v0.2",
				policy: &AccessControlPolicy{
					ID:      NewId(),
					Name:    "Parent v0.2",
					Type:    AccessControlPolicyTypeParent,
					Version: AccessControlPolicyVersionV0_2,
					Rules:   []AccessControlPolicyRule{withValues(AccessControlPolicyRule{Actions: []string{"*"}, Expression: "true"})},
				},
				validate: (*AccessControlPolicy).accessPolicyVersionV0_2,
			},
			{
				name: "v0.3",
				policy: &AccessControlPolicy{
					ID:      NewId(),
					Name:    "Perm v0.3",
					Type:    AccessControlPolicyTypePermission,
					Version: AccessControlPolicyVersionV0_3,
					Roles:   []string{SystemUserRoleId},
					Rules:   []AccessControlPolicyRule{withValues(AccessControlPolicyRule{Actions: []string{AccessControlPolicyActionUploadFileAttachment}, Expression: "true"})},
				},
				validate: (*AccessControlPolicy).accessPolicyVersionV0_3,
			},
			{
				name: "v0.4",
				policy: &AccessControlPolicy{
					ID:      NewId(),
					Type:    AccessControlPolicyTypeChannel,
					Version: AccessControlPolicyVersionV0_4,
					Rules:   []AccessControlPolicyRule{withValues(AccessControlPolicyRule{Actions: []string{AccessControlPolicyActionMembership}, Expression: "true"})},
				},
				validate: (*AccessControlPolicy).accessPolicyVersionV0_4,
			},
			{
				name: "v0.5",
				policy: &AccessControlPolicy{
					ID:      NewId(),
					Name:    "Plugin v0.5",
					Type:    testPluginPolicyType,
					Version: AccessControlPolicyVersionV0_5,
					Rules:   []AccessControlPolicyRule{withValues(AccessControlPolicyRule{Actions: []string{"use"}, Expression: "true"})},
				},
				validate: (*AccessControlPolicy).accessPolicyVersionV0_5,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := tc.validate(tc.policy)
				require.NotNil(t, err)
				require.Equal(t, "model.access_policy.is_valid.rule_metadata_values.app_error", err.Id)

				err = tc.policy.IsValid()
				require.NotNil(t, err)
				require.Equal(t, "model.access_policy.is_valid.rule_metadata_values.app_error", err.Id)
			})
		}
	})

	t.Run("rejects inherit involving system_setting policy across v0.1 through v0.6", func(t *testing.T) {
		parent := &AccessControlPolicy{
			ID:      NewId(),
			Name:    "Parent",
			Type:    AccessControlPolicyTypeParent,
			Version: AccessControlPolicyVersionV0_3,
			Rules:   []AccessControlPolicyRule{{Actions: []string{AccessControlPolicyActionMembership}, Expression: "true"}},
		}

		for _, version := range []string{
			AccessControlPolicyVersionV0_1,
			AccessControlPolicyVersionV0_2,
			AccessControlPolicyVersionV0_3,
			AccessControlPolicyVersionV0_4,
			AccessControlPolicyVersionV0_5,
			AccessControlPolicyVersionV0_6,
		} {
			sysChild := validPolicy()
			sysChild.Version = version
			err := sysChild.Inherit(parent)
			require.NotNil(t, err, version)
			require.Equal(t, "model.access_policy.inherit.system_setting.app_error", err.Id, version)
			require.Empty(t, sysChild.Imports, version)

			chanChild := &AccessControlPolicy{
				ID:      NewId(),
				Type:    AccessControlPolicyTypeChannel,
				Version: version,
				Rules:   []AccessControlPolicyRule{{Actions: []string{AccessControlPolicyActionMembership}, Expression: "true"}},
			}
			err = chanChild.Inherit(validPolicy())
			require.NotNil(t, err, version)
			require.Equal(t, "model.access_policy.inherit.system_setting.app_error", err.Id, version)
			require.Empty(t, chanChild.Imports, version)
		}
	})
}

func TestSetSystemSettingDefinitionsForTesting(t *testing.T) {
	const (
		outerKey = "OuterSetting"
		innerKey = "InnerSetting"
	)

	outerDefs := map[string]SystemSettingDefinition{
		outerKey: {
			Validate: func(val any) error { return nil },
			Format:   func(val any) string { return "outer" },
		},
	}

	t.Run("swaps, clones input, supports nested overrides, and restores on cleanup", func(t *testing.T) {
		var wg sync.WaitGroup
		stop := make(chan struct{})
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					LookupSystemSettingDefinition(outerKey)
					LookupSystemSettingDefinition(innerKey)
				}
			}
		})
		t.Cleanup(func() {
			close(stop)
			wg.Wait()
		})

		SetSystemSettingDefinitionsForTesting(t, outerDefs)
		outerDefs["MutatedAfterCall"] = SystemSettingDefinition{}

		_, ok := LookupSystemSettingDefinition(outerKey)
		require.True(t, ok)
		_, ok = LookupSystemSettingDefinition("MutatedAfterCall")
		require.False(t, ok)

		t.Run("nested override", func(t *testing.T) {
			SetSystemSettingDefinitionsForTesting(t, map[string]SystemSettingDefinition{
				innerKey: {
					Validate: func(val any) error { return nil },
					Format:   func(val any) string { return "inner" },
				},
			})
			_, innerOK := LookupSystemSettingDefinition(innerKey)
			require.True(t, innerOK)
			_, innerOK = LookupSystemSettingDefinition(outerKey)
			require.False(t, innerOK)
		})

		_, ok = LookupSystemSettingDefinition(outerKey)
		require.True(t, ok)
		_, ok = LookupSystemSettingDefinition(innerKey)
		require.False(t, ok)
	})

	_, ok := LookupSystemSettingDefinition(outerKey)
	require.False(t, ok)
}
