// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

const maxListSize = 1000

// rejectSpaceChannelByID returns true and sets c.Err if the channel ID belongs
// to a space channel. Space channels must use the spaces API, not /channels.
// Use this on write endpoints to give a clear error instead of a 404.
// It reads from the primary so a freshly created space cannot slip through on
// replica lag, and fails closed by rejecting on any error other than not-found.
func rejectSpaceChannelByID(c *Context, channelId string) bool {
	_, err := c.App.GetChannelOfType(c.AppContext.With(app.RequestContextWithMaster), channelId, model.ChannelTypeSpace)
	if err == nil {
		c.Err = model.NewAppError("", "api.channel.space_channel.app_error", nil, "space channels cannot be accessed via /channels endpoints", http.StatusBadRequest)
		return true
	}
	if err.StatusCode != http.StatusNotFound {
		c.Err = err
		return true
	}
	return false
}

// validateChannelSchemeAssignment checks a scheme id carried by a channel that is
// about to be created. Assigning a scheme at creation time requires the same
// permission as managing permission schemes, and the scheme must be an existing
// one whose scope is channel, matching what the channel scheme endpoint accepts.
// It returns false and sets c.Err when the request must not proceed.
func validateChannelSchemeAssignment(c *Context, channel *model.Channel) bool {
	if channel.SchemeId == nil || *channel.SchemeId == "" {
		return true
	}

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleWriteUserManagementPermissions) {
		c.SetPermissionError(model.PermissionSysconsoleWriteUserManagementPermissions)
		return false
	}

	scheme, appErr := c.App.GetScheme(*channel.SchemeId)
	if appErr != nil {
		c.Err = appErr
		return false
	}

	if scheme.DeleteAt != 0 {
		c.Err = model.NewAppError("validateChannelSchemeAssignment", "app.scheme.get.app_error", nil, "", http.StatusNotFound)
		return false
	}

	if scheme.Scope != model.SchemeScopeChannel {
		c.Err = model.NewAppError("validateChannelSchemeAssignment", "api.channel.create_channel.scheme_scope.error", nil, "", http.StatusBadRequest)
		return false
	}

	return true
}

func (api *API) InitChannel() {
	api.BaseRoutes.Channels.Handle("", api.APISessionRequired(getAllChannels)).Methods(http.MethodGet)
	api.BaseRoutes.Channels.Handle("", api.APISessionRequired(createChannel)).Methods(http.MethodPost)
	api.BaseRoutes.Channels.Handle("/direct", api.APISessionRequired(createDirectChannel)).Methods(http.MethodPost)
	api.BaseRoutes.Channels.Handle("/search", api.APISessionRequiredDisableWhenBusy(searchAllChannels, handlerParamScopedSession)).Methods(http.MethodPost)
	api.BaseRoutes.Channels.Handle("/group/search", api.APISessionRequiredDisableWhenBusy(searchGroupChannels)).Methods(http.MethodPost)
	api.BaseRoutes.Channels.Handle("/group", api.APISessionRequired(createGroupChannel)).Methods(http.MethodPost)
	api.BaseRoutes.Channels.Handle("/members/{user_id:[A-Za-z0-9]+}/view", api.APISessionRequired(viewChannel)).Methods(http.MethodPost)
	api.BaseRoutes.Channels.Handle("/members/{user_id:[A-Za-z0-9]+}/mark_read", api.APISessionRequired(readMultipleChannels)).Methods(http.MethodPost)
	api.BaseRoutes.Channels.Handle("/members/{user_id:[A-Za-z0-9]+}/direct/read", api.APISessionRequired(readAllMessages)).Methods(http.MethodPut)
	api.BaseRoutes.Channels.Handle("/{channel_id:[A-Za-z0-9]+}/scheme", api.APISessionRequired(updateChannelScheme)).Methods(http.MethodPut)
	api.BaseRoutes.Channels.Handle("/stats/member_count", api.APISessionRequired(getChannelsMemberCount)).Methods(http.MethodPost)

	api.BaseRoutes.ChannelsForTeam.Handle("", api.APISessionRequired(getPublicChannelsForTeam, handlerParamScopedSession)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelsForTeam.Handle("/deleted", api.APISessionRequired(getDeletedChannelsForTeam)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelsForTeam.Handle("/private", api.APISessionRequired(getPrivateChannelsForTeam)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelsForTeam.Handle("/recommended", api.APISessionRequired(getRecommendedChannelsForTeam)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelsForTeam.Handle("/ids", api.APISessionRequired(getPublicChannelsByIdsForTeam)).Methods(http.MethodPost)
	api.BaseRoutes.ChannelsForTeam.Handle("/search", api.APISessionRequiredDisableWhenBusy(searchChannelsForTeam, handlerParamScopedSession)).Methods(http.MethodPost)
	api.BaseRoutes.ChannelsForTeam.Handle("/autocomplete", api.APISessionRequired(autocompleteChannelsForTeam)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelsForTeam.Handle("/search_autocomplete", api.APISessionRequired(autocompleteChannelsForTeamForSearch)).Methods(http.MethodGet)
	api.BaseRoutes.User.Handle("/teams/{team_id:[A-Za-z0-9]+}/read", api.APISessionRequired(readAllInTeam)).Methods(http.MethodPut)
	if api.srv.Config().FeatureFlags.ManagedChannelCategories {
		api.BaseRoutes.ChannelsForTeam.Handle("/managed_categories", api.APISessionRequired(getManagedCategories)).Methods(http.MethodGet)
	}
	api.BaseRoutes.User.Handle("/teams/{team_id:[A-Za-z0-9]+}/channels", api.APISessionRequired(getChannelsForTeamForUser)).Methods(http.MethodGet)
	api.BaseRoutes.User.Handle("/channels", api.APISessionRequired(getChannelsForUser)).Methods(http.MethodGet)

	api.BaseRoutes.ChannelCategories.Handle("", api.APISessionRequired(getCategoriesForTeamForUser)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelCategories.Handle("", api.APISessionRequired(createCategoryForTeamForUser)).Methods(http.MethodPost)
	api.BaseRoutes.ChannelCategories.Handle("", api.APISessionRequired(updateCategoriesForTeamForUser)).Methods(http.MethodPut)
	api.BaseRoutes.ChannelCategories.Handle("/order", api.APISessionRequired(getCategoryOrderForTeamForUser)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelCategories.Handle("/order", api.APISessionRequired(updateCategoryOrderForTeamForUser)).Methods(http.MethodPut)
	api.BaseRoutes.ChannelCategories.Handle("/{category_id:[A-Za-z0-9_-]+}", api.APISessionRequired(getCategoryForTeamForUser)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelCategories.Handle("/{category_id:[A-Za-z0-9_-]+}", api.APISessionRequired(updateCategoryForTeamForUser)).Methods(http.MethodPut)
	api.BaseRoutes.ChannelCategories.Handle("/{category_id:[A-Za-z0-9_-]+}", api.APISessionRequired(deleteCategoryForTeamForUser)).Methods(http.MethodDelete)

	api.BaseRoutes.Channel.Handle("", api.APISessionRequired(getChannel, handlerParamScopedSession)).Methods(http.MethodGet)
	api.BaseRoutes.Channel.Handle("", api.APISessionRequired(updateChannel)).Methods(http.MethodPut)
	api.BaseRoutes.Channel.Handle("/patch", api.APISessionRequired(patchChannel)).Methods(http.MethodPut)
	api.BaseRoutes.Channel.Handle("/privacy", api.APISessionRequired(updateChannelPrivacy)).Methods(http.MethodPut)
	api.BaseRoutes.Channel.Handle("/restore", api.APISessionRequired(restoreChannel)).Methods(http.MethodPost)
	api.BaseRoutes.Channel.Handle("", api.APISessionRequired(deleteChannel)).Methods(http.MethodDelete)
	api.BaseRoutes.Channel.Handle("/stats", api.APISessionRequired(getChannelStats, handlerParamScopedSession)).Methods(http.MethodGet)
	api.BaseRoutes.Channel.Handle("/pinned", api.APISessionRequired(getPinnedPosts, handlerParamScopedSession)).Methods(http.MethodGet)
	api.BaseRoutes.Channel.Handle("/timezones", api.APISessionRequired(getChannelMembersTimezones)).Methods(http.MethodGet)
	api.BaseRoutes.Channel.Handle("/members_minus_group_members", api.APISessionRequired(channelMembersMinusGroupMembers)).Methods(http.MethodGet)
	api.BaseRoutes.Channel.Handle("/move", api.APISessionRequired(moveChannel)).Methods(http.MethodPost)
	api.BaseRoutes.Channel.Handle("/member_counts_by_group", api.APISessionRequired(channelMemberCountsByGroup)).Methods(http.MethodGet)
	api.BaseRoutes.Channel.Handle("/common_teams", api.APISessionRequired(getDirectOrGroupMessageMembersCommonTeams)).Methods(http.MethodGet)
	api.BaseRoutes.Channel.Handle("/convert_to_channel", api.APISessionRequired(convertGroupMessageToChannel)).Methods(http.MethodPost)
	api.BaseRoutes.Channel.Handle("/access_control/attributes", api.APISessionRequired(getChannelAccessControlAttributes)).Methods(http.MethodGet)

	api.BaseRoutes.ChannelForUser.Handle("/unread", api.APISessionRequired(getChannelUnread)).Methods(http.MethodGet)

	api.BaseRoutes.ChannelByName.Handle("", api.APISessionRequired(getChannelByName, handlerParamScopedSession)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelByNameForTeamName.Handle("", api.APISessionRequired(getChannelByNameForTeamName, handlerParamScopedSession)).Methods(http.MethodGet)

	api.BaseRoutes.ChannelMembers.Handle("", api.APISessionRequired(getChannelMembers)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelMembers.Handle("/ids", api.APISessionRequired(getChannelMembersByIds)).Methods(http.MethodPost)
	api.BaseRoutes.ChannelMembers.Handle("", api.APISessionRequired(addChannelMember)).Methods(http.MethodPost)
	api.BaseRoutes.ChannelMembers.Handle("", api.APISessionRequired(setChannelMembers)).Methods(http.MethodPut)
	api.BaseRoutes.ChannelMembersForUser.Handle("", api.APISessionRequired(getChannelMembersForTeamForUser)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelMember.Handle("", api.APISessionRequired(getChannelMember)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelMember.Handle("", api.APISessionRequired(removeChannelMember)).Methods(http.MethodDelete)
	api.BaseRoutes.ChannelMember.Handle("/roles", api.APISessionRequired(updateChannelMemberRoles)).Methods(http.MethodPut)
	api.BaseRoutes.ChannelMember.Handle("/schemeRoles", api.APISessionRequired(updateChannelMemberSchemeRoles)).Methods(http.MethodPut)
	api.BaseRoutes.ChannelMember.Handle("/notify_props", api.APISessionRequired(updateChannelMemberNotifyProps)).Methods(http.MethodPut)
	api.BaseRoutes.ChannelMember.Handle("/autotranslation", api.APISessionRequired(updateChannelMemberAutotranslation)).Methods(http.MethodPut)

	api.BaseRoutes.ChannelModerations.Handle("", api.APISessionRequired(getChannelModerations)).Methods(http.MethodGet)
	api.BaseRoutes.ChannelModerations.Handle("/patch", api.APISessionRequired(patchChannelModerations)).Methods(http.MethodPut)

	api.initChannelJoinRequestRoutes()
}

func createChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	var req *model.ChannelCreateRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil || req == nil {
		c.SetInvalidParamWithErr("channel", err)
		return
	}
	channel := &req.Channel

	if channel.IsSpace() {
		c.SetInvalidParamWithDetails("type", "cannot create space channels via /channels endpoint")
		return
	}

	channel.HiddenFromChannelList = false

	license := c.App.Channels().License()
	if !channel.IsGroupOrDirect() && model.SafeDereference(c.App.Config().PrivacySettings.UseAnonymousURLs) && model.MinimumEnterpriseAdvancedLicense(license) {
		channel.Name = model.NewId()
	}

	if channel.TeamId == "" {
		c.SetInvalidParamWithDetails("team_id", i18n.T("api.channel.create_channel.missing_team_id.error"))
		return
	}

	if channel.DisplayName == "" {
		c.SetInvalidParamWithDetails("display_name", i18n.T("api.channel.create_channel.missing_display_name.error"))
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventCreateChannel, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterAuditableToAuditRec(auditRec, "channel", channel)
	// Count only. The values themselves are markings, and this sink is shared with
	// user attribute values.
	model.AddEventParameterToAuditRec(auditRec, "property_value_count", len(req.PropertyValues))

	if channel.Type == model.ChannelTypeOpen && !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), channel.TeamId, model.PermissionCreatePublicChannel) {
		c.SetPermissionError(model.PermissionCreatePublicChannel)
		return
	}

	if channel.Type == model.ChannelTypePrivate && !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), channel.TeamId, model.PermissionCreatePrivateChannel) {
		c.SetPermissionError(model.PermissionCreatePrivateChannel)
		return
	}

	if !validateChannelSchemeAssignment(c, channel) {
		return
	}

	if channel.Discoverable {
		if !c.App.Config().FeatureFlags.DiscoverableChannels {
			c.Err = model.NewAppError("createChannel", "api.channel.discoverable_join_request.feature_disabled.app_error", nil, "", http.StatusBadRequest)
			return
		}
		if channel.Type != model.ChannelTypePrivate {
			c.Err = model.NewAppError("createChannel", "model.channel.is_valid.discoverable.app_error", nil, "", http.StatusBadRequest)
			return
		}
		// The team-scoped check is the closest analog to "would this user
		// have permission to manage discoverability after the channel is
		// created" — channel-scope grants don't exist yet at creation time.
		if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), channel.TeamId, model.PermissionManagePrivateChannelDiscoverability) {
			c.SetPermissionError(model.PermissionManagePrivateChannelDiscoverability)
			return
		}
	}

	propertyValues, appErr := channelAttributeValuesForCreate(c, channel, license, req.PropertyValues)
	if appErr != nil {
		c.Err = appErr
		return
	}

	sc, appErr := c.App.CreateChannelWithUserAndPropertyValues(c.AppContext, channel, c.AppContext.Session().UserId, propertyValues)
	if appErr != nil {
		c.Err = appErr
		return
	}

	auditRec.Success()
	auditRec.AddEventResultState(sc)
	auditRec.AddEventObjectType("channel")
	c.LogAudit("name=" + channel.Name)

	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(sc); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// channelAttributeValuesForCreate turns the submitted attribute values into
// PropertyValues to write with the channel, and refuses the creation when a
// required attribute has no value. Each field is gated by its own feature:
// classification by ClassificationMarkings + Enterprise, everything else by
// ChannelAttributes + Enterprise Advanced. Both off with no items keeps
// creation byte-identical to its pre-feature behaviour, which is what makes
// this safe to add to an endpoint every integration uses.
//
// Errors never name an attribute: which markings a server defines is itself
// sensitive, and the caller may not be allowed to see them.
func channelAttributeValuesForCreate(c *Context, channel *model.Channel, license *model.License, items []model.PropertyValuePatchItem) ([]*model.PropertyValue, *model.AppError) {
	// A DM/GM type reaching here is refused by the app layer anyway, but values on
	// one are never legitimate: DM/GM attributes are derived from the participants,
	// not hand-written.
	if channel.IsGroupOrDirect() {
		if len(items) > 0 {
			return nil, model.NewAppError("createChannel", "api.channel.create_channel.invalid_attribute.app_error", nil, "attributes are not assigned to direct or group channels", http.StatusBadRequest)
		}
		return nil, nil
	}

	channelAttributesAvailable := c.App.Config().FeatureFlags.ChannelAttributes && model.MinimumEnterpriseAdvancedLicense(license)
	classificationAvailable := c.App.Config().FeatureFlags.ClassificationMarkings && model.MinimumEnterpriseLicense(license)
	requiredAttributesEnforced := c.App.Config().FeatureFlags.IsChannelAttributesRequiredEnabled()

	if !channelAttributesAvailable && !classificationAvailable {
		if len(items) > 0 {
			return nil, model.NewAppError("createChannel", "api.channel.create_channel.attributes_feature_disabled.app_error", nil, "", http.StatusBadRequest)
		}
		return nil, nil
	}

	group, appErr := c.App.GetPropertyGroup(c.AppContext, model.AccessControlPropertyGroupName)
	if appErr != nil {
		return nil, appErr
	}

	// The group's field budget is capped, so every caller reads one oversized page
	// rather than paginating.
	fields, appErr := c.App.SearchPropertyFields(app.RequestContextWithCallerID(c.AppContext, sessionCallerID(c)), group.ID, model.PropertyFieldSearchOpts{
		GroupID:    group.ID,
		ObjectType: model.PropertyFieldObjectTypeChannel,
		TargetType: model.PropertyValueTargetTypeSystem,
		PerPage:    model.AccessControlGroupFieldLimit + 5,
	})
	if appErr != nil {
		return nil, appErr
	}

	values, err := c.App.ChannelAttributeValuesFromItems(group.ID, fields, items, func(field *model.PropertyField) bool {
		return c.App.CanSetChannelAttributeOnPendingChannel(c.AppContext, field)
	})
	if err != nil {
		return nil, model.AsAppError(err)
	}
	supplied := make(map[string]json.RawMessage, len(values))
	for _, value := range values {
		supplied[value.FieldID] = value.Value
	}

	for _, field := range fields {
		if !model.IsPropertyFieldRequired(field) || !c.App.CanSetChannelAttributeOnPendingChannel(c.AppContext, field) {
			continue
		}
		if !app.ChannelAttributeFieldAvailable(field, channelAttributesAvailable, classificationAvailable) {
			continue
		}
		if !requiredAttributesEnforced {
			continue
		}
		if value, ok := supplied[field.ID]; !ok || model.IsEmptyPropertyValue(value) {
			return nil, model.NewAppError("createChannel", "api.channel.create_channel.missing_required_attributes.app_error", nil, "", http.StatusBadRequest)
		}
	}

	if len(values) == 0 {
		return nil, nil
	}
	return values, nil
}

func updateChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	var channel *model.Channel
	err := json.NewDecoder(r.Body).Decode(&channel)
	if err != nil || channel == nil {
		c.SetInvalidParamWithErr("channel", err)
		return
	}

	// The channel being updated in the payload must be the same one as indicated in the URL.
	if channel.Id != c.Params.ChannelId {
		c.SetInvalidParam("channel_id")
		return
	}

	channel.HiddenFromChannelList = false

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateChannel, model.AuditStatusFail)
	model.AddEventParameterAuditableToAuditRec(auditRec, "channel", channel)
	defer c.LogAuditRec(auditRec)

	originalOldChannel, appErr := c.App.GetChannel(c.AppContext, channel.Id)
	if appErr != nil {
		c.Err = appErr
		return
	}
	oldChannel := originalOldChannel.DeepCopy()

	auditRec.AddEventPriorState(oldChannel)

	updatingGroupConstrained := channel.GroupConstrained != nil && *channel.GroupConstrained != oldChannel.IsGroupConstrained()

	switch oldChannel.Type {
	case model.ChannelTypeOpen:
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManagePublicChannelProperties); !ok {
			c.SetPermissionError(model.PermissionManagePublicChannelProperties)
			return
		}

	case model.ChannelTypePrivate:
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManagePrivateChannelProperties); !ok {
			c.SetPermissionError(model.PermissionManagePrivateChannelProperties)
			return
		}

	case model.ChannelTypeGroup, model.ChannelTypeDirect:
		// Modifying the header is not linked to any specific permission for group/dm channels, so just check for membership.
		if _, errGet := c.App.GetChannelMember(c.AppContext, channel.Id, c.AppContext.Session().UserId); errGet != nil {
			c.Err = model.NewAppError("updateChannel", "api.channel.patch_update_channel.forbidden.app_error", nil, "", http.StatusForbidden)
			return
		}
		if (channel.Name != "" && channel.Name != oldChannel.Name) || (channel.DisplayName != "" && channel.DisplayName != oldChannel.DisplayName) || (channel.Purpose != oldChannel.Purpose) {
			c.Err = model.NewAppError("updateChannel", "api.channel.update_channel.update_direct_or_group_messages_not_allowed.app_error", nil, "", http.StatusBadRequest)
			return
		}
		// The header is conversation content, so changing it is a write.
		if !requireChannelWriteAccess(c, oldChannel) {
			return
		}

	default:
		c.Err = model.NewAppError("updateChannel", "api.channel.patch_update_channel.forbidden.app_error", nil, "", http.StatusForbidden)
		return
	}

	if oldChannel.DeleteAt > 0 {
		c.Err = model.NewAppError("updateChannel", "api.channel.update_channel.deleted.app_error", nil, "", http.StatusBadRequest)
		return
	}

	if channel.Type != "" && channel.Type != oldChannel.Type {
		c.Err = model.NewAppError("updateChannel", "api.channel.update_channel.typechange.app_error", nil, "", http.StatusBadRequest)
		return
	}

	if oldChannel.Name == model.DefaultChannelName {
		if channel.Name != "" && channel.Name != oldChannel.Name {
			c.Err = model.NewAppError("updateChannel", "api.channel.update_channel.tried.app_error", map[string]any{"Channel": model.DefaultChannelName}, "", http.StatusBadRequest)
			return
		}
	}

	oldChannel.Header = channel.Header
	oldChannel.Purpose = channel.Purpose

	oldChannelDisplayName := oldChannel.DisplayName

	if channel.DisplayName != "" {
		oldChannel.DisplayName = channel.DisplayName
	}

	if channel.Name != "" {
		oldChannel.Name = channel.Name
		model.AddEventParameterToAuditRec(auditRec, "new_channel_name", oldChannel.Name)
	}

	if updatingGroupConstrained {
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManageChannelRoles); !ok {
			c.SetPermissionError(model.PermissionManageChannelRoles)
			return
		}

		if *channel.GroupConstrained {
			if groupErr := requireLinkedGroupsToConstrain(c, oldChannel.Id, "updateChannel"); groupErr != nil {
				c.Err = groupErr
				return
			}
		}
	}

	if channel.GroupConstrained != nil {
		oldChannel.GroupConstrained = channel.GroupConstrained
	}

	updatedChannel, appErr := c.App.UpdateChannel(c.AppContext, oldChannel)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if oldChannelDisplayName != channel.DisplayName {
		if err := c.App.PostUpdateChannelDisplayNameMessage(c.AppContext, c.AppContext.Session().UserId, channel, oldChannelDisplayName, channel.DisplayName); err != nil {
			c.Logger.Warn("Error while posting channel display name message", mlog.Err(err))
		}
	}

	auditRec.AddEventResultState(updatedChannel)
	auditRec.AddEventObjectType("channel")
	auditRec.Success()
	c.LogAudit("name=" + channel.Name)

	// The response carries the channel's stored name, display name and props, not only
	// what the caller sent.
	if !sessionCanReadChannel(c, oldChannel.Id) {
		oldChannel = channelWithoutContent(oldChannel)
	}

	if err := json.NewEncoder(w).Encode(oldChannel); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// requireLinkedGroupsToConstrain reads from the master so that groups linked just before the
// request, as the System Console does when it saves, are counted.
func requireLinkedGroupsToConstrain(c *Context, channelID, where string) *model.AppError {
	_, groupCount, appErr := c.App.GetGroupsByChannel(c.AppContext.With(app.RequestContextWithMaster), channelID, model.GroupSearchOpts{})
	if appErr != nil {
		return appErr
	}
	if groupCount == 0 {
		return model.NewAppError(where, "api.channel.patch_update_channel.group_constrained_no_groups.app_error", nil, "", http.StatusBadRequest)
	}
	return nil
}

func updateChannelPrivacy(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateChannelPrivacy, model.AuditStatusFail)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)
	defer c.LogAuditRec(auditRec)

	var req model.ChannelPrivacyUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		c.SetInvalidParamWithErr("privacy", err)
		return
	}
	privacy := req.Privacy
	if model.ChannelType(privacy) != model.ChannelTypeOpen && model.ChannelType(privacy) != model.ChannelTypePrivate {
		c.SetInvalidParam("privacy")
		return
	}

	model.AddEventParameterToAuditRec(auditRec, "privacy", privacy)

	channel, err := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	auditRec.AddEventPriorState(channel)

	if model.ChannelType(privacy) == model.ChannelTypeOpen {
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionConvertPrivateChannelToPublic); !ok {
			c.SetPermissionError(model.PermissionConvertPrivateChannelToPublic)
			return
		}
	}

	if model.ChannelType(privacy) == model.ChannelTypePrivate {
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionConvertPublicChannelToPrivate); !ok {
			c.SetPermissionError(model.PermissionConvertPublicChannelToPrivate)
			return
		}
	}

	if channel.Name == model.DefaultChannelName && model.ChannelType(privacy) == model.ChannelTypePrivate {
		c.Err = model.NewAppError("updateChannelPrivacy", "api.channel.update_channel_privacy.default_channel_error", nil, "", http.StatusBadRequest)
		return
	}

	user, err := c.App.GetUser(c.AppContext, c.AppContext.Session().UserId)
	if err != nil {
		c.Err = err
		return
	}

	wasPrivate := channel.Type == model.ChannelTypePrivate
	channel.Type = model.ChannelType(privacy)

	updatedChannel, err := c.App.UpdateChannelPrivacy(c.AppContext, channel, user, app.UpdateChannelPrivacyOptions{
		PropertyValues: req.PropertyValues,
		ByPerson:       true,
		WasPrivate:     wasPrivate,
	})
	if err != nil {
		c.Err = err
		return
	}

	auditRec.AddEventResultState(updatedChannel)
	auditRec.AddEventObjectType("channel")
	auditRec.Success()
	c.LogAudit("name=" + updatedChannel.Name)

	// Setting the privacy it already has still returns the whole channel.
	if !sessionCanReadChannel(c, updatedChannel.Id) {
		updatedChannel = channelWithoutContent(updatedChannel)
	}

	if err := json.NewEncoder(w).Encode(updatedChannel); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func patchChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	var patch *model.ChannelPatch
	err := json.NewDecoder(r.Body).Decode(&patch)
	if err != nil || patch == nil {
		c.SetInvalidParamWithErr("channel", err)
		return
	}

	originalOldChannel, appErr := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if appErr != nil {
		c.Err = appErr
		return
	}
	oldChannel := originalOldChannel.DeepCopy()

	auditRec := c.MakeAuditRecord(model.AuditEventPatchChannel, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterAuditableToAuditRec(auditRec, "channel", patch)
	auditRec.AddEventPriorState(oldChannel)

	updatingProperties := patch.DisplayName != nil || patch.Name != nil || patch.Header != nil || patch.Purpose != nil || patch.GroupConstrained != nil || patch.DefaultCategoryName != nil
	updatingAutoTranslation := patch.AutoTranslation != nil
	updatingManagedCategory := patch.ManagedCategoryName != nil
	updatingGroupConstrained := patch.GroupConstrained != nil && *patch.GroupConstrained != originalOldChannel.IsGroupConstrained()
	updatingDiscoverable := patch.Discoverable != nil
	updatingDisableJoinLeaveMessages := patch.DisableJoinLeaveMessages != nil

	if !updatingProperties && !updatingAutoTranslation && patch.BannerInfo == nil && !updatingManagedCategory && !updatingDiscoverable && !updatingDisableJoinLeaveMessages {
		c.Err = model.NewAppError("patchChannel", "api.channel.patch_update_channel.no_changes.app_error", nil, "", http.StatusBadRequest)
		return
	}

	if updatingDiscoverable {
		if !c.App.Config().FeatureFlags.DiscoverableChannels {
			c.Err = model.NewAppError("patchChannel", "api.channel.discoverable_join_request.feature_disabled.app_error", nil, "", http.StatusBadRequest)
			return
		}
		if oldChannel.Type != model.ChannelTypePrivate {
			c.Err = model.NewAppError("patchChannel", "model.channel.is_valid.discoverable.app_error", nil, "", http.StatusBadRequest)
			return
		}
		if oldChannel.DeleteAt != 0 {
			c.Err = model.NewAppError("patchChannel", "api.channel.update_channel.deleted.app_error", nil, "", http.StatusBadRequest)
			return
		}
		if oldChannel.IsShared() {
			c.Err = model.NewAppError("patchChannel", "api.channel.discoverable_join_request.shared.app_error", nil, "", http.StatusBadRequest)
			return
		}
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManagePrivateChannelDiscoverability); !ok {
			c.SetPermissionError(model.PermissionManagePrivateChannelDiscoverability)
			return
		}
	}

	if updatingAutoTranslation && (c.App.AutoTranslation() == nil || !c.App.AutoTranslation().IsFeatureAvailable()) {
		c.Err = model.NewAppError("patchChannel", "api.channel.patch_update_channel.feature_not_available.app_error", nil, "", http.StatusForbidden)
		return
	}

	if patch.GroupConstrained != nil && !oldChannel.SupportsGroupSync() {
		c.Err = model.NewAppError("patchChannel", "api.channel.patch_update_channel.group_constrained_not_allowed.app_error", nil, "", http.StatusBadRequest)
		return
	}

	if updatingDisableJoinLeaveMessages && (oldChannel.Type == model.ChannelTypeGroup || oldChannel.Type == model.ChannelTypeDirect) {
		c.Err = model.NewAppError("patchChannel", "api.channel.patch_update_channel.update_direct_or_group_messages_not_allowed.app_error", nil, "", http.StatusBadRequest)
		return
	}

	switch oldChannel.Type {
	case model.ChannelTypeOpen:
		if updatingProperties || updatingDisableJoinLeaveMessages {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManagePublicChannelProperties); !ok {
				c.SetPermissionError(model.PermissionManagePublicChannelProperties)
				return
			}
		}
		if updatingAutoTranslation {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManagePublicChannelAutoTranslation); !ok {
				c.SetPermissionError(model.PermissionManagePublicChannelAutoTranslation)
				return
			}
		}

	case model.ChannelTypePrivate:
		if updatingProperties || updatingDisableJoinLeaveMessages {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManagePrivateChannelProperties); !ok {
				c.SetPermissionError(model.PermissionManagePrivateChannelProperties)
				return
			}
		}
		if updatingAutoTranslation {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManagePrivateChannelAutoTranslation); !ok {
				c.SetPermissionError(model.PermissionManagePrivateChannelAutoTranslation)
				return
			}
		}

	case model.ChannelTypeGroup, model.ChannelTypeDirect:
		// Modifying the header is not linked to any specific permission for group/dm channels, so just check for membership.
		if _, appErr = c.App.GetChannelMember(c.AppContext, c.Params.ChannelId, c.AppContext.Session().UserId); appErr != nil {
			c.Err = model.NewAppError("patchChannel", "api.channel.patch_update_channel.forbidden.app_error", nil, "", http.StatusForbidden)
			return
		}
		if (patch.Name != nil && *patch.Name != oldChannel.Name) || (patch.DisplayName != nil && *patch.DisplayName != oldChannel.DisplayName) || (patch.Purpose != nil && *patch.Purpose != oldChannel.Purpose) || patch.DefaultCategoryName != nil {
			c.Err = model.NewAppError("patchChannel", "api.channel.patch_update_channel.update_direct_or_group_messages_not_allowed.app_error", nil, "", http.StatusBadRequest)
			return
		}

		if updatingAutoTranslation && *c.App.Config().AutoTranslationSettings.RestrictDMAndGM {
			c.Err = model.NewAppError("patchChannel", "api.channel.patch_update_channel.auto_translation_restricted.app_error", nil, "", http.StatusForbidden)
			return
		}
		// The header and auto-translation are conversation content, so changing them is a write.
		if !requireChannelWriteAccess(c, oldChannel) {
			return
		}

	default:
		c.Err = model.NewAppError("patchChannel", "api.channel.patch_update_channel.forbidden.app_error", nil, "", http.StatusForbidden)
		return
	}

	if oldChannel.Name == model.DefaultChannelName {
		if patch.Name != nil && *patch.Name != oldChannel.Name {
			c.Err = model.NewAppError("patchChannel", "api.channel.update_channel.tried.app_error", map[string]any{"Channel": model.DefaultChannelName}, "", http.StatusBadRequest)
			return
		}
	}

	if patch.BannerInfo != nil {
		canEditChannelBanner(c, originalOldChannel)
		if c.Err != nil {
			return
		}
	}

	if updatingManagedCategory {
		if model.MinimumEnterpriseLicense(c.App.Channels().License()) && c.App.Config().FeatureFlags.ManagedChannelCategories {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManageChannelRoles); !ok {
				c.Err = model.NewAppError("patchChannel", "api.channel.patch_update_channel.cannot_update_managed_category.app_error", nil, "", http.StatusForbidden)
				return
			}
		}
	}

	if updatingGroupConstrained {
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManageChannelRoles); !ok {
			c.SetPermissionError(model.PermissionManageChannelRoles)
			return
		}

		if *patch.GroupConstrained {
			if groupErr := requireLinkedGroupsToConstrain(c, oldChannel.Id, "patchChannel"); groupErr != nil {
				c.Err = groupErr
				return
			}
		}
	}

	rchannel, appErr := c.App.PatchChannel(c.AppContext, oldChannel, patch, c.AppContext.Session().UserId)
	if appErr != nil {
		c.Err = appErr
		return
	}

	// If the channel is now group constrained but wasn't previously, delete members that aren't part of the channel's groups
	if updatingGroupConstrained && *patch.GroupConstrained {
		c.App.Srv().Go(func() {
			if err := c.App.DeleteGroupConstrainedChannelMemberships(c.AppContext, &rchannel.Id); err != nil {
				c.Logger.Warn("Error deleting group-constrained channel memberships", mlog.Err(err))
			}
		})
	}

	if updatingManagedCategory {
		if !model.MinimumEnterpriseLicense(c.App.Channels().License()) || !c.App.Config().FeatureFlags.ManagedChannelCategories {
			c.Logger.Info("Managed category update ignored: feature not available")
		} else {
			name := *patch.ManagedCategoryName
			if name != "" {
				if appErr = c.App.SetChannelManagedCategory(c.AppContext, c.Params.ChannelId, name); appErr != nil {
					c.Err = appErr
					return
				}
			} else {
				if appErr = c.App.ClearChannelManagedCategory(c.AppContext, c.Params.ChannelId); appErr != nil {
					c.Err = appErr
					return
				}
			}
		}
	}

	appErr = c.App.FillInChannelProps(c.AppContext, rchannel)
	if appErr != nil {
		c.Err = appErr
		return
	}

	auditRec.AddEventResultState(rchannel)
	auditRec.AddEventObjectType("channel")
	auditRec.Success()
	c.LogAudit("")

	// A patch that changes nothing still returns the whole channel.
	if !sessionCanReadChannel(c, rchannel.Id) {
		rchannel = channelWithoutContent(rchannel)
	}

	if err := json.NewEncoder(w).Encode(rchannel); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// decodeChannelRestoreRequest reads the optional body of a channel restore. An
// empty body is as valid as "{}".
func decodeChannelRestoreRequest(r *http.Request) (*model.ChannelRestoreRequest, error) {
	var req model.ChannelRestoreRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return &req, nil
}

func restoreChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	channel, err := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}
	teamId := channel.TeamId

	auditRec := c.MakeAuditRecord(model.AuditEventRestoreChannel, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	auditRec.AddEventPriorState(channel)

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), teamId, model.PermissionManageTeam) &&
		!c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleWriteUserManagementChannels) {
		c.SetPermissionError(model.PermissionManageTeam)
		return
	}

	if !requireChannelManagementAccess(c, channel) {
		return
	}

	req, decodeErr := decodeChannelRestoreRequest(r)
	if decodeErr != nil {
		c.SetInvalidParamWithErr("property_values", decodeErr)
		return
	}

	channel, err = c.App.RestoreChannel(c.AppContext, channel, c.AppContext.Session().UserId, app.RestoreChannelOptions{
		PropertyValues: req.PropertyValues,
		ByPerson:       true,
	})
	if err != nil {
		c.Err = err
		return
	}

	auditRec.AddEventResultState(channel)
	auditRec.AddEventObjectType("channel")
	auditRec.Success()
	c.LogAudit("name=" + channel.Name)

	if !sessionCanReadChannel(c, channel.Id) {
		channel = channelWithoutContent(channel)
	}

	if err := json.NewEncoder(w).Encode(channel); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func createDirectChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	userIds, err := model.NonSortedArrayFromJSON(r.Body)
	if err != nil {
		c.Err = model.NewAppError("createDirectChannel", model.PayloadParseError, nil, "", http.StatusBadRequest).Wrap(err)
		return
	}
	allowed := false

	// single userId allowed if creating a self-channel
	// NonSortedArrayFromJSON will remove duplicates, so need to add back
	if len(userIds) == 1 && userIds[0] == c.AppContext.Session().UserId {
		userIds = append(userIds, userIds[0])
	}
	if len(userIds) != 2 {
		c.SetInvalidParam("user_ids")
		return
	}

	for _, id := range userIds {
		if !model.IsValidId(id) {
			c.SetInvalidParam("user_id")
			return
		}
		if id == c.AppContext.Session().UserId {
			allowed = true
		}
	}

	auditRec := c.MakeAuditRecord(model.AuditEventCreateDirectChannel, model.AuditStatusFail)
	model.AddEventParameterToAuditRec(auditRec, "user_ids", userIds)
	defer c.LogAuditRec(auditRec)

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionCreateDirectChannel) {
		c.SetPermissionError(model.PermissionCreateDirectChannel)
		return
	}

	if !allowed && !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}

	otherUserId := userIds[0]
	if c.AppContext.Session().UserId == otherUserId {
		otherUserId = userIds[1]
	}

	model.AddEventParameterToAuditRec(auditRec, "user_id", otherUserId)

	canSee, appErr := c.App.UserCanSeeOtherUser(c.AppContext, c.AppContext.Session().UserId, otherUserId)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if !canSee {
		c.SetPermissionError(model.PermissionViewMembers)
		return
	}

	if !requireConversationOpenOrStart(c, model.GetDMNameFromIds(userIds[0], userIds[1]), userIds, model.PermissionCreateDirectChannel) {
		return
	}

	sc, appErr := c.App.GetOrCreateDirectChannel(c.AppContext, userIds[0], userIds[1])
	if appErr != nil {
		c.Err = appErr
		return
	}

	auditRec.AddEventResultState(sc)
	auditRec.AddEventObjectType("channel")
	auditRec.Success()

	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(sc); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func readAllMessages(c *Context, w http.ResponseWriter, r *http.Request) {
	if !c.App.Config().FeatureFlags.EnableShiftEscapeToMarkAllRead {
		c.Err = model.NewAppError("readAllMessages", "api.mark_all_as_read.disabled.app_error", nil, "", http.StatusNotImplemented)
		return
	}

	c.RequireUserId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventMarkMessagesRead, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "user_id", c.Params.UserId)

	if !c.App.SessionHasPermissionToUser(c.AppContext, *c.AppContext.Session(), c.Params.UserId) {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return
	}

	// A rule about the other members decides each conversation; the app marks only the
	// readable ones, so the gate applies only to a decision about the user alone.
	if !c.App.DirectAndGroupReadPerConversation(c.AppContext, c.AppContext.Session().UserId) &&
		!requireDMGMAccess(c, model.AccessControlPolicyActionDMGMReadAccess, model.PermissionReadChannel) {
		return
	}

	times, err := c.App.MarkAllDirectAndGroupMessagesViewed(c.AppContext, c.Params.UserId, c.AppContext.Session().Id, c.App.IsCRTEnabledForUser(c.AppContext, c.Params.UserId))
	if err != nil {
		c.Err = err
		return
	}

	auditRec.Success()

	resp := &model.ChannelViewResponse{
		Status:            "OK",
		LastViewedAtTimes: times,
	}

	if err := json.NewEncoder(w).Encode(resp); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func searchGroupChannels(c *Context, w http.ResponseWriter, r *http.Request) {
	var props *model.ChannelSearch
	err := json.NewDecoder(r.Body).Decode(&props)
	if err != nil || props == nil {
		c.SetInvalidParamWithErr("channel_search", err)
		return
	}

	groupChannels, appErr := c.App.SearchGroupChannels(c.AppContext, c.AppContext.Session().UserId, props.Term)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if err := json.NewEncoder(w).Encode(groupChannels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func createGroupChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	userIds, err := model.SortedArrayFromJSON(r.Body)
	if err != nil {
		c.Err = model.NewAppError("createGroupChannel", model.PayloadParseError, nil, "", http.StatusBadRequest).Wrap(err)
		return
	} else if len(userIds) == 0 {
		c.SetInvalidParam("user_ids")
		return
	}

	found := false
	for _, id := range userIds {
		if !model.IsValidId(id) {
			c.SetInvalidParam("user_id")
			return
		}
		if id == c.AppContext.Session().UserId {
			found = true
		}
	}

	if !found {
		userIds = append(userIds, c.AppContext.Session().UserId)
	}

	auditRec := c.MakeAuditRecord(model.AuditEventCreateGroupChannel, model.AuditStatusFail)
	model.AddEventParameterToAuditRec(auditRec, "user_ids", userIds)
	defer c.LogAuditRec(auditRec)

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionCreateGroupChannel) {
		c.SetPermissionError(model.PermissionCreateGroupChannel)
		return
	}

	canSeeAll := true
	for _, id := range userIds {
		if c.AppContext.Session().UserId != id {
			canSee, err := c.App.UserCanSeeOtherUser(c.AppContext, c.AppContext.Session().UserId, id)
			if err != nil {
				c.Err = err
				return
			}
			if !canSee {
				canSeeAll = false
			}
		}
	}

	if !canSeeAll {
		c.SetPermissionError(model.PermissionViewMembers)
		return
	}

	// Outside the size bounds CreateGroupChannel refuses with its own 400.
	if len(userIds) >= model.ChannelGroupMinUsers && len(userIds) <= model.ChannelGroupMaxUsers {
		// GetGroupNameFromUserIds sorts in place.
		if !requireConversationOpenOrStart(c, model.GetGroupNameFromUserIds(slices.Clone(userIds)), userIds, model.PermissionCreateGroupChannel) {
			return
		}
	}

	groupChannel, appErr := c.App.CreateGroupChannel(c.AppContext, userIds, c.AppContext.Session().UserId)
	if appErr != nil {
		c.Err = appErr
		return
	}

	auditRec.AddEventResultState(groupChannel)
	auditRec.AddEventObjectType("channel")
	auditRec.Success()

	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(groupChannel); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	channel, err := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	isContentReviewer := false
	asContentReviewer, _ := strconv.ParseBool(r.URL.Query().Get(model.AsContentReviewerParam))
	if asContentReviewer {
		requireContentFlaggingEnabled(c)
		if c.Err != nil {
			return
		}

		checkChannelFlaggable(c, channel)
		if c.Err != nil {
			return
		}

		requireTeamContentReviewer(c, c.AppContext.Session().UserId, channel.TeamId)
		if c.Err != nil {
			return
		}

		flaggedPostId := r.URL.Query().Get("flagged_post_id")
		requireFlaggedPost(c, flaggedPostId)
		if c.Err != nil {
			return
		}

		post, appErr := c.App.GetSinglePost(c.AppContext, flaggedPostId, true)
		if appErr != nil {
			c.Err = appErr
			return
		}

		if post.ChannelId != channel.Id {
			c.Err = model.NewAppError("getChannel", "api.channel.get_channel.flagged_post_mismatch.app_error", nil, "", http.StatusBadRequest)
			return
		}

		isContentReviewer = true
	}

	if !isContentReviewer {
		if channel.Type == model.ChannelTypeOpen {
			if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), channel.TeamId, model.PermissionReadPublicChannel) {
				if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
					c.SetPermissionError(model.PermissionReadChannel)
					return
				}
			}
		} else if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
			if served := serveDiscoverableNonMember(c, w, channel); served {
				return
			}
			c.SetPermissionError(model.PermissionReadChannel)
			return
		}
	}

	// After the membership checks, so a non-member is refused the same way whether or not
	// a policy would also deny them.
	if !requireChannelReadAccess(c, channel) {
		return
	}

	err = c.App.FillInChannelProps(c.AppContext, channel)
	if err != nil {
		c.Err = err
		return
	}

	if err := json.NewEncoder(w).Encode(channel); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// sanitizeDiscoverableChannel returns a copy of `channel` containing only the
// fields safe to expose to a non-member who can see the channel through the
// discoverable surface. Cell-level secrets such as Props or per-channel
// scheme identifiers are stripped so this view is strictly read-only metadata.
func sanitizeDiscoverableChannel(channel *model.Channel) *model.Channel {
	if channel == nil {
		return nil
	}
	return &model.Channel{
		Id:             channel.Id,
		TeamId:         channel.TeamId,
		Type:           channel.Type,
		DisplayName:    channel.DisplayName,
		Name:           channel.Name,
		Header:         channel.Header,
		Purpose:        channel.Purpose,
		Discoverable:   channel.Discoverable,
		PolicyEnforced: channel.PolicyEnforced,
		CreateAt:       channel.CreateAt,
		UpdateAt:       channel.UpdateAt,
		DeleteAt:       channel.DeleteAt,
	}
}

func requireChannelReadAccess(c *Context, channel *model.Channel) bool {
	if c.App.EnforceChannelReadAccess(c.AppContext, c.AppContext.Session().UserId, channel) {
		return true
	}
	c.SetPermissionError(model.PermissionReadChannel)
	return false
}

func requireChannelReadAccessByID(c *Context, channelID string) bool {
	if c.App.EnforceChannelReadAccessByID(c.AppContext, c.AppContext.Session().UserId, channelID) {
		return true
	}
	c.SetPermissionError(model.PermissionReadChannel)
	return false
}

func requireChannelWriteAccess(c *Context, channel *model.Channel) bool {
	if c.App.EnforceChannelWriteAccess(c.AppContext, c.AppContext.Session().UserId, channel) {
		return true
	}
	c.SetPermissionError(model.PermissionCreatePost)
	return false
}

func requireChannelWriteAccessByID(c *Context, channelID string) bool {
	if c.App.EnforceChannelWriteAccessByID(c.AppContext, c.AppContext.Session().UserId, channelID) {
		return true
	}
	c.SetPermissionError(model.PermissionCreatePost)
	return false
}

func requireChannelManagementAccess(c *Context, channel *model.Channel) bool {
	if c.App.EnforceChannelManagementAccess(c.AppContext, c.AppContext.Session().UserId, channel) {
		return true
	}
	c.SetPermissionError(model.PermissionManageChannelRoles)
	return false
}

func requireChannelManagementAccessByID(c *Context, channelID string) bool {
	if c.App.EnforceChannelManagementAccessByID(c.AppContext, c.AppContext.Session().UserId, channelID) {
		return true
	}
	c.SetPermissionError(model.PermissionManageChannelRoles)
	return false
}

// requireDMGMAccess gates a direct and group message action for the session user on
// their own, such as Read, which is the same for every conversation, so no channel is
// needed; rbacPermission is what SetPermissionError reports if no denial was recorded.
func requireDMGMAccess(c *Context, action string, rbacPermission *model.Permission) bool {
	if c.App.EnforceDMGMAccess(c.AppContext, c.AppContext.Session().UserId, action) {
		return true
	}
	c.SetPermissionError(rbacPermission)
	return false
}

// requireConversationOpenOrStart gates opening the conversation with the given name and
// members. Reopening an existing conversation is reading it; only creating one is
// starting it, with the members other than the session user as context.other_user.
// Both are evaluated on the session, whoever the conversation is for.
func requireConversationOpenOrStart(c *Context, name string, memberIDs []string, rbacPermission *model.Permission) bool {
	existing, err := c.App.GetDirectOrGroupChannelByName(c.AppContext, name)
	if err != nil {
		c.Err = model.AsAppError(err)
		return false
	}
	if existing != nil {
		return requireChannelReadAccess(c, existing)
	}
	if c.App.EnforceDMGMStart(c.AppContext, c.AppContext.Session().UserId, memberIDs) {
		return true
	}
	c.SetPermissionError(rbacPermission)
	return false
}

func requireChannelReadAccessForIDs(c *Context, channelIDs []string) (kept []string, ok bool) {
	if len(channelIDs) == 0 {
		return channelIDs, true
	}

	kept = c.App.FilterChannelIDsByReadAccess(c.AppContext, c.AppContext.Session().UserId, channelIDs)
	if len(kept) == 0 {
		// Nothing survived, so the first id is necessarily one of the denials; running it
		// back through the enforcement gate records the witness SetPermissionError needs.
		requireChannelReadAccessByID(c, channelIDs[0])
		return nil, false
	}

	return kept, true
}

// discoverableNonMemberView returns a sanitized non-member view of `channel`
// when the calling user qualifies under the discoverable visibility rules,
// or (nil, nil) when the channel must remain hidden — the caller should
// emit its own permission-denied response. Errors from the discoverable
// lookup are returned for the caller to assign to c.Err. When the feature
// flag is off, this returns (nil, nil) and the caller falls through to its
// default 403/404 path so the existing read contract is preserved.
func discoverableNonMemberView(c *Context, channel *model.Channel) (*model.Channel, *model.AppError) {
	if !c.App.Config().FeatureFlags.DiscoverableChannels {
		return nil, nil
	}
	// A denied session must not learn the channel exists, let alone be offered a join.
	if !c.App.HasChannelReadAccess(c.AppContext, c.AppContext.Session().UserId, channel) {
		return nil, nil
	}
	user, userErr := c.App.GetUser(c.AppContext, c.AppContext.Session().UserId)
	if userErr != nil {
		return nil, userErr
	}
	allowed, allowedErr := c.App.IsDiscoverableJoinAllowed(c.AppContext, user, channel)
	if allowedErr != nil {
		return nil, allowedErr
	}
	if !allowed {
		return nil, nil
	}
	return sanitizeDiscoverableChannel(channel), nil
}

// serveDiscoverableNonMember writes the sanitized non-member discoverable
// view of `channel` to `w` and returns true when the request was handled
// here (either the response was written, or c.Err was set on a lookup
// failure). Returns false without touching the response when the caller
// should emit its own permission-denied response (the channel is hidden
// from this non-member, or the feature flag is off).
//
// Centralising this here means every read endpoint that previously emitted
// 403/404 to a non-member can keep its prior failure shape while opting in
// to the discoverable surface with a single `if served { return }` guard.
func serveDiscoverableNonMember(c *Context, w http.ResponseWriter, channel *model.Channel) bool {
	if c.AppContext.Session().IsScoped() {
		return false
	}
	sanitized, err := discoverableNonMemberView(c, channel)
	if err != nil {
		c.Err = err
		return true
	}
	if sanitized == nil {
		return false
	}
	if encErr := json.NewEncoder(w).Encode(sanitized); encErr != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(encErr))
	}
	return true
}

func getChannelUnread(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId().RequireUserId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionToUser(c.AppContext, *c.AppContext.Session(), c.Params.UserId) {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return
	}

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	channelUnread, err := c.App.GetChannelUnread(c.AppContext, c.Params.ChannelId, c.Params.UserId)
	if err != nil {
		c.Err = err
		return
	}

	if err := json.NewEncoder(w).Encode(channelUnread); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelStats(c *Context, w http.ResponseWriter, r *http.Request) {
	excludeFilesCount := r.URL.Query().Get("exclude_files_count")
	excludeFilesCountBool, _ := strconv.ParseBool(excludeFilesCount)

	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	memberCount, err := c.App.GetChannelMemberCount(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	guestCount, err := c.App.GetChannelGuestCount(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	pinnedPostCount, err := c.App.GetChannelPinnedPostCount(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	filesCount := int64(-1)
	if !excludeFilesCountBool {
		filesCount, err = c.App.GetChannelFileCount(c.AppContext, c.Params.ChannelId)
		if err != nil {
			c.Err = err
			return
		}
	}

	stats := model.ChannelStats{
		ChannelId:       c.Params.ChannelId,
		MemberCount:     memberCount,
		GuestCount:      guestCount,
		PinnedPostCount: pinnedPostCount,
		FilesCount:      filesCount,
	}
	if err := json.NewEncoder(w).Encode(stats); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelsMemberCount(c *Context, w http.ResponseWriter, r *http.Request) {
	if c.Err != nil {
		return
	}

	channelIDs, sortErr := model.SortedArrayFromJSON(r.Body)
	if sortErr != nil {
		c.Err = model.NewAppError("getChannelsMemberCount", model.PayloadParseError, nil, "", http.StatusBadRequest).Wrap(sortErr)
		return
	}

	channels, err := c.App.GetChannels(c.AppContext, channelIDs)
	if err != nil {
		c.Err = err
		return
	}

	filteredIDs := make([]string, len(channels))
	for i, ch := range channels {
		filteredIDs[i] = ch.Id
	}

	for _, channel := range channels {
		if !c.App.HasPermissionToChannelMemberCount(c.AppContext, c.AppContext.Session().UserId, channel) {
			c.SetPermissionError(model.PermissionListTeamChannels)
			return
		}
	}

	channelsMemberCount, appErr := c.App.GetChannelsMemberCount(c.AppContext, filteredIDs)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if err := json.NewEncoder(w).Encode(channelsMemberCount); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getPinnedPosts(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	channel, err := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}
	var hasPermission, isMember bool
	if hasPermission, isMember = c.App.SessionHasPermissionToReadChannel(c.AppContext, *c.AppContext.Session(), channel); !hasPermission {
		c.SetPermissionError(model.PermissionReadChannelContent)
		return
	}

	posts, err := c.App.GetPinnedPosts(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	pinnedEtag := c.App.AppendABACEtag(c.AppContext, posts.Etag(), c.Params.ChannelId)
	if c.HandleEtag(pinnedEtag, "Get Pinned Posts", w, r) {
		return
	}

	clientPostList := c.App.PreparePostListForClient(c.AppContext, posts, nil)
	clientPostList, isMemberForAllPreviews, err := c.App.SanitizePostListMetadataForUser(c.AppContext, clientPostList, c.AppContext.Session().UserId)
	if err != nil {
		c.Err = err
		return
	}

	w.Header().Set(model.HeaderEtagServer, pinnedEtag)
	if err := clientPostList.EncodeJSON(w); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	} else {
		c.App.RecordPostListDelivery(c.AppContext, c.AppContext.Session().UserId, clientPostList, model.DeliveryMechanismProduct)
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateChannelMemberRoles, model.AuditStatusSuccess)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)

	if !isMember || !isMemberForAllPreviews {
		model.AddEventParameterToAuditRec(auditRec, "non_channel_member_access", true)
	}
}

func getAllChannels(c *Context, w http.ResponseWriter, r *http.Request) {
	permissions := []*model.Permission{
		model.PermissionSysconsoleWriteUserManagementGroups,
		model.PermissionSysconsoleReadUserManagementChannels,
		model.PermissionSysconsoleReadComplianceDataRetentionPolicy,
	}
	if !c.App.SessionHasPermissionToAny(*c.AppContext.Session(), permissions) {
		c.SetPermissionError(permissions...)
		return
	}
	// Only system managers may use the ExcludePolicyConstrained parameter
	if c.Params.ExcludePolicyConstrained && !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleReadComplianceDataRetentionPolicy) {
		c.SetPermissionError(model.PermissionSysconsoleReadComplianceDataRetentionPolicy)
		return
	}

	if c.Params.ExcludeAccessControlPolicyEnforced && !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}

	opts := model.ChannelSearchOpts{
		NotAssociatedToGroup:               c.Params.NotAssociatedToGroup,
		ExcludeDefaultChannels:             c.Params.ExcludeDefaultChannels,
		IncludeDeleted:                     c.Params.IncludeDeleted,
		ExcludePolicyConstrained:           c.Params.ExcludePolicyConstrained,
		AccessControlPolicyEnforced:        c.Params.AccessControlPolicyEnforced,
		ExcludeAccessControlPolicyEnforced: c.Params.ExcludeAccessControlPolicyEnforced,
	}
	if c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleReadComplianceDataRetentionPolicy) {
		opts.IncludePolicyID = true
	}

	channels, err := c.App.GetAllChannels(c.AppContext, c.Params.Page, c.Params.PerPage, opts)
	if err != nil {
		c.Err = err
		return
	}

	channels = sanitizeAllChannelsResponse(c, channels)

	if c.Params.IncludeTotalCount {
		totalCount, err := c.App.GetAllChannelsCount(c.AppContext, opts)
		if err != nil {
			c.Err = err
			return
		}
		cwc := &model.ChannelsWithCount{
			Channels:   channels,
			TotalCount: totalCount,
		}
		if err := json.NewEncoder(w).Encode(cwc); err != nil {
			c.Logger.Warn("Error while writing response", mlog.Err(err))
		}
		return
	}

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func sanitizeAllChannelsResponse(c *Context, channels model.ChannelListWithTeamData) model.ChannelListWithTeamData {
	if !c.App.SessionHasPermissionToAny(*c.AppContext.Session(), []*model.Permission{
		model.PermissionSysconsoleReadComplianceDataRetentionPolicy,
		model.PermissionSysconsoleReadUserManagementChannels,
	}) {
		for _, channel := range channels {
			channel.Channel = channel.Channel.Sanitize()
		}
	}
	return channels
}

func getPublicChannelsForTeam(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionListTeamChannels) {
		c.SetPermissionError(model.PermissionListTeamChannels)
		return
	}

	offset := c.Params.Page * c.Params.PerPage

	var channels model.ChannelList
	var err *model.AppError
	if scope, scoped := c.AppContext.Session().Scope(); scoped {
		var scopedErr error
		channels, scopedErr = c.App.GetPublicChannelsForTeamInSessionScope(c.AppContext, scope, c.Params.TeamId, offset, c.Params.PerPage)
		err = model.AsAppError(scopedErr)
	} else {
		channels, err = c.App.GetPublicChannelsForTeam(c.AppContext, c.Params.TeamId, offset, c.Params.PerPage)
	}
	if err != nil {
		c.Err = err
		return
	}

	err = c.App.FillInChannelsProps(c.AppContext, channels)
	if err != nil {
		c.Err = err
		return
	}

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// getRecommendedChannelsForTeam returns public channels in the team with an
// active ABAC policy that the requesting user's attributes satisfy. The list
// is consumed by the "Recommended channels" feature in the browse UI.
func getRecommendedChannelsForTeam(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionListTeamChannels) {
		c.SetPermissionError(model.PermissionListTeamChannels)
		return
	}

	channels, err := c.App.GetRecommendedPublicChannelsForUser(c.AppContext, c.AppContext.Session().UserId, c.Params.TeamId)
	if err != nil {
		c.Err = err
		return
	}

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getDeletedChannelsForTeam(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionListTeamChannels) {
		c.SetPermissionError(model.PermissionListTeamChannels)
		return
	}

	skipTeamMembershipCheck := c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem)
	channels, err := c.App.GetDeletedChannels(c.AppContext, c.Params.TeamId, c.Params.Page*c.Params.PerPage, c.Params.PerPage, c.AppContext.Session().UserId, skipTeamMembershipCheck)
	if err != nil {
		c.Err = err
		return
	}

	err = c.App.FillInChannelsProps(c.AppContext, channels)
	if err != nil {
		c.Err = err
		return
	}

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getPrivateChannelsForTeam(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}

	channels, err := c.App.GetPrivateChannelsForTeam(c.AppContext, c.Params.TeamId, c.Params.Page*c.Params.PerPage, c.Params.PerPage)
	if err != nil {
		c.Err = err
		return
	}

	err = c.App.FillInChannelsProps(c.AppContext, channels)
	if err != nil {
		c.Err = err
		return
	}

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getPublicChannelsByIdsForTeam(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	channelIds, err := model.SortedArrayFromJSON(r.Body)
	if err != nil {
		c.Err = model.NewAppError("getPublicChannelsByIdsForTeam", model.PayloadParseError, nil, "", http.StatusBadRequest).Wrap(err)
		return
	} else if len(channelIds) == 0 {
		c.SetInvalidParam("channel_ids")
		return
	}

	for _, cid := range channelIds {
		if !model.IsValidId(cid) {
			c.SetInvalidParam("channel_id")
			return
		}
	}

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionViewTeam) {
		c.SetPermissionError(model.PermissionViewTeam)
		return
	}

	channels, appErr := c.App.GetPublicChannelsByIdsForTeam(c.AppContext, c.Params.TeamId, channelIds)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if session := c.AppContext.Session(); session.IsGuest() {
		for _, channel := range channels {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *session, channel.Id, model.PermissionReadChannel); !ok {
				c.SetPermissionError(model.PermissionReadChannel)
				return
			}
		}
	}

	appErr = c.App.FillInChannelsProps(c.AppContext, channels)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelsForTeamForUser(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireUserId().RequireTeamId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionToUser(c.AppContext, *c.AppContext.Session(), c.Params.UserId) {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return
	}

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionViewTeam) {
		c.SetPermissionError(model.PermissionViewTeam)
		return
	}

	query := r.URL.Query()
	lastDeleteAt, nErr := strconv.Atoi(query.Get("last_delete_at"))
	if nErr != nil {
		lastDeleteAt = 0
	}
	if lastDeleteAt < 0 {
		c.SetInvalidURLParam("last_delete_at")
		return
	}

	channels, err := c.App.GetChannelsForTeamForUser(c.AppContext, c.Params.TeamId, c.Params.UserId, &model.ChannelSearchOpts{
		IncludeDeleted: c.Params.IncludeDeleted,
		LastDeleteAt:   lastDeleteAt,
	})
	if err != nil {
		c.Err = err
		return
	}

	if c.HandleEtag(channels.Etag(), "Get Channels", w, r) {
		return
	}

	err = c.App.FillInChannelsProps(c.AppContext, channels)
	if err != nil {
		c.Err = err
		return
	}

	w.Header().Set(model.HeaderEtagServer, channels.Etag())
	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelsForUser(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireUserId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionToUser(c.AppContext, *c.AppContext.Session(), c.Params.UserId) {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return
	}

	query := r.URL.Query()
	lastDeleteAt, nErr := strconv.Atoi(query.Get("last_delete_at"))
	if nErr != nil {
		lastDeleteAt = 0
	}
	if lastDeleteAt < 0 {
		c.SetInvalidURLParam("last_delete_at")
		return
	}

	pageSize := 100
	fromChannelID := ""
	// We have to write `[` and `]` separately because we want to stream the response.
	// The internal API is paginated, but the client always needs to get the full data.
	// Therefore, to avoid forcing the client to go through all the pages,
	// we stream the full data from server side itself.
	//
	// Note that this means if an error occurs in mid-stream, the response won't be
	// fully JSON.
	if _, err := w.Write([]byte(`[`)); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
	enc := json.NewEncoder(w)
	// Filtered here rather than in the app layer: the cursor advance and the "short
	// page means done" test below both have to see the raw page, or one denied
	// channel would silently truncate the whole sidebar.
	currentUserId := c.AppContext.Session().UserId
	wroteAny := false
	for {
		channels, err := c.App.GetChannelsForUser(c.AppContext, c.Params.UserId, c.Params.IncludeDeleted, lastDeleteAt, pageSize, fromChannelID)
		if err != nil {
			// If the page size was a perfect multiple of the total number of results,
			// then the last query will always return zero results.
			if fromChannelID != "" && err.Id == "app.channel.get_channels.not_found.app_error" {
				break
			}
			c.Err = err
			return
		}

		err = c.App.FillInChannelsProps(c.AppContext, channels)
		if err != nil {
			c.Err = err
			return
		}

		c.App.PrepareChannelReadAccess(c.AppContext, currentUserId, channels)
		for _, ch := range channels {
			// Evaluated for the session, not the queried user: a requester acting for
			// someone else must not learn of a channel their own policy denies.
			if !c.App.HasChannelReadAccess(c.AppContext, currentUserId, ch) {
				continue
			}
			if wroteAny {
				if _, err := w.Write([]byte(`,`)); err != nil {
					c.Logger.Warn("Error while writing response", mlog.Err(err))
				}
			}
			if err := enc.Encode(ch); err != nil {
				c.Logger.Warn("Error while writing response", mlog.Err(err))
			}
			wroteAny = true
		}

		if len(channels) < pageSize {
			break
		}

		fromChannelID = channels[len(channels)-1].Id
	}
	if _, err := w.Write([]byte(`]`)); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func autocompleteChannelsForTeam(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionListTeamChannels) {
		c.SetPermissionError(model.PermissionListTeamChannels)
		return
	}

	name := r.URL.Query().Get("name")

	channels, err := c.App.AutocompleteChannelsForTeam(c.AppContext, c.Params.TeamId, c.AppContext.Session().UserId, name)
	if err != nil {
		c.Err = err
		return
	}

	// Don't fill in channels props, since unused by client and potentially expensive.

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func autocompleteChannelsForTeamForSearch(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	name := r.URL.Query().Get("name")

	channels, err := c.App.AutocompleteChannelsForSearch(c.AppContext, c.Params.TeamId, c.AppContext.Session().UserId, name)
	if err != nil {
		c.Err = err
		return
	}

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func searchChannelsForTeam(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	var props *model.ChannelSearch
	err := json.NewDecoder(r.Body).Decode(&props)
	if err != nil || props == nil {
		c.SetInvalidParamWithErr("channel_search", err)
		return
	}

	var channels model.ChannelList
	var appErr *model.AppError
	if c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionListTeamChannels) {
		if scope, scoped := c.AppContext.Session().Scope(); scoped {
			var scopedErr error
			channels, scopedErr = c.App.SearchChannelsInSessionScope(c.AppContext, scope, c.Params.TeamId, props.Term)
			appErr = model.AsAppError(scopedErr)
		} else {
			channels, appErr = c.App.SearchChannels(c.AppContext, c.Params.TeamId, props.Term)
		}
	} else if c.AppContext.Session().IsScoped() {
		c.SetPermissionError(model.PermissionListTeamChannels)
		return
	} else {
		// If the user is not a team member, return a 404
		if _, appErr = c.App.GetTeamMember(c.AppContext, c.Params.TeamId, c.AppContext.Session().UserId); appErr != nil {
			c.Err = appErr
			return
		}

		channels, appErr = c.App.SearchChannelsForUser(c.AppContext, c.AppContext.Session().UserId, c.Params.TeamId, props.Term)
	}

	if appErr != nil {
		c.Err = appErr
		return
	}

	// Don't fill in channels props, since unused by client and potentially expensive.

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// searchAllChannelsInSessionScope is the user (non-System Console) search of
// searchAllChannels for a scoped session: it searches only the scope's
// channels, on one team when a single team is given.
func searchAllChannelsInSessionScope(c *Context, w http.ResponseWriter, props *model.ChannelSearch, scope *model.SessionScope, fromSysConsole bool) {
	if fromSysConsole {
		c.SetPermissionError(model.PermissionSysconsoleReadUserManagementChannels)
		return
	}

	teamID := ""
	if len(props.TeamIds) == 1 && model.IsValidId(props.TeamIds[0]) {
		teamID = props.TeamIds[0]
		if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), teamID, model.PermissionListTeamChannels) {
			c.SetPermissionError(model.PermissionListTeamChannels)
			return
		}
	} else if !scope.HasPermission(model.PermissionListTeamChannels.Id) {
		c.SetPermissionError(model.PermissionListTeamChannels)
		return
	}

	if props.Private && !scope.HasPermission(model.PermissionReadChannel.Id) {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	found, scopedErr := c.App.SearchAllChannelsInSessionScope(c.AppContext, scope, teamID, props.Term, &model.ChannelSearchOpts{
		Private:                 props.Private,
		ExcludeGroupConstrained: props.ExcludeGroupConstrained,
	})
	if scopedErr != nil {
		c.Err = model.AsAppError(scopedErr)
		return
	}

	var response any = found
	if teamID != "" {
		channels := make(model.ChannelList, 0, len(found))
		for _, channel := range found {
			channels = append(channels, &channel.Channel)
		}
		response = channels
	}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func searchAllChannels(c *Context, w http.ResponseWriter, r *http.Request) {
	var props *model.ChannelSearch
	err := json.NewDecoder(r.Body).Decode(&props)
	if err != nil || props == nil {
		c.SetInvalidParamWithErr("channel_search", err)
		return
	}

	fromSysConsole := true
	if val := r.URL.Query().Get("system_console"); val != "" {
		fromSysConsole, err = strconv.ParseBool(val)
		if err != nil {
			c.SetInvalidParam("system_console")
			return
		}
	}

	if scope, scoped := c.AppContext.Session().Scope(); scoped {
		searchAllChannelsInSessionScope(c, w, props, scope, fromSysConsole)
		return
	}

	if !fromSysConsole {
		if len(props.TeamIds) == 1 && model.IsValidId(props.TeamIds[0]) {
			if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), props.TeamIds[0], model.PermissionViewTeam) {
				c.SetPermissionError(model.PermissionViewTeam)
				return
			}
			// Team-scoped search
			var channels model.ChannelList
			var appErr *model.AppError
			if props.Private || props.ExcludeGroupConstrained {
				channels, appErr = c.App.AutocompleteChannelsForTeamFiltered(c.AppContext, props.TeamIds[0], c.AppContext.Session().UserId, props.Term, props.Private, props.ExcludeGroupConstrained)
			} else {
				channels, appErr = c.App.AutocompleteChannelsForTeam(c.AppContext, props.TeamIds[0], c.AppContext.Session().UserId, props.Term)
			}
			if appErr != nil {
				c.Err = appErr
				return
			}
			if err := json.NewEncoder(w).Encode(channels); err != nil {
				c.Logger.Warn("Error while writing response", mlog.Err(err))
			}
			return
		}

		// No team filter — show user-level channels from all teams
		channels, err := c.App.AutocompleteChannels(c.AppContext, c.AppContext.Session().UserId, props.Term)
		if err != nil {
			c.Err = err
			return
		}
		if err := json.NewEncoder(w).Encode(channels); err != nil {
			c.Logger.Warn("Error while writing response", mlog.Err(err))
		}
		return
	}

	// Only system managers may use the ExcludePolicyConstrained field
	if props.ExcludePolicyConstrained && !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleReadComplianceDataRetentionPolicy) {
		c.SetPermissionError(model.PermissionSysconsoleReadComplianceDataRetentionPolicy)
		return
	}

	if !c.App.SessionHasPermissionToAny(*c.AppContext.Session(),
		[]*model.Permission{
			model.PermissionSysconsoleWriteUserManagementGroups,
			model.PermissionSysconsoleReadUserManagementChannels,
			model.PermissionSysconsoleReadComplianceDataRetentionPolicy,
		}) {
		c.SetPermissionError(model.PermissionSysconsoleReadUserManagementChannels)
		return
	}

	includeDeleted, _ := strconv.ParseBool(r.URL.Query().Get("include_deleted"))
	includeDeleted = includeDeleted || props.IncludeDeleted
	opts := model.ChannelSearchOpts{
		NotAssociatedToGroup:               props.NotAssociatedToGroup,
		ExcludeDefaultChannels:             props.ExcludeDefaultChannels,
		TeamIds:                            props.TeamIds,
		GroupConstrained:                   props.GroupConstrained,
		ExcludeGroupConstrained:            props.ExcludeGroupConstrained,
		ExcludePolicyConstrained:           props.ExcludePolicyConstrained,
		IncludeSearchById:                  props.IncludeSearchById,
		ExcludeRemote:                      props.ExcludeRemote,
		Public:                             props.Public,
		Private:                            props.Private,
		IncludeDeleted:                     includeDeleted,
		Deleted:                            props.Deleted,
		Page:                               props.Page,
		PerPage:                            props.PerPage,
		AccessControlPolicyEnforced:        props.AccessControlPolicyEnforced,
		ExcludeAccessControlPolicyEnforced: props.ExcludeAccessControlPolicyEnforced,
		ParentAccessControlPolicyId:        props.ParentAccessControlPolicyId,
	}
	if c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleReadComplianceDataRetentionPolicy) {
		opts.IncludePolicyID = true
	}

	channels, totalCount, appErr := c.App.SearchAllChannels(c.AppContext, props.Term, opts)
	if appErr != nil {
		c.Err = appErr
		return
	}

	channels = sanitizeAllChannelsResponse(c, channels)

	// Don't fill in channels props, since unused by client and potentially expensive.
	if props.Page != nil && props.PerPage != nil {
		data := model.ChannelsWithCount{Channels: channels, TotalCount: totalCount}

		if err := json.NewEncoder(w).Encode(data); err != nil {
			c.Logger.Warn("Error while writing response", mlog.Err(err))
		}
		return
	}

	if err := json.NewEncoder(w).Encode(channels); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func deleteChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	channel, err := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventDeleteChannel, model.AuditStatusFail)
	model.AddEventParameterToAuditRec(auditRec, "id", c.Params.ChannelId)
	auditRec.AddEventPriorState(channel)
	defer c.LogAuditRec(auditRec)

	if channel.Type == model.ChannelTypeDirect || channel.Type == model.ChannelTypeGroup {
		if !c.Params.Permanent {
			c.Err = model.NewAppError("deleteChannel", "api.channel.delete_channel.type.invalid", nil, "", http.StatusBadRequest)
			return
		}

		if channel.Type == model.ChannelTypeDirect {
			if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionDeleteDirectChannel) {
				c.SetPermissionError(model.PermissionDeleteDirectChannel)
				return
			}
		} else {
			if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionDeleteGroupChannel) {
				c.SetPermissionError(model.PermissionDeleteGroupChannel)
				return
			}
		}
	}

	if channel.Type == model.ChannelTypeOpen {
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, model.PermissionDeletePublicChannel); !ok {
			c.SetPermissionError(model.PermissionDeletePublicChannel)
			return
		}
	}

	if channel.Type == model.ChannelTypePrivate {
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, model.PermissionDeletePrivateChannel); !ok {
			c.SetPermissionError(model.PermissionDeletePrivateChannel)
			return
		}
	}

	if c.Params.Permanent {
		if *c.App.Config().ServiceSettings.EnableAPIChannelDeletion {
			err = c.App.PermanentDeleteChannel(c.AppContext, channel)
		} else {
			user, usrErr := c.App.GetUser(c.AppContext, c.AppContext.Session().UserId)
			if usrErr == nil && user != nil && user.IsSystemAdmin() {
				// More verbose error message for system admins
				err = model.NewAppError("deleteChannel", "api.user.delete_channel.not_enabled.for_admin.app_error", nil, "channelId="+c.Params.ChannelId, http.StatusUnauthorized)
			} else {
				err = model.NewAppError("deleteChannel", "api.user.delete_channel.not_enabled.app_error", nil, "channelId="+c.Params.ChannelId, http.StatusUnauthorized)
			}
		}
	} else {
		err = c.App.DeleteChannel(c.AppContext, channel, c.AppContext.Session().UserId)
	}
	if err != nil {
		c.Err = err
		return
	}

	auditRec.Success()
	c.LogAudit("name=" + channel.Name)

	ReturnStatusOK(w)
}

func getChannelByName(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId().RequireChannelName()
	if c.Err != nil {
		return
	}

	includeDeleted, _ := strconv.ParseBool(r.URL.Query().Get("include_deleted"))
	channel, appErr := c.App.GetChannelByName(c.AppContext, c.Params.ChannelName, c.Params.TeamId, includeDeleted)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if channel.Type == model.ChannelTypeOpen {
		if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), channel.TeamId, model.PermissionReadPublicChannel) {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, model.PermissionReadChannel); !ok {
				c.SetPermissionError(model.PermissionReadPublicChannel)
				return
			}
		}
	} else {
		// allows team admins to access private channel
		if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), channel.TeamId, model.PermissionManageTeam) {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, model.PermissionReadChannel); !ok {
				if served := serveDiscoverableNonMember(c, w, channel); served {
					return
				}
				c.Err = model.NewAppError("getChannelByName", "app.channel.get_by_name.missing.app_error", nil, "teamId="+channel.TeamId+", "+"name="+channel.Name+"", http.StatusNotFound)
				return
			}
		}
	}

	// After the membership checks: a policy denial is a distinct 403, so running it
	// first would tell a non-member that the private channel behind the 404 exists.
	if !requireChannelReadAccess(c, channel) {
		return
	}

	appErr = c.App.FillInChannelProps(c.AppContext, channel)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if err := json.NewEncoder(w).Encode(channel); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelByNameForTeamName(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamName().RequireChannelName()
	if c.Err != nil {
		return
	}

	includeDeleted, _ := strconv.ParseBool(r.URL.Query().Get("include_deleted"))
	channel, appErr := c.App.GetChannelByNameForTeamName(c.AppContext, c.Params.ChannelName, c.Params.TeamName, includeDeleted)
	if appErr != nil {
		c.Err = appErr
		return
	}

	channelOk, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, model.PermissionReadChannel)
	if channel.Type == model.ChannelTypeOpen {
		teamOk := c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), channel.TeamId, model.PermissionReadPublicChannel)
		if !teamOk && !channelOk {
			c.SetPermissionError(model.PermissionReadPublicChannel)
			return
		}
	} else if !channelOk {
		// allows team admins to access private channel
		if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), channel.TeamId, model.PermissionManageTeam) {
			if served := serveDiscoverableNonMember(c, w, channel); served {
				return
			}
			c.Err = model.NewAppError("getChannelByNameForTeamName", "app.channel.get_by_name.missing.app_error", nil, "teamId="+channel.TeamId+", "+"name="+channel.Name+"", http.StatusNotFound)
			return
		}
	}

	// After the membership checks, for the same reason as getChannelByName.
	if !requireChannelReadAccess(c, channel) {
		return
	}

	appErr = c.App.FillInChannelProps(c.AppContext, channel)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if err := json.NewEncoder(w).Encode(channel); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelMembers(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	members, err := c.App.GetChannelMembersPage(c.AppContext, c.Params.ChannelId, c.Params.Page, c.Params.PerPage)
	if err != nil {
		c.Err = err
		return
	}

	// Sanitize members for current user
	currentUserId := c.AppContext.Session().UserId
	for i := range members {
		members[i].SanitizeForCurrentUser(currentUserId)
	}

	if err := json.NewEncoder(w).Encode(members); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelMembersTimezones(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	membersTimezones, err := c.App.GetChannelMembersTimezones(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	if _, err := w.Write([]byte(model.ArrayToJSON(membersTimezones))); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelMembersByIds(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	userIds, err := model.SortedArrayFromJSON(r.Body)
	if err != nil {
		c.Err = model.NewAppError("getChannelMembersByIds", model.PayloadParseError, nil, "", http.StatusBadRequest).Wrap(err)
		return
	} else if len(userIds) == 0 {
		c.SetInvalidParam("user_ids")
		return
	}

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	members, appErr := c.App.GetChannelMembersByIds(c.AppContext, c.Params.ChannelId, userIds)
	if appErr != nil {
		c.Err = appErr
		return
	}

	// Sanitize members for current user
	currentUserId := c.AppContext.Session().UserId
	for i := range members {
		members[i].SanitizeForCurrentUser(currentUserId)
	}

	if err := json.NewEncoder(w).Encode(members); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelMember(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId().RequireUserId()
	if c.Err != nil {
		return
	}

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	c.AppContext = c.AppContext.With(app.RequestContextWithMaster)
	member, err := c.App.GetChannelMember(c.AppContext, c.Params.ChannelId, c.Params.UserId)
	if err != nil {
		c.Err = err
		return
	}

	// Sanitize member for current user
	member.SanitizeForCurrentUser(c.AppContext.Session().UserId)

	if err := json.NewEncoder(w).Encode(member); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelMembersForTeamForUser(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireUserId().RequireTeamId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionViewTeam) {
		c.SetPermissionError(model.PermissionViewTeam)
		return
	}

	if c.AppContext.Session().UserId != c.Params.UserId && !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}

	members, err := c.App.GetChannelMembersForUser(c.AppContext, c.Params.TeamId, c.Params.UserId)
	if err != nil {
		c.Err = err
		return
	}

	// Evaluated for the session, not the queried user, like getChannelsForUser: a
	// requester acting for someone else must not learn of a channel their own policy denies.
	members = c.App.FilterChannelMembersByReadAccess(c.AppContext, c.AppContext.Session().UserId, members)

	// Sanitize members for current user
	currentUserId := c.AppContext.Session().UserId
	for i := range members {
		members[i].SanitizeForCurrentUser(currentUserId)
	}

	if err := json.NewEncoder(w).Encode(members); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func viewChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireUserId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionToUser(c.AppContext, *c.AppContext.Session(), c.Params.UserId) {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return
	}

	var view model.ChannelView
	if jsonErr := json.NewDecoder(r.Body).Decode(&view); jsonErr != nil {
		c.SetInvalidParamWithErr("channel_view", jsonErr)
		return
	}

	// Validate view struct
	// Check IDs are valid or blank. Blank IDs are used to denote focus loss or initial channel view.
	if view.ChannelId != "" && !model.IsValidId(view.ChannelId) {
		c.SetInvalidParam("channel_view.channel_id")
		return
	}
	if view.PrevChannelId != "" && !model.IsValidId(view.PrevChannelId) {
		c.SetInvalidParam("channel_view.prev_channel_id")
		return
	}

	// The client's detection point for losing access mid-session, so the channel being
	// opened reports its denial, before ViewChannel can move the read marker. The
	// previous channel is only being left behind, so dropping it is enough.
	if view.ChannelId != "" && !c.App.EnforceChannelReadAccessByID(c.AppContext, c.Params.UserId, view.ChannelId) {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}
	if view.PrevChannelId != "" && !c.App.HasChannelReadAccessByID(c.AppContext, c.Params.UserId, view.PrevChannelId) {
		view.PrevChannelId = ""
	}

	times, err := c.App.ViewChannel(c.AppContext, &view, c.Params.UserId, c.AppContext.Session().Id, view.CollapsedThreadsSupported)
	if err != nil {
		c.Err = err
		return
	}

	c.App.Srv().Platform().UpdateLastActivityAtIfNeeded(*c.AppContext.Session())
	c.ExtendSessionExpiryIfNeeded(w, r)

	// Returning {"status": "OK", ...} for backwards compatibility
	resp := &model.ChannelViewResponse{
		Status:            "OK",
		LastViewedAtTimes: times,
	}

	if err := json.NewEncoder(w).Encode(resp); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func readMultipleChannels(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireUserId()

	channelIds, err := model.SortedArrayFromJSON(r.Body)
	if err != nil {
		c.Err = model.NewAppError("readMultipleChannels", model.PayloadParseError, nil, "", http.StatusBadRequest).Wrap(err)
		return
	} else if len(channelIds) == 0 {
		c.SetInvalidParam("channel_ids")
		return
	}

	if !c.App.SessionHasPermissionToUser(c.AppContext, *c.AppContext.Session(), c.Params.UserId) {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return
	}

	// Per channel rather than failing the batch: the channels the user can still see
	// should be marked read regardless.
	channelIds = c.App.FilterChannelIDsByReadAccess(c.AppContext, c.Params.UserId, channelIds)

	times, appErr := c.App.MarkChannelsAsViewed(c.AppContext, channelIds, c.Params.UserId, c.AppContext.Session().Id, true, c.App.IsCRTEnabledForUser(c.AppContext, c.Params.UserId))
	if appErr != nil {
		c.Err = appErr
		return
	}

	resp := &model.ChannelViewResponse{
		Status:            "OK",
		LastViewedAtTimes: times,
	}

	if err := json.NewEncoder(w).Encode(resp); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func readAllInTeam(c *Context, w http.ResponseWriter, r *http.Request) {
	if !c.App.Config().FeatureFlags.EnableShiftEscapeToMarkAllRead {
		c.Err = model.NewAppError("readAllInTeam", "api.mark_all_as_read.disabled.app_error", nil, "", http.StatusNotImplemented)
		return
	}

	c.RequireUserId().RequireTeamId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventMarkTeamRead, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "user_id", c.Params.UserId)
	model.AddEventParameterToAuditRec(auditRec, "team_id", c.Params.TeamId)

	if !c.App.SessionHasPermissionToUser(c.AppContext, *c.AppContext.Session(), c.Params.UserId) {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return
	}
	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionViewTeam) {
		c.SetPermissionError(model.PermissionViewTeam)
		return
	}

	times, err := c.App.MarkTeamChannelsAndThreadsViewed(c.AppContext, c.Params.TeamId, c.Params.UserId, c.AppContext.Session().Id, c.App.IsCRTEnabledForUser(c.AppContext, c.Params.UserId))
	if err != nil {
		c.Err = err
		return
	}

	auditRec.Success()

	resp := &model.ChannelViewResponse{
		Status:            "OK",
		LastViewedAtTimes: times,
	}

	if err := json.NewEncoder(w).Encode(resp); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func updateChannelMemberRoles(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId().RequireUserId()
	if c.Err != nil {
		return
	}

	if rejectSpaceChannelByID(c, c.Params.ChannelId) {
		return
	}

	props := model.MapFromJSON(r.Body)

	newRoles := props["roles"]
	if !model.IsValidChannelMemberRoles(newRoles) {
		c.SetInvalidParam("roles")
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateChannelMemberRoles, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "props", props)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManageChannelRoles); !ok {
		c.SetPermissionError(model.PermissionManageChannelRoles)
		return
	}

	if _, err := c.App.UpdateChannelMemberRolesAndNotifyNewAdmin(c.AppContext, c.Params.ChannelId, c.Params.UserId, newRoles); err != nil {
		c.SetError(err)
		return
	}

	auditRec.Success()

	ReturnStatusOK(w)
}

func updateChannelMemberSchemeRoles(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId().RequireUserId()
	if c.Err != nil {
		return
	}

	if rejectSpaceChannelByID(c, c.Params.ChannelId) {
		return
	}

	var schemeRoles model.SchemeRoles
	if jsonErr := json.NewDecoder(r.Body).Decode(&schemeRoles); jsonErr != nil {
		c.SetInvalidParamWithErr("scheme_roles", jsonErr)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateChannelMemberSchemeRoles, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)
	model.AddEventParameterAuditableToAuditRec(auditRec, "roles", &schemeRoles)

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManageChannelRoles); !ok {
		c.SetPermissionError(model.PermissionManageChannelRoles)
		return
	}

	if _, err := c.App.UpdateChannelMemberSchemeRolesAndNotifyNewAdmin(c.AppContext, c.Params.ChannelId, c.Params.UserId, schemeRoles.SchemeGuest, schemeRoles.SchemeUser, schemeRoles.SchemeAdmin); err != nil {
		c.SetError(err)
		return
	}

	auditRec.Success()

	ReturnStatusOK(w)
}

func updateChannelMemberNotifyProps(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId().RequireUserId()
	if c.Err != nil {
		return
	}

	if rejectSpaceChannelByID(c, c.Params.ChannelId) {
		return
	}

	props := model.MapFromJSON(r.Body)
	if props == nil {
		c.SetInvalidParam("notify_props")
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateChannelMemberNotifyProps, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)
	model.AddEventParameterToAuditRec(auditRec, "props", props)

	if !c.App.SessionHasPermissionToUser(c.AppContext, *c.AppContext.Session(), c.Params.UserId) {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return
	}

	_, err := c.App.UpdateChannelMemberNotifyProps(c.AppContext, props, c.Params.ChannelId, c.Params.UserId)
	if err != nil {
		c.Err = err
		return
	}

	auditRec.Success()

	ReturnStatusOK(w)
}

type UpdateChannelMemberAutotranslationProps struct {
	AutoTranslationDisabled bool `json:"autotranslation_disabled"`
}

func updateChannelMemberAutotranslation(c *Context, w http.ResponseWriter, r *http.Request) {
	if c.App.AutoTranslation() == nil || !c.App.AutoTranslation().IsFeatureAvailable() {
		c.Err = model.NewAppError("updateChannelMemberAutotranslation", "api.channel.update_channel_member_autotranslation.feature_not_available.app_error", nil, "", http.StatusForbidden)
		return
	}

	c.RequireUserId().RequireChannelId()
	if c.Err != nil {
		return
	}

	if rejectSpaceChannelByID(c, c.Params.ChannelId) {
		return
	}

	props := UpdateChannelMemberAutotranslationProps{}
	if err := json.NewDecoder(r.Body).Decode(&props); err != nil {
		c.SetInvalidParamWithErr("autotranslation_disabled", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateChannelMemberAutotranslation, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)
	model.AddEventParameterToAuditRec(auditRec, "autotranslation_disabled", props.AutoTranslationDisabled)
	model.AddEventParameterToAuditRec(auditRec, "user_id", c.Params.UserId)

	if !c.App.SessionHasPermissionToUser(c.AppContext, *c.AppContext.Session(), c.Params.UserId) {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return
	}

	_, err := c.App.GetChannelMember(c.AppContext, c.Params.ChannelId, c.Params.UserId)
	if err != nil {
		c.Err = err
		return
	}

	channelEnabled, err := c.App.AutoTranslation().IsChannelEnabled(c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	if !channelEnabled {
		c.Err = model.NewAppError("updateChannelMemberAutotranslation", "api.channel.update_channel_member_autotranslation.channel_not_enabled.app_error", nil, "", http.StatusBadRequest)
		return
	}

	_, appErr := c.App.UpdateChannelMemberAutotranslation(c.AppContext, c.Params.ChannelId, c.Params.UserId, props.AutoTranslationDisabled)
	if appErr != nil {
		c.Err = appErr
		return
	}

	auditRec.Success()

	ReturnStatusOK(w)
}

func addChannelMember(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	// A read error is ignored on purpose: the truncated body then fails below as a missing user_id or user_ids.
	body, _ := io.ReadAll(r.Body)
	if err := utils.CheckJSONValues(body); err != nil {
		c.SetInvalidParamWithErr("user_id or user_ids", err)
		return
	}
	props := model.StringInterfaceFromJSON(bytes.NewReader(body))

	var userIds []string
	interfaceIds, ok := props["user_ids"].([]any)
	if ok {
		if len(interfaceIds) > maxListSize {
			c.SetInvalidParam("user_ids")
			return
		}
		for _, userId := range interfaceIds {
			uid, isString := userId.(string)

			if !isString || !model.IsValidId(uid) {
				c.SetInvalidParam("user_id in user_ids")
				return
			}

			userIds = append(userIds, uid)
		}
	} else {
		userId, ok2 := props["user_id"].(string)
		if !ok2 || !model.IsValidId(userId) {
			c.SetInvalidParam("user_id or user_ids")
			return
		}
		userIds = append(userIds, userId)
	}

	postRootId, ok := props["post_root_id"].(string)
	if ok && postRootId != "" {
		if !model.IsValidId(postRootId) {
			c.SetInvalidParam("post_root_id")
			return
		}

		rootPost, err := c.App.GetSinglePost(c.AppContext, postRootId, false)
		if err != nil {
			c.Err = err
			return
		}
		if rootPost.ChannelId != c.Params.ChannelId {
			c.SetInvalidParam("post_root_id")
			return
		}
	} else if !ok {
		postRootId = ""
	}

	channel, err := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	// Security check: if the user is a guest, they must have access to the channel
	// to view its members
	if c.AppContext.Session().IsGuest() {
		if hasPermission, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !hasPermission {
			c.SetPermissionError(model.PermissionReadChannel)
			return
		}
		for _, userId := range userIds {
			allowed, appErr := c.App.UserCanSeeOtherUser(c.AppContext, c.AppContext.Session().UserId, userId)
			if appErr != nil {
				c.Err = appErr
				return
			}
			if !allowed {
				c.SetPermissionError(model.PermissionInviteUser)
				return
			}
		}
	}

	if channel.Type == model.ChannelTypeDirect || channel.Type == model.ChannelTypeGroup {
		c.Err = model.NewAppError("addUserToChannel", "api.channel.add_user_to_channel.type.app_error", nil, "", http.StatusBadRequest)
		return
	}

	// Read rather than management, and gated here rather than at the manage-members choke
	// point below, because the public-channel self-add path is authorised on a team
	// permission and never reaches that point. Joining is a read-tier action: a
	// management rule that excludes non-members would otherwise make a channel you can
	// plainly see unjoinable. So only a request that adds the caller is gated on read.
	// Adding *other* users gets the management gate alone, from the manage_*_channel_members
	// checks below, like /invite, team invites and member removal. Matches
	// requestJoinChannel.
	if slices.Contains(userIds, c.AppContext.Session().UserId) && !requireChannelReadAccess(c, channel) {
		return
	}

	canAddSelf := false
	canAddOthers := false
	if channel.Type == model.ChannelTypeOpen {
		if c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), channel.TeamId, model.PermissionJoinPublicChannels) {
			canAddSelf = true
		}
		if hasPermission, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, model.PermissionManagePublicChannelMembers); hasPermission {
			canAddOthers = true
		}
	}

	if channel.Type == model.ChannelTypePrivate {
		if hasPermission, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, model.PermissionManagePrivateChannelMembers); !hasPermission {
			// Allow the user to self-add to a discoverable private channel only
			// through the request flow — the discoverable toggle does not
			// implicitly grant PermissionManagePrivateChannelMembers, and the
			// existing addChannelMember API would otherwise let any caller
			// bypass the queue by issuing a direct POST.
			c.SetPermissionError(model.PermissionManagePrivateChannelMembers)
			return
		}

		// Discoverable + no policy: the request flow is the only path. Even
		// admins use it to ensure the audit trail. We exempt the case where
		// the requester is adding someone other than themselves so admin
		// invites still work.
		for _, userId := range userIds {
			if c.App.IsDiscoverableSelfAddBlocked(c.AppContext, channel, c.AppContext.Session().UserId, userId) {
				c.Err = model.NewAppError("addChannelMember", "api.channel.discoverable_join_request.discoverable_requires_approval.app_error", nil, "channel_id="+channel.Id, http.StatusForbidden)
				return
			}
		}
	}

	if channel.IsGroupConstrained() {
		nonMembers, err := c.App.FilterNonGroupChannelMembers(c.AppContext, userIds, channel)
		if err != nil {
			if v, ok2 := err.(*model.AppError); ok2 {
				c.Err = v
			} else {
				c.Err = model.NewAppError("addChannelMember", "api.channel.add_members.error", nil, "", http.StatusBadRequest).Wrap(err)
			}
			return
		}
		if len(nonMembers) > 0 {
			c.Err = model.NewAppError("addChannelMember", "api.channel.add_members.user_denied", map[string]any{"UserIDs": nonMembers}, "", http.StatusBadRequest)
			return
		}
	}

	var lastError *model.AppError
	var newChannelMembers []model.ChannelMember
	for _, userId := range userIds {
		if !model.IsValidId(userId) {
			c.Logger.Warn("Error adding channel member, invalid UserId", mlog.String("user_id", userId), mlog.String("channel_id", channel.Id))
			c.SetInvalidParam("user_id")
			lastError = c.Err
			continue
		}

		auditRec := c.MakeAuditRecord(model.AuditEventAddChannelMember, model.AuditStatusFail)
		defer c.LogAuditRec(auditRec)
		model.AddEventParameterToAuditRec(auditRec, "user_id", userId)
		model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)
		model.AddEventParameterToAuditRec(auditRec, "post_root_id", postRootId)

		member := &model.ChannelMember{
			ChannelId: c.Params.ChannelId,
			UserId:    userId,
		}

		existingMember, err := c.App.GetChannelMember(c.AppContext, member.ChannelId, member.UserId)
		if err != nil {
			if err.Id != app.MissingChannelMemberError {
				c.Logger.Warn("Error adding channel member, error getting channel member", mlog.String("user_id", userId), mlog.String("channel_id", channel.Id), mlog.Err(err))
				lastError = err
				continue
			}
		}

		if channel.Type == model.ChannelTypeOpen {
			isSelfAdd := member.UserId == c.AppContext.Session().UserId
			if isSelfAdd && existingMember != nil {
				// users should be able to add themselves if they're already a member, even if they don't have permissions
				newChannelMembers = append(newChannelMembers, *existingMember)
				continue
			} else if isSelfAdd && !canAddSelf {
				c.Logger.Warn("Error adding channel member, Invalid Permission to add self", mlog.String("user_id", userId), mlog.String("channel_id", channel.Id))
				c.SetPermissionError(model.PermissionJoinPublicChannels)
				lastError = c.Err
				continue
			} else if !isSelfAdd && !canAddOthers {
				c.Logger.Warn("Error adding channel member, Invalid Permission to add others", mlog.String("user_id", userId), mlog.String("channel_id", channel.Id))
				c.SetPermissionError(model.PermissionManagePublicChannelMembers)
				lastError = c.Err
				continue
			}
		}

		if existingMember != nil {
			// user is already a member, go to next
			c.Logger.Warn("User is already a channel member, skipping", mlog.String("user_id", userId), mlog.String("channel_id", channel.Id))
			newChannelMembers = append(newChannelMembers, *existingMember)
			continue
		}

		cm, err := c.App.AddChannelMember(c.AppContext, member.UserId, channel, app.ChannelMemberOpts{
			UserRequestorID: c.AppContext.Session().UserId,
			PostRootID:      postRootId,
		})
		if err != nil {
			c.Logger.Warn("Error adding channel member", mlog.String("user_id", userId), mlog.String("channel_id", channel.Id), mlog.Err(err))
			lastError = err
			continue
		}
		newChannelMembers = append(newChannelMembers, *cm)

		if postRootId != "" {
			err := c.App.UpdateThreadFollowForUserFromChannelAdd(c.AppContext, cm.UserId, channel.TeamId, postRootId)
			if err != nil {
				c.Logger.Warn("Error adding channel member, error updating thread", mlog.String("user_id", userId), mlog.String("channel_id", channel.Id), mlog.Err(err))
				lastError = err
				continue
			}
		}

		auditRec.Success()
		auditRec.AddEventResultState(cm)
		auditRec.AddEventObjectType("channel_member")
		auditRec.AddMeta("add_user_id", cm.UserId)
		c.LogAudit("name=" + channel.Name + " user_id=" + cm.UserId)
	}

	if lastError != nil && len(newChannelMembers) == 0 {
		c.Err = lastError
		return
	}

	// Sanitize the returned members
	currentUserId := c.AppContext.Session().UserId
	for i := range newChannelMembers {
		newChannelMembers[i].SanitizeForCurrentUser(currentUserId)
	}

	w.WriteHeader(http.StatusCreated)
	userId, ok := props["user_id"]
	if ok && len(newChannelMembers) == 1 && newChannelMembers[0].UserId == userId {
		if err := json.NewEncoder(w).Encode(newChannelMembers[0]); err != nil {
			c.Logger.Warn("Error while writing response", mlog.Err(err))
		}
	} else {
		if err := json.NewEncoder(w).Encode(newChannelMembers); err != nil {
			c.Logger.Warn("Error while writing response", mlog.Err(err))
		}
	}
}

const (
	setChannelMembersDefaultBatchSize    = 100
	setChannelMembersMinBatchSize        = 1
	setChannelMembersMaxBatchSize        = 1000
	setChannelMembersDefaultBatchDelayMs = 500
	setChannelMembersMinBatchDelayMs     = 0
	setChannelMembersMaxBatchDelayMs     = 10000
	setChannelMembersMaxBodySize         = 12 * 1024 * 1024 // 12 MB
)

func setChannelMembers(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	// Require system admin
	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}

	// Parse query params
	batchSize := setChannelMembersDefaultBatchSize
	if v := r.URL.Query().Get("batch_size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < setChannelMembersMinBatchSize || n > setChannelMembersMaxBatchSize {
			c.SetInvalidURLParam("batch_size")
			return
		}
		batchSize = n
	}

	batchDelayMs := setChannelMembersDefaultBatchDelayMs
	if v := r.URL.Query().Get("batch_delay_ms"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < setChannelMembersMinBatchDelayMs || n > setChannelMembersMaxBatchDelayMs {
			c.SetInvalidURLParam("batch_delay_ms")
			return
		}
		batchDelayMs = n
	}

	// Cap request body size
	r.Body = http.MaxBytesReader(w, r.Body, setChannelMembersMaxBodySize)

	// Decode request body
	var req model.SetChannelMembersRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}
	if req.Members == nil {
		c.SetInvalidParam("members")
		return
	}

	// Validate and deduplicate member IDs. The desired membership is the
	// union of Members and ChannelAdmins (admins are implicitly members).
	seen := make(map[string]struct{}, len(req.Members))
	deduped := make([]string, 0, len(req.Members))
	for _, id := range req.Members {
		if !model.IsValidId(id) {
			c.SetInvalidParam("members")
			return
		}
		if _, exists := seen[id]; !exists {
			seen[id] = struct{}{}
			deduped = append(deduped, id)
		}
	}

	// Build admin set and merge admin IDs into the desired membership list.
	var adminSet map[string]struct{}
	if req.ChannelAdmins != nil {
		adminSet = make(map[string]struct{}, len(*req.ChannelAdmins))
		for _, id := range *req.ChannelAdmins {
			if !model.IsValidId(id) {
				c.SetInvalidParam("channel_admins")
				return
			}
			adminSet[id] = struct{}{}
			if _, exists := seen[id]; !exists {
				seen[id] = struct{}{}
				deduped = append(deduped, id)
			}
		}
	}
	desiredUserIDs := deduped

	channel, appErr := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if appErr != nil {
		c.Err = appErr
		return
	}

	// Reject DM/GM channels
	if channel.Type == model.ChannelTypeDirect || channel.Type == model.ChannelTypeGroup {
		c.Err = model.NewAppError("setChannelMembers", "api.channel.set_members.type.app_error", nil, "", http.StatusBadRequest)
		return
	}

	// Reject group-constrained channels
	if channel.IsGroupConstrained() {
		c.Err = model.NewAppError("setChannelMembers", "api.channel.set_members.group_constrained.app_error", nil, "", http.StatusBadRequest)
		return
	}

	// Reject channels whose policy controls membership (ABAC). Channels
	// carrying only a permission policy (e.g. file upload restriction) keep
	// the bulk-edit endpoint usable — those policies do not gate joins.
	// App.GetChannel hydrates PolicyActions so this check is reliable.
	if channel.HasMembershipPolicyAction() {
		c.Err = model.NewAppError("setChannelMembers", "api.channel.set_members.policy_enforced.app_error", nil, "", http.StatusBadRequest)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventSetChannelMembers, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)
	model.AddEventParameterToAuditRec(auditRec, "desired_user_count", len(desiredUserIDs))
	model.AddEventParameterToAuditRec(auditRec, "channel_admin_count", len(adminSet))
	model.AddEventParameterToAuditRec(auditRec, "batch_size", batchSize)
	model.AddEventParameterToAuditRec(auditRec, "batch_delay_ms", batchDelayMs)

	enc := json.NewEncoder(w)
	flusher, _ := w.(http.Flusher)
	streamingStarted := false
	var totalAdded, totalRemoved, totalErrors int

	appErr = c.App.SetChannelMembers(c.AppContext, channel, desiredUserIDs, adminSet, c.AppContext.Session().UserId, batchSize, batchDelayMs, func(result *model.SetChannelMembersResponse) {
		if !streamingStarted {
			w.Header().Set("Content-Type", "application/x-ndjson")
			streamingStarted = true
		}
		if result.Added == nil {
			result.Added = []string{}
		}
		if result.Removed == nil {
			result.Removed = []string{}
		}
		if result.Errors == nil {
			result.Errors = []model.SetChannelMembersError{}
		}
		totalAdded += len(result.Added)
		totalRemoved += len(result.Removed)
		totalErrors += len(result.Errors)
		if err := enc.Encode(result); err != nil {
			c.Logger.Warn("Error while writing response", mlog.Err(err))
		}
		if flusher != nil {
			flusher.Flush()
		}
	})

	model.AddEventParameterToAuditRec(auditRec, "total_added", totalAdded)
	model.AddEventParameterToAuditRec(auditRec, "total_removed", totalRemoved)
	model.AddEventParameterToAuditRec(auditRec, "total_errors", totalErrors)

	if appErr != nil {
		if streamingStarted {
			// Response is already committed (NDJSON lines written), so we cannot
			// set c.Err — the framework would try to write a JSON error into the
			// NDJSON stream. Emit a final error line so the client can detect
			// the incomplete operation.
			errLine := map[string]string{"error": appErr.Error()}
			if err := enc.Encode(errLine); err != nil {
				c.Logger.Warn("Error writing terminal error to NDJSON stream", mlog.Err(err))
			}
			if flusher != nil {
				flusher.Flush()
			}
			c.Logger.Warn("SetChannelMembers terminated with error", mlog.Err(appErr))
		} else {
			c.Err = appErr
		}
		return
	}

	auditRec.Success()
}

func removeChannelMember(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId().RequireUserId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventRemoveChannelMember, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)
	model.AddEventParameterToAuditRec(auditRec, "user_id", c.Params.UserId)

	channel, err := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	user, err := c.App.GetUser(c.AppContext, c.Params.UserId)
	if err != nil {
		c.Err = err
		return
	}

	if !(channel.Type == model.ChannelTypeOpen || channel.Type == model.ChannelTypePrivate) {
		c.Err = model.NewAppError("removeChannelMember", "api.channel.remove_channel_member.type.app_error", nil, "", http.StatusBadRequest)
		return
	}

	if channel.IsGroupConstrained() && (c.Params.UserId != c.AppContext.Session().UserId) && !user.IsBot {
		c.Err = model.NewAppError("removeChannelMember", "api.channel.remove_member.group_constrained.app_error", nil, "", http.StatusBadRequest)
		return
	}

	if c.Params.UserId != c.AppContext.Session().UserId {
		if channel.Type == model.ChannelTypeOpen {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, model.PermissionManagePublicChannelMembers); !ok {
				c.SetPermissionError(model.PermissionManagePublicChannelMembers)
				return
			}
		}

		if channel.Type == model.ChannelTypePrivate {
			if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, model.PermissionManagePrivateChannelMembers); !ok {
				c.SetPermissionError(model.PermissionManagePrivateChannelMembers)
				return
			}
		}
	}

	if err = c.App.RemoveUserFromChannel(c.AppContext, c.Params.UserId, c.AppContext.Session().UserId, channel); err != nil {
		c.Err = err
		return
	}

	auditRec.Success()
	c.LogAudit("name=" + channel.Name + " user_id=" + c.Params.UserId)

	ReturnStatusOK(w)
}

func updateChannelScheme(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateChannelScheme, model.AuditStatusFail)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)
	defer c.LogAuditRec(auditRec)

	var p model.SchemeIDPatch
	if jsonErr := json.NewDecoder(r.Body).Decode(&p); jsonErr != nil || p.SchemeID == nil || !model.IsValidId(*p.SchemeID) {
		c.SetInvalidParamWithErr("scheme_id", jsonErr)
		return
	}
	schemeID := p.SchemeID

	model.AddEventParameterToAuditRec(auditRec, "scheme_id", *schemeID)

	if c.App.Channels().License() == nil {
		c.Err = model.NewAppError("Api4.UpdateChannelScheme", "api.channel.update_channel_scheme.license.error", nil, "", http.StatusForbidden)
		return
	}

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}

	scheme, err := c.App.GetScheme(*schemeID)
	if err != nil {
		c.Err = err
		return
	}

	if scheme.Scope != model.SchemeScopeChannel {
		c.Err = model.NewAppError("Api4.UpdateChannelScheme", "api.channel.update_channel_scheme.scheme_scope.error", nil, "", http.StatusBadRequest)
		return
	}

	channel, err := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	auditRec.AddEventPriorState(channel)

	channel.SchemeId = &scheme.Id

	updatedChannel, err := c.App.UpdateChannelScheme(c.AppContext, channel)
	if err != nil {
		c.Err = err
		return
	}

	auditRec.AddEventResultState(updatedChannel)
	auditRec.AddEventObjectType("channel")

	auditRec.Success()

	ReturnStatusOK(w)
}

func channelMembersMinusGroupMembers(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if rejectSpaceChannelByID(c, c.Params.ChannelId) {
		return
	}

	groupIDsParam := groupIDsQueryParamRegex.ReplaceAllString(c.Params.GroupIDs, "")

	if len(groupIDsParam) < 26 {
		c.SetInvalidParam("group_ids")
		return
	}

	groupIDs := []string{}
	for gid := range strings.SplitSeq(c.Params.GroupIDs, ",") {
		if !model.IsValidId(gid) {
			c.SetInvalidParam("group_ids")
			return
		}
		groupIDs = append(groupIDs, gid)
	}

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleReadUserManagementChannels) {
		c.SetPermissionError(model.PermissionSysconsoleReadUserManagementChannels)
		return
	}

	// No channel_read_access gate: this is group-sync administration behind a sysconsole
	// permission, matching teamMembersMinusGroupMembers. Gating it would let a
	// mis-scoped policy hide the membership an admin needs in order to repair it.
	users, totalCount, appErr := c.App.ChannelMembersMinusGroupMembers(
		c.Params.ChannelId,
		groupIDs,
		c.Params.Page,
		c.Params.PerPage,
	)
	if appErr != nil {
		c.Err = appErr
		return
	}

	b, err := json.Marshal(&model.UsersWithGroupsAndCount{
		Users: users,
		Count: totalCount,
	})
	if err != nil {
		c.Err = model.NewAppError("Api4.channelMembersMinusGroupMembers", "api.marshal_error", nil, "", http.StatusInternalServerError).Wrap(err)
		return
	}

	if _, err := w.Write(b); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func channelMemberCountsByGroup(c *Context, w http.ResponseWriter, r *http.Request) {
	if c.App.Channels().License() == nil {
		c.Err = model.NewAppError("Api4.channelMemberCountsByGroup", "api.channel.channel_member_counts_by_group.license.error", nil, "", http.StatusForbidden)
		return
	}

	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	includeTimezones := r.URL.Query().Get("include_timezones") == "true"

	channelMemberCounts, appErr := c.App.GetMemberCountsByGroup(c.AppContext.With(app.RequestContextWithMaster), c.Params.ChannelId, includeTimezones)
	if appErr != nil {
		c.Err = appErr
		return
	}

	b, err := json.Marshal(channelMemberCounts)
	if err != nil {
		c.Err = model.NewAppError("Api4.channelMemberCountsByGroup", "api.marshal_error", nil, "", http.StatusInternalServerError).Wrap(err)
		return
	}

	if _, err := w.Write(b); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getChannelModerations(c *Context, w http.ResponseWriter, r *http.Request) {
	if c.App.Channels().License() == nil {
		c.Err = model.NewAppError("Api4.GetChannelModerations", "api.channel.get_channel_moderations.license.error", nil, "", http.StatusForbidden)
		return
	}

	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleReadUserManagementChannels) {
		c.SetPermissionError(model.PermissionSysconsoleReadUserManagementChannels)
		return
	}

	channel, appErr := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if appErr != nil {
		c.Err = appErr
		return
	}

	channelModerations, appErr := c.App.GetChannelModerationsForChannel(c.AppContext, channel)
	if appErr != nil {
		c.Err = appErr
		return
	}

	b, err := json.Marshal(channelModerations)
	if err != nil {
		c.Err = model.NewAppError("Api4.getChannelModerations", "api.marshal_error", nil, "", http.StatusInternalServerError).Wrap(err)
		return
	}

	if _, err := w.Write(b); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func patchChannelModerations(c *Context, w http.ResponseWriter, r *http.Request) {
	if c.App.Channels().License() == nil {
		c.Err = model.NewAppError("Api4.patchChannelModerations", "api.channel.patch_channel_moderations.license.error", nil, "", http.StatusForbidden)
		return
	}

	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventPatchChannelModerations, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleWriteUserManagementChannels) {
		c.SetPermissionError(model.PermissionSysconsoleWriteUserManagementChannels)
		return
	}

	channel, appErr := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if appErr != nil {
		c.Err = appErr
		return
	}
	model.AddEventParameterAuditableToAuditRec(auditRec, "channel", channel)

	// The same sysconsole permission as restoreChannel, gated the same way: moderations
	// decide who may post and who may manage members. A system admin is never bound, so
	// a policy that denies everyone else stays repairable.
	if !requireChannelManagementAccess(c, channel) {
		return
	}

	var channelModerationsPatch []*model.ChannelModerationPatch
	err := json.NewDecoder(r.Body).Decode(&channelModerationsPatch)
	if err != nil {
		c.Err = model.NewAppError("Api4.patchChannelModerations", "api.marshal_error", nil, "", http.StatusInternalServerError).Wrap(err)
		return
	}

	channelModerations, appErr := c.App.PatchChannelModerationsForChannel(c.AppContext, channel, channelModerationsPatch)
	if appErr != nil {
		c.Err = appErr
		return
	}
	model.AddEventParameterAuditableArrayToAuditRec(auditRec, "channel_moderations_patch", channelModerationsPatch)

	b, err := json.Marshal(channelModerations)
	if err != nil {
		c.Err = model.NewAppError("Api4.patchChannelModerations", "api.marshal_error", nil, "", http.StatusInternalServerError).Wrap(err)
		return
	}

	auditRec.Success()
	if _, err := w.Write(b); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func moveChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	channel, err := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if err != nil {
		c.Err = err
		return
	}

	props := model.StringInterfaceFromJSON(r.Body)
	teamId, ok := props["team_id"].(string)
	if !ok {
		c.SetInvalidParam("team_id")
		return
	}

	force, ok := props["force"].(bool)
	if !ok {
		c.SetInvalidParam("force")
		return
	}

	team, err := c.App.GetTeam(teamId)
	if err != nil {
		c.Err = err
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventMoveChannel, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.ChannelId)
	model.AddEventParameterToAuditRec(auditRec, "team_id", teamId)
	model.AddEventParameterToAuditRec(auditRec, "force", force)
	auditRec.AddEventPriorState(channel)

	// TODO check and verify if the below three things are parameters or prior state if any
	auditRec.AddMeta("channel_name", channel.Name)
	auditRec.AddMeta("team_id", team.Id)
	auditRec.AddMeta("team_name", team.Name)

	if channel.Type == model.ChannelTypeDirect || channel.Type == model.ChannelTypeGroup {
		c.Err = model.NewAppError("moveChannel", "api.channel.move_channel.type.invalid", nil, "", http.StatusForbidden)
		return
	}

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}

	user, err := c.App.GetUser(c.AppContext, c.AppContext.Session().UserId)
	if err != nil {
		c.Err = err
		return
	}

	err = c.App.RemoveAllDeactivatedMembersFromChannel(c.AppContext, channel)
	if err != nil {
		c.Err = err
		return
	}

	if force {
		err = c.App.RemoveUsersFromChannelNotMemberOfTeam(c.AppContext, user, channel, team)
		if err != nil {
			c.Err = err
			return
		}
	}

	err = c.App.MoveChannel(c.AppContext, team, channel, user)
	if err != nil {
		c.Err = err
		return
	}

	auditRec.AddEventResultState(channel)
	auditRec.AddEventObjectType("channel")

	auditRec.Success()
	c.LogAudit("channel=" + channel.Name)
	c.LogAudit("team=" + team.Name)

	if err := json.NewEncoder(w).Encode(channel); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getDirectOrGroupMessageMembersCommonTeams(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	user, err := c.App.GetUser(c.AppContext, c.AppContext.Session().UserId)
	if err != nil {
		c.Err = err
		return
	}
	if user.IsGuest() {
		c.Err = model.NewAppError("Api4.getDirectOrGroupMessageMembersCommonTeams", "api.channel.gm_to_channel_conversion.not_allowed_for_user.request_error", nil, "userId="+c.AppContext.Session().UserId, http.StatusForbidden)
		return
	}

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	teams, appErr := c.App.GetDirectOrGroupMessageMembersCommonTeamsAsUser(c.AppContext, c.Params.ChannelId)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if err := json.NewEncoder(w).Encode(c.App.SanitizeTeams(*c.AppContext.Session(), teams)); err != nil {
		c.Logger.Warn("Error while writing response from getDirectOrGroupMessageMembersCommonTeams", mlog.Err(err))
	}
}

func convertGroupMessageToChannel(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if rejectSpaceChannelByID(c, c.Params.ChannelId) {
		return
	}

	var gmConversionRequest *model.GroupMessageConversionRequestBody
	if err := json.NewDecoder(r.Body).Decode(&gmConversionRequest); err != nil || gmConversionRequest == nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}

	user, err := c.App.GetUser(c.AppContext, c.AppContext.Session().UserId)
	if err != nil {
		c.Err = err
		return
	}
	if user.IsGuest() {
		c.Err = model.NewAppError("Api4.convertGroupMessageToChannel", "api.channel.gm_to_channel_conversion.not_allowed_for_user.request_error", nil, "userId="+c.AppContext.Session().UserId, http.StatusForbidden)
		return
	}

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), gmConversionRequest.TeamID, model.PermissionCreatePrivateChannel) {
		c.SetPermissionError(model.PermissionCreatePrivateChannel)
		return
	}

	// The channel id the payload must be the same one as indicated in the URL.
	if gmConversionRequest.ChannelID != c.Params.ChannelId {
		c.SetInvalidParam("channel_id")
		return
	}

	if !requireChannelWriteAccessByID(c, c.Params.ChannelId) {
		return
	}

	// The converted channel falls under channel policies alone, so the DM/GM Read rules
	// must allow the converter and every other member, or the conversion would hand the
	// history to someone those rules keep out of it.
	if !requireChannelReadAccessByID(c, c.Params.ChannelId) {
		return
	}
	channel, appErr := c.App.GetChannel(c.AppContext, c.Params.ChannelId)
	if appErr != nil {
		c.Err = appErr
		return
	}
	if channel.Type == model.ChannelTypeGroup && !c.App.ConversationReadableByAllMembers(c.AppContext, channel) {
		c.Err = model.NewAppError("Api4.convertGroupMessageToChannel", "api.channel.gm_to_channel_conversion.member_read_denied.app_error", nil, "channelId="+c.Params.ChannelId, http.StatusForbidden)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventConvertGroupMessageToChannel, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", gmConversionRequest.ChannelID)
	model.AddEventParameterToAuditRec(auditRec, "team_id", gmConversionRequest.TeamID)
	model.AddEventParameterToAuditRec(auditRec, "user_id", user.Id)

	updatedChannel, appErr := c.App.ConvertGroupMessageToChannel(c.AppContext, c.AppContext.Session().UserId, gmConversionRequest)
	if appErr != nil {
		c.Err = appErr
		return
	}

	auditRec.Success()
	if err := json.NewEncoder(w).Encode(updatedChannel); err != nil {
		c.Logger.Warn("Error while writing response from convertGroupMessageToChannel", mlog.Err(err))
	}
}

func canEditChannelBanner(c *Context, originalChannel *model.Channel) {
	if !model.MinimumEnterpriseAdvancedLicense(c.App.License()) {
		c.Err = model.NewAppError("patchChannel", "license_error.feature_unavailable.specific", map[string]any{"Feature": "Channel Banner"}, "feature is not available for the current license", http.StatusForbidden)
		return
	}

	switch originalChannel.Type {
	case model.ChannelTypePrivate:
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManagePrivateChannelBanner); !ok {
			c.SetPermissionError(model.PermissionManagePrivateChannelBanner)
			return
		}
	case model.ChannelTypeOpen:
		if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionManagePublicChannelBanner); !ok {
			c.SetPermissionError(model.PermissionManagePublicChannelBanner)
			return
		}
	default:
		c.Err = model.NewAppError("patchChannel", "api.channel.update_channel.banner_info.channel_type.not_allowed", nil, "", http.StatusBadRequest)
	}
}

func getChannelAccessControlAttributes(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), c.Params.ChannelId, model.PermissionReadChannel); !ok {
		c.SetPermissionError(model.PermissionReadChannel)
		return
	}

	// When channel policy indicators are disabled, the matching attribute
	// values must not leak to end users — not through the UI nor this API.
	// Return an empty set so callers simply render no indicators.
	if !*c.App.Config().AccessControlSettings.EnableChannelPolicyIndicators {
		if err := json.NewEncoder(w).Encode(map[string][]string{}); err != nil {
			c.Logger.Warn("Error while writing response", mlog.Err(err))
		}
		return
	}

	// Channel banners care about the membership rule — the attributes that
	// determine who can be in the channel. Since the v0.3 migration stores the
	// action as "membership" rather than "*", ask for it explicitly; the
	// wildcard fallback in GetRule still covers older policies that kept "*".
	attributes, err := c.App.GetAccessControlPolicyAttributes(c.AppContext, c.Params.ChannelId, model.AccessControlPolicyActionMembership)
	if err != nil {
		c.Err = err
		return
	}

	if err := json.NewEncoder(w).Encode(attributes); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getManagedCategories(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	teamID := c.Params.TeamId

	if !model.MinimumEnterpriseLicense(c.App.Channels().License()) {
		c.Err = model.NewAppError("Api4.getManagedCategories", "api.license_error", nil, "", http.StatusNotImplemented)
		return
	}

	mappings, appErr := c.App.GetVisibleManagedCategoryMappings(c.AppContext, teamID)
	if appErr != nil {
		c.Err = appErr
		return
	}

	if err := json.NewEncoder(w).Encode(mappings); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}
