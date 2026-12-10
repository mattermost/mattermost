// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

func (api *API) InitSignInLog() {
	api.BaseRoutes.APIRoot.Handle("/auth/signin_log", api.APISessionRequired(getSignInLog)).Methods(http.MethodGet)
	api.BaseRoutes.Users.Handle("/{user_id:[A-Za-z0-9]+}/signin_log", api.APISessionRequired(getUserSignInLog)).Methods(http.MethodGet)
	api.BaseRoutes.APIRoot.Handle("/auth/openid/id_token_warnings", api.APISessionRequired(getOIDCIDTokenWarnings)).Methods(http.MethodGet)
}

func parseSignInLogFilter(r *http.Request) (*model.SignInEventFilter, *model.AppError) {
	q := r.URL.Query()
	filter := &model.SignInEventFilter{
		UserId:       q.Get("user_id"),
		EventType:    q.Get("event_type"),
		Result:       q.Get("result"),
		PolicyId:     q.Get("policy_id"),
		ProviderId:   q.Get("provider_id"),
		IdTokenCheck: q.Get("id_token_check"),
	}
	if v := q.Get("since"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return nil, model.NewAppError("parseSignInLogFilter", "api.context.invalid_url_param.app_error", map[string]any{"Name": "since"}, "", http.StatusBadRequest)
		}
		filter.Since = n
	}
	if v := q.Get("until"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return nil, model.NewAppError("parseSignInLogFilter", "api.context.invalid_url_param.app_error", map[string]any{"Name": "until"}, "", http.StatusBadRequest)
		}
		filter.Until = n
	}
	if v := q.Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return nil, model.NewAppError("parseSignInLogFilter", "api.context.invalid_url_param.app_error", map[string]any{"Name": "page"}, "", http.StatusBadRequest)
		}
		filter.Page = n
	}
	if v := q.Get("per_page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return nil, model.NewAppError("parseSignInLogFilter", "api.context.invalid_url_param.app_error", map[string]any{"Name": "per_page"}, "", http.StatusBadRequest)
		}
		filter.PerPage = n
	}
	return filter, nil
}

func serveSignInLog(c *Context, w http.ResponseWriter, r *http.Request, filter *model.SignInEventFilter) {
	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleReadAuthenticationSignInLog) {
		c.SetPermissionError(model.PermissionSysconsoleReadAuthenticationSignInLog)
		return
	}

	q := r.URL.Query()
	format := q.Get("format")
	isExport := format == "csv" || q.Get("export") == "true"
	if format != "" && format != "json" && format != "csv" {
		c.SetInvalidURLParam("format")
		return
	}

	var auditRec *model.AuditRecord
	if isExport {
		auditRec = c.MakeAuditRecord(model.AuditEventExportSignInLog, model.AuditStatusFail)
		defer c.LogAuditRec(auditRec)
		model.AddEventParameterToAuditRec(auditRec, "format", format)
		model.AddEventParameterToAuditRec(auditRec, "user_id", filter.UserId)
	}

	events, err := c.App.GetSignInEvents(filter)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if auditRec != nil {
		auditRec.Success()
		model.AddEventParameterToAuditRec(auditRec, "count", len(events))
	}

	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="signin_log.csv"`)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{
			"id", "create_at", "last_at", "count", "event_type", "result", "reason",
			"user_id", "session_id", "provider_id", "mfa_method", "credential_type",
			"id_token_check", "client_type", "ip_address", "policy_id",
		})
		for _, e := range events {
			_ = cw.Write([]string{
				e.Id,
				time.UnixMilli(e.CreateAt).UTC().Format(time.RFC3339),
				time.UnixMilli(e.LastAt).UTC().Format(time.RFC3339),
				strconv.Itoa(e.Count),
				e.EventType,
				e.Result,
				e.Reason,
				e.UserId,
				e.SessionId,
				e.ProviderId,
				e.MfaMethod,
				e.CredentialType,
				e.IdTokenCheck,
				e.ClientType,
				e.IpAddress,
				e.PolicyId,
			})
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			c.Logger.Warn("Error writing sign-in log CSV", mlog.Err(err))
		}
		return
	}

	if events == nil {
		events = []*model.SignInEvent{}
	}
	if err := json.NewEncoder(w).Encode(events); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getSignInLog(c *Context, w http.ResponseWriter, r *http.Request) {
	filter, appErr := parseSignInLogFilter(r)
	if appErr != nil {
		c.Err = appErr
		return
	}
	serveSignInLog(c, w, r, filter)
}

func getUserSignInLog(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireUserId()
	if c.Err != nil {
		return
	}
	filter, appErr := parseSignInLogFilter(r)
	if appErr != nil {
		c.Err = appErr
		return
	}
	filter.UserId = c.Params.UserId
	serveSignInLog(c, w, r, filter)
}

func getOIDCIDTokenWarnings(c *Context, w http.ResponseWriter, r *http.Request) {
	session := *c.AppContext.Session()
	if !c.App.SessionHasPermissionTo(session, model.PermissionSysconsoleReadAuthenticationOpenid) &&
		!c.App.SessionHasPermissionTo(session, model.PermissionSysconsoleReadAuthenticationSignInLog) {
		c.SetPermissionError(model.PermissionSysconsoleReadAuthenticationOpenid)
		return
	}

	service := r.URL.Query().Get("service")
	stats, err := c.App.GetOIDCIDTokenWarnings(service)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(stats); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}
