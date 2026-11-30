// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

var validPluginIDRegex = regexp.MustCompile(`^[A-Za-z0-9_\-\.]+$`)

type PluginAuthHandoffData struct {
	UserID     string `json:"user_id"`
	SessionID  string `json:"session_id"`
	PluginID   string `json:"plugin_id"`
	TargetPath string `json:"target_path"`
}

func (a *App) CreatePluginAuthHandoff(rctx request.CTX, rawTargetPath string) (string, *model.AppError) {
	session := rctx.Session()
	if session == nil || session.UserId == "" || session.Id == "" {
		return "", model.NewAppError("CreatePluginAuthHandoff", "api.context.session_expired.app_error", nil, "", http.StatusUnauthorized)
	}

	if appErr := a.MFARequired(rctx, http.MethodGet); appErr != nil {
		return "", appErr
	}

	if rawTargetPath == "" || !strings.HasPrefix(rawTargetPath, "/") || strings.HasPrefix(rawTargetPath, "//") || strings.ContainsAny(rawTargetPath, "\\\r\n\x00") {
		return "", model.NewAppError("CreatePluginAuthHandoff", "app.plugin_auth_handoff.invalid_target.app_error", nil, "", http.StatusBadRequest)
	}

	parsedURL, err := url.Parse(rawTargetPath)
	if err != nil || parsedURL.Scheme != "" || parsedURL.Host != "" || parsedURL.Opaque != "" {
		return "", model.NewAppError("CreatePluginAuthHandoff", "app.plugin_auth_handoff.invalid_target.app_error", nil, "", http.StatusBadRequest)
	}

	subpath, err := utils.GetSubpathFromConfig(a.Config())
	if err != nil {
		return "", model.NewAppError("CreatePluginAuthHandoff", "app.plugin_auth_handoff.create.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	pluginRelativePath := parsedURL.Path
	if subpath != "/" && strings.HasPrefix(pluginRelativePath, subpath+"/") {
		pluginRelativePath = strings.TrimPrefix(pluginRelativePath, subpath)
	}

	hadTrailingSlash := strings.HasSuffix(pluginRelativePath, "/")
	cleanedPath := path.Clean(pluginRelativePath)
	if !strings.HasPrefix(cleanedPath, "/plugins/") {
		return "", model.NewAppError("CreatePluginAuthHandoff", "app.plugin_auth_handoff.invalid_target.app_error", nil, "", http.StatusBadRequest)
	}

	rest := strings.TrimPrefix(cleanedPath, "/plugins/")
	pluginID, _, _ := strings.Cut(rest, "/")
	if pluginID == "" || !validPluginIDRegex.MatchString(pluginID) {
		return "", model.NewAppError("CreatePluginAuthHandoff", "app.plugin_auth_handoff.invalid_target.app_error", nil, "", http.StatusBadRequest)
	}

	pluginsEnv := a.GetPluginsEnvironment()
	if pluginsEnv == nil {
		return "", model.NewAppError("CreatePluginAuthHandoff", "app.plugin.disabled.app_error", nil, "", http.StatusNotImplemented)
	}
	if _, hookErr := pluginsEnv.HooksForPlugin(pluginID); hookErr != nil {
		return "", model.NewAppError("CreatePluginAuthHandoff", "app.plugin_auth_handoff.plugin_not_found.app_error", nil, "", http.StatusNotFound).Wrap(hookErr)
	}

	targetPath := cleanedPath
	if subpath != "/" {
		targetPath = path.Join(subpath, cleanedPath)
	}
	if hadTrailingSlash && !strings.HasSuffix(targetPath, "/") {
		targetPath += "/"
	}
	if parsedURL.RawQuery != "" {
		targetPath += "?" + parsedURL.RawQuery
	}

	dataBytes, err := json.Marshal(PluginAuthHandoffData{
		UserID:     session.UserId,
		SessionID:  session.Id,
		PluginID:   pluginID,
		TargetPath: targetPath,
	})
	if err != nil {
		return "", model.NewAppError("CreatePluginAuthHandoff", "app.plugin_auth_handoff.create.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	token := model.NewToken(model.TokenTypePluginAuthHandoff, string(dataBytes))
	if err := a.Srv().Store().Token().Save(token); err != nil {
		return "", model.NewAppError("CreatePluginAuthHandoff", "app.plugin_auth_handoff.create.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return token.Token, nil
}

func (a *App) ExchangePluginAuthHandoff(rctx request.CTX, handoffToken string) (string, *PluginAuthHandoffData, *model.AppError) {
	if handoffToken == "" {
		return "", nil, model.NewAppError("ExchangePluginAuthHandoff", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	consumed, appErr := a.ConsumeTokenOnce(model.TokenTypePluginAuthHandoff, handoffToken)
	if appErr != nil {
		return "", nil, model.NewAppError("ExchangePluginAuthHandoff", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized).Wrap(appErr)
	}

	if consumed.IsExpired() {
		return "", nil, model.NewAppError("ExchangePluginAuthHandoff", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	var data PluginAuthHandoffData
	if err := json.Unmarshal([]byte(consumed.Extra), &data); err != nil {
		return "", nil, model.NewAppError("ExchangePluginAuthHandoff", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized).Wrap(err)
	}

	session, sessionErr := a.GetSessionById(rctx, data.SessionID)
	if sessionErr != nil || session.IsExpired() || session.UserId != data.UserID {
		return "", nil, model.NewAppError("ExchangePluginAuthHandoff", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	user, userErr := a.GetUser(rctx, data.UserID)
	if userErr != nil || user.DeleteAt != 0 {
		return "", nil, model.NewAppError("ExchangePluginAuthHandoff", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	cookieBytes, err := json.Marshal(PluginAuthHandoffData{
		UserID:    data.UserID,
		SessionID: data.SessionID,
		PluginID:  data.PluginID,
	})
	if err != nil {
		return "", nil, model.NewAppError("ExchangePluginAuthHandoff", "app.plugin_auth_handoff.create.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	cookieToken := model.NewToken(model.TokenTypePluginAuthCookie, string(cookieBytes))
	if err := a.Srv().Store().Token().Save(cookieToken); err != nil {
		return "", nil, model.NewAppError("ExchangePluginAuthHandoff", "app.plugin_auth_handoff.create.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return cookieToken.Token, &data, nil
}

func (a *App) ValidatePluginAuthCookie(rctx request.CTX, cookieToken, pluginID string) (*model.Session, *model.AppError) {
	if cookieToken == "" || pluginID == "" {
		return nil, model.NewAppError("ValidatePluginAuthCookie", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	tok, err := a.Srv().Store().Token().GetByToken(cookieToken)
	if err != nil {
		return nil, model.NewAppError("ValidatePluginAuthCookie", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized).Wrap(err)
	}

	if tok.Type != model.TokenTypePluginAuthCookie || tok.IsExpired() {
		return nil, model.NewAppError("ValidatePluginAuthCookie", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	var data PluginAuthHandoffData
	if err := json.Unmarshal([]byte(tok.Extra), &data); err != nil || data.PluginID != pluginID {
		return nil, model.NewAppError("ValidatePluginAuthCookie", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	session, sessionErr := a.GetSessionById(rctx, data.SessionID)
	if sessionErr != nil || session.IsExpired() || session.UserId != data.UserID {
		return nil, model.NewAppError("ValidatePluginAuthCookie", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	return session, nil
}
