// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// A field's options are addressable one at a time, which is what a hierarchy of
// them needs: past a thousand options the field stops serving its option list at
// all, so a change has to name the options it touches.
//
// Every option change is written under a compare-and-swap, anchored on a field
// the property service reads from the master, so a change decided against
// options somebody else has since altered is refused rather than applied.

// GetPropertyFieldOptions returns one page of a field's effective option set.
func (a *App) GetPropertyFieldOptions(rctx request.CTX, groupID, fieldID string, cursorCreateAt int64, cursorID string, perPage int) (*model.PropertyFieldOptionPage, *model.AppError) {
	page, err := a.Srv().propertyService.GetFieldOptions(rctx, groupID, fieldID, cursorCreateAt, cursorID, perPage)
	if err != nil {
		if appErr := mapPropertyServiceError("GetPropertyFieldOptions", err); appErr != nil {
			return nil, appErr
		}
		return nil, model.NewAppError("GetPropertyFieldOptions", "app.property_field.options.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return page, nil
}

// PropertyFieldOptionsInUse returns which of optionIDs can't be deleted because
// a live value of a channel, archived or not, holds them on the field or on any
// channel field linking to it. None are while that refusal is off or for a
// field its source manages. Only the verdict is reported, never how many
// channels hold an option.
func (a *App) PropertyFieldOptionsInUse(rctx request.CTX, groupID, fieldID string, optionIDs []string) ([]string, error) {
	if !a.refusesOptionsInUse() {
		return []string{}, nil
	}

	field, dependents, err := a.Srv().propertyService.FieldWithDependents(rctx, groupID, fieldID)
	if err != nil {
		if appErr := mapPropertyServiceError("PropertyFieldOptionsInUse", err); appErr != nil {
			return nil, appErr
		}
		return nil, model.NewAppError("PropertyFieldOptionsInUse", "app.property_field.options.in_use.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if isPropertyFieldSourceManaged(field) {
		return []string{}, nil
	}

	var fieldIDs []string
	if field.ObjectType == model.PropertyFieldObjectTypeChannel {
		fieldIDs = append(fieldIDs, field.ID)
	}
	for _, dependent := range dependents {
		if dependent.ObjectType == model.PropertyFieldObjectTypeChannel {
			fieldIDs = append(fieldIDs, dependent.ID)
		}
	}
	if len(fieldIDs) == 0 {
		return []string{}, nil
	}

	inUse, err := a.Srv().Store().PropertyValue().SelectOptionIDsInUse(groupID, fieldIDs, optionIDs)
	if err != nil {
		return nil, model.NewAppError("PropertyFieldOptionsInUse", "app.property_field.options.in_use.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return inUse, nil
}

// refusesOptionsInUse reports whether removing an option that channels use is
// refused on this server. Callers check it first so that a server without the
// feature pays for no query.
func (a *App) refusesOptionsInUse() bool {
	return a.Config().FeatureFlags.IsChannelAttributesRequiredEnabled() && model.MinimumEnterpriseAdvancedLicense(a.License())
}

// isPropertyFieldSourceManaged reports whether a field's definition belongs to
// the plugin or sync that owns it, which decides its options rather than an admin.
func isPropertyFieldSourceManaged(field *model.PropertyField) bool {
	return model.HasPropertyFieldOwners(field) || model.IsPropertyFieldProtected(field) || model.IsPropertyFieldSynced(field)
}

// refuseDeletingOptionsInUse refuses with a 409 when any of optionIDs is held by
// a channel value, as PropertyFieldOptionsInUse judges it. The details carry
// option IDs only.
func (a *App) refuseDeletingOptionsInUse(rctx request.CTX, callerName, groupID, fieldID string, optionIDs []string) error {
	if len(optionIDs) == 0 {
		return nil
	}

	inUse, err := a.PropertyFieldOptionsInUse(rctx, groupID, fieldID, optionIDs)
	if err != nil {
		return err
	}
	if len(inUse) == 0 {
		return nil
	}
	return model.NewAppError(callerName, "api.property_field.options.delete.in_use.app_error", nil, "option_ids="+strings.Join(inUse, ","), http.StatusConflict)
}

// inlineOptionIDs returns the IDs of the options a field's attrs carry, and
// whether the attrs carry an option list at all.
func inlineOptionIDs(attrs model.StringInterface) ([]string, bool) {
	raw, ok := attrs[model.PropertyFieldAttributeOptions]
	if !ok || raw == nil {
		return nil, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, false
	}
	var options []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(encoded, &options); err != nil {
		return nil, false
	}
	ids := make([]string, 0, len(options))
	for _, option := range options {
		if option.ID != "" {
			ids = append(ids, option.ID)
		}
	}
	return ids, true
}

// refuseUpdateDroppingOptionsInUse refuses an update whose options leave out
// saved options that channels use. An update that does not supply an option list
// drops nothing.
func (a *App) refuseUpdateDroppingOptionsInUse(rctx request.CTX, callerName, groupID string, existing, next *model.PropertyField) error {
	if model.PropertyFieldOptionsOmitted(next.Attrs) || model.PropertyFieldOptionsOmitted(existing.Attrs) {
		return nil
	}
	kept, supplied := inlineOptionIDs(next.Attrs)
	if !supplied {
		return nil
	}
	saved, _ := inlineOptionIDs(existing.Attrs)
	var dropped []string
	for _, id := range saved {
		if !slices.Contains(kept, id) {
			dropped = append(dropped, id)
		}
	}
	return a.refuseDeletingOptionsInUse(rctx, callerName, groupID, existing.ID, dropped)
}

// CreatePropertyFieldOptions adds options to a field.
func (a *App) CreatePropertyFieldOptions(rctx request.CTX, groupID, fieldID string, options []*model.PropertyFieldOption, connectionID string) ([]*model.PropertyFieldOption, *model.AppError) {
	created, err := a.Srv().propertyService.CreateFieldOptions(rctx, groupID, fieldID, options)
	if err != nil {
		if appErr := mapPropertyServiceError("CreatePropertyFieldOptions", err); appErr != nil {
			return nil, appErr
		}
		return nil, model.NewAppError("CreatePropertyFieldOptions", "app.property_field.options.create.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	a.propertyFieldOptionsChanged(rctx, groupID, fieldID, connectionID, false)
	return created, nil
}

// UpdatePropertyFieldOptions rewrites options a field owns, and reports what
// those options were beforehand so a caller can record what the change replaced.
func (a *App) UpdatePropertyFieldOptions(rctx request.CTX, groupID, fieldID string, options []*model.PropertyFieldOption, connectionID string) (updated, prior []*model.PropertyFieldOption, appErr *model.AppError) {
	updated, prior, err := a.Srv().propertyService.UpdateFieldOptions(rctx, groupID, fieldID, options)
	if err != nil {
		if mapped := mapPropertyServiceError("UpdatePropertyFieldOptions", err); mapped != nil {
			return nil, nil, mapped
		}
		return nil, nil, model.NewAppError("UpdatePropertyFieldOptions", "app.property_field.options.update.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	a.propertyFieldOptionsChanged(rctx, groupID, fieldID, connectionID, false)
	return updated, prior, nil
}

// DeletePropertyFieldOptions removes options a field owns, and reports them as
// they stood: a parent link is deleted outright, so this is the only chance to
// record that it existed.
func (a *App) DeletePropertyFieldOptions(rctx request.CTX, groupID, fieldID string, optionIDs []string, connectionID string) ([]*model.PropertyFieldOption, *model.AppError) {
	deleted, err := a.deletePropertyFieldOptions(rctx, groupID, fieldID, optionIDs, connectionID, true)
	return deleted, model.AsAppError(err)
}

// deletePropertyFieldOptions is DeletePropertyFieldOptions for callers that decide
// whether the attribute views are refreshed before it returns. One deleting only
// options no value holds can skip it: the views project nothing different, and are
// still marked stale for the next read.
func (a *App) deletePropertyFieldOptions(rctx request.CTX, groupID, fieldID string, optionIDs []string, connectionID string, refreshViews bool) ([]*model.PropertyFieldOption, error) {
	if err := a.refuseDeletingOptionsInUse(rctx, "DeletePropertyFieldOptions", groupID, fieldID, optionIDs); err != nil {
		return nil, err
	}

	deleted, err := a.Srv().propertyService.DeleteFieldOptions(rctx, groupID, fieldID, optionIDs)
	if err != nil {
		if appErr := mapPropertyServiceError("DeletePropertyFieldOptions", err); appErr != nil {
			return nil, appErr
		}
		return nil, model.NewAppError("DeletePropertyFieldOptions", "app.property_field.options.delete.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	a.propertyFieldOptionsChanged(rctx, groupID, fieldID, connectionID, refreshViews)
	return deleted, nil
}

// propertyFieldOptionsChanged announces a change to a field's options: it drops
// the access control caches resting on them and tells connected clients to read
// the field again.
//
// Both go to the field named by the change *and* to every field linking to it. A
// linked field serves the template's options as its own without holding a copy of
// them, so a change to the template changes what the dependent serves while
// leaving the dependent's own row untouched -- nothing about the dependent would
// otherwise say that its option list had moved. Access rules are written against
// option names and compiled per field, so a policy compiled against a dependent
// would go on deciding from options that have been renamed or deleted, and a
// client holding the dependent would go on offering them.
//
// Each field is published separately rather than as a list, because each event is
// a different one: the option list is inlined from that field's own perspective,
// and the broadcast is scoped to that field's own target.
//
// connectionID is the connection that asked for the change, which is excluded from
// the event for the field it named -- it already knows. It is not excluded from the
// dependents' events, which are about fields it did not write.
//
// The invalidation runs before the broadcast, so that a client acting on the event
// cannot read back a cache entry the event was announcing the end of. This is the
// ordering the field write path uses, for the same reason.
//
// refreshViews says the change soft-deleted options a value may hold. The
// attribute views are then refreshed first of all, so that a removed option
// stops granting with this change rather than with the next periodic refresh.
func (a *App) propertyFieldOptionsChanged(rctx request.CTX, groupID, fieldID, connectionID string, refreshViews bool) {
	current, dependents, err := a.Srv().propertyService.FieldWithDependents(rctx, groupID, fieldID)
	if refreshViews && (err != nil || anyAttributeViewObjectType(append([]*model.PropertyField{current}, dependents...))) {
		a.refreshAttributeViewsAfterOptionRemoval(rctx)
	}
	if err != nil {
		// Which fields' policies went stale is unknown -- that is exactly what
		// this read failed to produce -- so every compiled policy is dropped
		// rather than just the named field's. A policy names the dependent
		// field it reads the attribute off, not the template, so per-field
		// invalidation for the template would match no policy and leave every
		// stale dependent policy in place. Nothing is published, because the
		// only field state to publish is the one from before the change.
		rctx.Logger().Error(
			"Failed to read the property fields serving changed options; involved fields are unknown and clients were not notified",
			mlog.String("field_id", fieldID),
			mlog.Err(err),
		)
		if acs := a.Srv().ch.AccessControl; acs != nil {
			acs.InvalidateAllPolicyCaches(rctx)
		}
		// Unconditional, unlike the success path below, which can see whether any
		// field involved is one the AttributeView materializes. Here nothing can:
		// a template carries object type "template" and its user-scoped dependents
		// are exactly what could not be read, so testing the field ID the change
		// named would skip the invalidation in the case most likely to need it.
		// The cost of invalidating when nothing was affected is one matview
		// refresh.
		a.invalidateAllUserAttributeCaches(nil)
		return
	}

	a.invalidatePolicyCachesForOptionChange(rctx, current.ID)
	for _, dependent := range dependents {
		a.invalidatePolicyCachesForOptionChange(rctx, dependent.ID)
	}

	// The matview resolves an object's stored option IDs to names through
	// PropertyOptions, so an option write changes what every subject resolves to
	// without touching a single PropertyValues row -- which is what the per-user
	// epoch is computed from, so it cannot see this on its own.
	if current.ObjectType == model.PropertyFieldObjectTypeUser || anyUserObjectType(dependents) {
		a.invalidateAllUserAttributeCaches(propertyFieldIDs([]*model.PropertyField{current}, dependents))
	}

	a.publishPropertyFieldEvent(rctx, model.WebsocketEventPropertyFieldUpdated, current, connectionID)
	for _, dependent := range dependents {
		a.publishPropertyFieldEvent(rctx, model.WebsocketEventPropertyFieldUpdated, dependent, "")
	}
}

// invalidatePolicyCachesForOptionChange tells the access control service that a
// field's options have changed, so the per-field metadata it caches and any
// compiled policy resting on it are dropped. Access rules are written against
// option names, so a cache holding options that have been renamed or removed
// would go on deciding from a set of options that no longer exists.
func (a *App) invalidatePolicyCachesForOptionChange(rctx request.CTX, fieldID string) {
	if acs := a.Srv().ch.AccessControl; acs != nil {
		acs.OnPropertyFieldOptionsChanged(rctx, fieldID)
	}
}
