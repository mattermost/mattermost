// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"crypto/subtle"
	"encoding/json"
	"math"
	"net/http"
	"strconv"

	"github.com/throttled/throttled/v2"
	"github.com/throttled/throttled/v2/store/memstore"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
)

const (
	pluginAuthHandoffRateLimitPerMin    = 10
	pluginAuthHandoffRateLimitMaxBurst  = 5
	pluginAuthHandoffRateLimitStoreSize = 10000
)

type pluginAuthHandoffRequest struct {
	TargetPath string `json:"target_path"`
}

type pluginAuthHandoffResponse struct {
	Token string `json:"token"`
	Code  string `json:"code"`
}

func (api *API) InitPluginAuthHandoff() {
	rateLimiter := newPluginAuthHandoffRateLimiter(api.srv.Log())
	api.BaseRoutes.Users.Handle("/me/plugin_auth_handoff", api.APISessionRequired(makeCreatePluginAuthHandoffHandler(rateLimiter))).Methods(http.MethodPost)
}

func newPluginAuthHandoffRateLimiter(logger mlog.LoggerIFace) *throttled.GCRARateLimiterCtx {
	memStore, err := memstore.NewCtx(pluginAuthHandoffRateLimitStoreSize)
	if err != nil {
		logger.Error("Failed to initialize plugin auth handoff rate limit store", mlog.Err(err))
		return nil
	}

	limiter, err := throttled.NewGCRARateLimiterCtx(memStore, throttled.RateQuota{
		MaxRate:  throttled.PerMin(pluginAuthHandoffRateLimitPerMin),
		MaxBurst: pluginAuthHandoffRateLimitMaxBurst - 1,
	})
	if err != nil {
		logger.Error("Failed to initialize plugin auth handoff rate limiter", mlog.Err(err))
		return nil
	}

	return limiter
}

func makeCreatePluginAuthHandoffHandler(rateLimiter *throttled.GCRARateLimiterCtx) handlerFunc {
	return func(c *Context, w http.ResponseWriter, r *http.Request) {
		auditRec := c.MakeAuditRecord(model.AuditEventCreatePluginAuthHandoff, model.AuditStatusFail)
		defer c.LogAuditRec(auditRec)

		if !c.App.Config().FeatureFlags.PluginAuthHandoff {
			c.Err = model.NewAppError("createPluginAuthHandoff", "api.user.plugin_auth_handoff.disabled.app_error", nil, "", http.StatusNotImplemented)
			return
		}

		session := c.AppContext.Session()
		if session == nil || session.UserId == "" || session.IsIntegration() || session.Props[model.SessionPropType] != "" || session.Local {
			c.Err = model.NewAppError("createPluginAuthHandoff", "api.user.plugin_auth_handoff.real_session_required.app_error", nil, "", http.StatusForbidden)
			return
		}

		// Require an explicit X-CSRF-Token matching the session CSRF secret for
		// cookie-authenticated calls regardless of ExperimentalStrictCSRFEnforcement.
		if _, tokenLocation := app.ParseAuthTokenFromRequest(r); tokenLocation == app.TokenLocationCookie {
			csrfHeader := r.Header.Get(model.HeaderCsrfToken)
			if csrfHeader == "" || subtle.ConstantTimeCompare([]byte(csrfHeader), []byte(session.GetCSRF())) != 1 {
				c.Err = model.NewAppError("createPluginAuthHandoff", "api.context.session_expired.app_error", nil, "Appears to be a CSRF attempt", http.StatusUnauthorized)
				return
			}
		}

		if rateLimiter != nil {
			limited, rlCtx, err := rateLimiter.RateLimitCtx(r.Context(), session.UserId, 1)
			if err != nil {
				c.Logger.Error("Failed to evaluate plugin auth handoff rate limit", mlog.Err(err))
			} else {
				if rlCtx.Limit >= 0 {
					w.Header().Set("X-RateLimit-Limit", strconv.Itoa(rlCtx.Limit))
				}
				if rlCtx.Remaining >= 0 {
					w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(rlCtx.Remaining))
				}
				if rlCtx.ResetAfter >= 0 {
					w.Header().Set("X-RateLimit-Reset", strconv.Itoa(int(math.Ceil(rlCtx.ResetAfter.Seconds()))))
				}
				if rlCtx.RetryAfter >= 0 {
					w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rlCtx.RetryAfter.Seconds()))))
				}
				if limited {
					c.Err = model.NewAppError("createPluginAuthHandoff", "api.user.plugin_auth_handoff.rate_limited.app_error", nil, "", http.StatusTooManyRequests)
					return
				}
			}
		}

		var req pluginAuthHandoffRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			c.SetInvalidParamWithErr("target_path", err)
			return
		}
		if req.TargetPath == "" {
			c.SetInvalidParam("target_path")
			return
		}
		auditRec.AddEventParameter("target_path", app.PluginHandoffAuditTargetPath(req.TargetPath))

		user, appErr := c.App.GetUser(c.AppContext, session.UserId)
		if appErr != nil {
			c.Err = appErr
			return
		}
		if user.IsBot {
			c.Err = model.NewAppError("createPluginAuthHandoff", "api.user.plugin_auth_handoff.real_session_required.app_error", nil, "", http.StatusForbidden)
			return
		}

		token, normalizedPath, createErr := c.App.CreatePluginAuthHandoffToken(c.AppContext, user, req.TargetPath)
		if createErr != nil {
			c.Err = model.AsAppError(createErr)
			return
		}
		auditTargetPath := app.PluginHandoffAuditTargetPath(normalizedPath)
		auditRec.AddEventParameter("target_path", auditTargetPath)

		auditRec.Success()
		c.LogAudit("target_path=" + auditTargetPath)

		w.Header().Set("Cache-Control", "no-store")
		if err := json.NewEncoder(w).Encode(pluginAuthHandoffResponse{Token: token.Token, Code: app.PluginAuthHandoffTokenCode(token)}); err != nil {
			c.Logger.Warn("Error while writing plugin auth handoff response", mlog.Err(err))
		}
	}
}
