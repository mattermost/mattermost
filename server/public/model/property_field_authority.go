// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import "slices"

// ValuesWritableOnlyByAdmins reports whether only system admins, integrations
// and identity syncs can write the field's values, so no user can set their
// own and the field may decide authority.
//
// It follows the value.write decision for a person: the restrictions tier
// unioned with any user or role grant. A field without a permissions object is
// judged by its permission_values column and owners, and one with neither by
// being admin-managed or synced from LDAP, SAML or OpenID Connect.
func (pf *PropertyField) ValuesWritableOnlyByAdmins() bool {
	if pf == nil {
		return false
	}
	if pf.Permissions != nil {
		if !pf.valueWriteTierIsAdminOnly(pf.Permissions.Restrictions.TierFor(PropertyActionValueWrite)) {
			return false
		}
		return !slices.ContainsFunc(pf.Permissions.Grants, func(g Grant) bool {
			return identityMayWriteValues(g.Type, g.ID, g.Allow)
		})
	}
	if pf.PermissionValues != nil {
		if !pf.valueWriteTierIsAdminOnly(*pf.PermissionValues) {
			return false
		}
		return !slices.ContainsFunc(GetPropertyFieldOwners(pf), func(o PropertyOwner) bool {
			return identityMayWriteValues(o.Type, o.ID, o.Allow)
		})
	}
	cpaField, err := NewCPAFieldFromPropertyField(pf)
	return err == nil && (cpaField.IsAdminManaged() || cpaField.IsSynced())
}

func (pf *PropertyField) valueWriteTierIsAdminOnly(tier PermissionLevel) bool {
	switch tier {
	case PermissionLevelNone, PermissionLevelSysadmin:
		return true
	case PermissionLevelAdmin:
		return pf.TargetType == string(PropertyFieldTargetLevelSystem)
	default:
		return false
	}
}

// identityMayWriteValues reports whether a grant or owner may let someone below
// system admin write values. Plugin and service identities match machine
// callers only.
func identityMayWriteValues(identityType, id string, allow []string) bool {
	switch identityType {
	case PropertyOwnerTypePlugin, PropertyOwnerTypeService:
		return false
	case PropertyOwnerTypeRole:
		if id == SystemAdminRoleId {
			return false
		}
	}
	return len(allow) == 0 || slices.Contains(allow, PropertyActionValueWrite)
}
