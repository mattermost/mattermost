// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func (a *App) createInitialSidebarCategories(rctx request.CTX, userID string, teamID string) (*model.OrderedSidebarCategories, *model.AppError) {
	categories, nErr := a.Srv().Store().Channel().CreateInitialSidebarCategories(rctx, userID, teamID)
	if nErr != nil {
		return nil, model.NewAppError("createInitialSidebarCategories", "app.channel.create_initial_sidebar_categories.internal_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
	}

	return categories, nil
}

func (a *App) GetSidebarCategoriesForTeamForUser(rctx request.CTX, userID, teamID string) (*model.OrderedSidebarCategories, *model.AppError) {
	var appErr *model.AppError
	categories, err := a.Srv().Store().Channel().GetSidebarCategoriesForTeamForUser(userID, teamID)
	if err == nil && len(categories.Categories) == 0 {
		// A user must always have categories, so migration must not have happened yet, and we should run it ourselves
		categories, appErr = a.createInitialSidebarCategories(rctx, userID, teamID)
		if appErr != nil {
			return nil, appErr
		}
	}

	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("GetSidebarCategoriesForTeamForUser", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("GetSidebarCategoriesForTeamForUser", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return categories, nil
}

func (a *App) GetSidebarCategories(rctx request.CTX, userID string, teamID string) (*model.OrderedSidebarCategories, *model.AppError) {
	var appErr *model.AppError
	categories, err := a.Srv().Store().Channel().GetSidebarCategories(userID, teamID)
	if err == nil && len(categories.Categories) == 0 {
		// A user must always have categories, so migration must not have happened yet, and we should run it ourselves
		categories, appErr = a.createInitialSidebarCategories(rctx, userID, teamID)
		if appErr != nil {
			return nil, appErr
		}
	}

	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("GetSidebarCategories", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("GetSidebarCategories", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return categories, nil
}

func (a *App) GetSidebarCategoryOrder(rctx request.CTX, userID, teamID string) ([]string, *model.AppError) {
	categories, err := a.Srv().Store().Channel().GetSidebarCategoryOrder(userID, teamID)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("GetSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("GetSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return categories, nil
}

func (a *App) GetSidebarCategory(rctx request.CTX, categoryId string) (*model.SidebarCategoryWithChannels, *model.AppError) {
	category, err := a.Srv().Store().Channel().GetSidebarCategory(categoryId)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("GetSidebarCategory", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("GetSidebarCategory", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return category, nil
}

func (a *App) CreateSidebarCategory(rctx request.CTX, userID, teamID string, newCategory *model.SidebarCategoryWithChannels) (*model.SidebarCategoryWithChannels, *model.AppError) {
	category, err := a.Srv().Store().Channel().CreateSidebarCategory(userID, teamID, newCategory)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("CreateSidebarCategory", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("CreateSidebarCategory", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	message := model.NewWebSocketEvent(model.WebsocketEventSidebarCategoryCreated, teamID, "", userID, nil, "")
	message.Add("category_id", category.Id)
	a.Publish(message)
	return category, nil
}

func (a *App) UpdateSidebarCategoryOrder(rctx request.CTX, userID, teamID string, categoryOrder []string) *model.AppError {
	err := a.Srv().Store().Channel().UpdateSidebarCategoryOrder(userID, teamID, categoryOrder)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return model.NewAppError("UpdateSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		} else if _, ok := errors.AsType[*store.ErrInvalidInput](err); ok {
			return model.NewAppError("UpdateSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		return model.NewAppError("UpdateSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	message := model.NewWebSocketEvent(model.WebsocketEventSidebarCategoryOrderUpdated, teamID, "", userID, nil, "")
	message.Add("order", categoryOrder)
	a.Publish(message)
	return nil
}

// UpdateSidebarCategories replaces the channels of each given category with the ones it lists,
// except for channels the user can't read right now: those stay in the category they are stored
// in (see keepReadDeniedSidebarChannels). The returned categories hold every stored channel,
// readable or not; callers that answer a client must filter them.
func (a *App) UpdateSidebarCategories(rctx request.CTX, userID, teamID string, categories []*model.SidebarCategoryWithChannels) ([]*model.SidebarCategoryWithChannels, *model.AppError) {
	categories, keepErr := a.keepReadDeniedSidebarChannels(rctx, userID, teamID, categories)
	if keepErr != nil {
		return nil, model.AsAppError(keepErr)
	}

	updatedCategories, originalCategories, err := a.Srv().Store().Channel().UpdateSidebarCategories(userID, teamID, categories)
	if err != nil {
		return nil, model.NewAppError("UpdateSidebarCategories", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	// The event goes to the user's clients, which must not learn of a channel they can't read.
	// Muting works from the same view: muting a category leaves its hidden channels as they
	// were, since muting one would send the user a channel_member_updated event for it.
	visibleCategories := a.filterSidebarCategoriesByReadAccess(rctx, userID, updatedCategories)

	message := model.NewWebSocketEvent(model.WebsocketEventSidebarCategoryUpdated, teamID, "", userID, nil, "")

	updatedCategoriesJSON, jsonErr := json.Marshal(visibleCategories)
	if jsonErr != nil {
		return nil, model.NewAppError("UpdateSidebarCategories", "api.marshal_error", nil, "", http.StatusInternalServerError).Wrap(jsonErr)
	}

	message.Add("updatedCategories", string(updatedCategoriesJSON))

	a.Publish(message)

	a.muteChannelsForUpdatedCategories(rctx, userID, visibleCategories, originalCategories)

	return updatedCategories, nil
}

// keepReadDeniedSidebarChannels puts back the channels that an update would take out of a
// category only because the user can't read them right now. A client is sent only the channels
// it may read, and the store replaces a category's channels with the ones the update lists, so
// without this a reorder, collapse, rename or favorite made while a channel is denied would drop
// that channel from its category: it would come back in the Channels category, and no longer a
// favorite, once access returned.
//
// A stored channel is put back when the update places it in no category and either the user or
// the requester is denied reading it. The requester counts too because the client they used was
// sent only what they may read. Put-back channels go to the bottom of the category they are
// stored in, keeping their stored order. The given categories are not modified.
func (a *App) keepReadDeniedSidebarChannels(rctx request.CTX, userID, teamID string, categories []*model.SidebarCategoryWithChannels) ([]*model.SidebarCategoryWithChannels, error) {
	if len(categories) == 0 || !a.ChannelAccessEnforcementActive() {
		return categories, nil
	}

	stored, err := a.Srv().Store().Channel().GetSidebarCategories(userID, teamID)
	if err != nil {
		return nil, model.NewAppError("UpdateSidebarCategories", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	storedByID := make(map[string]*model.SidebarCategoryWithChannels, len(stored.Categories))
	for _, category := range stored.Categories {
		storedByID[category.Id] = category
	}

	placed := make(map[string]struct{})
	for _, category := range categories {
		for _, channelID := range category.Channels {
			placed[channelID] = struct{}{}
		}
	}

	// leftOut holds, per category in the update, the stored channels that the update places nowhere.
	leftOut := make(map[string][]string)
	var candidates []string
	for _, category := range categories {
		storedCategory, ok := storedByID[category.Id]
		// The store doesn't keep channels for the Direct Messages category, and DMs and GMs
		// are never read-denied anyway.
		if !ok || storedCategory.Type == model.SidebarCategoryDirectMessages {
			continue
		}

		for _, channelID := range storedCategory.Channels {
			if _, ok := placed[channelID]; !ok {
				leftOut[category.Id] = append(leftOut[category.Id], channelID)
				candidates = append(candidates, channelID)
			}
		}
	}

	if len(candidates) == 0 {
		return categories, nil
	}

	denied := a.readDeniedChannelIDs(rctx, userID, candidates)
	if requesterID := rctx.Session().UserId; requesterID != "" && requesterID != userID {
		maps.Copy(denied, a.readDeniedChannelIDs(rctx, requesterID, candidates))
	}

	if len(denied) == 0 {
		return categories, nil
	}

	result := make([]*model.SidebarCategoryWithChannels, len(categories))
	for i, category := range categories {
		result[i] = category

		var kept []string
		for _, channelID := range leftOut[category.Id] {
			if _, ok := denied[channelID]; !ok {
				continue
			}
			// Marking it placed keeps a category listed twice in the update from getting it twice.
			if _, ok := placed[channelID]; ok {
				continue
			}
			placed[channelID] = struct{}{}
			kept = append(kept, channelID)
		}

		if len(kept) == 0 {
			continue
		}

		withKept := *category
		withKept.Channels = append(slices.Clone(category.Channels), kept...)
		result[i] = &withKept
	}

	return result, nil
}

// readDeniedChannelIDs returns the channels among channelIDs that userID may not read.
func (a *App) readDeniedChannelIDs(rctx request.CTX, userID string, channelIDs []string) map[string]struct{} {
	allowed := a.FilterChannelIDsByReadAccess(WithChannelAccessMemo(rctx), userID, channelIDs)

	denied := make(map[string]struct{})
	if len(allowed) == len(channelIDs) {
		return denied
	}

	allowedSet := make(map[string]struct{}, len(allowed))
	for _, channelID := range allowed {
		allowedSet[channelID] = struct{}{}
	}
	for _, channelID := range channelIDs {
		if _, ok := allowedSet[channelID]; !ok {
			denied[channelID] = struct{}{}
		}
	}

	return denied
}

// filterSidebarCategoriesByReadAccess returns copies of the categories without the channels
// userID may not read. The given categories are not modified.
func (a *App) filterSidebarCategoriesByReadAccess(rctx request.CTX, userID string, categories []*model.SidebarCategoryWithChannels) []*model.SidebarCategoryWithChannels {
	if !a.ChannelAccessEnforcementActive() {
		return categories
	}

	var channelIDs []string
	for _, category := range categories {
		channelIDs = append(channelIDs, category.Channels...)
	}

	denied := a.readDeniedChannelIDs(rctx, userID, channelIDs)
	if len(denied) == 0 {
		return categories
	}

	filtered := make([]*model.SidebarCategoryWithChannels, len(categories))
	for i, category := range categories {
		visible := *category
		visible.Channels = make([]string, 0, len(category.Channels))
		for _, channelID := range category.Channels {
			if _, ok := denied[channelID]; !ok {
				visible.Channels = append(visible.Channels, channelID)
			}
		}
		filtered[i] = &visible
	}

	return filtered
}

func (a *App) muteChannelsForUpdatedCategories(rctx request.CTX, userID string, updatedCategories []*model.SidebarCategoryWithChannels, originalCategories []*model.SidebarCategoryWithChannels) {
	var channelsToMute []string
	var channelsToUnmute []string

	// Mute or unmute all channels in categories that were muted or unmuted
	for i, updatedCategory := range updatedCategories {
		if i > len(originalCategories)-1 {
			// The two slices should be the same length, but double check that to be safe
			continue
		}

		originalCategory := originalCategories[i]

		if updatedCategory.Muted && !originalCategory.Muted {
			channelsToMute = append(channelsToMute, updatedCategory.Channels...)
		} else if !updatedCategory.Muted && originalCategory.Muted {
			channelsToUnmute = append(channelsToUnmute, updatedCategory.Channels...)
		}
	}

	// Mute any channels moved from an unmuted category into a muted one and vice versa
	channelsDiff := diffChannelsBetweenCategories(updatedCategories, originalCategories)
	if len(channelsDiff) != 0 {
		makeCategoryMap := func(categories []*model.SidebarCategoryWithChannels) map[string]*model.SidebarCategoryWithChannels {
			result := make(map[string]*model.SidebarCategoryWithChannels)
			for _, category := range categories {
				result[category.Id] = category
			}

			return result
		}

		updatedCategoriesById := makeCategoryMap(updatedCategories)
		originalCategoriesById := makeCategoryMap(originalCategories)

		for channelID, diff := range channelsDiff {
			fromCategory := originalCategoriesById[diff.fromCategoryId]
			toCategory := updatedCategoriesById[diff.toCategoryId]

			if toCategory.Muted && !fromCategory.Muted {
				channelsToMute = append(channelsToMute, channelID)
			} else if !toCategory.Muted && fromCategory.Muted {
				channelsToUnmute = append(channelsToUnmute, channelID)
			}
		}
	}

	if len(channelsToMute) > 0 {
		_, err := a.setChannelsMuted(rctx, channelsToMute, userID, true)
		if err != nil {
			rctx.Logger().Error(
				"Failed to mute channels to match category",
				mlog.String("user_id", userID),
				mlog.Err(err),
			)
		}
	}

	if len(channelsToUnmute) > 0 {
		_, err := a.setChannelsMuted(rctx, channelsToUnmute, userID, false)
		if err != nil {
			rctx.Logger().Error(
				"Failed to unmute channels to match category",
				mlog.String("user_id", userID),
				mlog.Err(err),
			)
		}
	}
}

type categoryChannelDiff struct {
	fromCategoryId string
	toCategoryId   string
}

func diffChannelsBetweenCategories(updatedCategories []*model.SidebarCategoryWithChannels, originalCategories []*model.SidebarCategoryWithChannels) map[string]*categoryChannelDiff {
	// mapChannelIdsToCategories returns a map of channel IDs to the IDs of the categories that they're a member of.
	mapChannelIdsToCategories := func(categories []*model.SidebarCategoryWithChannels) map[string]string {
		result := make(map[string]string)
		for _, category := range categories {
			for _, channelID := range category.Channels {
				result[channelID] = category.Id
			}
		}

		return result
	}

	updatedChannelIdsMap := mapChannelIdsToCategories(updatedCategories)
	originalChannelIdsMap := mapChannelIdsToCategories(originalCategories)

	// Check for any channels that have changed categories. Note that we don't worry about any channels that have moved
	// outside of these categories since that heavily complicates things and doesn't currently happen in our apps.
	channelsDiff := make(map[string]*categoryChannelDiff)
	for channelID, originalCategoryId := range originalChannelIdsMap {
		updatedCategoryId := updatedChannelIdsMap[channelID]

		if originalCategoryId != updatedCategoryId && updatedCategoryId != "" {
			channelsDiff[channelID] = &categoryChannelDiff{originalCategoryId, updatedCategoryId}
		}
	}

	return channelsDiff
}

func (a *App) DeleteSidebarCategory(rctx request.CTX, userID, teamID, categoryId string) *model.AppError {
	err := a.Srv().Store().Channel().DeleteSidebarCategory(categoryId)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrInvalidInput](err); ok {
			return model.NewAppError("DeleteSidebarCategory", "app.channel.sidebar_categories.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		return model.NewAppError("DeleteSidebarCategory", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	message := model.NewWebSocketEvent(model.WebsocketEventSidebarCategoryDeleted, teamID, "", userID, nil, "")
	message.Add("category_id", categoryId)
	a.Publish(message)

	return nil
}

func (a *App) SetChannelManagedCategory(rctx request.CTX, channelID, categoryName string) *model.AppError {
	categoryName = strings.TrimSpace(categoryName)
	if categoryName == "" {
		return model.NewAppError("SetChannelManagedCategory", "app.managed_category.empty_name.app_error", nil, "", http.StatusBadRequest)
	}

	channel, appErr := a.GetChannel(rctx, channelID)
	if appErr != nil {
		return appErr
	}
	if channel.Type == model.ChannelTypeDirect || channel.Type == model.ChannelTypeGroup {
		return model.NewAppError("SetChannelManagedCategory", "app.managed_category.dm_gm_not_allowed.app_error", nil, "", http.StatusBadRequest)
	}

	nameJSON, _ := json.Marshal(categoryName)

	value := &model.PropertyValue{
		GroupID:    a.Channels().managedCategoryGroupID,
		FieldID:    a.Channels().managedCategoryFieldID,
		TargetID:   channelID,
		TargetType: model.PropertyValueTargetTypeChannel,
		Value:      nameJSON,
	}

	if _, appErr := a.UpsertPropertyValues(rctxWithSessionCallerID(rctx), []*model.PropertyValue{value}, model.PropertyFieldObjectTypeChannel, channelID, ""); appErr != nil {
		return model.NewAppError("SetChannelManagedCategory", "app.managed_category.set.app_error", nil, "", http.StatusInternalServerError).Wrap(appErr)
	}

	return nil
}

func (a *App) ClearChannelManagedCategory(rctx request.CTX, channelID string) *model.AppError {
	rctx = rctxWithSessionCallerID(rctx)

	values, appErr := a.SearchPropertyValues(rctx, a.Channels().managedCategoryGroupID, model.PropertyValueSearchOpts{
		FieldID:   a.Channels().managedCategoryFieldID,
		TargetIDs: []string{channelID},
		PerPage:   1,
	})
	if appErr != nil {
		return model.NewAppError("ClearChannelManagedCategory", "app.managed_category.search.app_error", nil, "", http.StatusInternalServerError).Wrap(appErr)
	}

	if len(values) == 0 {
		return nil
	}

	if appErr := a.DeletePropertyValue(rctx, a.Channels().managedCategoryGroupID, values[0].ID); appErr != nil {
		return model.NewAppError("ClearChannelManagedCategory", "app.managed_category.clear.app_error", nil, "", http.StatusInternalServerError).Wrap(appErr)
	}

	return nil
}

// rctxWithSessionCallerID tags rctx with the property-service caller ID the
// access control hook needs, taken from the request's session. The managed
// category entry points and channel creation's attribute values reach here
// from the channel handlers, where the session's user ID is the right caller
// to attribute the write to, and from PluginAPI.CreateChannel, which has no
// session. Post hydration uses it to identify the viewer of a post read, and
// the policy simulation's redaction to read CPA fields as the requester. A
// local-mode session (empty UserId, full privileges) is tagged
// CallerIDLocalAdmin instead, matching how api4's sessionCallerID does it for
// other property writes.
func rctxWithSessionCallerID(rctx request.CTX) request.CTX {
	session := rctx.Session()
	if session.IsUnrestricted() {
		return RequestContextWithCallerID(rctx, model.CallerIDLocalAdmin)
	}
	if session.UserId != "" {
		return RequestContextWithCallerID(rctx, session.UserId)
	}
	// No session user means the caller is not an HTTP request, so keep
	// whatever caller the context already carries: PluginAPI.CreateChannel
	// tags the plugin's manifest ID before it calls in. Overwriting that with
	// an empty caller would have the hook refuse the write, and CreateChannel
	// logs and drops that error, so the channel would quietly come back with
	// no managed category at all.
	return rctx
}

// GetVisibleManagedCategoryMappings returns a map of channelID -> categoryName for all channels
// the user is a member of (within the given team) that have a managed category assigned.
func (a *App) GetVisibleManagedCategoryMappings(rctx request.CTX, teamID string) (map[string]string, *model.AppError) {
	channels, appErr := a.GetChannelsForTeamForUser(rctx, teamID, rctx.Session().UserId, &model.ChannelSearchOpts{})
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return map[string]string{}, nil
		}
		return nil, appErr
	}

	if len(channels) == 0 {
		return map[string]string{}, nil
	}

	channelIDs := make([]string, 0, len(channels))
	for _, ch := range channels {
		channelIDs = append(channelIDs, ch.Id)
	}

	// Tagged like the write and the clear: this read goes through the access
	// control hook, and an untagged context names nobody, which filters every
	// value out and hands back an empty map instead of the caller's categories.
	values, appErr := a.SearchPropertyValues(rctxWithSessionCallerID(rctx), a.Channels().managedCategoryGroupID, model.PropertyValueSearchOpts{
		FieldID:   a.Channels().managedCategoryFieldID,
		TargetIDs: channelIDs,
		PerPage:   len(channelIDs),
	})
	if appErr != nil {
		return nil, model.NewAppError("GetVisibleManagedCategoryMappings", "app.managed_category.get_mappings.app_error", nil, "", http.StatusInternalServerError).Wrap(appErr)
	}

	result := make(map[string]string, len(values))
	for _, v := range values {
		var name string
		if err := json.Unmarshal(v.Value, &name); err != nil {
			rctx.Logger().Warn("Failed to unmarshal managed category name",
				mlog.String("channel_id", v.TargetID),
				mlog.Err(err),
			)
			continue
		}
		result[v.TargetID] = name
	}

	return result, nil
}
