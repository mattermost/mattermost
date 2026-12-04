// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/web"
)

// maxSpaceChildrenPerRequest caps how many channels one request can add to a space.
const maxSpaceChildrenPerRequest = 200

func (api *API) InitSpace() {
	api.BaseRoutes.Team.Handle("/spaces", api.APISessionRequired(createSpace)).Methods(http.MethodPost)
	api.BaseRoutes.Team.Handle("/spaces", api.APISessionRequired(getSpaces)).Methods(http.MethodGet)
	api.BaseRoutes.Channel.Handle("/space/children", api.APISessionRequired(addSpaceChildren)).Methods(http.MethodPost)
	api.BaseRoutes.Channel.Handle("/space/children/{child_id:[A-Za-z0-9]+}", api.APISessionRequired(removeSpaceChild)).Methods(http.MethodDelete)
}

// requireSpacesEnabled answers 501 when the Spaces feature flag is off. The flag is read per request,
// so turning it on or off needs no restart.
func requireSpacesEnabled(c *Context) bool {
	if c.App.Config().FeatureFlags.Spaces {
		return true
	}
	c.Err = model.NewAppError("requireSpacesEnabled", "api.space.feature_disabled.app_error", nil, "", http.StatusNotImplemented)
	return false
}

// spaceChildOp is the kind of change to a space's children that checkSpaceChildPermission judges.
type spaceChildOp int

const (
	// spaceChildAdd puts an existing channel into a space, or moves it there from another one.
	spaceChildAdd spaceChildOp = iota
	// spaceChildRemove takes a channel out of its space.
	spaceChildRemove
	// spaceChildCreate puts a channel that is being created into a space. Its creator becomes its
	// administrator, so it has no child to read or manage yet and the create permission that
	// the caller has already been through takes the place of the child checks.
	spaceChildCreate
)

// sessionCanManageChannel reports whether the session may manage the properties of an open or
// private channel. Every other kind of channel is not manageable. The check goes through
// SessionHasPermissionToChannel, so channel-level roles, team and system roles, and the management
// gate of channel access policies all apply, and any error ends in false.
func sessionCanManageChannel(c *Context, channel *model.Channel) bool {
	if channel == nil {
		return false
	}

	var permission *model.Permission
	switch channel.Type {
	case model.ChannelTypeOpen:
		permission = model.PermissionManagePublicChannelProperties
	case model.ChannelTypePrivate:
		permission = model.PermissionManagePrivateChannelProperties
	default:
		return false
	}

	ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, *c.AppContext.Session(), channel.Id, permission)
	return ok
}

// sessionCanSeeChannel reports whether the session may read the channel, the way getChannel decides
// it: members, and anyone who may read the public channels of the team for an open channel.
func sessionCanSeeChannel(c *Context, channel *model.Channel) bool {
	session := *c.AppContext.Session()

	if channel.Type == model.ChannelTypeOpen && c.App.SessionHasPermissionToTeam(session, channel.TeamId, model.PermissionReadPublicChannel) {
		return c.App.HasChannelReadAccess(c.AppContext, session.UserId, channel)
	}

	ok, _ := c.App.SessionHasPermissionToChannel(c.AppContext, session, channel.Id, model.PermissionReadChannel)
	return ok
}

// checkSpaceChildPermission is the one rule that says who may change the children of a space. Every
// path that does so goes through it: adding children in bulk, removing a child, patching space_id of
// a channel and creating a channel with a space_id.
//
// "Manage" a channel means to hold the permission to manage the properties of an open channel, or of
// a private channel, on that channel.
//
//   - Add: the session manages the space and manages the child. A child that does not exist, or that
//     the session may not read, is reported as not found, so that the answer does not tell whether a
//     private channel exists.
//   - Remove: the session manages the space or manages the child. The space may be nil when it can no
//     longer be read, in which case only the child counts. When neither is managed, a child that the
//     session may not read is reported as not found.
//   - Create: the session manages the space. The child is the channel about to be created.
//
// The result is a denial on the space, which fails a whole request, or a denial on the child, which a
// bulk request reports for that child only. Both are nil when the change is allowed. Neither is
// returned for a space or child that does not exist: the caller has looked them up. The space check
// comes first and a child is not looked at when it fails.
func checkSpaceChildPermission(c *Context, op spaceChildOp, space, child *model.Channel) (spaceErr, childErr *model.AppError) {
	switch op {
	case spaceChildRemove:
		if child == nil {
			return nil, newSpaceChildNotFoundError()
		}
		if sessionCanManageChannel(c, space) || sessionCanManageChannel(c, child) {
			return nil, nil
		}
		if !sessionCanSeeChannel(c, child) {
			return nil, newSpaceChildNotFoundError()
		}
		return nil, newSpaceChildRemoveNoPermissionError()

	case spaceChildAdd, spaceChildCreate:
		if !sessionCanManageChannel(c, space) {
			return model.NewAppError("checkSpaceChildPermission", "api.space.no_permission", nil, "", http.StatusForbidden), nil
		}
		if op == spaceChildCreate {
			return nil, nil
		}
		if child == nil || !sessionCanSeeChannel(c, child) {
			return nil, newSpaceChildNotFoundError()
		}
		if !sessionCanManageChannel(c, child) {
			return nil, newSpaceChildNoPermissionError()
		}
		return nil, nil
	}

	return model.NewAppError("checkSpaceChildPermission", "api.space.no_permission", nil, "", http.StatusForbidden), nil
}

func newSpaceChildNotFoundError() *model.AppError {
	return model.NewAppError("checkSpaceChildPermission", "api.space.child.not_found", nil, "", http.StatusNotFound)
}

func newSpaceChildNoPermissionError() *model.AppError {
	return model.NewAppError("checkSpaceChildPermission", "api.space.child.no_permission", nil, "", http.StatusForbidden)
}

func newSpaceChildRemoveNoPermissionError() *model.AppError {
	return model.NewAppError("checkSpaceChildPermission", "api.space.child.remove_no_permission", nil, "", http.StatusForbidden)
}

func newSpaceChildInOtherSpaceError() *model.AppError {
	return model.NewAppError("addSpaceChildren", "api.space.child_in_other_space", nil, "", http.StatusConflict)
}

// getSpaceChannel loads the channel of a space. A channel that does not exist is the error of
// GetChannel, with its 404.
func getSpaceChannel(c *Context, spaceID string) (*model.Channel, bool) {
	space, appErr := c.App.GetChannel(c.AppContext, spaceID)
	if appErr != nil {
		c.Err = appErr
		return nil, false
	}
	return space, true
}

// requireSpaceChildChange runs the checks for changing the space of an existing channel to spaceID,
// where an empty spaceID takes it out of its space. It is the permission step of patching space_id.
func requireSpaceChildChange(c *Context, child *model.Channel, spaceID string) bool {
	if !requireSpacesEnabled(c) {
		return false
	}

	if spaceID == "" {
		var oldSpace *model.Channel
		if child.SpaceId != "" {
			var appErr *model.AppError
			oldSpace, appErr = c.App.GetChannel(c.AppContext, child.SpaceId)
			if appErr != nil && appErr.StatusCode != http.StatusNotFound {
				c.Err = appErr
				return false
			}
		}

		spaceErr, childErr := checkSpaceChildPermission(c, spaceChildRemove, oldSpace, child)
		if spaceErr != nil {
			c.Err = spaceErr
			return false
		}
		if childErr != nil {
			c.Err = childErr
			return false
		}
		return true
	}

	space, appErr := c.App.GetChannel(c.AppContext, spaceID)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			c.Err = model.NewAppError("requireSpaceChildChange", "app.space.validate_child.not_a_space.app_error", nil, "", http.StatusBadRequest).Wrap(appErr)
		} else {
			c.Err = appErr
		}
		return false
	}

	spaceErr, childErr := checkSpaceChildPermission(c, spaceChildAdd, space, child)
	if spaceErr != nil {
		c.Err = spaceErr
		return false
	}
	if childErr != nil {
		c.Err = childErr
		return false
	}
	return true
}

// requireSpaceForNewChannel runs the checks for creating channel inside the space it names. The
// channel has not been created yet.
func requireSpaceForNewChannel(c *Context, channel *model.Channel) bool {
	if !requireSpacesEnabled(c) {
		return false
	}

	space, appErr := c.App.GetChannel(c.AppContext, channel.SpaceId)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			c.Err = model.NewAppError("requireSpaceForNewChannel", "app.space.validate_child.not_a_space.app_error", nil, "", http.StatusBadRequest).Wrap(appErr)
		} else {
			c.Err = appErr
		}
		return false
	}

	spaceErr, childErr := checkSpaceChildPermission(c, spaceChildCreate, space, channel)
	if spaceErr != nil {
		c.Err = spaceErr
		return false
	}
	if childErr != nil {
		c.Err = childErr
		return false
	}

	if err := c.App.ValidateSpaceChild(c.AppContext, space, channel); err != nil {
		c.Err = model.AsAppError(err)
		return false
	}
	return true
}

func createSpace(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	if !requireSpacesEnabled(c) {
		return
	}

	var req *model.Channel
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req == nil {
		c.SetInvalidParamWithErr("channel", err)
		return
	}

	// Only what the contract names is taken from the body, so that a space cannot be created with
	// attributes that createChannel guards with a permission of their own.
	channel := &model.Channel{
		TeamId:      c.Params.TeamId,
		Type:        req.Type,
		DisplayName: req.DisplayName,
		Name:        req.Name,
		Purpose:     req.Purpose,
		Header:      req.Header,
	}

	if channel.Type != model.ChannelTypeOpen && channel.Type != model.ChannelTypePrivate {
		c.SetInvalidParamWithDetails("type", "a space is an open or a private channel")
		return
	}

	if channel.DisplayName == "" {
		c.SetInvalidParamWithDetails("display_name", "display_name is required")
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventCreateSpace, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterAuditableToAuditRec(auditRec, "channel", channel)

	if !requireChannelCreatePermission(c, channel) {
		return
	}

	if model.SafeDereference(c.App.Config().PrivacySettings.UseAnonymousURLs) && model.MinimumEnterpriseAdvancedLicense(c.App.Channels().License()) {
		channel.Name = model.NewId()
	}

	space, err := c.App.CreateSpace(c.AppContext, channel, c.AppContext.Session().UserId)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	auditRec.Success()
	auditRec.AddEventResultState(space)
	auditRec.AddEventObjectType("channel")
	c.LogAudit("name=" + space.Name)

	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(space); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getSpaces(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireTeamId()
	if c.Err != nil {
		return
	}

	if !requireSpacesEnabled(c) {
		return
	}

	if !c.App.SessionHasPermissionToTeam(*c.AppContext.Session(), c.Params.TeamId, model.PermissionViewTeam) {
		c.SetPermissionError(model.PermissionViewTeam)
		return
	}

	summaries, err := c.App.GetSpaceSummariesForUser(c.AppContext, c.Params.TeamId, c.AppContext.Session().UserId)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	// A space the user belongs to, or that is open, is left out when a channel access policy denies
	// them to read it. A private space that is only a label for a channel of the user is shown
	// either way: the label holds no content.
	visible := make([]*model.SpaceSummary, 0, len(summaries))
	for _, summary := range summaries {
		if (summary.IsMember || summary.Type == model.ChannelTypeOpen) && !c.App.HasChannelReadAccessByID(c.AppContext, c.AppContext.Session().UserId, summary.Id) {
			continue
		}
		visible = append(visible, summary)
	}

	if err := json.NewEncoder(w).Encode(visible); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

type addSpaceChildrenRequest struct {
	ChannelIds []string `json:"channel_ids"`
}

func addSpaceChildren(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if !requireSpacesEnabled(c) {
		return
	}

	var req addSpaceChildrenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		c.SetInvalidParamWithErr("channel_ids", err)
		return
	}
	if len(req.ChannelIds) == 0 || len(req.ChannelIds) > maxSpaceChildrenPerRequest {
		c.SetInvalidParamWithDetails("channel_ids", "channel_ids must hold between 1 and 200 channel IDs")
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventAddSpaceChildren, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "space_id", c.Params.ChannelId)
	model.AddEventParameterToAuditRec(auditRec, "channel_ids", req.ChannelIds)

	space, ok := getSpaceChannel(c, c.Params.ChannelId)
	if !ok {
		return
	}

	results := make([]*model.SpaceChildResult, len(req.ChannelIds))
	toAdd := make([]string, 0, len(req.ChannelIds))
	queued := make(map[string]bool, len(req.ChannelIds))

	for i, id := range req.ChannelIds {
		result := &model.SpaceChildResult{ChannelId: id}
		results[i] = result

		var child *model.Channel
		if model.IsValidId(id) {
			var appErr *model.AppError
			child, appErr = c.App.GetChannel(c.AppContext, id)
			if appErr != nil {
				if appErr.StatusCode != http.StatusNotFound {
					c.Err = appErr
					return
				}
				child = nil
			}
		}

		spaceErr, childErr := checkSpaceChildPermission(c, spaceChildAdd, space, child)
		if spaceErr != nil {
			c.Err = spaceErr
			return
		}
		if childErr != nil {
			result.Error = childErr.Id
			continue
		}

		if child.SpaceId == space.Id {
			continue
		}
		if child.SpaceId != "" {
			result.Error = newSpaceChildInOtherSpaceError().Id
			continue
		}

		if err := c.App.ValidateSpaceChild(c.AppContext, space, child); err != nil {
			appErr := model.AsAppError(err)
			if appErr.StatusCode >= http.StatusInternalServerError {
				c.Err = appErr
				return
			}
			result.Error = appErr.Id
			continue
		}

		if !queued[child.Id] {
			queued[child.Id] = true
			toAdd = append(toAdd, child.Id)
		}
	}

	added := toAdd
	if len(toAdd) > 0 {
		changed, err := c.App.SetChannelsSpace(c.AppContext, space.Id, toAdd)
		if err != nil {
			c.Err = model.AsAppError(err)
			return
		}

		// The write only moves the channels that still belong to no space, so a channel that another
		// request put in a space after it was checked above is left there and reported like one that
		// was in another space to begin with.
		changedSet := make(map[string]bool, len(changed))
		for _, id := range changed {
			changedSet[id] = true
		}
		added = changed
		for _, result := range results {
			if result.Error == "" && queued[result.ChannelId] && !changedSet[result.ChannelId] {
				result.Error = newSpaceChildInOtherSpaceError().Id
			}
		}
	}

	model.AddEventParameterToAuditRec(auditRec, "added_channel_ids", added)
	auditRec.Success()
	auditRec.AddEventObjectType("space")

	if err := json.NewEncoder(w).Encode(results); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func removeSpaceChild(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireChannelId()
	if c.Err != nil {
		return
	}

	if !model.IsValidId(c.Params.SpaceChildId) {
		c.SetInvalidURLParam("child_id")
		return
	}

	if !requireSpacesEnabled(c) {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventRemoveSpaceChild, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "space_id", c.Params.ChannelId)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", c.Params.SpaceChildId)

	space, ok := getSpaceChannel(c, c.Params.ChannelId)
	if !ok {
		return
	}

	child, appErr := c.App.GetChannel(c.AppContext, c.Params.SpaceChildId)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			c.Err = newSpaceChildNotFoundError().Wrap(appErr)
		} else {
			c.Err = appErr
		}
		return
	}

	spaceErr, childErr := checkSpaceChildPermission(c, spaceChildRemove, space, child)
	if spaceErr != nil {
		c.Err = spaceErr
		return
	}
	if childErr != nil {
		c.Err = childErr
		return
	}

	if child.SpaceId != space.Id {
		c.Err = newSpaceChildNotFoundError()
		return
	}

	// Only removes the channel while it is still in this space. Another request may have moved it
	// since it was checked above, and then it is no longer a child of this space.
	removed, err := c.App.RemoveChannelFromSpace(c.AppContext, child.Id, space.Id)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	if !removed {
		c.Err = newSpaceChildNotFoundError()
		return
	}

	auditRec.Success()
	auditRec.AddEventObjectType("space")

	web.ReturnStatusOK(w)
}
