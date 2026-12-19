// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
)

// requireScheduledRecapOwnership fetches a scheduled recap and verifies the current user owns it.
// Returns the recap on success, or nil if c.Err was set.
func requireScheduledRecapOwnership(c *Context) *model.ScheduledRecap {
	recap, err := c.App.GetScheduledRecap(c.AppContext, c.Params.ScheduledRecapId)
	if err != nil {
		c.SetError(err)
		return nil
	}

	if recap.UserId != c.AppContext.Session().UserId {
		c.Err = model.NewAppError("requireScheduledRecapOwnership", "api.scheduled_recap.permission_denied", nil, "", http.StatusForbidden)
		return nil
	}

	return recap
}

func (api *API) InitScheduledRecap() {
	api.BaseRoutes.ScheduledRecaps.Handle("", api.APISessionRequired(createScheduledRecap)).Methods(http.MethodPost)
	api.BaseRoutes.ScheduledRecaps.Handle("", api.APISessionRequired(getScheduledRecaps)).Methods(http.MethodGet)
	api.BaseRoutes.ScheduledRecap.Handle("", api.APISessionRequired(getScheduledRecap)).Methods(http.MethodGet)
	api.BaseRoutes.ScheduledRecap.Handle("", api.APISessionRequired(updateScheduledRecap)).Methods(http.MethodPut)
	api.BaseRoutes.ScheduledRecap.Handle("", api.APISessionRequired(deleteScheduledRecap)).Methods(http.MethodDelete)
	api.BaseRoutes.ScheduledRecap.Handle("/pause", api.APISessionRequired(pauseScheduledRecap)).Methods(http.MethodPost)
	api.BaseRoutes.ScheduledRecap.Handle("/resume", api.APISessionRequired(resumeScheduledRecap)).Methods(http.MethodPost)
}

func createScheduledRecap(c *Context, w http.ResponseWriter, r *http.Request) {
	requireRecapsEnabled(c)
	if c.Err != nil {
		return
	}

	var recap model.ScheduledRecap
	if err := json.NewDecoder(r.Body).Decode(&recap); err != nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}

	// Validate required fields
	if recap.Title == "" {
		c.SetInvalidParam("title")
		return
	}
	if recap.DaysOfWeek == 0 {
		c.SetInvalidParam("days_of_week")
		return
	}
	if recap.TimeOfDay == "" {
		c.SetInvalidParam("time_of_day")
		return
	}
	if recap.Timezone == "" {
		c.SetInvalidParam("timezone")
		return
	}
	if recap.TimePeriod == "" {
		c.SetInvalidParam("time_period")
		return
	}
	if recap.ChannelMode == "" {
		c.SetInvalidParam("channel_mode")
		return
	}
	if recap.AgentId == "" {
		c.SetInvalidParam("agent_id")
		return
	}
	recap.Enabled = true

	if recap.ChannelMode == model.ChannelModeSpecific {
		kept, ok := requireChannelReadAccessForIDs(c, recap.ChannelIds)
		if !ok {
			return
		}
		recap.ChannelIds = kept
	}

	auditRec := c.MakeAuditRecord(model.AuditEventCreateScheduledRecap, model.AuditStatusFail)
	defer c.LogAuditRecWithLevel(auditRec, app.LevelContent)
	auditRec.AddEventObjectType("scheduled_recap")
	model.AddEventParameterToAuditRec(auditRec, "title", recap.Title)
	model.AddEventParameterToAuditRec(auditRec, "agent_id", recap.AgentId)
	model.AddEventParameterToAuditRec(auditRec, "channel_mode", recap.ChannelMode)

	savedRecap, err := c.App.CreateScheduledRecap(c.AppContext, &recap)
	if err != nil {
		c.SetError(err)
		return
	}

	auditRec.Success()
	auditRec.AddEventResultState(savedRecap)

	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(savedRecap); err != nil {
		c.Logger.Warn("Error encoding response", mlog.Err(err))
	}
}

func getScheduledRecap(c *Context, w http.ResponseWriter, r *http.Request) {
	requireRecapsEnabled(c)
	if c.Err != nil {
		return
	}

	c.RequireScheduledRecapId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventGetScheduledRecap, model.AuditStatusFail)
	defer c.LogAuditRecWithLevel(auditRec, app.LevelContent)
	auditRec.AddEventObjectType("scheduled_recap")
	model.AddEventParameterToAuditRec(auditRec, "scheduled_recap_id", c.Params.ScheduledRecapId)

	recap := requireScheduledRecapOwnership(c)
	if c.Err != nil {
		return
	}

	auditRec.Success()
	auditRec.AddEventResultState(recap)

	if err := json.NewEncoder(w).Encode(recap); err != nil {
		c.Logger.Warn("Error encoding response", mlog.Err(err))
	}
}

func getScheduledRecaps(c *Context, w http.ResponseWriter, r *http.Request) {
	requireRecapsEnabled(c)
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventGetScheduledRecaps, model.AuditStatusFail)
	defer c.LogAuditRecWithLevel(auditRec, app.LevelAPI)
	model.AddEventParameterToAuditRec(auditRec, "page", c.Params.Page)
	model.AddEventParameterToAuditRec(auditRec, "per_page", c.Params.PerPage)

	recaps, err := c.App.GetScheduledRecapsForUser(c.AppContext, c.Params.Page, c.Params.PerPage)
	if err != nil {
		c.SetError(err)
		return
	}

	auditRec.Success()
	if len(recaps) > 0 {
		auditRec.AddMeta("scheduled_recap_count", len(recaps))
	}

	if err := json.NewEncoder(w).Encode(recaps); err != nil {
		c.Logger.Warn("Error encoding response", mlog.Err(err))
	}
}

func updateScheduledRecap(c *Context, w http.ResponseWriter, r *http.Request) {
	requireRecapsEnabled(c)
	if c.Err != nil {
		return
	}

	c.RequireScheduledRecapId()
	if c.Err != nil {
		return
	}

	var recap model.ScheduledRecap
	if err := json.NewDecoder(r.Body).Decode(&recap); err != nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}

	// Ensure ID matches URL param
	recap.Id = c.Params.ScheduledRecapId

	existingRecap := requireScheduledRecapOwnership(c)
	if c.Err != nil {
		return
	}

	// Preserve fields that shouldn't be changed via update
	recap.UserId = existingRecap.UserId
	recap.CreateAt = existingRecap.CreateAt
	recap.LastRunAt = existingRecap.LastRunAt
	recap.RunCount = existingRecap.RunCount
	recap.Enabled = existingRecap.Enabled

	if recap.ChannelMode == model.ChannelModeSpecific {
		kept, ok := requireChannelReadAccessForAddedIDs(c, existingRecap.ChannelIds, recap.ChannelIds)
		if !ok {
			return
		}
		recap.ChannelIds = kept
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateScheduledRecap, model.AuditStatusFail)
	defer c.LogAuditRecWithLevel(auditRec, app.LevelContent)
	auditRec.AddEventObjectType("scheduled_recap")
	model.AddEventParameterToAuditRec(auditRec, "scheduled_recap_id", c.Params.ScheduledRecapId)
	auditRec.AddEventPriorState(existingRecap)

	updatedRecap, err := c.App.UpdateScheduledRecap(c.AppContext, &recap)
	if err != nil {
		c.SetError(err)
		return
	}

	auditRec.Success()
	auditRec.AddEventResultState(updatedRecap)

	if err := json.NewEncoder(w).Encode(updatedRecap); err != nil {
		c.Logger.Warn("Error encoding response", mlog.Err(err))
	}
}

func deleteScheduledRecap(c *Context, w http.ResponseWriter, r *http.Request) {
	requireRecapsEnabled(c)
	if c.Err != nil {
		return
	}

	c.RequireScheduledRecapId()
	if c.Err != nil {
		return
	}

	existingRecap := requireScheduledRecapOwnership(c)
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventDeleteScheduledRecap, model.AuditStatusFail)
	defer c.LogAuditRecWithLevel(auditRec, app.LevelContent)
	auditRec.AddEventObjectType("scheduled_recap")
	model.AddEventParameterToAuditRec(auditRec, "scheduled_recap_id", c.Params.ScheduledRecapId)
	auditRec.AddEventPriorState(existingRecap)

	if err := c.App.DeleteScheduledRecap(c.AppContext, c.Params.ScheduledRecapId); err != nil {
		c.SetError(err)
		return
	}

	auditRec.Success()
	ReturnStatusOK(w)
}

func pauseScheduledRecap(c *Context, w http.ResponseWriter, r *http.Request) {
	requireRecapsEnabled(c)
	if c.Err != nil {
		return
	}

	c.RequireScheduledRecapId()
	if c.Err != nil {
		return
	}

	existingRecap := requireScheduledRecapOwnership(c)
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventPauseScheduledRecap, model.AuditStatusFail)
	defer c.LogAuditRecWithLevel(auditRec, app.LevelContent)
	auditRec.AddEventObjectType("scheduled_recap")
	model.AddEventParameterToAuditRec(auditRec, "scheduled_recap_id", c.Params.ScheduledRecapId)
	auditRec.AddEventPriorState(existingRecap)

	pausedRecap, err := c.App.PauseScheduledRecap(c.AppContext, c.Params.ScheduledRecapId)
	if err != nil {
		c.SetError(err)
		return
	}

	auditRec.Success()
	auditRec.AddEventResultState(pausedRecap)

	if err := json.NewEncoder(w).Encode(pausedRecap); err != nil {
		c.Logger.Warn("Error encoding response", mlog.Err(err))
	}
}

func resumeScheduledRecap(c *Context, w http.ResponseWriter, r *http.Request) {
	requireRecapsEnabled(c)
	if c.Err != nil {
		return
	}

	c.RequireScheduledRecapId()
	if c.Err != nil {
		return
	}

	existingRecap := requireScheduledRecapOwnership(c)
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventResumeScheduledRecap, model.AuditStatusFail)
	defer c.LogAuditRecWithLevel(auditRec, app.LevelContent)
	auditRec.AddEventObjectType("scheduled_recap")
	model.AddEventParameterToAuditRec(auditRec, "scheduled_recap_id", c.Params.ScheduledRecapId)
	auditRec.AddEventPriorState(existingRecap)

	resumedRecap, err := c.App.ResumeScheduledRecap(c.AppContext, c.Params.ScheduledRecapId)
	if err != nil {
		c.SetError(err)
		return
	}

	auditRec.Success()
	auditRec.AddEventResultState(resumedRecap)

	if err := json.NewEncoder(w).Encode(resumedRecap); err != nil {
		c.Logger.Warn("Error encoding response", mlog.Err(err))
	}
}

// requireChannelReadAccessForAddedIDs gates only the channels an update adds to a
// scheduled recap. Channels it already had are kept as they are: a read denial can be
// temporary (off the VPN, say), and every run checks each channel's access anyway, so
// editing just the schedule while one is denied must not drop it for good. Added
// channels the user can't read are left out, as on create; the update is refused only
// when nothing would remain.
func requireChannelReadAccessForAddedIDs(c *Context, existingIDs, channelIDs []string) (kept []string, ok bool) {
	var added []string
	for _, channelID := range channelIDs {
		if !slices.Contains(existingIDs, channelID) {
			added = append(added, channelID)
		}
	}
	if len(added) == 0 {
		return channelIDs, true
	}

	allowedAdded := c.App.FilterChannelIDsByReadAccess(c.AppContext, c.AppContext.Session().UserId, added)
	kept = make([]string, 0, len(channelIDs))
	for _, channelID := range channelIDs {
		if slices.Contains(existingIDs, channelID) || slices.Contains(allowedAdded, channelID) {
			kept = append(kept, channelID)
		}
	}
	if len(kept) == 0 {
		// Nothing survived, so the first added id is necessarily one of the denials;
		// running it back through the enforcement gate records the witness
		// SetPermissionError needs.
		requireChannelReadAccessByID(c, added[0])
		return nil, false
	}

	return kept, true
}
