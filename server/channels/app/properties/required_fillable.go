// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"fmt"
	"net/http"
	"reflect"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// CheckRequiredChannelFieldFillable refuses a save that leaves a system-scoped
// channel field required while channel creators can't set its value: new
// channels would be created without it and Required would do nothing. Required
// is enforced on system-scoped fields only, so no other field is judged.
// existing is the stored field on update, nil on create. A field that was
// already required and unfillable before this save is grandfathered, so it
// stays editable; making a required, fillable field unfillable is refused like
// any other transition.
//
// On update the field is judged on the permissions it will be stored with,
// after this save's legacy-column translation, so an update that only changes
// permission_values is judged by its result. On create it is judged as given,
// so the service runs it once the field's permissions are final. Callers gate
// it on required-attribute enforcement.
func (ps *PropertyService) CheckRequiredChannelFieldFillable(rctx request.CTX, field, existing *model.PropertyField) error {
	// The store never updates ObjectType, so an existing field keeps its own
	// whatever the update claims.
	objectType := field.ObjectType
	if existing != nil {
		objectType = existing.ObjectType
	}
	if objectType != model.PropertyFieldObjectTypeChannel || !isRequiredEnforcedOn(field) {
		return nil
	}
	if existing != nil && isRequiredEnforcedOn(existing) {
		fillable, err := ps.isFillableByCreators(rctx, existing)
		if err != nil {
			return err
		}
		if !fillable {
			return nil
		}
	}

	judged := *field
	judged.ObjectType = objectType
	judged.Permissions = ps.permissionsAfterSave(rctx, field, existing)
	if existing != nil && judged.GroupID == "" {
		judged.GroupID = existing.GroupID
	}
	fillable, err := ps.isFillableByCreators(rctx, &judged)
	if err != nil {
		return err
	}
	if fillable {
		return nil
	}

	details := fmt.Sprintf("field %s: cannot be required while channel creators can't set its value", field.ID)
	return model.NewAppError("UpsertPropertyField", "app.property_field.required_unfillable.app_error", nil, details, http.StatusBadRequest)
}

// isRequiredEnforcedOn reports whether field is required where Required is
// enforced: channel creation checks system-scoped fields only.
func isRequiredEnforcedOn(field *model.PropertyField) bool {
	return field.TargetType == string(model.PropertyFieldTargetLevelSystem) && model.IsPropertyFieldRequired(field)
}

// permissionsAfterSave returns the Permissions an update of existing to field
// stores, or field's own on create, where a nil object is converted from the
// legacy columns later and IsChannelFieldFillableByCreators converts it the
// same way.
func (ps *PropertyService) permissionsAfterSave(rctx request.CTX, field, existing *model.PropertyField) *model.Permissions {
	if existing == nil {
		return field.Permissions
	}

	translated := *field
	if err := ps.translateLegacyPermissionKeys(rctx, &translated, existing, map[string]*model.PropertyField{}); err != nil {
		// The update is refused with this same error once it reaches the
		// translation itself; until then, judge what it would otherwise keep.
		translated.Permissions = field.Permissions
	}
	if translated.Permissions != nil {
		return translated.Permissions
	}
	return existing.Permissions
}

// isFillableByCreators runs model.IsChannelFieldFillableByCreators with the
// masking that applies to field. A linked field never stores its own masking,
// so its template's is used, as the value write hook does.
func (ps *PropertyService) isFillableByCreators(rctx request.CTX, field *model.PropertyField) (bool, error) {
	templateID := field.LinkSourceID()
	if templateID == "" {
		return model.IsChannelFieldFillableByCreators(field), nil
	}

	template, err := ps.getPropertyField(rctx, field.GroupID, templateID)
	if err != nil {
		return false, fmt.Errorf("failed to resolve template %q for field %q: %w", templateID, field.ID, err)
	}
	return fillableUnderTemplateMasking(field, template), nil
}

// fillableUnderTemplateMasking judges a linked field with template's masking in
// place of its own.
func fillableUnderTemplateMasking(field, template *model.PropertyField) bool {
	permissions := *model.ChannelFieldEffectivePermissions(field)
	permissions.Masking = nil
	if template.Permissions != nil {
		permissions.Masking = template.Permissions.Masking
	}
	judged := *field
	judged.Permissions = &permissions
	return model.IsChannelFieldFillableByCreators(&judged)
}

// validateDependentRequiredFillable refuses a template update whose new
// masking would leave a required channel field linked to it unfillable by
// channel creators. A linked field takes its masking from the template, so
// CheckRequiredChannelFieldFillable never sees this change on the field's own
// save. A dependent that was already unfillable is grandfathered, as there.
// incoming holds every field in the same UpdatePropertyFields call, keyed by
// ID, so a dependent this call also updates is judged as the call leaves it.
func (ps *PropertyService) validateDependentRequiredFillable(field, existing *model.PropertyField, incoming map[string]*model.PropertyField) error {
	if !ps.requiredFillableEnforced() || field.Permissions == nil || field.Permissions.Masking == nil {
		return nil
	}
	if existing.Permissions != nil && reflect.DeepEqual(existing.Permissions.Masking, field.Permissions.Masking) {
		return nil
	}

	dependents, err := ps.fieldStore.GetLinkedFields([]string{field.ID}, nil)
	if err != nil {
		return fmt.Errorf("failed to get linked fields for required fillable check: %w", err)
	}

	for _, stored := range dependents {
		dependent := stored
		if inc, ok := incoming[stored.ID]; ok {
			if inc.LinkedFieldID == nil || *inc.LinkedFieldID == "" {
				continue
			}
			dependent = inc
		}
		if stored.ObjectType != model.PropertyFieldObjectTypeChannel || !isRequiredEnforcedOn(dependent) {
			continue
		}
		if isRequiredEnforcedOn(stored) && !fillableUnderTemplateMasking(stored, existing) {
			continue
		}
		if fillableUnderTemplateMasking(dependent, field) {
			continue
		}
		return model.NewAppError(
			"UpdatePropertyFields",
			"app.property_field.update.required_unfillable_dependents.app_error",
			map[string]any{"DependentName": stored.Name},
			fmt.Sprintf("required channel field %q links to template %q and channel creators couldn't set it under this masking", stored.ID, field.ID),
			http.StatusConflict,
		)
	}

	return nil
}
