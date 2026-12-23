// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"net/http"
	"strconv"

	"github.com/gorilla/websocket"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

const (
	connectionIDParam      = "connection_id"
	sequenceNumberParam    = "sequence_number"
	postedAckParam         = "posted_ack"
	disconnectErrCodeParam = "disconnect_err_code"

	clientPingTimeoutErrCode      = 4000
	clientSequenceMismatchErrCode = 4001
)

// normalizeDisconnectErrCode returns the canonical form of a valid websocket
// close code, or an empty string if the code is not supported
func normalizeDisconnectErrCode(errCode string) string {
	code, err := strconv.Atoi(errCode)
	if err != nil {
		return ""
	}

	// We only support the standard close codes between
	// 1000 and 1016, and a few custom application codes
	if (code < 1000 || code > 1016) &&
		code != clientPingTimeoutErrCode &&
		code != clientSequenceMismatchErrCode {
		return ""
	}

	return strconv.Itoa(code)
}

func (api *API) InitWebSocket() {
	// Optionally supports a trailing slash
	api.BaseRoutes.APIRoot.Handle("/{websocket:websocket(?:\\/)?}", api.APIHandlerTrustRequester(connectWebSocket)).Methods(http.MethodGet)
}

func connectWebSocket(c *Context, w http.ResponseWriter, r *http.Request) {
	// ProcessSessionAttributesRequest runs in web.Handler before this handler and may
	// have revoked the session on a device ID mismatch (leaving no request attributes).
	if token := c.AppContext.Session().Token; token != "" &&
		*c.App.Config().AccessControlSettings.EnforceDeviceIDConsistency &&
		app.RequestSessionAttributes(c.AppContext) == nil {
		if _, err := c.App.GetSession(token); err != nil {
			c.Err = err
			return
		}
	}

	if c.App.Srv().IsDraining() {
		c.Err = model.NewAppError("connect", "api.web_socket.connect.draining.app_error", nil, "server is shutting down", http.StatusServiceUnavailable)
		return
	}

	upgrader := websocket.Upgrader{
		ReadBufferSize:  model.SocketMaxMessageSizeKb,
		WriteBufferSize: model.SocketMaxMessageSizeKb,
		CheckOrigin:     c.App.OriginChecker(),
	}

	// The upgrade writes only the headers that it is given.
	span := tracing.SpanFromContext(c.AppContext.Context())
	var upgradeHeader http.Header
	if span.Sampled() {
		upgradeHeader = http.Header{tracing.HeaderTraceID: {span.TraceID()}}
	}

	ws, err := upgrader.Upgrade(w, r, upgradeHeader)
	if err != nil {
		params := map[string]any{
			"BlockedOrigin": r.Header.Get("Origin"),
		}
		c.Err = model.NewAppError("connect", "api.web_socket.connect.upgrade.app_error", params, "", http.StatusBadRequest).Wrap(err)
		return
	}
	span.SetHTTPStatus(http.StatusSwitchingProtocols)

	// We initialize webconn with all the necessary data.
	// If the queues are empty, they are initialized in the constructor.
	cfg := &platform.WebConnConfig{
		WebSocket:                ws,
		Session:                  *c.AppContext.Session(),
		TFunc:                    c.AppContext.T,
		Locale:                   "",
		Active:                   true,
		PostedAck:                r.URL.Query().Get(postedAckParam) == "true",
		RemoteAddress:            c.AppContext.IPAddress(),
		XForwardedFor:            c.AppContext.XForwardedFor(),
		RequestSessionAttributes: app.RequestSessionAttributes(c.AppContext),
	}

	if c.AppContext.Session().UserId == "" {
		// The handler blocks in wc.Pump() for the connection's lifetime, so r and
		// c.AppContext remain valid when the authentication challenge arrives.
		cfg.ResolveRequestAttributes = func(session *model.Session) *platform.RequestSessionAttributes {
			return app.RequestSessionAttributes(c.App.ProcessSessionAttributesRequest(c.AppContext.WithSession(session), r))
		}
	}

	cfg.DisconnectErrCode = normalizeDisconnectErrCode(r.URL.Query().Get(disconnectErrCodeParam))

	// The WebSocket upgrade request coming from mobile is missing the
	// user agent so we need to fallback on the session's metadata.
	if c.AppContext.Session().IsMobileApp() {
		cfg.OriginClient = "mobile"
	} else {
		cfg.OriginClient = string(utils.GetOriginClient(r))
	}

	cfg.ConnectionID = r.URL.Query().Get(connectionIDParam)
	if cfg.ConnectionID == "" || c.AppContext.Session().UserId == "" {
		// If not present, we assume client is not capable yet, or it's a fresh connection.
		// We just create a new ID.
		cfg.ConnectionID = model.NewId()
		// In case of fresh connection id, sequence number is already zero.
	} else {
		cfg, err = c.App.Srv().Platform().PopulateWebConnConfig(c.AppContext.Session(), cfg, r.URL.Query().Get(sequenceNumberParam))
		if err != nil {
			c.Logger.Error("Error while populating webconn config", mlog.String("id", r.URL.Query().Get(connectionIDParam)), mlog.Err(err))
			ws.Close()
			return
		}
	}

	wc := c.App.Srv().Platform().NewWebConn(cfg, c.App, c.App.Srv().Channels())
	if c.AppContext.Session().UserId != "" {
		err = c.App.Srv().Platform().HubRegister(wc)
		if err != nil {
			c.Logger.Error("Error while registering to hub", mlog.String("id", r.URL.Query().Get(connectionIDParam)), mlog.Err(err))
			ws.Close()
			return
		}
	}

	c.App.Srv().Platform().Tracing().SetSession(span, c.AppContext.Session())
	// Pump returns when the connection closes, which can take days.
	span.End()
	wc.Pump()
}
