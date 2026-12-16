// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// GetPropertyBoundsBreaches lists, a page at a time, the stored values of group groupID that the
// change req proposes would leave out of bounds, from the same checks that refuse that change, with
// a summary of each channel listed. A non-empty targetType narrows the page, not the counts, to that
// target type. Values the caller on rctx may not read, or whose target it may not read, are left out
// of the page but counted. The caller must already be allowed the matching write.
func (a *App) GetPropertyBoundsBreaches(rctx request.CTX, groupID string, req *model.PropertyBoundsBreachesRequest, targetType string, page, perPage int) (*model.PropertyBoundsBreaches, error) {
	var counts map[string]int64
	var values []*model.PropertyValue
	var err error
	if req.Field != nil {
		counts, values, err = a.Srv().propertyService.FieldBoundsBreaches(rctx, groupID, req.Field, targetType, page*perPage, perPage)
	} else {
		// Trimmed as a write of this value is, so the list matches what that write would check.
		req.Value.Value = model.SanitizePropertyValue(req.Value.Value)
		counts, values, err = a.Srv().propertyService.ValueBoundsBreaches(rctx, groupID, req.Value, targetType, page*perPage, perPage)
	}
	if err != nil {
		if appErr := mapPropertyServiceError("GetPropertyBoundsBreaches", err); appErr != nil {
			return nil, appErr
		}
		return nil, model.NewAppError("GetPropertyBoundsBreaches", "app.property_value.bounds_breaches.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if values, err = a.breachesWithReadableTargets(rctx, values); err != nil {
		return nil, err
	}

	result := &model.PropertyBoundsBreaches{
		TargetTypeCounts: counts,
		Breaches:         make([]*model.PropertyBoundsBreach, len(values)),
		Targets:          map[string]*model.PropertyBoundsBreachTarget{},
	}
	for _, n := range counts {
		result.TotalCount += n
	}
	var channelIDs []string
	for i, v := range values {
		result.Breaches[i] = &model.PropertyBoundsBreach{FieldID: v.FieldID, TargetType: v.TargetType, TargetID: v.TargetID, Value: v.Value}
		if v.TargetType == model.PropertyValueTargetTypeChannel {
			channelIDs = append(channelIDs, v.TargetID)
		}
	}
	if err := a.addChannelBreachTargets(result.Targets, channelIDs); err != nil {
		return nil, err
	}
	return result, nil
}

// breachesWithReadableTargets returns the values whose target the session on rctx may read, as a
// value read of that target judges it: a channel by read_channel on it, a post by read_channel on
// its channel, a user by whether the caller may see them, the system always. A channel that no
// longer exists (values outlive a permanently deleted channel) is kept for a system admin only, so
// they can page to every breach the count includes. So is a post deleted between the count and the
// lookup.
func (a *App) breachesWithReadableTargets(rctx request.CTX, values []*model.PropertyValue) ([]*model.PropertyValue, error) {
	session := *rctx.Session()
	sysAdmin := a.SessionHasPermissionTo(session, model.PermissionManageSystem)

	var channelIDs, postIDs []string
	for _, v := range values {
		switch v.TargetType {
		case model.PropertyValueTargetTypeChannel:
			channelIDs = append(channelIDs, v.TargetID)
		case model.PropertyValueTargetTypePost:
			postIDs = append(postIDs, v.TargetID)
		}
	}
	// Only a system admin is shown missing channels, so only for them is existence looked up.
	channelExists := map[string]bool{}
	if sysAdmin && len(channelIDs) > 0 {
		channels, err := a.Srv().Store().Channel().GetMany(channelIDs, true)
		if err != nil && !isNotFoundError(err) {
			return nil, model.NewAppError("GetPropertyBoundsBreaches", "app.channel.get.find.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		for _, c := range channels {
			channelExists[c.Id] = true
		}
	}
	postChannel := map[string]string{}
	if len(postIDs) > 0 {
		posts, err := a.Srv().Store().Post().GetPostsByIds(postIDs)
		if err != nil && !isNotFoundError(err) {
			return nil, model.NewAppError("GetPropertyBoundsBreaches", "app.post.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		for _, p := range posts {
			// A value read of a deleted post finds no post.
			if p.DeleteAt == 0 {
				postChannel[p.Id] = p.ChannelId
			}
		}
	}

	channelReads := map[string]bool{}
	readsChannel := func(channelID string) bool {
		reads, seen := channelReads[channelID]
		if !seen {
			reads, _ = a.SessionHasPermissionToChannel(rctx, session, channelID, model.PermissionReadChannel)
			channelReads[channelID] = reads
		}
		return reads
	}

	readable := make([]*model.PropertyValue, 0, len(values))
	for _, v := range values {
		var reads bool
		switch v.TargetType {
		case model.PropertyValueTargetTypeChannel:
			if sysAdmin && !channelExists[v.TargetID] {
				reads = true
			} else {
				reads = readsChannel(v.TargetID)
			}
		case model.PropertyValueTargetTypePost:
			if channelID, ok := postChannel[v.TargetID]; ok {
				reads = readsChannel(channelID)
			} else {
				reads = sysAdmin
			}
		case model.PropertyValueTargetTypeUser:
			if session.IsUnrestricted() {
				reads = true
				break
			}
			var appErr *model.AppError
			if reads, appErr = a.UserCanSeeOtherUser(rctx, session.UserId, v.TargetID); appErr != nil {
				return nil, appErr
			}
		case model.PropertyValueTargetTypeSystem:
			reads = true
		}
		if reads {
			readable = append(readable, v)
		}
	}
	return readable, nil
}

// addChannelBreachTargets adds a summary of each channel in channelIDs to targets, archived ones
// included. A channel that no longer exists, listed only to a system admin, gets none.
func (a *App) addChannelBreachTargets(targets map[string]*model.PropertyBoundsBreachTarget, channelIDs []string) error {
	if len(channelIDs) == 0 {
		return nil
	}
	channels, err := a.Srv().Store().Channel().GetMany(channelIDs, true)
	if err != nil && !isNotFoundError(err) {
		return model.NewAppError("GetPropertyBoundsBreaches", "app.channel.get.find.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	var teamIDs []string
	for _, c := range channels {
		if c.TeamId != "" {
			teamIDs = append(teamIDs, c.TeamId)
		}
	}
	teamNames := map[string]string{}
	if len(teamIDs) > 0 {
		teams, err := a.Srv().Store().Team().GetMany(teamIDs)
		if err != nil && !isNotFoundError(err) {
			return model.NewAppError("GetPropertyBoundsBreaches", "app.team.get.finding.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		for _, t := range teams {
			teamNames[t.Id] = t.DisplayName
		}
	}
	for _, c := range channels {
		targets[c.Id] = &model.PropertyBoundsBreachTarget{
			Name:            c.Name,
			DisplayName:     c.DisplayName,
			Type:            c.Type,
			TeamID:          c.TeamId,
			TeamDisplayName: teamNames[c.TeamId],
		}
	}
	return nil
}

// SessionReadsContainedPostValues reports whether the session may read, unmasked, every post
// value in channelID of each post field whose parent rule reads channelField. The session must
// first be able to read the channel: the breaches list drops rows in channels it can't read but
// still counts them, so without this check the counts would describe a channel hidden from it.
// Then the post field's value.read tier must admit the session on that channel's posts, or a
// grant must, and no masking may narrow what it is shown. Past the read_channel check it looks
// only at field definitions, so the answer doesn't depend on which posts hold values.
func (a *App) SessionReadsContainedPostValues(rctx request.CTX, session model.Session, channelField *model.PropertyField, channelID string) (bool, error) {
	if reads, _ := a.SessionHasPermissionToChannel(rctx, session, channelID, model.PermissionReadChannel); !reads {
		return false, nil
	}
	children, err := a.Srv().propertyService.ChildFieldsWithParentRule(rctx, channelField)
	if err != nil {
		return false, model.NewAppError("SessionReadsContainedPostValues", "app.property_field.search.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	for _, child := range children {
		if !a.sessionReadsPostValuesInChannel(rctx, session, child, channelID) {
			return false, nil
		}
		masked, err := a.Srv().propertyAccessControlHook.MasksValues(RequestContextWithCallerID(rctx, session.UserId), child)
		if err != nil {
			return false, model.NewAppError("SessionReadsContainedPostValues", "app.property_field.search.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		if masked {
			return false, nil
		}
	}
	return true, nil
}

// sessionReadsPostValuesInChannel reports whether the session may read postField's value on every
// post in channelID. The value.read tier is resolved through the channel, as the post ladder
// (hasPropertyFieldValuePermissionLevel) resolves each post through its own channel. The creator
// tier lets an author read only their own posts' values, so here only its admin arm counts.
func (a *App) sessionReadsPostValuesInChannel(rctx request.CTX, session model.Session, postField *model.PropertyField, channelID string) bool {
	if session.IsUnrestricted() {
		return true
	}
	if postField.Permissions == nil {
		return false
	}
	userID := session.UserId
	allowed := false
	switch postField.Permissions.Restrictions.TierFor(model.PropertyActionValueRead) {
	case model.PermissionLevelEveryone:
		allowed = true
	case model.PermissionLevelSysadmin:
		allowed = a.HasPermissionTo(rctx, userID, model.PermissionManageSystem)
	case model.PermissionLevelAdmin, model.PermissionLevelCreator:
		allowed = a.hasChannelPropertyAdmin(rctx, userID, channelID)
	case model.PermissionLevelMember:
		allowed, _ = a.HasPermissionToChannel(rctx, userID, channelID, model.PermissionReadChannel)
	}
	return allowed || a.propertyGrantForHuman(rctx, userID, postField, model.PropertyActionValueRead) != nil
}
