// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPropertyFieldValuesWritableOnlyByAdmins(t *testing.T) {
	permissions := func(tier PermissionLevel, grants ...Grant) *Permissions {
		return &Permissions{Restrictions: &Restrictions{Value: ReadWrite{Read: PermissionLevelEveryone, Write: tier}}, Grants: grants}
	}
	grant := func(identityType, id string, allow ...string) Grant {
		return Grant{Identity: Identity{Type: identityType, ID: id}, Allow: allow}
	}
	managed := StringInterface{CustomProfileAttributesPropertyAttrsManaged: "admin"}
	ldap := StringInterface{CustomProfileAttributesPropertyAttrsLDAP: "dept"}
	openID := StringInterface{PropertyFieldAttrOpenID: "dept"}

	for _, tc := range []struct {
		name        string
		attrs       StringInterface
		targetType  string
		values      *PermissionLevel
		permissions *Permissions
		want        bool
	}{
		{name: "legacy: unmanaged", attrs: StringInterface{}},
		{name: "legacy: admin-managed", attrs: managed, want: true},
		{name: "legacy: LDAP-synced", attrs: ldap, want: true},
		{name: "legacy: OpenID-synced", attrs: openID, want: true},
		{name: "legacy: unreadable attrs", attrs: StringInterface{CustomProfileAttributesPropertyAttrsManaged: 7}},
		{name: "values column sysadmin, unmanaged", attrs: StringInterface{}, values: NewPointer(PermissionLevelSysadmin), want: true},
		{name: "values column none", values: NewPointer(PermissionLevelNone), want: true},
		{name: "values column admin on a system field", targetType: "system", values: NewPointer(PermissionLevelAdmin), want: true},
		{name: "values column admin on a team field", targetType: "team", values: NewPointer(PermissionLevelAdmin)},
		{name: "values column member, admin-managed", attrs: managed, values: NewPointer(PermissionLevelMember)},
		{name: "values column everyone", values: NewPointer(PermissionLevelEveryone)},
		{name: "values column unknown level", values: NewPointer(PermissionLevel("someday"))},
		{name: "permissions sysadmin, unmanaged", attrs: StringInterface{}, permissions: permissions(PermissionLevelSysadmin), want: true},
		{name: "permissions override the column", values: NewPointer(PermissionLevelSysadmin), permissions: permissions(PermissionLevelMember)},
		{name: "permissions none with sync and plugin grants", attrs: ldap, permissions: permissions(PermissionLevelNone,
			grant(PropertyOwnerTypeService, "ldap", PropertyActionValueWrite), grant(PropertyOwnerTypePlugin, "*", PropertyActionValueWrite)), want: true},
		{name: "permissions member", attrs: managed, permissions: permissions(PermissionLevelMember)},
		{name: "permissions creator", permissions: permissions(PermissionLevelCreator)},
		{name: "permissions with no restrictions", permissions: &Permissions{}, want: true},
		{name: "user grant writes values", permissions: permissions(PermissionLevelSysadmin, grant(PropertyOwnerTypeUser, "u1", PropertyActionValueWrite))},
		{name: "role grant writes values", permissions: permissions(PermissionLevelSysadmin, grant(PropertyOwnerTypeRole, SystemUserRoleId, PropertyActionValueWrite))},
		{name: "system admin role grant", permissions: permissions(PermissionLevelSysadmin, grant(PropertyOwnerTypeRole, SystemAdminRoleId, PropertyActionValueWrite)), want: true},
		{name: "user grant reads values only", permissions: permissions(PermissionLevelSysadmin, grant(PropertyOwnerTypeUser, "u1", PropertyActionValueRead)), want: true},
		{name: "user grant with no allow list", permissions: permissions(PermissionLevelSysadmin, grant(PropertyOwnerTypeUser, "u1"))},
		{name: "grant of an unknown type", permissions: permissions(PermissionLevelSysadmin, grant("group", "g1", PropertyActionValueWrite))},
		{
			name:   "legacy owners: non-admin role writes values",
			values: NewPointer(PermissionLevelSysadmin),
			attrs: StringInterface{PropertyAttrsOwners: []PropertyOwner{
				{Type: PropertyOwnerTypeRole, ID: SystemUserRoleId, Allow: []string{PropertyActionValueWrite}},
			}},
		},
		{
			name:   "legacy owners: user owner with empty allow list",
			values: NewPointer(PermissionLevelNone),
			attrs: StringInterface{PropertyAttrsOwners: []PropertyOwner{
				{Type: PropertyOwnerTypeUser, ID: "u1"},
			}},
		},
		{
			name:   "legacy owners: user owner reads values only",
			values: NewPointer(PermissionLevelSysadmin),
			attrs: StringInterface{PropertyAttrsOwners: []PropertyOwner{
				{Type: PropertyOwnerTypeUser, ID: "u1", Allow: []string{PropertyActionValueRead}},
			}},
			want: true,
		},
		{
			name:   "legacy owners: sysadmin role, plugin and service owners",
			values: NewPointer(PermissionLevelNone),
			attrs: StringInterface{PropertyAttrsOwners: []PropertyOwner{
				{Type: PropertyOwnerTypeRole, ID: SystemAdminRoleId, Allow: []string{PropertyActionValueWrite}},
				{Type: PropertyOwnerTypePlugin, ID: "com.example.sync", Allow: []string{PropertyActionValueWrite}},
				{Type: PropertyOwnerTypeService, ID: "ldap", Allow: []string{PropertyActionValueWrite}},
			}},
			want: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			field := &PropertyField{
				ID:               NewId(),
				GroupID:          NewId(),
				Name:             "dept",
				Type:             PropertyFieldTypeText,
				ObjectType:       PropertyFieldObjectTypeUser,
				TargetType:       tc.targetType,
				Attrs:            tc.attrs,
				PermissionValues: tc.values,
				Permissions:      tc.permissions,
			}
			assert.Equal(t, tc.want, field.ValuesWritableOnlyByAdmins())
		})
	}

	t.Run("nil field", func(t *testing.T) {
		var field *PropertyField
		assert.False(t, field.ValuesWritableOnlyByAdmins())
	})
}

func TestAccessControlPolicyRequiresAdminControlledAttributes(t *testing.T) {
	var nilPolicy *AccessControlPolicy
	assert.False(t, nilPolicy.RequiresAdminControlledAttributes())
	assert.False(t, (&AccessControlPolicy{}).RequiresAdminControlledAttributes())
	assert.False(t, (&AccessControlPolicy{Props: map[string]any{AccessControlPolicyPropRequireAdminControlledAttributes: "true"}}).RequiresAdminControlledAttributes())
	assert.True(t, (&AccessControlPolicy{Props: map[string]any{AccessControlPolicyPropRequireAdminControlledAttributes: true}}).RequiresAdminControlledAttributes())
}
