// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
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
	categories, err := a.Srv().Store().Channel().GetSidebarCategoriesForTeamForUser(userID, teamID)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("GetSidebarCategoriesForTeamForUser", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("GetSidebarCategoriesForTeamForUser", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	prepared, err := a.prepareSidebarCategories(rctx, userID, teamID, categories)
	if err != nil {
		return nil, model.AsAppError(err)
	}
	return prepared, nil
}

func (a *App) GetSidebarCategories(rctx request.CTX, userID string, teamID string) (*model.OrderedSidebarCategories, *model.AppError) {
	categories, err := a.Srv().Store().Channel().GetSidebarCategories(userID, teamID)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("GetSidebarCategories", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("GetSidebarCategories", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	prepared, err := a.prepareSidebarCategories(rctx, userID, teamID, categories)
	if err != nil {
		return nil, model.AsAppError(err)
	}
	return prepared, nil
}

// prepareSidebarCategories completes the categories that the store has read: it creates the default categories
// of a user who has none yet and, when Spaces is on, the Spaces category of a user who has not got one, and it
// settles where the spaces that are not in any category are shown. Without Spaces, the Spaces category that
// the store creates for every user is left out, so that nothing changes for what does not know about spaces.
func (a *App) prepareSidebarCategories(rctx request.CTX, userID, teamID string, categories *model.OrderedSidebarCategories) (*model.OrderedSidebarCategories, error) {
	if len(categories.Categories) == 0 {
		// A user must always have categories, so migration must not have happened yet, and we should run it ourselves
		var appErr *model.AppError
		categories, appErr = a.createInitialSidebarCategories(rctx, userID, teamID)
		if appErr != nil {
			return nil, appErr
		}
	}

	if !a.spacesEnabled() {
		return withoutSpacesCategory(categories), nil
	}

	if !slices.ContainsFunc(categories.Categories, isSpacesCategory) {
		var err error
		categories, err = a.createSpacesCategory(rctx, userID, teamID)
		if err != nil {
			return nil, err
		}
	}

	if err := a.showOrphanSpacesInSpacesCategory(rctx, userID, teamID, categories.Categories); err != nil {
		return nil, err
	}

	return categories, nil
}

func isSpacesCategory(category *model.SidebarCategoryWithChannels) bool {
	return category.Type == model.SidebarCategorySpaces
}

// withoutSpacesCategory returns the categories and their order without the Spaces category.
func withoutSpacesCategory(categories *model.OrderedSidebarCategories) *model.OrderedSidebarCategories {
	if !slices.ContainsFunc(categories.Categories, isSpacesCategory) {
		return categories
	}

	result := &model.OrderedSidebarCategories{
		Categories: make(model.SidebarCategoriesWithChannels, 0, len(categories.Categories)),
		Order:      make(model.SidebarCategoryOrder, 0, len(categories.Order)),
	}
	for _, category := range categories.Categories {
		if !isSpacesCategory(category) {
			result.Categories = append(result.Categories, category)
		}
	}
	for _, categoryID := range categories.Order {
		if !model.IsSpacesCategoryId(categoryID) {
			result.Order = append(result.Order, categoryID)
		}
	}
	return result
}

// createSpacesCategory creates the Spaces category that a user who had categories before Spaces existed
// is missing, and returns the categories of the user and the team after that. The default categories have
// deterministic IDs and the store creates only the missing ones and ignores a category that a concurrent
// request creates at the same time, so any number of requests, on any server of a cluster, can run it.
func (a *App) createSpacesCategory(rctx request.CTX, userID, teamID string) (*model.OrderedSidebarCategories, error) {
	categories, appErr := a.createInitialSidebarCategories(rctx, userID, teamID)
	if appErr == nil {
		return categories, nil
	}

	// Another request may have won the race in a way that the store did not absorb. What counts is that the
	// category is there.
	if existing, err := a.Srv().Store().Channel().GetSidebarCategoriesForTeamForUser(userID, teamID); err == nil && slices.ContainsFunc(existing.Categories, isSpacesCategory) {
		return existing, nil
	}
	return nil, appErr
}

// showOrphanSpacesInSpacesCategory moves the spaces that the user has not placed in any category out of
// the Channels category, where the store shows every channel that is in no category, and into the end of the
// Spaces category. A space that the user has placed in a category, the Channels category included, stays there.
func (a *App) showOrphanSpacesInSpacesCategory(rctx request.CTX, userID, teamID string, categories []*model.SidebarCategoryWithChannels) error {
	if !slices.ContainsFunc(categories, func(category *model.SidebarCategoryWithChannels) bool {
		return category.Type == model.SidebarCategoryChannels || category.Type == model.SidebarCategorySpaces
	}) {
		return nil
	}

	orphanSpaceIDs, err := a.getOrphanSpaceIDs(rctx, userID, teamID)
	if err != nil {
		return err
	}

	moveOrphanSpaces(categories, orphanSpaceIDs)
	return nil
}

// getOrphanSpaceIDs returns the IDs of the spaces that the user is a member of on the team and has not placed
// in any category, ordered like the store orders the channels that it shows in the Channels category.
func (a *App) getOrphanSpaceIDs(rctx request.CTX, userID, teamID string) ([]string, error) {
	spaceIDs, err := a.getSpaceChannelIDSet(rctx)
	if err != nil {
		return nil, err
	}
	if len(spaceIDs) == 0 {
		return nil, nil
	}

	orphanIDs, err := a.Srv().Store().Channel().GetOrphanedSidebarChannelIDs(userID, teamID)
	if err != nil {
		return nil, model.NewAppError("getOrphanSpaceIDs", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return slices.DeleteFunc(orphanIDs, func(channelID string) bool {
		return !spaceIDs[channelID]
	}), nil
}

// moveOrphanSpaces takes the given orphan spaces out of the Channels category and adds the ones that the
// Spaces category does not hold to its end, when the categories have them. The orphan spaces come from the
// primary database while the categories may come from a replica, so a space that the categories already
// place in any other category is not an orphan and is left where it is.
func moveOrphanSpaces(categories []*model.SidebarCategoryWithChannels, orphanSpaceIDs []string) {
	if len(orphanSpaceIDs) == 0 {
		return
	}

	placed := map[string]bool{}
	for _, category := range categories {
		if category.Type == model.SidebarCategoryChannels || category.Type == model.SidebarCategorySpaces {
			continue
		}
		for _, channelID := range category.Channels {
			placed[channelID] = true
		}
	}

	orphans := make(map[string]bool, len(orphanSpaceIDs))
	for _, channelID := range orphanSpaceIDs {
		if !placed[channelID] {
			orphans[channelID] = true
		}
	}
	if len(orphans) == 0 {
		return
	}

	for _, category := range categories {
		switch category.Type {
		case model.SidebarCategoryChannels:
			category.Channels = slices.DeleteFunc(slices.Clone(category.Channels), func(channelID string) bool {
				return orphans[channelID]
			})
		case model.SidebarCategorySpaces:
			for _, channelID := range orphanSpaceIDs {
				if orphans[channelID] && !slices.Contains(category.Channels, channelID) {
					category.Channels = append(category.Channels, channelID)
				}
			}
		}
	}
}

func (a *App) GetSidebarCategoryOrder(rctx request.CTX, userID, teamID string) ([]string, *model.AppError) {
	order, err := a.Srv().Store().Channel().GetSidebarCategoryOrder(userID, teamID)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("GetSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("GetSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	spacesCategoryID := model.SpacesCategoryId(userID, teamID)
	if !a.spacesEnabled() {
		return slices.DeleteFunc(order, model.IsSpacesCategoryId), nil
	}

	if len(order) > 0 && !slices.Contains(order, spacesCategoryID) {
		categories, err := a.createSpacesCategory(rctx, userID, teamID)
		if err != nil {
			return nil, model.AsAppError(err)
		}
		return slices.Clone(categories.Order), nil
	}

	return order, nil
}

func (a *App) GetSidebarCategory(rctx request.CTX, categoryId string) (*model.SidebarCategoryWithChannels, *model.AppError) {
	category, err := a.Srv().Store().Channel().GetSidebarCategory(categoryId)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("GetSidebarCategory", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("GetSidebarCategory", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if a.spacesEnabled() {
		if err := a.showOrphanSpacesInSpacesCategory(rctx, category.UserId, category.TeamId, []*model.SidebarCategoryWithChannels{category}); err != nil {
			return nil, model.AsAppError(err)
		}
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
	existingOrder, err := a.Srv().Store().Channel().GetSidebarCategoryOrder(userID, teamID)
	if err != nil {
		return model.NewAppError("UpdateSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	categoryOrder = withSpacesCategoryInOrder(categoryOrder, existingOrder, model.SpacesCategoryId(userID, teamID))

	err = a.Srv().Store().Channel().UpdateSidebarCategoryOrder(userID, teamID, categoryOrder)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return model.NewAppError("UpdateSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusNotFound).Wrap(err)
		} else if _, ok := errors.AsType[*store.ErrInvalidInput](err); ok {
			return model.NewAppError("UpdateSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		return model.NewAppError("UpdateSidebarCategoryOrder", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	message := model.NewWebSocketEvent(model.WebsocketEventSidebarCategoryOrderUpdated, teamID, "", userID, nil, "")
	// A client that does not know about spaces would not know what to do with the Spaces category, so it is
	// left out of the order that every client reads, and sent on its own for the clients that know about it.
	message.Add("order", slices.DeleteFunc(slices.Clone(categoryOrder), model.IsSpacesCategoryId))
	if a.spacesEnabled() && slices.ContainsFunc(categoryOrder, model.IsSpacesCategoryId) {
		message.Add("order_with_spaces", categoryOrder)
	}
	a.Publish(message)
	return nil
}

// withSpacesCategoryInOrder makes sure that a new order of categories holds the Spaces category of the user if
// the user has one, as the store needs every category to be in the order. A client that does not know about
// spaces does not send it. It goes where it was, right after the category that was before it.
func withSpacesCategoryInOrder(order, existingOrder []string, spacesCategoryID string) []string {
	index := slices.Index(existingOrder, spacesCategoryID)
	if index == -1 || slices.Contains(order, spacesCategoryID) {
		return order
	}

	position := 0
	if index > 0 {
		if previous := slices.Index(order, existingOrder[index-1]); previous != -1 {
			position = previous + 1
		}
	}
	return slices.Insert(slices.Clone(order), position, spacesCategoryID)
}

func (a *App) UpdateSidebarCategories(rctx request.CTX, userID, teamID string, categories []*model.SidebarCategoryWithChannels) ([]*model.SidebarCategoryWithChannels, *model.AppError) {
	var orphanSpacesBefore []string
	if a.spacesEnabled() {
		var err error
		orphanSpacesBefore, err = a.getOrphanSpaceIDs(rctx, userID, teamID)
		if err != nil {
			return nil, model.AsAppError(err)
		}
	}

	updatedCategories, originalCategories, err := a.Srv().Store().Channel().UpdateSidebarCategories(userID, teamID, categories)
	if err != nil {
		return nil, model.NewAppError("UpdateSidebarCategories", "app.channel.sidebar_categories.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if a.spacesEnabled() {
		// The update is committed, so a failed lookup must not stop the event or the muting below. Without the
		// lookup, neither list is relocated, which keeps them comparable for the muting.
		orphanSpacesAfter, orphanErr := a.getOrphanSpaceIDs(rctx, userID, teamID)
		if orphanErr != nil {
			rctx.Logger().Warn(
				"Failed to find the spaces that are in no category after updating the categories",
				mlog.String("user_id", userID),
				mlog.String("team_id", teamID),
				mlog.Err(orphanErr),
			)
		} else {
			// The categories before the update are compared with the ones after it to find the channels that moved
			// from a category to another, so both show the spaces that were in no category in the Spaces category.
			moveOrphanSpaces(originalCategories, orphanSpacesBefore)
			moveOrphanSpaces(updatedCategories, orphanSpacesAfter)
		}
	}

	message := model.NewWebSocketEvent(model.WebsocketEventSidebarCategoryUpdated, teamID, "", userID, nil, "")

	// The Spaces category is not sent in the event, for clients that do not know about it. The clients that do
	// load the categories again on the event.
	eventCategories := slices.DeleteFunc(slices.Clone(updatedCategories), isSpacesCategory)
	updatedCategoriesJSON, jsonErr := json.Marshal(eventCategories)
	if jsonErr != nil {
		return nil, model.NewAppError("UpdateSidebarCategories", "api.marshal_error", nil, "", http.StatusInternalServerError).Wrap(jsonErr)
	}

	message.Add("updatedCategories", string(updatedCategoriesJSON))

	a.Publish(message)

	a.muteChannelsForUpdatedCategories(rctx, userID, updatedCategories, originalCategories)

	return updatedCategories, nil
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
