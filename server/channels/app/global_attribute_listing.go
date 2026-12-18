// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"maps"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/properties"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// globalAttributeListingPolicy is the part of the Global Attributes listing that
// depends on the licence and configuration, which only the app layer can read.
// It mirrors the webapp's useAllowedResourceTypes and
// useClassificationMarkingsReachable: user attributes always, channel attributes
// with the ChannelAttributes flag on Enterprise Advanced, post attributes with
// the PostAttributes flag on Enterprise Advanced, and the Classification
// template only with the ClassificationMarkings flag on Enterprise Advanced. A
// template's System resource is listed, as Attribute Details shows its System
// row, only with both the PropertyFieldBounds and PropertyFieldPermissionsV3
// flags on.
func (a *App) globalAttributeListingPolicy() properties.GlobalAttributeListingPolicy {
	flags := a.Config().FeatureFlags
	enterpriseAdvanced := model.MinimumEnterpriseAdvancedLicense(a.License())

	allowed := []string{model.PropertyFieldObjectTypeUser}
	if flags.ChannelAttributes && enterpriseAdvanced {
		allowed = append(allowed, model.PropertyFieldObjectTypeChannel)
	}
	if flags.PostAttributes && enterpriseAdvanced {
		allowed = append(allowed, model.PropertyFieldObjectTypePost)
	}

	return properties.GlobalAttributeListingPolicy{
		AllowedResourceTypes:    allowed,
		ClassificationReachable: flags.ClassificationMarkings && enterpriseAdvanced,
		ListSystemResource:      flags.PropertyFieldBounds && flags.PropertyFieldPermissionsV3,
	}
}

// SearchGlobalAttributeListing returns the Global Attributes listing. Like
// every other access_control read it needs an Enterprise licence, refused with
// the same error the property service's licence hook raises.
func (a *App) SearchGlobalAttributeListing(rctx request.CTX, search model.GlobalAttributeListingSearch) (*model.GlobalAttributeListing, *model.AppError) {
	if !model.MinimumEnterpriseLicense(a.License()) {
		return nil, mapPropertyServiceError("SearchGlobalAttributeListing", properties.ErrLicenseRequired)
	}

	group, err := a.Srv().propertyService.Group(model.AccessControlPropertyGroupName)
	if err != nil {
		return nil, model.NewAppError("SearchGlobalAttributeListing", "app.property_group.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	listing, err := a.Srv().propertyService.SearchGlobalAttributeListing(rctx, group.ID, search, a.globalAttributeListingPolicy())
	if err != nil {
		if appErr := mapPropertyServiceError("SearchGlobalAttributeListing", err); appErr != nil {
			return nil, appErr
		}
		return nil, model.NewAppError("SearchGlobalAttributeListing", "app.property_field.search_global_attribute_listing.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return listing, nil
}

// ReorderGlobalAttributes saves the unfiltered Attribute Management listing
// order. order must be exactly the rows a system admin would see from an empty
// search; a different set means the listing changed since the admin loaded it
// and is refused with a 409.
//
// The order is written as sort_order on every row whose position changes, in one
// update through the same path as any field edit, so hooks, conflict checks,
// cache invalidation and events all apply. Rows the caller cannot see, because
// of the licence or a feature flag, follow the visible ones. connectionID is
// the requesting connection, which does not receive property_field_updated.
// The custom profile attribute events still reach it: only they refresh its
// copy of the user attributes.
func (a *App) ReorderGlobalAttributes(rctx request.CTX, order []string, connectionID string) (*model.GlobalAttributeListing, error) {
	if !model.MinimumEnterpriseLicense(a.License()) {
		return nil, mapPropertyServiceError("ReorderGlobalAttributes", properties.ErrLicenseRequired)
	}

	// Use the primary DB for every read so a saved order is not hidden by
	// replica lag.
	masterRctx := store.RequestContextWithMaster(rctx)

	if hasDuplicateID(order) {
		return nil, model.NewAppError("ReorderGlobalAttributes", "app.property_field.reorder_global_attribute_listing.invalid_order.app_error", nil, "", http.StatusBadRequest)
	}

	group, err := a.Srv().propertyService.Group(model.AccessControlPropertyGroupName)
	if err != nil {
		return nil, model.NewAppError("ReorderGlobalAttributes", "app.property_group.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	// Read the universe before the visible listing: a row created between the
	// two reads then fails the membership check below instead of being taken
	// for a hidden row and saved after the submitted ones.
	universe, err := a.Srv().Store().PropertyField().SearchGlobalAttributeListing(masterRctx, properties.ListingUniverseOpts(group.ID))
	if err != nil {
		return nil, model.NewAppError("ReorderGlobalAttributes", "app.property_field.reorder_global_attribute_listing.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	current, appErr := a.SearchGlobalAttributeListing(masterRctx, model.GlobalAttributeListingSearch{})
	if appErr != nil {
		return nil, appErr
	}
	if !listingOrderMatches(current, order) {
		return nil, reorderListingChangedError()
	}

	changed, expectedUpdateAts, ok := listingSortOrderChanges(universe, order)
	if !ok {
		return nil, reorderListingChangedError()
	}
	if len(changed) == 0 {
		return current, nil
	}

	written, _, err := a.updatePropertyFields(properties.WithListingSortOrderWrite(masterRctx, group.ID), group.ID, changed, false, connectionID, expectedUpdateAts)
	if err != nil {
		updateErr := model.AsAppError(err)
		if updateErr.StatusCode == http.StatusConflict || updateErr.StatusCode == http.StatusNotFound {
			return nil, reorderListingChangedError()
		}
		return nil, updateErr
	}
	a.publishCPAFieldUpdates(masterRctx, written)

	listing, appErr := a.SearchGlobalAttributeListing(masterRctx, model.GlobalAttributeListingSearch{})
	if appErr != nil {
		return nil, appErr
	}
	return listing, nil
}

func reorderListingChangedError() error {
	return model.NewAppError("ReorderGlobalAttributes", "app.property_field.reorder_global_attribute_listing.listing_changed.app_error", nil, "", http.StatusConflict)
}

// publishCPAFieldUpdates sends the custom profile attribute update event for
// each written user field, which is the only signal clients that don't read
// property_field_updated, such as mobile, refresh their profile attributes
// from. A field whose options the broadcast withholds is skipped: the event
// replaces the stored field, so it would blank the options on the client.
func (a *App) publishCPAFieldUpdates(rctx request.CTX, fields []*model.PropertyField) {
	for _, field := range fields {
		if field.ObjectType != model.PropertyFieldObjectTypeUser {
			continue
		}
		broadcastField := a.PropertyFieldForBroadcast(rctx, field)
		if model.PropertyFieldOptionsOmitted(broadcastField.Attrs) {
			continue
		}
		cpaField, err := model.NewCPAFieldFromPropertyField(broadcastField)
		if err != nil {
			rctx.Logger().Warn("Failed to convert property field to a CPA field", mlog.String("field_id", field.ID), mlog.Err(err))
			continue
		}
		message := model.NewWebSocketEvent(model.WebsocketEventCPAFieldUpdated, "", "", "", nil, "")
		message.Add("field", cpaField)
		message.Add("delete_values", false)
		a.Publish(message)
	}
}

// listingSortOrderChanges builds the update that gives universe the order
// submitted followed by the rows not submitted, which keep their listing
// order. Each returned field is a copy of a stored row whose sort_order is not
// already its new index, with sort_order as the only difference, and
// expectedUpdateAts holds the UpdateAt each copy was taken from. ok is false
// when order names a row that is not in universe.
func listingSortOrderChanges(universe []*model.PropertyField, order []string) (changed []*model.PropertyField, expectedUpdateAts map[string]int64, ok bool) {
	byID := make(map[string]*model.PropertyField, len(universe))
	for _, field := range universe {
		byID[field.ID] = field
	}

	target := make([]*model.PropertyField, 0, len(universe))
	submitted := make(map[string]struct{}, len(order))
	for _, id := range order {
		field, found := byID[id]
		if !found {
			return nil, nil, false
		}
		submitted[id] = struct{}{}
		target = append(target, field)
	}
	for _, field := range universe {
		if _, isSubmitted := submitted[field.ID]; !isSubmitted {
			target = append(target, field)
		}
	}

	expectedUpdateAts = map[string]int64{}
	for index, field := range target {
		if current, hasOrder := model.PropertyFieldSortOrder(field.Attrs); hasOrder && current == float64(index) {
			continue
		}
		moved := *field
		moved.Attrs = make(model.StringInterface, len(field.Attrs)+1)
		maps.Copy(moved.Attrs, field.Attrs)
		moved.Attrs[model.PropertyFieldAttrSortOrder] = float64(index)
		changed = append(changed, &moved)
		expectedUpdateAts[field.ID] = field.UpdateAt
	}
	return changed, expectedUpdateAts, true
}

func hasDuplicateID(ids []string) bool {
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			return true
		}
		seen[id] = struct{}{}
	}
	return false
}

// listingOrderMatches reports whether order names exactly the rows of listing,
// whatever their order.
func listingOrderMatches(listing *model.GlobalAttributeListing, order []string) bool {
	if listing == nil || len(order) != len(listing.Rows) {
		return false
	}
	ids := make(map[string]struct{}, len(listing.Rows))
	for _, row := range listing.Rows {
		if row == nil || row.Field == nil {
			return false
		}
		ids[row.Field.ID] = struct{}{}
	}
	for _, id := range order {
		if _, ok := ids[id]; !ok {
			return false
		}
	}
	return true
}
