// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"net/http"
	"path"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

func (w *Web) InitPluginAuthHandoff() {
	w.MainRouter.Handle("/auth/plugin_handoff", w.APIHandler(pluginAuthHandoff)).Methods(http.MethodGet)
}

func pluginAuthHandoff(c *Context, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")

	if c.App.Srv().RateLimiter != nil {
		rateLimitKey := c.App.Srv().RateLimiter.GenerateKey(r)
		if c.App.Srv().RateLimiter.RateLimitWriter(r.Context(), rateLimitKey, w) {
			return
		}
	}

	handoffToken := r.URL.Query().Get("token")
	cookieToken, data, appErr := c.App.ExchangePluginAuthHandoff(c.AppContext, handoffToken)
	if appErr != nil {
		utils.RenderWebAppError(c.App.Config(), w, r, appErr, c.App.AsymmetricSigningKey())
		return
	}

	subpath, err := utils.GetSubpathFromConfig(c.App.Config())
	if err != nil {
		utils.RenderWebAppError(c.App.Config(), w, r, model.NewAppError("pluginAuthHandoff", "app.plugin_auth_handoff.create.app_error", nil, "", http.StatusInternalServerError).Wrap(err), c.App.AsymmetricSigningKey())
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     model.SessionCookiePluginAuth,
		Value:    cookieToken,
		Path:     path.Join(subpath, "plugins", data.PluginID),
		Domain:   c.App.GetCookieDomain(),
		MaxAge:   int(model.PluginAuthCookieExpiryTime / 1000),
		Expires:  time.Now().Add(time.Duration(model.PluginAuthCookieExpiryTime) * time.Millisecond),
		HttpOnly: true,
		Secure:   app.GetProtocol(r) == "https",
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, data.TargetPath, http.StatusFound)
}
