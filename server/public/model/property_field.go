// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"unicode/utf8"
)

type PropertyFieldType string

// PropertyFieldTargetLevel represents the hierarchy level of a property field.
// Used both for TargetType field values and for conflict detection results.
type PropertyFieldTargetLevel string

// PermissionLevel represents the access level for property field operations
type PermissionLevel string

const (
	PropertyFieldTypeText        PropertyFieldType = "text"
	PropertyFieldTypeSelect      PropertyFieldType = "select"
	PropertyFieldTypeMultiselect PropertyFieldType = "multiselect"
	PropertyFieldTypeDate        PropertyFieldType = "date"
	PropertyFieldTypeUser        PropertyFieldType = "user"
	PropertyFieldTypeMultiuser   PropertyFieldType = "multiuser"
	PropertyFieldTypeRank        PropertyFieldType = "rank"
	// PropertyFieldTypeGraph is a multi-value select whose options are meant to
	// form a hierarchy: one option can stand above another, and access rules are
	// to reason over that relation rather than over exact option equality. An
	// object holds several options at once, as it does for multiselect; there is
	// no single-value variant, which is why the name is unqualified.
	//
	// The hierarchy is held as parent links between options, in
	// PropertyOptionEdges. A graph field's options are served inline like a
	// multiselect field's and read back without any parent information: an
	// option's place in the hierarchy is reported by the endpoints that address
	// options one at a time. A write may state it, though -- see
	// PropertyField.OptionParentLinks.
	PropertyFieldTypeGraph PropertyFieldType = "graph"
	// PropertyFieldTypeNumber holds a JSON number. A null or absent value is
	// empty. See ValidatePropertyValueForFieldType.
	PropertyFieldTypeNumber PropertyFieldType = "number"
	// PropertyFieldTypeCheckbox holds a JSON boolean. False, null, or an absent
	// value is unchecked. See ValidatePropertyValueForFieldType.
	PropertyFieldTypeCheckbox PropertyFieldType = "checkbox"

	PropertyFieldNameMaxRunes       = 255
	PropertyFieldTargetIDMaxRunes   = 255
	PropertyFieldTargetTypeMaxRunes = 255
	PropertyFieldObjectTypeMaxRunes = 255

	PropertyFieldTargetLevelSystem  PropertyFieldTargetLevel = "system"
	PropertyFieldTargetLevelTeam    PropertyFieldTargetLevel = "team"
	PropertyFieldTargetLevelChannel PropertyFieldTargetLevel = "channel"

	PermissionLevelNone     PermissionLevel = "none"
	PermissionLevelSysadmin PermissionLevel = "sysadmin"
	PermissionLevelMember   PermissionLevel = "member"
	// PermissionLevelAdmin resolves to the admin of the field's target: sysadmin
	// for system targets, team admin for team targets, channel admin for
	// channel targets. The specific permission checked per scope is documented
	// at hasPropertyFieldPermissionLevel in the app package.
	PermissionLevelAdmin PermissionLevel = "admin"
	// PermissionLevelCreator grants access to the creator of the entity the
	// action concerns, plus everyone PermissionLevelAdmin grants. For values
	// the entity is the value's target object: the post's UserId for
	// post-object fields, the channel's CreatorId for channel-object fields.
	// For the field and options slots the entity is the field itself, so the
	// creator is its CreatedBy, and the creator must also still have access to
	// the field's own scope — creating a field does not keep it editable once
	// its creator is removed from the channel or team it is scoped to.
	// Only valid on post- and channel-object fields; see IsValid. The specific
	// checks per scope are documented at
	// hasPropertyFieldPermissionLevel and hasPropertyFieldValuePermissionLevel
	// in the app package.
	PermissionLevelCreator PermissionLevel = "creator"
	// PermissionLevelEveryone is the most permissive tier: any caller satisfies
	// it. It still sits behind hasTargetAccess's object-level check, so it is
	// not the same as open access. The legacy permission columns accept it too.
	PermissionLevelEveryone PermissionLevel = "everyone"

	PropertyFieldObjectTypePost     = "post"
	PropertyFieldObjectTypeChannel  = "channel"
	PropertyFieldObjectTypeUser     = "user"
	PropertyFieldObjectTypeTemplate = "template"
	PropertyFieldObjectTypeSession  = "session"

	PropertyFieldObjectTypeSystem = "system"
)

// validPermissionLevels contains all valid PermissionLevel values.
var validPermissionLevels = []PermissionLevel{
	PermissionLevelNone,
	PermissionLevelSysadmin,
	PermissionLevelMember,
	PermissionLevelAdmin,
	PermissionLevelCreator,
	PermissionLevelEveryone,
}

// validPSAv2TargetTypes contains all valid TargetType values for PSAv2 properties.
var validPSAv2TargetTypes = []string{
	string(PropertyFieldTargetLevelSystem),
	string(PropertyFieldTargetLevelTeam),
	string(PropertyFieldTargetLevelChannel),
}

// validPropertyFieldObjectTypes contains all valid ObjectType values for PSAv2 properties.
var validPropertyFieldObjectTypes = []string{
	PropertyFieldObjectTypePost,
	PropertyFieldObjectTypeChannel,
	PropertyFieldObjectTypeUser,
	PropertyFieldObjectTypeTemplate,
	PropertyFieldObjectTypeSession,
	PropertyFieldObjectTypeSystem,
}

// validPropertyFieldTypes contains every PropertyFieldType a field may have.
var validPropertyFieldTypes = []PropertyFieldType{
	PropertyFieldTypeText,
	PropertyFieldTypeSelect,
	PropertyFieldTypeMultiselect,
	PropertyFieldTypeDate,
	PropertyFieldTypeUser,
	PropertyFieldTypeMultiuser,
	PropertyFieldTypeRank,
	PropertyFieldTypeGraph,
	PropertyFieldTypeNumber,
	PropertyFieldTypeCheckbox,
}

// IsValid reports whether t is a known field type.
func (t PropertyFieldType) IsValid() bool {
	return slices.Contains(validPropertyFieldTypes, t)
}

// accessControlUnsupportedFieldTypes are the field types the access control
// group does not accept. Access policies (CEL) and the attribute views they read
// compare option names, user IDs, and strings; nothing in that pipeline knows
// how to compare a number or a boolean, so these types are refused there rather
// than half supported.
var accessControlUnsupportedFieldTypes = []PropertyFieldType{
	PropertyFieldTypeNumber,
	PropertyFieldTypeCheckbox,
}

// SupportsAccessControl reports whether a field of this type may live in the
// access control group, where custom profile attributes, channel attributes,
// and global post attributes are defined and read by access policies. An
// unknown type is not refused here; IsValid reports it.
func (t PropertyFieldType) SupportsAccessControl() bool {
	return !slices.Contains(accessControlUnsupportedFieldTypes, t)
}

// optionFieldTypes are the property field types whose `options` attribute is
// meaningful: each stores a list of selectable options. Kept as a single
// allow-list so the "does this field carry options?" check stays consistent
// across the model, API, and access-control layers.
var optionFieldTypes = []PropertyFieldType{
	PropertyFieldTypeSelect,
	PropertyFieldTypeMultiselect,
	PropertyFieldTypeRank,
	PropertyFieldTypeGraph,
}

// SupportsOptions reports whether the field type carries a list of options
// (select, multiselect, rank, graph). Mirrors the webapp's supportsOptions
// helper, which does not list graph: that helper also gates the admin
// console's "at least one option" save requirement, which a graph field
// whose options the server withheld cannot meet.
func (t PropertyFieldType) SupportsOptions() bool {
	return slices.Contains(optionFieldTypes, t)
}

var externallySyncableFieldTypes = []PropertyFieldType{
	PropertyFieldTypeText,
	PropertyFieldTypeSelect,
	PropertyFieldTypeMultiselect,
}

// SupportsExternalSync reports whether values of this field type can be
// populated from an external identity source (AD/LDAP, SAML). Text and select
// store the first value the source delivers; multiselect stores all of them.
// Rank and graph are excluded because their option order and hierarchy are
// authored by an admin, and the remaining types have no meaningful mapping
// from an attribute value.
func (t PropertyFieldType) SupportsExternalSync() bool {
	return slices.Contains(externallySyncableFieldTypes, t)
}

// creatorPermissionObjectTypes are the object types whose target entity has an
// established creator, and therefore the only ones on which
// PermissionLevelCreator is meaningful. Fields of any other object type reject
// the level at validation rather than silently aliasing it to admin.
var creatorPermissionObjectTypes = []string{
	PropertyFieldObjectTypePost,
	PropertyFieldObjectTypeChannel,
}

// SupportsCreatorPermissionLevel reports whether a field's object type can
// carry PermissionLevelCreator in any of its permission slots.
func (pf *PropertyField) SupportsCreatorPermissionLevel() bool {
	return slices.Contains(creatorPermissionObjectTypes, pf.ObjectType)
}

type PropertyField struct {
	ID                string                  `json:"id"`
	GroupID           string                  `json:"group_id"`
	Name              string                  `json:"name"`
	Type              PropertyFieldType       `json:"type"`
	Attrs             StringInterface         `json:"attrs"`
	TargetID          string                  `json:"target_id"`
	TargetType        string                  `json:"target_type"`
	ObjectType        string                  `json:"object_type"`
	Protected         bool                    `json:"protected"`
	PermissionField   *PermissionLevel        `json:"permission_field,omitempty"`
	PermissionValues  *PermissionLevel        `json:"permission_values,omitempty"`
	PermissionOptions *PermissionLevel        `json:"permission_options,omitempty"`
	Permissions       *Permissions            `json:"permissions,omitempty"`
	Bounds            PropertyBounds          `json:"bounds,omitempty"`
	Mutability        PropertyFieldMutability `json:"mutability,omitempty"`
	LinkedFieldID     *string                 `json:"linked_field_id,omitempty"`
	CreateAt          int64                   `json:"create_at"`
	UpdateAt          int64                   `json:"update_at"`
	DeleteAt          int64                   `json:"delete_at"`
	CreatedBy         string                  `json:"created_by"`
	UpdatedBy         string                  `json:"updated_by"`
}

func (pf *PropertyField) Auditable() map[string]any {
	return map[string]any{
		"id":                 pf.ID,
		"group_id":           pf.GroupID,
		"name":               pf.Name,
		"type":               pf.Type,
		"attrs":              pf.Attrs,
		"target_id":          pf.TargetID,
		"target_type":        pf.TargetType,
		"object_type":        pf.ObjectType,
		"protected":          pf.Protected,
		"permission_field":   pf.PermissionField,
		"permission_values":  pf.PermissionValues,
		"permission_options": pf.PermissionOptions,
		"permissions":        pf.Permissions,
		"bounds":             pf.Bounds,
		"mutability":         pf.Mutability,
		"linked_field_id":    pf.LinkedFieldID,
		"create_at":          pf.CreateAt,
		"update_at":          pf.UpdateAt,
		"delete_at":          pf.DeleteAt,
		"created_by":         pf.CreatedBy,
		"updated_by":         pf.UpdatedBy,
	}
}

// PreSave will set the Id if missing. It will also fill in the CreateAt, UpdateAt
// times and ensure DeleteAt is 0. It should be run before saving the field to the db.
func (pf *PropertyField) PreSave() {
	if pf.ID == "" {
		pf.ID = NewId()
	}

	pf.CreateAt = GetMillis()
	pf.UpdateAt = pf.CreateAt
	pf.DeleteAt = 0
}

// EnsureOptionIDs generates IDs for any options that don't have them in select/multiselect fields.
// This ensures option IDs are always set, similar to how field IDs are auto-generated.
func (pf *PropertyField) EnsureOptionIDs() error {
	if !pf.Type.SupportsOptions() {
		return nil
	}

	if pf.Attrs == nil {
		return nil
	}

	optionsRaw, ok := pf.Attrs[PropertyFieldAttributeOptions]
	if !ok {
		return nil
	}

	// Normalize with JSON to handle any slice type
	optionsBytes, err := json.Marshal(optionsRaw)
	if err != nil {
		return fmt.Errorf("failed to marshal options for field ID %s: %w", pf.ID, err)
	}

	var options []map[string]any
	if err := json.Unmarshal(optionsBytes, &options); err != nil {
		return fmt.Errorf("invalid options format for field ID %s: %w", pf.ID, err)
	}

	for _, optMap := range options {
		if id, ok := optMap["id"].(string); !ok || id == "" {
			optMap["id"] = NewId()
		}
	}

	// Convert back to []any to maintain type compatibility
	optionsAny := make([]any, len(options))
	for i, opt := range options {
		optionsAny[i] = opt
	}
	pf.Attrs[PropertyFieldAttributeOptions] = optionsAny

	return nil
}

// PropertyFieldOptionKeyParents is the key an inline option carries the options
// directly above it under. Its value is a list of option *names*: an identifier
// is assigned when an option is created, so a list that creates a hierarchy in
// one write has no identifier to refer to yet, while a name is something the
// caller chose and can refer forwards to.
const PropertyFieldOptionKeyParents = "parents"

// OptionParentLinks returns the parent links the field's inline option list asks
// for, and the options whose parents that list states in full.
//
// A name resolves within the list itself, and nowhere else: the list is the whole
// of the field's option set once the write lands, so an option outside it is
// either about to be removed or belongs to another field. That is also what lets
// one write build a hierarchy, naming an option that appears further down the
// list.
//
// An option with no "parents" key is absent from replacing, because a write that
// says nothing about an option's parents leaves them as they are. The alternative
// -- treating an absent key as "no parents" -- would make an unrelated edit, or a
// read-modify-write of a field read back without parent information, silently turn
// options into roots: an option covered by nothing but itself, which every rule
// that reached it through an option above stops matching.
//
// Run EnsureOptionIDs first. Every option's identifier is taken as given here,
// and so is the field's, which the returned links belong to.
func (pf *PropertyField) OptionParentLinks() (add []*PropertyOptionEdge, replacing []string, err error) {
	options, err := pf.inlineOptions()
	if err != nil || len(options) == 0 {
		return nil, nil, err
	}

	// Two options answering to the same name make every reference to it
	// ambiguous. Only a name actually referenced is refused, so a field whose
	// options are not uniquely named -- which nothing has ever stopped for a type
	// with no hierarchy -- stays writable.
	idsByName := make(map[string]string, len(options))
	ambiguous := make(map[string]bool)
	for _, option := range options {
		name, _ := option["name"].(string)
		if name == "" {
			continue
		}
		if _, taken := idsByName[name]; taken {
			ambiguous[name] = true
			continue
		}
		idsByName[name], _ = option["id"].(string)
	}

	for i, option := range options {
		raw, ok := option[PropertyFieldOptionKeyParents]
		if !ok || raw == nil {
			continue
		}
		if pf.Type != PropertyFieldTypeGraph {
			return nil, nil, fmt.Errorf("the option at index %d carries parents, and the options of a %s field form no hierarchy", i, pf.Type)
		}

		parents, ok := optionParentNames(raw)
		if !ok {
			return nil, nil, fmt.Errorf("the parents of the option at index %d are not a list of option names", i)
		}
		optionID, _ := option["id"].(string)
		if optionID == "" {
			return nil, nil, fmt.Errorf("the option at index %d carries parents but has no id", i)
		}
		replacing = append(replacing, optionID)

		named, _ := option["name"].(string)
		if len(parents) > PropertyGraphMaxParentsPerOption {
			return nil, nil, fmt.Errorf("the option at index %d would have %d options directly above it, and no option may have more than %d", i, len(parents), PropertyGraphMaxParentsPerOption)
		}
		// Duplicate names in this list would write the same parent edge twice.
		seen := make(map[string]bool, len(parents))
		for _, parent := range parents {
			switch {
			case parent == "":
				return nil, nil, fmt.Errorf("the option at index %d is put under an option with no name", i)
			case seen[parent]:
				return nil, nil, fmt.Errorf("the option at index %d names %q as a parent more than once", i, parent)
			case ambiguous[parent]:
				return nil, nil, fmt.Errorf("the option at index %d is put under %q, and two of the field's options are called that", i, parent)
			case idsByName[parent] == "":
				return nil, nil, fmt.Errorf("the option at index %d is put under %q, which the field has no option called", i, parent)
			case idsByName[parent] == optionID:
				return nil, nil, fmt.Errorf("the option at index %d, %q, is put under itself", i, named)
			}
			seen[parent] = true
			add = append(add, &PropertyOptionEdge{
				FieldID:        pf.ID,
				ChildOptionID:  optionID,
				ParentOptionID: idsByName[parent],
			})
		}
	}
	return add, replacing, nil
}

// inlineOptions returns the field's option list as the objects it is made of.
// The shape is the one EnsureOptionIDs normalizes any option list to, so a list
// in any other shape is a caller that did not run it.
func (pf *PropertyField) inlineOptions() ([]map[string]any, error) {
	if pf.Attrs == nil {
		return nil, nil
	}
	raw, ok := pf.Attrs[PropertyFieldAttributeOptions]
	if !ok || raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, errors.New("the option list is not a list")
	}

	options := make([]map[string]any, 0, len(list))
	for i, item := range list {
		option, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("the option at index %d is not an object", i)
		}
		options = append(options, option)
	}
	return options, nil
}

// optionParentNames reads an inline option's parents key. It arrives as []any of
// string from JSON, and as []string from a Go caller building a field directly.
func optionParentNames(raw any) ([]string, bool) {
	switch value := raw.(type) {
	case []string:
		return value, true
	case []any:
		names := make([]string, 0, len(value))
		for _, item := range value {
			name, ok := item.(string)
			if !ok {
				return nil, false
			}
			names = append(names, name)
		}
		return names, true
	default:
		return nil, false
	}
}

func (pf *PropertyField) IsValid() error {
	if !IsValidId(pf.ID) {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "id", "Reason": "invalid id"}, "", http.StatusBadRequest)
	}

	if !IsValidId(pf.GroupID) {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "group_id", "Reason": "invalid id"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if pf.Name == "" {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "name", "Reason": "value cannot be empty"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if utf8.RuneCountInString(pf.Name) > PropertyFieldNameMaxRunes {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "name", "Reason": "value exceeds maximum length"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if utf8.RuneCountInString(pf.TargetType) > PropertyFieldTargetTypeMaxRunes {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "target_type", "Reason": "value exceeds maximum length"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if utf8.RuneCountInString(pf.TargetID) > PropertyFieldTargetIDMaxRunes {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "target_id", "Reason": "value exceeds maximum length"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if utf8.RuneCountInString(pf.ObjectType) > PropertyFieldObjectTypeMaxRunes {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "object_type", "Reason": "value exceeds maximum length"}, "id="+pf.ID, http.StatusBadRequest)
	}

	// PSAv2-specific validations: ObjectType, TargetType, and TargetType/TargetID consistency
	if pf.IsPSAv2() {
		if !IsValidPropertyFieldObjectType(pf.ObjectType) {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "object_type", "Reason": "unknown value"}, "id="+pf.ID, http.StatusBadRequest)
		}

		if !IsValidPSAv2PropertyFieldTargetType(pf.TargetType) {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "target_type", "Reason": "unknown value"}, "id="+pf.ID, http.StatusBadRequest)
		}

		switch pf.TargetType {
		case string(PropertyFieldTargetLevelSystem):
			if pf.TargetID != "" {
				return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "target_id", "Reason": "must be empty for system target type"}, "id="+pf.ID, http.StatusBadRequest)
			}
		case string(PropertyFieldTargetLevelTeam), string(PropertyFieldTargetLevelChannel):
			if !IsValidId(pf.TargetID) {
				return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "target_id", "Reason": "must be a valid ID for team or channel target type"}, "id="+pf.ID, http.StatusBadRequest)
			}
		}

		// System-object fields attach to the system itself; they cannot be scoped below the system level.
		if pf.ObjectType == PropertyFieldObjectTypeSystem && pf.TargetType != string(PropertyFieldTargetLevelSystem) {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "target_type", "Reason": "must be system for system object type"}, "id="+pf.ID, http.StatusBadRequest)
		}
	} else {
		// PSAv1 properties cannot have permissions or be protected
		if pf.Protected {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "protected", "Reason": "PSAv1 properties cannot be protected"}, "id="+pf.ID, http.StatusBadRequest)
		}

		if pf.PermissionField != nil {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_field", "Reason": "PSAv1 properties cannot have permissions"}, "id="+pf.ID, http.StatusBadRequest)
		}

		if pf.PermissionValues != nil {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_values", "Reason": "PSAv1 properties cannot have permissions"}, "id="+pf.ID, http.StatusBadRequest)
		}

		if pf.PermissionOptions != nil {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_options", "Reason": "PSAv1 properties cannot have permissions"}, "id="+pf.ID, http.StatusBadRequest)
		}

		if pf.Permissions != nil {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permissions", "Reason": "PSAv1 properties cannot have permissions"}, "id="+pf.ID, http.StatusBadRequest)
		}
	}

	if !pf.Type.IsValid() {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "type", "Reason": "unknown value"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if pf.Type == PropertyFieldTypeGraph {
		// The list a field is written with is the whole of its option set, so its
		// length is the count the limit is about. A field grown past the limit one
		// option at a time is refused where those options are created instead.
		// Checked before the scans below: this is a slice-length check through
		// reflection, so an over-limit list is rejected before paying for the
		// JSON round-trip those scans need.
		if count := propertyFieldOptionCount(pf.Attrs); count > PropertyGraphMaxOptions {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "attrs.options", "Reason": fmt.Sprintf("a graph field cannot have more than %d options", PropertyGraphMaxOptions)}, "id="+pf.ID, http.StatusBadRequest)
		}

		options := decodedInlineOptions(pf.Attrs)
		if i := optionIndexCarryingRank(options); i >= 0 {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": fmt.Sprintf("attrs.options[%d].rank", i), "Reason": "rank is not supported on a graph field"}, "id="+pf.ID, http.StatusBadRequest)
		}

		if i, name := optionIndexRepeatingName(options); i >= 0 {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": fmt.Sprintf("attrs.options[%d].name", i), "Reason": fmt.Sprintf("two options are called %q, and a name has to identify one option", name)}, "id="+pf.ID, http.StatusBadRequest)
		}
	}

	// LinkedFieldID validation: if set, must be a valid 26-char ID.
	// Empty string is allowed as a transient signal for unlinking; callers
	// must canonicalize it to nil before persistence.
	if pf.LinkedFieldID != nil && *pf.LinkedFieldID != "" && !IsValidId(*pf.LinkedFieldID) {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "linked_field_id", "Reason": "invalid id"}, "id="+pf.ID, http.StatusBadRequest)
	}

	// Template fields are canonical schema definitions and must not link to other fields
	if pf.ObjectType == PropertyFieldObjectTypeTemplate && pf.LinkedFieldID != nil && *pf.LinkedFieldID != "" {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "linked_field_id", "Reason": "template fields cannot have a linked field"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if pf.CreateAt == 0 {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "create_at", "Reason": "value cannot be zero"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if pf.UpdateAt == 0 {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "update_at", "Reason": "value cannot be zero"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if pf.PermissionField != nil && !slices.Contains(validPermissionLevels, *pf.PermissionField) {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_field", "Reason": "invalid permission level"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if pf.PermissionValues != nil && !slices.Contains(validPermissionLevels, *pf.PermissionValues) {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_values", "Reason": "invalid permission level"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if pf.PermissionOptions != nil && !slices.Contains(validPermissionLevels, *pf.PermissionOptions) {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_options", "Reason": "invalid permission level"}, "id="+pf.ID, http.StatusBadRequest)
	}

	// PermissionLevelCreator requires an object type with an established
	// creator.
	//
	// Runs after the membership checks above so an unrecognized level still
	// reports "invalid permission level", and before the protected rules below
	// so a protected field is rejected on the protected/none rule instead.
	if !pf.SupportsCreatorPermissionLevel() {
		for _, slot := range []struct {
			name  string
			level *PermissionLevel
		}{
			{"permission_field", pf.PermissionField},
			{"permission_values", pf.PermissionValues},
			{"permission_options", pf.PermissionOptions},
		} {
			if slot.level != nil && *slot.level == PermissionLevelCreator {
				return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": slot.name, "Reason": "creator permission level requires a post or channel object type"}, "id="+pf.ID, http.StatusBadRequest)
			}
		}
	}

	// Cross-validation: protected fields must have field permission set to "none"
	if pf.Protected {
		if pf.PermissionField == nil {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_field", "Reason": "protected fields must have explicit permissions with field set to none"}, "id="+pf.ID, http.StatusBadRequest)
		}
		if *pf.PermissionField != PermissionLevelNone {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_field", "Reason": "protected fields must have field permission set to none"}, "id="+pf.ID, http.StatusBadRequest)
		}
	}

	// Cross-validation: non-protected fields cannot have field permission set to "none"
	if !pf.Protected && pf.PermissionField != nil && *pf.PermissionField == PermissionLevelNone {
		return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_field", "Reason": "non-protected fields cannot have field permission set to none"}, "id="+pf.ID, http.StatusBadRequest)
	}

	if pf.Permissions != nil {
		if err := pf.Permissions.IsValid(pf.ObjectType); err != nil {
			return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permissions", "Reason": err.Error()}, "id="+pf.ID, http.StatusBadRequest)
		}

		// Both rules below apply only to a linked field, so share the one test for it.
		if linked := pf.LinkedFieldID != nil && *pf.LinkedFieldID != ""; linked {
			// A linked field inherits its template's masking object whole, so letting it
			// declare one of its own would let anyone who can create a linked field point
			// it at a sensitive template and name themselves in that template's except
			// list. Nothing legitimate is lost: withholding value.read already keeps the
			// linked field's own readers out, and masking one field of an otherwise open
			// scheme is done by masking the template instead.
			if pf.Permissions.Masking != nil {
				return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permissions.masking", "Reason": "a linked field cannot declare its own masking"}, "id="+pf.ID, http.StatusBadRequest)
			}

			// option.read on a linked field is read access to the template's own scheme,
			// not the linked field's own, so a grant is just a second way to say it: capping
			// the ladder alone would leave this door open, and creating a linked field is
			// cheap enough (it only has to match the template's target type, not its target
			// ID) that anyone able to reach a sensitive template could grant themselves its
			// option list. This costs the ability to grant option.read on one linked field
			// without granting it on the template too; loosen it to "only identities the
			// template already grants it to" if that's ever needed.
			for i, grant := range pf.Permissions.Grants {
				if slices.Contains(grant.Allow, PropertyActionOptionRead) {
					return NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permissions.grants", "Reason": fmt.Sprintf("grant %d: a linked field cannot grant option.read", i)}, "id="+pf.ID, http.StatusBadRequest)
				}
			}
		}
	}

	if err := pf.validateBounds(); err != nil {
		return err
	}

	return nil
}

type PropertyFieldPatch struct {
	Name          *string            `json:"name"`
	Type          *PropertyFieldType `json:"type"`
	Attrs         *StringInterface   `json:"attrs"`
	TargetID      *string            `json:"target_id"`
	TargetType    *string            `json:"target_type"`
	LinkedFieldID *string            `json:"linked_field_id,omitempty"`

	PermissionValues *PermissionLevel  `json:"permission_values,omitempty"`
	Permissions      *PermissionsPatch `json:"permissions,omitempty"`

	// Bounds and Mutability are applied by the v3 field endpoint, not by
	// PropertyField.Patch, so the v2-shaped CPA patch endpoint never sets them.
	Bounds     *PropertyBounds          `json:"bounds,omitempty"`
	Mutability *PropertyFieldMutability `json:"mutability,omitempty"`
}

func (pfp *PropertyFieldPatch) Auditable() map[string]any {
	return map[string]any{
		"name":              pfp.Name,
		"type":              pfp.Type,
		"attrs":             pfp.Attrs,
		"target_id":         pfp.TargetID,
		"target_type":       pfp.TargetType,
		"linked_field_id":   pfp.LinkedFieldID,
		"permission_values": pfp.PermissionValues,
		"permissions":       pfp.Permissions,
		"bounds":            pfp.Bounds,
		"mutability":        pfp.Mutability,
	}
}

func (pfp *PropertyFieldPatch) IsValid() error {
	if pfp.Name != nil && *pfp.Name == "" {
		return NewAppError("PropertyFieldPatch.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "name", "Reason": "value cannot be empty"}, "", http.StatusBadRequest)
	}

	if pfp.Name != nil && utf8.RuneCountInString(*pfp.Name) > PropertyFieldNameMaxRunes {
		return NewAppError("PropertyFieldPatch.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "name", "Reason": "value exceeds maximum length"}, "", http.StatusBadRequest)
	}

	if pfp.TargetType != nil && utf8.RuneCountInString(*pfp.TargetType) > PropertyFieldTargetTypeMaxRunes {
		return NewAppError("PropertyFieldPatch.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "target_type", "Reason": "value exceeds maximum length"}, "", http.StatusBadRequest)
	}

	if pfp.TargetID != nil && utf8.RuneCountInString(*pfp.TargetID) > PropertyFieldTargetIDMaxRunes {
		return NewAppError("PropertyFieldPatch.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "target_id", "Reason": "value exceeds maximum length"}, "", http.StatusBadRequest)
	}

	if pfp.Type != nil && !pfp.Type.IsValid() {
		return NewAppError("PropertyFieldPatch.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "type", "Reason": "unknown value"}, "", http.StatusBadRequest)
	}

	if pfp.PermissionValues != nil && !slices.Contains(validPermissionLevels, *pfp.PermissionValues) {
		return NewAppError("PropertyFieldPatch.IsValid", "model.property_field.is_valid.app_error", map[string]any{"FieldName": "permission_values", "Reason": "invalid permission level"}, "", http.StatusBadRequest)
	}

	return nil
}

// Patch applies a PropertyFieldPatch to the field. When mergeAttrs is true,
// only the keys present in the patch are updated in Attrs, with nil values
// deleting keys. When false, Attrs is replaced wholesale.
func (pf *PropertyField) Patch(patch *PropertyFieldPatch, mergeAttrs bool) {
	if patch.Name != nil {
		pf.Name = *patch.Name
	}

	if patch.Type != nil {
		pf.Type = *patch.Type
	}

	if patch.Attrs != nil {
		if mergeAttrs {
			if pf.Attrs == nil {
				pf.Attrs = make(StringInterface)
			}
			for key, value := range *patch.Attrs {
				if value == nil {
					delete(pf.Attrs, key)
				} else {
					pf.Attrs[key] = value
				}
			}
		} else {
			pf.Attrs = *patch.Attrs
		}
	}

	if patch.TargetID != nil {
		pf.TargetID = *patch.TargetID
	}

	if patch.TargetType != nil {
		pf.TargetType = *patch.TargetType
	}

	if patch.LinkedFieldID != nil {
		if *patch.LinkedFieldID == "" {
			// Empty string means unlink — clear to NULL
			pf.LinkedFieldID = nil
		} else {
			pf.LinkedFieldID = patch.LinkedFieldID
		}
	}

	if patch.PermissionValues != nil {
		pf.PermissionValues = patch.PermissionValues
	}
}

// IsPSAv1 returns true if this property field uses the legacy PSAv1 schema.
// Legacy properties have an empty ObjectType and rely on simple TargetID uniqueness
// enforced by the idx_propertyfields_unique_legacy database constraint, rather than
// the hierarchical uniqueness model used by PSAv2 (ObjectType-based) properties.
func (pf *PropertyField) IsPSAv1() bool {
	return pf.ObjectType == ""
}

// IsPSAv2 returns true if this property field uses the PSAv2 schema.
// PSAv2 properties have a non-empty ObjectType and use hierarchical
// uniqueness based on ObjectType, TargetType, and TargetID.
func (pf *PropertyField) IsPSAv2() bool {
	return pf.ObjectType != ""
}

// LinkSourceID returns the template this field derives (inherits) its options
// from, or an empty string when it derives none.
func (pf *PropertyField) LinkSourceID() string {
	if pf.LinkedFieldID == nil {
		return ""
	}
	return *pf.LinkedFieldID
}

// IsValidPSAv2PropertyFieldTargetType checks if the given TargetType string is a valid
// PSAv2 target level
func IsValidPSAv2PropertyFieldTargetType(targetType string) bool {
	return slices.Contains(validPSAv2TargetTypes, targetType)
}

// IsValidPropertyFieldObjectType checks if the given ObjectType string is a valid
// property field object type
func IsValidPropertyFieldObjectType(objectType string) bool {
	return slices.Contains(validPropertyFieldObjectTypes, objectType)
}

// PropertyFieldSearchCursor carries two alternative pagination keys because
// field listings serve two different read patterns:
//
//   - Directory listings (no since filter) page in creation order using
//     CreateAt + PropertyFieldID. CreateAt never changes, so the scan is
//     stable across concurrent patches.
//   - Delta sync (SinceUpdateAt > 0) pages in update order using UpdateAt +
//     PropertyFieldID, matching the ORDER BY the store applies in that mode.
//
// IsValid requires exactly one of CreateAt or UpdateAt to be positive
// alongside a valid PropertyFieldID. An empty cursor is also valid and means
// "start from the beginning".
type PropertyFieldSearchCursor struct {
	PropertyFieldID string
	CreateAt        int64
	UpdateAt        int64
}

func (p PropertyFieldSearchCursor) IsEmpty() bool {
	return p.PropertyFieldID == "" && p.CreateAt == 0 && p.UpdateAt == 0
}

func (p PropertyFieldSearchCursor) IsValid() error {
	if p.IsEmpty() {
		return nil
	}

	if !IsValidId(p.PropertyFieldID) {
		return errors.New("property field id is invalid")
	}

	hasCreate := p.CreateAt > 0
	hasUpdate := p.UpdateAt > 0
	if hasCreate == hasUpdate {
		return errors.New("cursor must have exactly one of create_at or update_at set")
	}
	return nil
}

// PropertyFieldSearch captures the parameters provided by a client for
// searching property fields.
//
// Scope is specified one of two ways (mutually exclusive):
//   - Hierarchical: ChannelID and/or TeamID — returns rows at the named scope
//     plus every ancestor above it.
//   - Single-target: TargetType + TargetID — returns rows for exactly one
//     resource.
//
// SinceUpdateAt > 0 switches the endpoint to delta mode: rows are ordered by
// update_at, tombstones are included, and pagination must use CursorUpdateAt
// (CursorCreateAt is used in the default directory mode).
type PropertyFieldSearch struct {
	ObjectTypes    []string `json:"object_types,omitempty"`
	TargetType     string   `json:"target_type,omitempty"`
	TargetID       string   `json:"target_id,omitempty"`
	ChannelID      string   `json:"channel_id,omitempty"`
	TeamID         string   `json:"team_id,omitempty"`
	SinceUpdateAt  int64    `json:"since,omitempty"`
	CursorID       string   `json:"cursor_id,omitempty"`
	CursorCreateAt int64    `json:"cursor_create_at,omitempty"`
	CursorUpdateAt int64    `json:"cursor_update_at,omitempty"`
	PerPage        int      `json:"per_page"`
}

// PropertyFieldSearchOpts captures the filters accepted by SearchPropertyFields.
//
// Invariants enforced by IsValid:
//   - ObjectType and ObjectTypes are mutually exclusive.
//   - Every entry in ObjectTypes must be a valid PSAv2 object type.
//   - ChannelID/TeamID and TargetType/TargetIDs are mutually exclusive scope modes.
//   - ChannelID requires TeamID (callers must resolve TeamID before search).
//   - SinceUpdateAt <= 0 means "no filter".
type PropertyFieldSearchOpts struct {
	GroupID string
	// Deprecated: use ObjectTypes instead. Kept for backwards compatibility
	// with existing callers; mutually exclusive with ObjectTypes.
	ObjectType     string
	ObjectTypes    []string
	TargetType     string
	TargetIDs      []string
	ChannelID      string
	TeamID         string
	LinkedFieldID  string
	SinceUpdateAt  int64
	IncludeDeleted bool
	Cursor         PropertyFieldSearchCursor
	PerPage        int
}

// IsValid runs the cross-field invariants documented on PropertyFieldSearchOpts.
func (o PropertyFieldSearchOpts) IsValid() error {
	if o.ObjectType != "" && len(o.ObjectTypes) > 0 {
		return errors.New("object_type and object_types are mutually exclusive")
	}

	if o.ObjectType != "" && !IsValidPropertyFieldObjectType(o.ObjectType) {
		return fmt.Errorf("invalid object_type %q", o.ObjectType)
	}

	for _, ot := range o.ObjectTypes {
		if !IsValidPropertyFieldObjectType(ot) {
			return fmt.Errorf("invalid object_type %q", ot)
		}
	}

	scopeByChanTeam := o.ChannelID != "" || o.TeamID != ""
	scopeByTarget := o.TargetType != "" || len(o.TargetIDs) > 0
	if scopeByChanTeam && scopeByTarget {
		return errors.New("channel_id/team_id cannot be combined with target_type/target_id")
	}

	if err := o.Cursor.IsValid(); err != nil {
		return err
	}

	// Cursor key must match the active ordering: delta mode (SinceUpdateAt>0)
	// pages by UpdateAt; directory mode pages by CreateAt. A mismatch would
	// silently skip rows because the WHERE clause references the wrong column.
	if !o.Cursor.IsEmpty() {
		deltaMode := o.SinceUpdateAt > 0
		if deltaMode && o.Cursor.UpdateAt == 0 {
			return errors.New("cursor_update_at required when since is set")
		}
		if !deltaMode && o.Cursor.CreateAt == 0 {
			return errors.New("cursor_create_at required when since is not set")
		}
	}

	return nil
}

func (pf *PropertyField) GetAttr(key string) any {
	return pf.Attrs[key]
}

const PropertyFieldAttributeOptions = "options"

// A field's options are stored as rows and inlined into
// Attrs[PropertyFieldAttributeOptions] when the field is read. Past
// PropertyFieldMaxHydratedOptions that would be an unbounded amount of JSON on
// every field listing, so the options are left out and replaced by these two
// keys: the number of options the field actually has, and a marker saying the
// list was withheld rather than empty. Never an error — a field with too many
// options must still list.
const (
	PropertyFieldAttributeOptionsCount   = "options_count"
	PropertyFieldAttributeOptionsOmitted = "options_omitted"

	PropertyFieldMaxHydratedOptions = 1000
)

// PropertyFieldOptionsOmitted reports whether these attrs came from a read that
// left the option list out because the field has more than
// PropertyFieldMaxHydratedOptions of them. The options key is absent in that
// case exactly as it is for a field with no options at all, so anything that
// treats an absent list as "this field has none" has to ask this first.
func PropertyFieldOptionsOmitted(attrs StringInterface) bool {
	omitted, _ := attrs[PropertyFieldAttributeOptionsOmitted].(bool)
	return omitted
}

// HideOptions empties the field's option list and removes the keys that report a
// withheld one, so a masked field discloses neither option names nor how many
// options exist. Mutates in place — call it on a copy, never on a field another
// caller (or a cache) still holds.
func (pf *PropertyField) HideOptions() {
	if pf.Attrs == nil {
		pf.Attrs = make(StringInterface, 1)
	}
	pf.Attrs[PropertyFieldAttributeOptions] = []any{}
	delete(pf.Attrs, PropertyFieldAttributeOptionsCount)
	delete(pf.Attrs, PropertyFieldAttributeOptionsOmitted)
}

// PropertyFieldSuppliesOptions reports whether these attrs carry a non-empty
// option list — a caller asserting what the field's options should be, as
// opposed to one that left the key out or echoed back an empty list because the
// list it read was withheld.
func PropertyFieldSuppliesOptions(attrs StringInterface) bool {
	return propertyFieldOptionCount(attrs) > 0
}

// accessControlInertAttrs are the attrs keys no access control decision or
// cache reads. A key belongs here only after checking that no policy, attribute
// view or ABAC cache depends on it; every other key is treated as one that does.
var accessControlInertAttrs = []string{PropertyFieldAttrSortOrder}

// propertyFieldChange compares updated with existing. changed reports whether
// they differ at all, and outside whether any difference lies beyond the attrs
// keys named in scoped, which covers every non-attrs member of the field.
func propertyFieldChange(existing, updated *PropertyField, scoped []string) (changed, outside bool) {
	if existing.Name != updated.Name ||
		existing.Type != updated.Type ||
		existing.TargetID != updated.TargetID ||
		existing.TargetType != updated.TargetType ||
		existing.ObjectType != updated.ObjectType ||
		existing.Protected != updated.Protected ||
		existing.DeleteAt != updated.DeleteAt {
		return true, true
	}
	if !equalStringPointers(existing.LinkedFieldID, updated.LinkedFieldID) {
		return true, true
	}

	// A permissions-bearing change decides who may read or write the definition
	// itself, so it is never a scoped change however the rest compares.
	// Compared as the patch handler compares them, so the two agree on an echo.
	if !PermissionsEqual(existing.Permissions, updated.Permissions) {
		return true, true
	}
	// Nil bounds and empty mutability mean "not stated" (an older plugin or a
	// v2-shaped write that doesn't know these settings), so they count as unchanged.
	if updated.Bounds != nil && !PropertyBoundsEqual(existing.Bounds, updated.Bounds) {
		return true, true
	}
	if updated.Mutability != "" && updated.Mutability != existing.Mutability.OrMutable() {
		return true, true
	}
	if !equalPermissionLevelPointers(existing.PermissionField, updated.PermissionField) ||
		!equalPermissionLevelPointers(existing.PermissionValues, updated.PermissionValues) ||
		!equalPermissionLevelPointers(existing.PermissionOptions, updated.PermissionOptions) {
		return true, true
	}

	// Compared key by key rather than whole-map so that a differing scoped key
	// does not mask a differing sibling.
	for key := range attrKeyUnion(existing.Attrs, updated.Attrs) {
		if reflect.DeepEqual(existing.Attrs[key], updated.Attrs[key]) {
			continue
		}
		changed = true
		if !slices.Contains(scoped, key) {
			return true, true
		}
	}

	return changed, false
}

// propertyFieldChangeIsConfinedTo reports whether updated differs from existing
// and every difference lies in the named attrs keys.
func propertyFieldChangeIsConfinedTo(existing, updated *PropertyField, scoped ...string) bool {
	if existing == nil || updated == nil {
		return false
	}
	changed, outside := propertyFieldChange(existing, updated, scoped)
	return changed && !outside
}

// PropertyFieldInlineOptions extracts the options from an attrs map as
// []map[string]any. The canonical shape is []any of map[string]any (from JSON
// deserialization, EnsureOptionIDs, or the attribute validation hook's option
// sanitizing). A plugin can still pass a typed slice, and the access hook and
// the app layer compare options before the validation hook canonicalizes it, so
// any other shape is canonicalized here through JSON. One that does not
// round-trip yields nil.
func PropertyFieldInlineOptions(attrs StringInterface) []map[string]any {
	if attrs == nil {
		return nil
	}
	raw, ok := attrs[PropertyFieldAttributeOptions]
	if !ok || raw == nil {
		return nil
	}
	slice, ok := raw.([]any)
	if !ok {
		b, err := json.Marshal(raw)
		if err != nil || json.Unmarshal(b, &slice) != nil {
			return nil
		}
	}
	result := make([]map[string]any, 0, len(slice))
	for _, item := range slice {
		if m, ok := item.(map[string]any); ok {
			result = append(result, m)
		}
	}
	return result
}

// PropertyFieldOptionsChanged compares the options in two attrs maps and returns
// true if they differ. Options are matched by ID, so order does not matter, and
// compared with reflect.DeepEqual so nested values count.
//
// A withheld list (no options key, options_omitted set) compares as empty. A
// caller that must tell a withheld list from an empty one checks
// PropertyFieldOptionsOmitted first.
func PropertyFieldOptionsChanged(oldAttrs, newAttrs StringInterface) bool {
	oldOpts := PropertyFieldInlineOptions(oldAttrs)
	newOpts := PropertyFieldInlineOptions(newAttrs)

	if len(oldOpts) != len(newOpts) {
		return true
	}
	if len(oldOpts) == 0 {
		return false
	}

	newByID := make(map[string]map[string]any, len(newOpts))
	for _, opt := range newOpts {
		if id, _ := opt["id"].(string); id != "" {
			newByID[id] = opt
		}
	}

	for _, oldOpt := range oldOpts {
		id, _ := oldOpt["id"].(string)
		newOpt, exists := newByID[id]
		if !exists || !reflect.DeepEqual(oldOpt, newOpt) {
			return true
		}
	}
	return false
}

// PropertyFieldOptionsEqualInOrder reports whether two attrs maps carry the same
// option list in the same order. Unlike PropertyFieldOptionsChanged it counts a
// reorder as a difference, which a masked caller is refused. An absent list and
// an empty one are equal.
func PropertyFieldOptionsEqualInOrder(a, b StringInterface) bool {
	aOpts, bOpts := PropertyFieldInlineOptions(a), PropertyFieldInlineOptions(b)
	return len(aOpts) == len(bOpts) && (len(aOpts) == 0 || reflect.DeepEqual(aOpts, bOpts))
}

// PropertyFieldChangeIsOptionsOnly reports whether updated differs from existing
// in nothing but its option list. An option change is gated on option.write and
// every other change on field.write, so the enforcement hook needs the same
// distinction the api4 patch handler draws from the patch body (see
// isOptionsOnlyPatch) -- the hook only ever sees the merged field, so it has to
// derive the answer by comparing.
//
// Ambiguity resolves to false, which is the stricter answer: a caller that lands
// here is then held to field.write.
func PropertyFieldChangeIsOptionsOnly(existing, updated *PropertyField) bool {
	return propertyFieldChangeIsConfinedTo(existing, updated, PropertyFieldAttributeOptions)
}

// PropertyFieldChangeIsSortOrderOnly reports whether updated differs from
// existing in nothing but attrs.sort_order, with the same ambiguity rule as
// PropertyFieldChangeIsOptionsOnly.
func PropertyFieldChangeIsSortOrderOnly(existing, updated *PropertyField) bool {
	return propertyFieldChangeIsConfinedTo(existing, updated, PropertyFieldAttrSortOrder)
}

// PropertyFieldChangeAffectsAccessControl reports whether replacing old with
// updated can change an access control outcome, so that policy and attribute
// caches have to be dropped. It fails closed: a missing side, or any difference
// outside accessControlInertAttrs, reports true.
func PropertyFieldChangeAffectsAccessControl(old, updated *PropertyField) bool {
	if old == nil || updated == nil {
		return true
	}
	changed, outside := propertyFieldChange(old, updated, accessControlInertAttrs)
	return changed && outside
}

func attrKeyUnion(a, b StringInterface) map[string]struct{} {
	keys := make(map[string]struct{}, len(a)+len(b))
	for key := range a {
		keys[key] = struct{}{}
	}
	for key := range b {
		keys[key] = struct{}{}
	}
	return keys
}

func equalStringPointers(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func equalPermissionLevelPointers(a, b *PermissionLevel) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// propertyFieldOptionCount reports how many options an option list carries.
// Counted through reflection rather than a type switch because the key
// legitimately holds any slice shape: []any from JSON, []map[string]any from Go
// callers, or a typed PropertyOptions. Anything that is not a list carries no
// options.
func propertyFieldOptionCount(attrs StringInterface) int {
	options, ok := attrs[PropertyFieldAttributeOptions]
	if !ok || options == nil {
		return 0
	}
	v := reflect.ValueOf(options)
	switch v.Kind() {
	case reflect.Slice, reflect.Array:
		return v.Len()
	default:
		return 0
	}
}

// decodedInlineOptions returns the field's inline option list as the objects it
// is made of.
//
// Decoded through JSON because the options key legitimately holds several
// shapes (see PropertyFieldSuppliesOptions). A list that will not decode comes
// back empty rather than as an error, so the checks over it report nothing
// wrong: the field-level callers run EnsureOptionIDs first, which rejects an
// undecodable list with a message about the real problem.
func decodedInlineOptions(attrs StringInterface) []map[string]any {
	raw, ok := attrs[PropertyFieldAttributeOptions]
	if !ok || raw == nil {
		return nil
	}

	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var options []map[string]any
	if err := json.Unmarshal(encoded, &options); err != nil {
		return nil
	}
	return options
}

// optionIndexCarryingRank returns the position of the first inline option that
// carries a non-null "rank", or -1 if none does. Used to keep ranks off the
// types they mean nothing for: the option store promotes the key into a column
// of its own for every option-bearing type, so an unwanted rank does not stay
// inert — it is persisted, served back, and reads as an ordering the field does
// not have.
func optionIndexCarryingRank(options []map[string]any) int {
	for i, option := range options {
		if rank, ok := option["rank"]; ok && rank != nil {
			return i
		}
	}
	return -1
}

// optionIndexRepeatingName returns the position of the first inline option whose
// name an option earlier in the list already has, with that name, or -1 and "".
//
// A rule naming an option is stored as the identifier that name resolved to, and
// a lookup over two rows answering to one name keeps whichever the query
// returned last — so every holder of the other one is denied with nothing
// reporting a problem. The options endpoints refuse a repeat within their own
// payload; this is the same rule for the list a field is written with, which is
// the whole of the field's option set.
//
// Only graph fields are held to it. The types with no hierarchy never have been,
// and a field whose options are already named ambiguously has to stay writable
// for the name to be fixable.
//
// An option is not required to carry a name, and two that do not are not two
// answers to the same name.
func optionIndexRepeatingName(options []map[string]any) (int, string) {
	seen := make(map[string]bool, len(options))
	for i, option := range options {
		name, _ := option["name"].(string)
		if name == "" {
			continue
		}
		if seen[name] {
			return i, name
		}
		seen[name] = true
	}
	return -1, ""
}

type PropertyOption interface {
	GetID() string
	GetName() string
	SetID(id string)
	IsValid() error
}

type PropertyOptions[T PropertyOption] []T

func NewPropertyOptionsFromFieldAttrs[T PropertyOption](optionsArr any) (PropertyOptions[T], error) {
	options := PropertyOptions[T]{}
	b, err := json.Marshal(optionsArr)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal options: %w", err)
	}

	err = json.Unmarshal(b, &options)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal options: %w", err)
	}

	for i := range options {
		if options[i].GetID() == "" {
			options[i].SetID(NewId())
		}
	}

	return options, nil
}

func (p PropertyOptions[T]) IsValid() error {
	if len(p) == 0 {
		return errors.New("options list cannot be empty")
	}

	seenIDs := make(map[string]struct{})
	seenNames := make(map[string]struct{})
	for i, option := range p {
		if err := option.IsValid(); err != nil {
			return fmt.Errorf("invalid option at index %d: %w", i, err)
		}

		// Blank IDs are filled in before validation and are required to be
		// blank on option-create payloads, so they are never duplicates.
		if id := option.GetID(); id != "" {
			if _, exists := seenIDs[id]; exists {
				return fmt.Errorf("duplicate option id found at index %d: %s", i, id)
			}
			seenIDs[id] = struct{}{}
		}

		if _, exists := seenNames[option.GetName()]; exists {
			return fmt.Errorf("duplicate option name found at index %d: %s", i, option.GetName())
		}
		seenNames[option.GetName()] = struct{}{}
	}

	return nil
}

// PluginPropertyOption provides a simple implementation of PropertyOption for plugins
// using a map[string]string for flexible key-value storage
type PluginPropertyOption struct {
	Data map[string]string `json:"data"`
}

func NewPluginPropertyOption(id, name string) *PluginPropertyOption {
	return &PluginPropertyOption{
		Data: map[string]string{
			"id":   id,
			"name": name,
		},
	}
}

func (p *PluginPropertyOption) GetID() string {
	if p.Data == nil {
		return ""
	}
	return p.Data["id"]
}

func (p *PluginPropertyOption) GetName() string {
	if p.Data == nil {
		return ""
	}
	return p.Data["name"]
}

func (p *PluginPropertyOption) SetID(id string) {
	if p.Data == nil {
		p.Data = make(map[string]string)
	}
	p.Data["id"] = id
}

func (p *PluginPropertyOption) IsValid() error {
	if p.Data == nil {
		return errors.New("data cannot be nil")
	}

	id := p.GetID()
	if id == "" {
		return errors.New("id cannot be empty")
	}

	if !IsValidId(id) {
		return errors.New("id is not a valid ID")
	}

	name := p.GetName()
	if name == "" {
		return errors.New("name cannot be empty")
	}

	return nil
}

// GetValue retrieves a custom value from the option data
func (p *PluginPropertyOption) GetValue(key string) string {
	if p.Data == nil {
		return ""
	}
	return p.Data[key]
}

// SetValue sets a custom value in the option data
func (p *PluginPropertyOption) SetValue(key, value string) {
	if p.Data == nil {
		p.Data = make(map[string]string)
	}
	p.Data[key] = value
}

// MarshalJSON implements custom JSON marshaling to avoid wrapping in "data"
func (p *PluginPropertyOption) MarshalJSON() ([]byte, error) {
	if p.Data == nil {
		return json.Marshal(map[string]string{})
	}
	return json.Marshal(p.Data)
}

// UnmarshalJSON implements custom JSON unmarshaling to handle unwrapped JSON
func (p *PluginPropertyOption) UnmarshalJSON(data []byte) error {
	var result map[string]string
	if err := json.Unmarshal(data, &result); err != nil {
		return err
	}
	p.Data = result
	return nil
}
