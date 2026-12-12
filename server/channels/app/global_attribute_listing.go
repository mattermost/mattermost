// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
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
// template only with the ClassificationMarkings flag on Enterprise Advanced.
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
// order. order must be a permutation of the rows a system admin would see
// from an empty search. Writes go through PropertyService so sort_order stays
// a service-owned listing op (exempt from field.write) rather than a naked
// store update.
func (a *App) ReorderGlobalAttributes(rctx request.CTX, order []string) (*model.GlobalAttributeListing, error) {
	if !model.MinimumEnterpriseLicense(a.License()) {
		return nil, mapPropertyServiceError("ReorderGlobalAttributes", properties.ErrLicenseRequired)
	}

	// Use the primary DB for both reads so a saved order is not hidden by
	// replica lag.
	masterRctx := store.RequestContextWithMaster(rctx)

	current, appErr := a.SearchGlobalAttributeListing(masterRctx, model.GlobalAttributeListingSearch{})
	if appErr != nil {
		return nil, appErr
	}
	if !listingOrderIsPermutation(current, order) {
		return nil, model.NewAppError("ReorderGlobalAttributes", "app.property_field.reorder_global_attribute_listing.invalid_order.app_error", nil, "", http.StatusBadRequest)
	}

	group, err := a.Srv().propertyService.Group(model.AccessControlPropertyGroupName)
	if err != nil {
		return nil, model.NewAppError("ReorderGlobalAttributes", "app.property_group.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	listingOpts, err := a.Srv().propertyService.UnfilteredListingOpts(masterRctx, group.ID, a.globalAttributeListingPolicy())
	if err != nil {
		return nil, model.NewAppError("ReorderGlobalAttributes", "app.property_group.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if err := a.Srv().propertyService.SetGlobalAttributeSortOrders(group.ID, order, listingOpts); err != nil {
		if errors.Is(err, store.ErrGlobalAttributeListingChanged) {
			return nil, model.NewAppError("ReorderGlobalAttributes", "app.property_field.reorder_global_attribute_listing.listing_changed.app_error", nil, "", http.StatusConflict)
		}
		return nil, model.NewAppError("ReorderGlobalAttributes", "app.property_field.reorder_global_attribute_listing.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	listing, appErr := a.SearchGlobalAttributeListing(masterRctx, model.GlobalAttributeListingSearch{})
	if appErr != nil {
		return nil, appErr
	}
	return listing, nil
}

// listingOrderIsPermutation reports whether order contains each listing row's
// field id exactly once.
func listingOrderIsPermutation(listing *model.GlobalAttributeListing, order []string) bool {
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
	seen := make(map[string]struct{}, len(order))
	for _, id := range order {
		if _, ok := ids[id]; !ok {
			return false
		}
		if _, dup := seen[id]; dup {
			return false
		}
		seen[id] = struct{}{}
	}
	return len(seen) == len(ids)
}
