// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"github.com/vmihailenco/msgpack/v5/msgpcode"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store/sqlstore"
)

const (
	sendQueueSize                  = 256
	sendSlowWarn                   = (sendQueueSize * 50) / 100
	sendFullWarn                   = (sendQueueSize * 95) / 100
	writeWaitTime                  = 30 * time.Second
	pongWaitTime                   = 100 * time.Second
	pingInterval                   = (pongWaitTime * 6) / 10
	authCheckInterval              = 5 * time.Second
	webConnMemberCacheTime         = 1000 * 60 * 30 // 30 minutes
	webConnViewRestrictionsTime    = 1000 * 30      // 30 seconds
	deadQueueSize                  = 128            // Approximated from /proc/sys/net/core/wmem_default / 2048 (avg msg size)
	websocketSuppressWarnThreshold = time.Minute
)

const (
	reconnectFound    = "success"
	reconnectNotFound = "failure"
	reconnectLossless = "lossless"
)

const (
	// reconnectFailureOldConnStillOpen means the old connection is still considered active,
	// usually because its network vanished and the server is waiting out its pong deadline.
	reconnectFailureOldConnStillOpen = "old_conn_still_open"

	// reconnectFailureMissedEventsEvicted means the old connection was found, but the events
	// the client missed have already been evicted from its dead queue.
	reconnectFailureMissedEventsEvicted = "missed_events_evicted"

	// reconnectFailureConnNotFound means no node has the old connection: it was reaped, its
	// node restarted, or its send queue overflowed while it was inactive.
	reconnectFailureConnNotFound = "conn_not_found"

	// reconnectFailureClusterLookupFailed means the other nodes could not be asked for the
	// old connection.
	reconnectFailureClusterLookupFailed = "cluster_lookup_failed"
)

const websocketMessagePluginPrefix = "custom_"

// UnsetPresenceIndicator is the value that gets set initially for active channel/
// thread/team. This is done to differentiate it from an explicitly set empty value.
const UnsetPresenceIndicator = "<>"

type pluginWSPostedHook struct {
	connectionID string
	userID       string
	req          *model.WebSocketRequest
}

// RequestSessionAttributes holds what a request offered for the session attributes that
// are taken from the request itself rather than from the session cache. The values are
// checked against the session attribute schema when a policy is evaluated, not when the
// request arrives, so a long-lived websocket connection follows schema changes.
type RequestSessionAttributes struct {
	// Platform is the session attribute platform the request came from.
	Platform string
	// ServerDerived are the IP address and user agent values, not yet validated.
	ServerDerived map[string]any
	// ProxyDeviceID is the proxy's device ID header, only recorded while that header is trusted.
	ProxyDeviceID string
}

type WebConnConfig struct {
	WebSocket                *websocket.Conn
	Session                  model.Session
	TFunc                    i18n.TranslateFunc
	Locale                   string
	ConnectionID             string
	Active                   bool
	ReuseCount               int
	OriginClient             string
	PostedAck                bool
	RemoteAddress            string
	XForwardedFor            string
	DisconnectErrCode        string
	RequestSessionAttributes *RequestSessionAttributes
	// ResolveRequestAttributes processes the upgrade request's session attributes
	// for the session an authentication challenge supplies. Only set when the
	// upgrade request had no session.
	ResolveRequestAttributes func(session *model.Session) *RequestSessionAttributes

	// These aren't necessary to be exported to api layer.
	sequence         int64
	activeQueue      chan model.WebSocketMessage
	deadQueue        []*model.WebSocketEvent
	deadQueuePointer int
}

// WebConn represents a single websocket connection to a user.
// It contains all the necessary state to manage sending/receiving data to/from
// a websocket.
type WebConn struct {
	sessionExpiresAt  int64 // This should stay at the top for 64-bit alignment of 64-bit words accessed atomically
	Platform          *PlatformService
	Suite             SuiteIFace
	HookRunner        HookRunner
	WebSocket         *websocket.Conn
	T                 i18n.TranslateFunc
	Locale            string
	Sequence          int64
	UserId            string
	PostedAck         bool
	DisconnectErrCode string
	// RequestSessionAttributes are the request-scoped session attribute inputs of the
	// websocket upgrade request.
	RequestSessionAttributes *RequestSessionAttributes
	resolveRequestAttributes func(session *model.Session) *RequestSessionAttributes

	allChannelMembers         channelSet
	lastAllChannelMembersTime int64
	// viewRestrictions caches which users this connection's user may see, so that
	// per-event visibility checks do not hit the database for every event.
	viewRestrictions        *model.ViewUsersRestrictions
	viewRestrictionChannels map[string]struct{}
	viewRestrictionsTime    int64
	lastUserActivityAt      int64
	send                    chan model.WebSocketMessage
	// deadQueue behaves like a queue of a finite size
	// which is used to store all messages that are sent via the websocket.
	// It basically acts as the user-space socket buffer, and is used
	// to resuscitate any messages that might have got lost when the connection is broken.
	// It is implemented by using a circular buffer to keep it fast.
	deadQueue []*model.WebSocketEvent
	// Pointer which indicates the next slot to insert.
	// It is only to be incremented during writing or clearing the queue.
	deadQueuePointer int
	// active indicates whether there is an open websocket connection attached
	// to this webConn or not.
	Active atomic.Bool

	sendClosed           atomic.Bool
	authChallengeHandled atomic.Bool
	closeCode            atomic.Int32

	// reuseCount indicates how many times this connection has been reused.
	// This is used to differentiate between a fresh connection and
	// a reused connection.
	// It's theoretically possible for this number to wrap around. But we
	// leave that as an edge-case.
	reuseCount   int
	sessionToken atomic.Value
	session      atomic.Pointer[webConnSession]
	sessionMeta  atomic.Pointer[webConnSessionMeta]
	connectionID atomic.Value

	// The client type behind the connection (i.e. web, desktop or mobile)
	originClient string
	// The remote address from the original HTTP Upgrade request
	remoteAddress string
	// The X-Forwarded-For HTTP header value from the origina HTTP Upgrade request
	xForwardedFor string

	activeChannelID                 atomic.Value
	activeTeamID                    atomic.Value
	activeRHSThreadChannelID        atomic.Value
	activeThreadViewThreadChannelID atomic.Value

	endWritePump chan struct{}
	pumpFinished chan struct{}
	pluginPosted chan pluginWSPostedHook

	// These counters are to suppress spammy websocket.slow
	// and websocket.full logs which happen continuously, if they
	// do happen. To improve the situation, we log them only once
	// per minute.
	lastLogTimeSlow time.Time
	lastLogTimeFull time.Time
}

// CheckConnResult indicates whether a connectionID was present in the hub or not.
// And if so, contains the active and dead queue details.
type CheckConnResult struct {
	ConnectionID     string
	UserID           string
	ActiveQueue      chan model.WebSocketMessage
	DeadQueue        []*model.WebSocketEvent
	DeadQueuePointer int
	ReuseCount       int
}

// PopulateWebConnConfig checks if the connection id already exists in the hub,
// and if so, accordingly populates the other fields of the webconn.
func (ps *PlatformService) PopulateWebConnConfig(s *model.Session, cfg *WebConnConfig, seqVal string) (*WebConnConfig, error) {
	if !model.IsValidId(cfg.ConnectionID) {
		return nil, fmt.Errorf("invalid connection id: %s", cfg.ConnectionID)
	}

	// Sequence_number must be sent with connection id.
	// A client must be either non-compliant or fully compliant.
	if seqVal == "" {
		return nil, errors.New("sequence number not present in websocket request")
	}

	seqNum, err := strconv.ParseInt(seqVal, 10, 0)
	if err != nil {
		return nil, fmt.Errorf("invalid sequence number %s in query param: %w", seqVal, err)
	}

	res, reason, isRemote := ps.CheckWebConn(s.UserId, cfg.ConnectionID, seqNum)
	if res == nil {
		ps.Log().Debug("Websocket resume failed, issuing new connection id",
			mlog.String("user_id", s.UserId),
			mlog.String("connection_id", cfg.ConnectionID),
			mlog.Int("sequence_number", seqNum),
			mlog.String("reason", reason),
			mlog.Bool("is_remote", isRemote),
			mlog.String("origin_client", cfg.OriginClient),
			mlog.String("disconnect_err_code", cfg.DisconnectErrCode))
		if m := ps.metricsIFace; m != nil {
			m.IncrementWebsocketReconnectEvent(reconnectNotFound, cfg.DisconnectErrCode, cfg.OriginClient)
			m.IncrementWebsocketReconnectFailure(reason, isRemote, cfg.DisconnectErrCode, cfg.OriginClient)
		}
		cfg.ConnectionID = model.NewId()
	} else {
		// Connection is present, we get the active queue, dead queue
		cfg.activeQueue = res.ActiveQueue
		cfg.deadQueue = res.DeadQueue
		cfg.deadQueuePointer = res.DeadQueuePointer
		cfg.Active = false
		cfg.ReuseCount = res.ReuseCount
		cfg.sequence = seqNum
	}
	return cfg, nil
}

// NewWebConn returns a new WebConn instance.
func (ps *PlatformService) NewWebConn(cfg *WebConnConfig, suite SuiteIFace, runner HookRunner) *WebConn {
	userID := cfg.Session.UserId
	session := cfg.Session
	if cfg.Session.UserId != "" {
		ps.Go(func() {
			ps.SetStatusOnline(userID, false)
			ps.UpdateLastActivityAtIfNeeded(session)
		})
	}

	// Disable TCP_NO_DELAY for higher throughput
	var tcpConn *net.TCPConn
	switch conn := cfg.WebSocket.UnderlyingConn().(type) {
	case *net.TCPConn:
		tcpConn = conn
	case *tls.Conn:
		newConn, ok := conn.NetConn().(*net.TCPConn)
		if ok {
			tcpConn = newConn
		}
	}

	if tcpConn != nil {
		err := tcpConn.SetNoDelay(false)
		if err != nil {
			ps.logger.Warn("Error in setting NoDelay socket opts", mlog.Err(err))
		}
	}

	if cfg.activeQueue == nil {
		cfg.activeQueue = make(chan model.WebSocketMessage, sendQueueSize)
	}

	if cfg.deadQueue == nil {
		cfg.deadQueue = make([]*model.WebSocketEvent, deadQueueSize)
	}

	wc := &WebConn{
		Platform:                 ps,
		Suite:                    suite,
		HookRunner:               runner,
		send:                     cfg.activeQueue,
		deadQueue:                cfg.deadQueue,
		deadQueuePointer:         cfg.deadQueuePointer,
		Sequence:                 cfg.sequence,
		WebSocket:                cfg.WebSocket,
		lastUserActivityAt:       model.GetMillis(),
		UserId:                   cfg.Session.UserId,
		T:                        cfg.TFunc,
		Locale:                   cfg.Locale,
		PostedAck:                cfg.PostedAck,
		DisconnectErrCode:        cfg.DisconnectErrCode,
		RequestSessionAttributes: cfg.RequestSessionAttributes,
		resolveRequestAttributes: cfg.ResolveRequestAttributes,
		reuseCount:               cfg.ReuseCount,
		endWritePump:             make(chan struct{}),
		pumpFinished:             make(chan struct{}),
		pluginPosted:             make(chan pluginWSPostedHook, 10),
		lastLogTimeSlow:          time.Now(),
		lastLogTimeFull:          time.Now(),
		originClient:             cfg.OriginClient,
		remoteAddress:            cfg.RemoteAddress,
		xForwardedFor:            cfg.XForwardedFor,
	}
	wc.Active.Store(cfg.Active)

	wc.SetSession(&cfg.Session)
	wc.SetSessionToken(cfg.Session.Token)
	wc.SetSessionExpiresAt(cfg.Session.ExpiresAt)
	wc.SetConnectionID(cfg.ConnectionID)
	// <> means unset. This is to differentiate from empty value.
	// Because we need to support mobile clients where the value might be unset.
	wc.SetActiveChannelID(UnsetPresenceIndicator)
	wc.SetActiveTeamID(UnsetPresenceIndicator)
	wc.SetActiveRHSThreadChannelID(UnsetPresenceIndicator)
	wc.SetActiveThreadViewThreadChannelID(UnsetPresenceIndicator)

	ps.Go(func() {
		runner.RunMultiHook(func(hooks plugin.Hooks, _ *model.Manifest) bool {
			hooks.OnWebSocketConnect(wc.GetConnectionID(), userID)
			return true
		}, plugin.OnWebSocketConnectID)
	})

	return wc
}

func (wc *WebConn) pluginPostedConsumer(wg *sync.WaitGroup) {
	defer wg.Done()

	for msg := range wc.pluginPosted {
		wc.HookRunner.RunMultiHook(func(hooks plugin.Hooks, _ *model.Manifest) bool {
			hooks.WebSocketMessageHasBeenPosted(msg.connectionID, msg.userID, msg.req)
			return true
		}, plugin.WebSocketMessageHasBeenPostedID)
	}
}

// Close closes the WebConn.
func (wc *WebConn) Close() {
	wc.WebSocket.Close()
	<-wc.pumpFinished
}

// CloseWithGoingAway sends a WebSocket close frame with status 1001 (Going Away)
// before closing the connection. If deadline is non-zero, the control-frame write
// is bounded by deadline (and skipped if deadline has already elapsed).
func (wc *WebConn) CloseWithGoingAway(deadline time.Time) {
	now := time.Now()
	writeDeadline := now.Add(time.Second)
	if !deadline.IsZero() && deadline.Before(writeDeadline) {
		writeDeadline = deadline
	}
	if deadline.IsZero() || writeDeadline.After(now) {
		msg := websocket.FormatCloseMessage(websocket.CloseGoingAway, "")
		if err := wc.WebSocket.WriteControl(websocket.CloseMessage, msg, writeDeadline); err != nil {
			wc.logSocketErr("websocket.WriteControl", err)
		}
	}
	wc.Close()
}

// GetSessionExpiresAt returns the time at which the session expires.
func (wc *WebConn) GetSessionExpiresAt() int64 {
	return atomic.LoadInt64(&wc.sessionExpiresAt)
}

// SetSessionExpiresAt sets the time at which the session expires.
func (wc *WebConn) SetSessionExpiresAt(v int64) {
	atomic.StoreInt64(&wc.sessionExpiresAt, v)
}

// GetSessionToken returns the session token of the connection.
func (wc *WebConn) GetSessionToken() string {
	return wc.sessionToken.Load().(string)
}

// SetSessionToken sets the session token of the connection.
func (wc *WebConn) SetSessionToken(v string) {
	wc.sessionToken.Store(v)
}

// SetConnectionID sets the connection id of the connection.
func (wc *WebConn) SetConnectionID(id string) {
	wc.connectionID.Store(id)
}

// GetConnectionID returns the connection id of the connection.
func (wc *WebConn) GetConnectionID() string {
	if wc.connectionID.Load() == nil {
		return ""
	}
	return wc.connectionID.Load().(string)
}

// SetActiveChannelID sets the active channel id of the connection.
func (wc *WebConn) SetActiveChannelID(id string) {
	wc.activeChannelID.Store(id)
}

// GetActiveChannelID returns the active channel id of the connection.
func (wc *WebConn) GetActiveChannelID() string {
	if wc.activeChannelID.Load() == nil {
		return UnsetPresenceIndicator
	}
	return wc.activeChannelID.Load().(string)
}

// SetActiveTeamID sets the active team id of the connection.
func (wc *WebConn) SetActiveTeamID(id string) {
	wc.activeTeamID.Store(id)
}

// GetActiveTeamID returns the active team id of the connection.
func (wc *WebConn) GetActiveTeamID() string {
	if wc.activeTeamID.Load() == nil {
		return UnsetPresenceIndicator
	}
	return wc.activeTeamID.Load().(string)
}

// GetActiveRHSThreadChannelID returns the channel id of the active thread of the connection.
func (wc *WebConn) GetActiveRHSThreadChannelID() string {
	if wc.activeRHSThreadChannelID.Load() == nil {
		return UnsetPresenceIndicator
	}
	return wc.activeRHSThreadChannelID.Load().(string)
}

// SetActiveRHSThreadChannelID sets the channel id of the active thread of the connection.
func (wc *WebConn) SetActiveRHSThreadChannelID(id string) {
	wc.activeRHSThreadChannelID.Store(id)
}

// GetActiveThreadViewThreadChannelID returns the channel id of the active thread of the connection.
func (wc *WebConn) GetActiveThreadViewThreadChannelID() string {
	if wc.activeThreadViewThreadChannelID.Load() == nil {
		return UnsetPresenceIndicator
	}
	return wc.activeThreadViewThreadChannelID.Load().(string)
}

// SetActiveThreadViewThreadChannelID sets the channel id of the active thread of the connection.
func (wc *WebConn) SetActiveThreadViewThreadChannelID(id string) {
	wc.activeThreadViewThreadChannelID.Store(id)
}

// isSet is a helper to check if a value is unset or not.
func (wc *WebConn) isSet(val string) bool {
	return val != UnsetPresenceIndicator
}

// webConnSession bundles the connection's session with the values that are derived
// from it and needed on every broadcast: the parsed role names and a request context
// carrying the session. They are computed once in SetSession instead of on every
// ShouldSendEvent call, which keeps the hub's per-connection filtering allocation-free.
// A bundle is immutable once stored; SetSession replaces it as a whole.
type webConnSession struct {
	session *model.Session
	// roles is session.GetUserRoles(), split once.
	roles []string
	// rctx is request.EmptyContext(logger).WithSession(session), built once.
	// request.Context is immutable (every With* method clones), so sharing it
	// across calls and goroutines is safe. It is shared by the hub goroutine
	// (ShouldSendEvent) and the readPump goroutine (IsAuthenticated) for the life
	// of the session, and its Session() returns an interior pointer into it, so
	// callees must treat rctx.Session() as read-only.
	rctx request.CTX
}

// GetSession returns the session of the connection. The returned session must not
// be mutated: it is a copy taken at SetSession time and is shared with the cached
// request context, so a write here would diverge from what Suite.MFARequired sees.
func (wc *WebConn) GetSession() *model.Session {
	if s := wc.session.Load(); s != nil {
		return s.session
	}
	return nil
}

type webConnSessionMeta struct {
	sessionID       string
	sessionPolicyID string
	signedInAt      int64
}

// SetSession sets the session of the connection.
func (wc *WebConn) SetSession(s *model.Session) {
	if s == nil {
		wc.session.Store(nil)
		return
	}

	s = s.DeepCopy()

	var logger mlog.LoggerIFace
	if wc.Platform != nil {
		logger = wc.Platform.logger
	}

	signedInAt := s.SignedInAt
	if signedInAt == 0 {
		signedInAt = s.CreateAt
	}
	wc.sessionMeta.Store(&webConnSessionMeta{
		sessionID:       s.Id,
		sessionPolicyID: s.SessionPolicyId,
		signedInAt:      signedInAt,
	})

	wc.session.Store(&webConnSession{
		session: s,
		roles:   s.GetUserRoles(),
		rctx:    request.EmptyContext(logger).WithSession(s),
	})
}

func (wc *WebConn) SessionID() string {
	if m := wc.sessionMeta.Load(); m != nil {
		return m.sessionID
	}
	return ""
}

func (wc *WebConn) SessionPolicyID() string {
	if m := wc.sessionMeta.Load(); m != nil {
		return m.sessionPolicyID
	}
	return ""
}

func (wc *WebConn) SignedInAt() int64 {
	if m := wc.sessionMeta.Load(); m != nil {
		return m.signedInAt
	}
	return 0
}

func (wc *WebConn) SetCloseCode(code int) {
	wc.closeCode.Store(int32(code))
}

// getSessionRoles returns the role names of the connection's session, parsed once at SetSession time.
// The slice is handed read-only to Suite.RolesGrantPermission on every call; implementations
// must not sort or append to it in place.
func (wc *WebConn) getSessionRoles() []string {
	if s := wc.session.Load(); s != nil {
		return s.roles
	}
	return nil
}

// Pump starts the WebConn instance. After this, the websocket
// is ready to send/receive messages.
func (wc *WebConn) Pump() {
	var wg sync.WaitGroup
	wg.Go(func() {
		wc.writePump()
	})

	wg.Add(1)
	go wc.pluginPostedConsumer(&wg)

	defer func() {
		close(wc.endWritePump)
		close(wc.pluginPosted)
		wg.Wait()
		wc.Platform.HubUnregister(wc)
		close(wc.pumpFinished)

		userID := wc.UserId
		wc.Platform.Go(func() {
			wc.HookRunner.RunMultiHook(func(hooks plugin.Hooks, _ *model.Manifest) bool {
				hooks.OnWebSocketDisconnect(wc.GetConnectionID(), userID)
				return true
			}, plugin.OnWebSocketDisconnectID)
		})
	}()

	wc.readPump()
}

func (wc *WebConn) readPump() {
	defer func() {
		if metrics := wc.Platform.metricsIFace; metrics != nil {
			metrics.DecrementHTTPWebSockets(wc.originClient)
		}
		wc.WebSocket.Close()
	}()
	if metrics := wc.Platform.metricsIFace; metrics != nil {
		metrics.IncrementHTTPWebSockets(wc.originClient)
	}

	wc.WebSocket.SetReadLimit(model.SocketMaxMessageSizeKb)
	err := wc.WebSocket.SetReadDeadline(time.Now().Add(pongWaitTime))
	if err != nil {
		wc.logSocketErr("websocket.SetReadDeadline", err)
		return
	}
	wc.WebSocket.SetPongHandler(func(string) error {
		if err := wc.WebSocket.SetReadDeadline(time.Now().Add(pongWaitTime)); err != nil {
			return err
		}
		if wc.IsBasicAuthenticated() {
			userID := wc.UserId
			wc.Platform.Go(func() {
				wc.Platform.SetStatusAwayIfNeeded(userID, false)
			})
		}
		return nil
	})

	for {
		msgType, rd, err := wc.WebSocket.NextReader()
		if err != nil {
			wc.logSocketErr("websocket.NextReader", err)
			return
		}

		authenticated := wc.IsAuthenticated()

		// Reject binary frames from unauthenticated connections. See MM-68222.
		if msgType != websocket.TextMessage && !authenticated {
			wc.logSocketErr("websocket.UnauthBinary", errors.New("binary frames require authentication"))
			return
		}

		var limits *frameLimits
		if wc.Platform.Config().FeatureFlags.WebSocketFrameLimits {
			limits = &unauthenticatedFrameLimits
			if authenticated {
				limits = &authenticatedFrameLimits
			}
		}

		var req model.WebSocketRequest
		if msgType == websocket.TextMessage {
			err = decodeTextRequest(rd, &req, limits)
		} else {
			err = decodeBinaryRequest(rd, &req, limits)
		}
		if err != nil {
			wc.logDecodeErr(authenticated, err)
			return
		}

		// Messages which actions are prefixed with the plugin prefix
		// should only be dispatched to the plugins
		if !strings.HasPrefix(req.Action, websocketMessagePluginPrefix) {
			wc.Platform.WebSocketRouter.ServeWebSocket(wc, &req)
		}

		// Don't pass the request to plugins when none implements the hook, or
		// when the connection hadn't authenticated before this frame arrived.
		// A plugin would get an empty user ID it can't act on, and an
		// authentication challenge would give every plugin the session token.
		if limits != nil && (!authenticated || !wc.hasWebSocketMessageHooks()) {
			continue
		}

		clonedReq, err := req.Clone()
		if err != nil {
			wc.logSocketErr("websocket.cloneRequest", err)
			continue
		}

		if session := wc.GetSession(); session != nil {
			clonedReq.Session.Id = session.Id
		}

		if clonedReq.Data == nil {
			clonedReq.Data = map[string]any{}
		}
		clonedReq.Data[model.WebSocketRemoteAddr] = wc.remoteAddress
		clonedReq.Data[model.WebSocketXForwardedFor] = wc.xForwardedFor

		wc.pluginPosted <- pluginWSPostedHook{wc.GetConnectionID(), wc.UserId, clonedReq}
	}
}

func (wc *WebConn) hasWebSocketMessageHooks() bool {
	if wc.HookRunner == nil {
		return false
	}
	env := wc.HookRunner.GetPluginsEnvironment()
	return env != nil && env.HasPluginImplementing(plugin.WebSocketMessageHasBeenPostedID)
}

// frameLimits bounds the structure of a websocket request, whichever encoding
// it uses. A token is a value, a map key, or the opening of a map or array.
type frameLimits struct {
	depth  int
	tokens int
}

// The only request a client sends before authenticating is the authentication
// challenge, which nests two deep and holds fewer than ten tokens. The largest
// request core clients and pre-packaged plugins send after authenticating is
// get_statuses_by_ids, which nests three deep and, within the frame size limit,
// holds under 300 tokens.
var (
	unauthenticatedFrameLimits = frameLimits{depth: 4, tokens: 32}
	authenticatedFrameLimits   = frameLimits{depth: 16, tokens: 512}
)

var (
	errFrameTooLarge      = errors.New("websocket frame exceeds max size")
	errFrameTooDeep       = errors.New("websocket frame exceeds max nesting depth")
	errFrameTooManyTokens = errors.New("websocket frame exceeds max token count")
	errFrameExtension     = errors.New("websocket frame contains a msgpack extension value")
)

func isFrameLimitError(err error) bool {
	return errors.Is(err, errFrameTooLarge) ||
		errors.Is(err, errFrameTooDeep) ||
		errors.Is(err, errFrameTooManyTokens) ||
		errors.Is(err, errFrameExtension)
}

// logDecodeErr logs a frame that could not be decoded. A frame an authenticated
// client sends past the limits most likely comes from a client or plugin that
// needs more room, so it is logged where an admin will see it, and the client
// is told why it is being disconnected.
func (wc *WebConn) logDecodeErr(authenticated bool, err error) {
	if !authenticated || !isFrameLimitError(err) {
		wc.logSocketErr("websocket.Decode", err)
		return
	}

	wc.Platform.logger.Warn("Rejected websocket frame exceeding limits; disable the WebSocketFrameLimits feature flag if a legitimate client is affected",
		mlog.String("user_id", wc.UserId),
		mlog.String("conn_id", wc.GetConnectionID()),
		mlog.String("origin_client", wc.originClient),
		mlog.Err(err))

	msg := websocket.FormatCloseMessage(websocket.ClosePolicyViolation, err.Error())
	if writeErr := wc.WebSocket.WriteControl(websocket.CloseMessage, msg, time.Now().Add(time.Second)); writeErr != nil {
		wc.logSocketErr("websocket.WriteControl", writeErr)
	}
}

// framePool holds buffers one byte larger than the max frame size, so a
// completely filled buffer means the frame is too large.
var framePool = sync.Pool{
	New: func() any {
		b := make([]byte, model.SocketMaxMessageSizeKb+1)
		return &b
	},
}

func readFrame(rd io.Reader, buf []byte) ([]byte, error) {
	n, err := io.ReadFull(rd, buf)
	switch {
	case err == nil:
		return nil, errFrameTooLarge
	case err != io.EOF && err != io.ErrUnexpectedEOF:
		return nil, err
	}
	return buf[:n], nil
}

// decodeTextRequest decodes a text frame as JSON. With limits, it reads the
// frame into memory and walks its structure first. Decoded strings are copies,
// so they do not share the pooled buffer.
func decodeTextRequest(rd io.Reader, req *model.WebSocketRequest, limits *frameLimits) error {
	if limits == nil {
		return json.NewDecoder(rd).Decode(req)
	}

	bp := framePool.Get().(*[]byte)
	defer framePool.Put(bp)

	frame, err := readFrame(rd, *bp)
	if err != nil {
		return err
	}

	if err := checkJSONStructure(frame, limits); err != nil {
		return err
	}

	return json.NewDecoder(bytes.NewReader(frame)).Decode(req)
}

// checkJSONStructure walks the first JSON value in frame, the one Decode
// reads, and enforces limits on it.
func checkJSONStructure(frame []byte, limits *frameLimits) error {
	dec := json.NewDecoder(bytes.NewReader(frame))
	depth, tokens := 0, 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return err
		}

		switch tok {
		case json.Delim('}'), json.Delim(']'):
			depth--
		case json.Delim('{'), json.Delim('['):
			depth++
			if depth > limits.depth {
				return errFrameTooDeep
			}
			fallthrough
		default:
			tokens++
			if tokens > limits.tokens {
				return errFrameTooManyTokens
			}
		}

		if depth == 0 {
			return nil
		}
	}
}

// decodeBinaryRequest reads a binary frame into memory and walks its structure
// before decoding it, so that the lengths its headers declare are matched
// against the bytes the frame carries. With limits, the walk also enforces them.
func decodeBinaryRequest(rd io.Reader, req *model.WebSocketRequest, limits *frameLimits) error {
	bp := framePool.Get().(*[]byte)
	defer framePool.Put(bp)

	frame, err := readFrame(rd, *bp)
	if err != nil {
		return err
	}

	r := bytes.NewReader(frame)
	if limits == nil {
		err = msgpack.NewDecoder(r).Skip()
	} else {
		tokens := 0
		err = checkMsgpackValue(msgpack.NewDecoder(r), r, 1, &tokens, limits)
	}
	if err != nil {
		return err
	}

	return msgpack.NewDecoder(bytes.NewReader(frame)).Decode(req)
}

// checkMsgpackValue walks the next msgpack value read by dec, which sits at the
// given nesting depth, and enforces limits on it. r is the reader dec reads
// from directly, so its length is the bytes left to walk.
func checkMsgpackValue(dec *msgpack.Decoder, r *bytes.Reader, depth int, tokens *int, limits *frameLimits) error {
	*tokens++
	if *tokens > limits.tokens {
		return errFrameTooManyTokens
	}

	c, err := dec.PeekCode()
	if err != nil {
		return err
	}

	var entries, values int
	switch {
	case msgpcode.IsExt(c):
		// Requests carry no extension types, and the decoder reads past an
		// extension header in places where it expects a map.
		return errFrameExtension
	case msgpcode.IsString(c) || msgpcode.IsBin(c):
		var n int
		n, err = dec.DecodeBytesLen()
		if err != nil {
			return err
		}
		if n > r.Len() {
			return io.ErrUnexpectedEOF
		}
		_, err = r.Seek(int64(n), io.SeekCurrent)
		return err
	case msgpcode.IsFixedArray(c) || c == msgpcode.Array16 || c == msgpcode.Array32:
		entries, err = dec.DecodeArrayLen()
		values = entries
	case msgpcode.IsFixedMap(c) || c == msgpcode.Map16 || c == msgpcode.Map32:
		entries, err = dec.DecodeMapLen()
		values = 2 * entries
	default:
		return dec.Skip()
	}
	if err != nil {
		return err
	}

	if depth > limits.depth {
		return errFrameTooDeep
	}
	// Every value takes at least one byte.
	if entries < 0 || entries > r.Len() || values > r.Len() {
		return io.ErrUnexpectedEOF
	}

	for range values {
		if err := checkMsgpackValue(dec, r, depth+1, tokens, limits); err != nil {
			return err
		}
	}
	return nil
}

func (wc *WebConn) writePump() {
	ticker := time.NewTicker(pingInterval)
	authTicker := time.NewTicker(authCheckInterval)

	defer func() {
		ticker.Stop()
		authTicker.Stop()
		wc.WebSocket.Close()
	}()

	if wc.Sequence != 0 {
		if ok, index := wc.isInDeadQueue(wc.Sequence); ok {
			if err := wc.drainDeadQueue(index); err != nil {
				wc.logSocketErr("websocket.drainDeadQueue", err)
				return
			}
			if m := wc.Platform.metricsIFace; m != nil {
				m.IncrementWebsocketReconnectEvent(reconnectFound, wc.DisconnectErrCode, wc.originClient)
			}
		} else if wc.hasMsgLoss() {
			wc.Platform.Log().Debug("Websocket resume failed, missed events evicted from dead queue",
				mlog.String("user_id", wc.UserId),
				mlog.String("connection_id", wc.GetConnectionID()),
				mlog.Int("sequence_number", wc.Sequence),
				mlog.String("origin_client", wc.originClient),
				mlog.String("disconnect_err_code", wc.DisconnectErrCode))

			// If the seq number is not in dead queue, but it was supposed to be,
			// then generate a different connection ID,
			// and set sequence to 0, and clear dead queue.
			wc.clearDeadQueue()
			wc.SetConnectionID(model.NewId())
			wc.Sequence = 0

			// Send hello message
			msg := wc.createHelloMessage()
			wc.addToDeadQueue(msg)
			if err := wc.writeMessage(msg); err != nil {
				wc.logSocketErr("websocket.sendHello", err)
				return
			}
			if m := wc.Platform.metricsIFace; m != nil {
				m.IncrementWebsocketReconnectEvent(reconnectNotFound, wc.DisconnectErrCode, wc.originClient)
				m.IncrementWebsocketReconnectFailure(reconnectFailureMissedEventsEvicted, false, wc.DisconnectErrCode, wc.originClient)
			}
		} else {
			if m := wc.Platform.metricsIFace; m != nil {
				m.IncrementWebsocketReconnectEvent(reconnectLossless, wc.DisconnectErrCode, wc.originClient)
			}
		}
	}

	var buf bytes.Buffer
	// 2k is seen to be a good heuristic under which 98.5% of message sizes remain.
	buf.Grow(1024 * 2)
	enc := json.NewEncoder(&buf)

	for {
		select {
		case msg, ok := <-wc.send:
			if !ok {
				var closePayload []byte
				if code := wc.closeCode.Load(); code != 0 {
					closePayload = websocket.FormatCloseMessage(int(code), "session_expired")
				}
				if err := wc.writeMessageBuf(websocket.CloseMessage, closePayload); err != nil {
					wc.logSocketErr("websocket.send", err)
				}
				return
			}

			evt, evtOk := msg.(*model.WebSocketEvent)

			if evtOk && evt.IsRejected() {
				continue
			}

			buf.Reset()
			var err error
			if evtOk {
				evt = evt.SetSequence(wc.Sequence)
				err = evt.Encode(enc, &buf)
				wc.Sequence++
			} else {
				err = enc.Encode(msg)
			}
			if err != nil {
				wc.Platform.logger.Warn("Error in encoding websocket message", mlog.Err(err))
				continue
			}

			if wc.Active.Load() && len(wc.send) >= sendFullWarn && time.Since(wc.lastLogTimeFull) > websocketSuppressWarnThreshold {
				logData := []mlog.Field{
					mlog.String("user_id", wc.UserId),
					mlog.String("conn_id", wc.GetConnectionID()),
					mlog.String("type", msg.EventType()),
					mlog.Int("size", buf.Len()),
				}
				if evtOk {
					logData = append(logData, mlog.String("channel_id", evt.GetBroadcast().ChannelId))
				}

				wc.Platform.logger.Warn("websocket.full", logData...)
				wc.lastLogTimeFull = time.Now()
			}

			if evtOk {
				wc.addToDeadQueue(evt)
			}

			if err := wc.writeMessageBuf(websocket.TextMessage, buf.Bytes()); err != nil {
				wc.logSocketErr("websocket.send", err)
				return
			}

			if m := wc.Platform.metricsIFace; m != nil {
				m.IncrementWebSocketBroadcast(msg.EventType())
			}
		case <-ticker.C:
			if err := wc.writeMessageBuf(websocket.PingMessage, []byte{}); err != nil {
				wc.logSocketErr("websocket.ticker", err)
				return
			}

		case <-wc.endWritePump:
			return

		case <-authTicker.C:
			if wc.GetSessionToken() == "" {
				wc.Platform.logger.Debug("websocket.authTicker: did not authenticate", mlog.Stringer("ip_address", wc.WebSocket.RemoteAddr()))
				return
			}
			authTicker.Stop()
		}
	}
}

// writeMessageBuf is a helper utility that wraps the write to the socket
// along with setting the write deadline.
func (wc *WebConn) writeMessageBuf(msgType int, data []byte) error {
	if err := wc.WebSocket.SetWriteDeadline(time.Now().Add(writeWaitTime)); err != nil {
		return err
	}
	return wc.WebSocket.WriteMessage(msgType, data)
}

func (wc *WebConn) writeMessage(msg *model.WebSocketEvent) error {
	// We don't use the encoder from the write pump because it's unwieldy to pass encoders
	// around, and this is only called during initialization of the webConn.
	var buf bytes.Buffer
	err := msg.Encode(json.NewEncoder(&buf), &buf)
	if err != nil {
		wc.Platform.logger.Warn("Error in encoding websocket message", mlog.Err(err))
		return nil
	}
	wc.Sequence++

	return wc.writeMessageBuf(websocket.TextMessage, buf.Bytes())
}

// addToDeadQueue appends a message to the dead queue.
func (wc *WebConn) addToDeadQueue(msg *model.WebSocketEvent) {
	wc.deadQueue[wc.deadQueuePointer] = msg
	wc.deadQueuePointer = (wc.deadQueuePointer + 1) % deadQueueSize
}

// hasMsgLoss indicates whether the next wanted sequence is right after
// the latest element in the dead queue, which would mean there is no message loss.
func (wc *WebConn) hasMsgLoss() bool {
	return _hasMsgLoss(wc.deadQueue, wc.deadQueuePointer, wc.Sequence)
}

// isInDeadQueue checks whether a given sequence number is in the dead queue or not.
// And if it is, it returns that index.
func (wc *WebConn) isInDeadQueue(seq int64) (bool, int) {
	return _isInDeadQueue(wc.deadQueue, seq)
}

// _hasMsgLoss is called from 2 places: wc.hasMsgLoss and ps.GetWSQueues.
// It is done this way because it is difficult to call wc.hasMsgLoss from inside
// ps.GetWSQueues
func _hasMsgLoss(deadQueue []*model.WebSocketEvent, deadQueuePtr int, seq int64) bool {
	var index int
	// deadQueuePointer = 0 means either no msg written or the pointer
	// has rolled over to its starting position.
	if deadQueuePtr == 0 {
		// If first entry is nil, it means no msg is written.
		if deadQueue[0] == nil {
			return false
		}
		// If it's not nil, that means it has rolled over to start, and we
		// check the last position.
		index = deadQueueSize - 1
	} else { // deadQueuePointer != 0 means it's somewhere in the middle.
		index = deadQueuePtr - 1
	}

	if deadQueue[index].GetSequence() == seq-1 {
		return false
	}
	return true
}

// _isInDeadQueue is called from 2 places: wc.isInDeadQueue and ps.GetWSQueues.
// It is done this way because it is difficult to call wc.isInDeadQueue from inside
// ps.GetWSQueues
func _isInDeadQueue(deadQueue []*model.WebSocketEvent, seq int64) (bool, int) {
	// Can be optimized to traverse backwards from deadQueuePointer
	// Hopefully, traversing 128 elements is not too much overhead.
	for i := range deadQueueSize {
		elem := deadQueue[i]
		if elem == nil {
			return false, 0
		}

		if elem.GetSequence() == seq {
			return true, i
		}
	}
	return false, 0
}

func (wc *WebConn) clearDeadQueue() {
	for i := range deadQueueSize {
		if wc.deadQueue[i] == nil {
			break
		}
		wc.deadQueue[i] = nil
	}
	wc.deadQueuePointer = 0
}

// drainDeadQueue will write all messages from a given index to the socket.
// It is called with the assumption that the item with wc.Sequence is present
// in it, because otherwise it would have been cleared from WebConn.
func (wc *WebConn) drainDeadQueue(index int) error {
	if wc.deadQueue[0] == nil {
		// Empty queue
		return nil
	}

	// This means pointer hasn't rolled over.
	if wc.deadQueue[wc.deadQueuePointer] == nil {
		// Clear till the end of queue.
		for i := index; i < wc.deadQueuePointer; i++ {
			if err := wc.writeMessage(wc.deadQueue[i]); err != nil {
				return err
			}
		}
		return nil
	}

	// We go on until next sequence number is smaller than previous one.
	// Which means it has rolled over.
	currPtr := index
	for {
		if err := wc.writeMessage(wc.deadQueue[currPtr]); err != nil {
			return err
		}
		oldSeq := wc.deadQueue[currPtr].GetSequence() // TODO: possibly move this
		currPtr = (currPtr + 1) % deadQueueSize       // to for loop condition
		newSeq := wc.deadQueue[currPtr].GetSequence()
		if oldSeq > newSeq {
			break
		}
	}
	return nil
}

// InvalidateCache resets all internal data of the WebConn.
func (wc *WebConn) InvalidateCache() {
	wc.allChannelMembers = nil
	wc.lastAllChannelMembersTime = 0
	wc.viewRestrictions = nil
	wc.viewRestrictionChannels = nil
	wc.viewRestrictionsTime = 0
	wc.SetSession(nil)
	wc.SetSessionExpiresAt(0)
}

func (wc *WebConn) sessionLogFields(err error) []mlog.Field {
	fields := []mlog.Field{
		mlog.String("user_id", wc.UserId),
		mlog.String("connection_id", wc.GetConnectionID()),
	}
	if session := wc.GetSession(); session != nil {
		fields = append(fields, mlog.String("session_id", session.Id))
	}
	return append(fields, mlog.Err(err))
}

// IsBasicAuthenticated returns whether the given WebConn has a valid session.
func (wc *WebConn) IsBasicAuthenticated() bool {
	// Check the expiry to see if we need to check for a new session
	if wc.GetSessionExpiresAt() < model.GetMillis() {
		if wc.GetSessionToken() == "" {
			return false
		}

		session, err := wc.Suite.GetSession(wc.GetSessionToken())
		if err != nil {
			if err.StatusCode >= http.StatusBadRequest && err.StatusCode < http.StatusInternalServerError {
				wc.Platform.logger.Debug("Invalid session.", mlog.Err(err))
			} else {
				wc.Platform.logger.Error("Could not get session", wc.sessionLogFields(err)...)
			}

			wc.SetSessionToken("")
			wc.SetSession(nil)
			wc.SetSessionExpiresAt(0)
			return false
		}

		wc.SetSession(session)
		wc.SetSessionExpiresAt(session.ExpiresAt)
	}

	return true
}

// getRCtx returns the request context built in SetSession, or an empty one when there is no
// session. IsMFAAuthenticated runs for every broadcast event on every connection, and building
// a context there would allocate on each call.
func (wc *WebConn) getRCtx() request.CTX {
	if s := wc.session.Load(); s != nil {
		return s.rctx
	}
	return request.EmptyContext(wc.Platform.logger).WithSession(nil)
}

// IsMFAAuthenticated returns whether the user has completed MFA when required.
func (wc *WebConn) IsMFAAuthenticated() bool {
	// Check if MFA is required and user has NOT completed MFA
	// WebSocket connections are established via an HTTP GET upgrade request.
	if appErr := wc.Suite.MFARequired(wc.getRCtx(), http.MethodGet); appErr != nil {
		return false
	}

	return true
}

// IsAuthenticated returns whether the given WebConn is fully authenticated (session + MFA).
func (wc *WebConn) IsAuthenticated() bool {
	return wc.IsBasicAuthenticated() && wc.IsMFAAuthenticated()
}

func (wc *WebConn) createHelloMessage() *model.WebSocketEvent {
	ee := wc.Platform.LicenseManager() != nil

	msg := model.NewWebSocketEvent(model.WebsocketEventHello, "", "", wc.UserId, nil, "")
	msg.Add("server_version", fmt.Sprintf("%v.%v.%v.%v", model.CurrentVersion,
		model.BuildNumber,
		wc.Platform.ClientConfigHash(),
		ee))
	msg.Add("connection_id", wc.connectionID.Load())

	hostname, err := os.Hostname()
	if err != nil {
		wc.Platform.logger.Warn("Could not get hostname",
			mlog.String("user_id", wc.UserId),
			mlog.String("conn_id", wc.GetConnectionID()),
			mlog.Err(err))
		// return without the hostname in the message
		return msg
	}

	msg.Add("server_hostname", hostname)
	return msg
}

func (wc *WebConn) ShouldSendEventToGuest(msg *model.WebSocketEvent) bool {
	var userID string
	var canSee bool
	// Property events can be published once per synced user, so they use the
	// cached visibility check instead of a store round trip per guest connection.
	cachedCheck := false

	switch msg.EventType() {
	case model.WebsocketEventUserUpdated:
		user, ok := msg.GetData()["user"].(*model.User)
		if !ok {
			wc.Platform.logger.Debug("webhub.shouldSendEvent: user not found in message", mlog.Any("user", msg.GetData()["user"]))
			return false
		}
		userID = user.Id
	case model.WebsocketEventNewUser:
		userID = msg.GetData()["user_id"].(string)
	case model.WebsocketEventCPAValuesUpdated:
		id, ok := msg.GetData()["user_id"].(string)
		if !ok || id == "" {
			wc.Platform.logger.Debug("webhub.shouldSendEvent: user_id not found in message", mlog.Any("user_id", msg.GetData()["user_id"]))
			return false
		}
		userID = id
		cachedCheck = true
	case model.WebsocketEventPropertyValuesUpdated:
		// Field-wide clears (a field deleted or its values reset) carry no
		// object_type or target_id and an empty values list, so they reveal
		// nothing about any user and every client needs them to drop its cache.
		if isPropertyFieldValuesClearedEvent(msg) {
			return true
		}
		objectType, ok := msg.GetData()["object_type"].(string)
		if !ok || objectType == "" {
			wc.Platform.logger.Debug("webhub.shouldSendEvent: object_type not found in message", mlog.Any("object_type", msg.GetData()["object_type"]))
			return false
		}
		if objectType != model.PropertyFieldObjectTypeUser {
			return true
		}
		id, ok := msg.GetData()["target_id"].(string)
		if !ok || id == "" {
			wc.Platform.logger.Debug("webhub.shouldSendEvent: target_id not found in message", mlog.Any("target_id", msg.GetData()["target_id"]))
			return false
		}
		userID = id
		cachedCheck = true
	default:
		return true
	}

	// In the future, other methods in WebConn will use a request.Context.
	// For now, it's fine to create it here.
	c := request.EmptyContext(wc.Platform.logger)

	var err *model.AppError
	if cachedCheck {
		canSee, err = wc.canSeeUserCached(c, userID)
	} else {
		canSee, err = wc.Suite.UserCanSeeOtherUser(c, wc.UserId, userID)
	}
	if err != nil {
		mlog.Error("webhub.shouldSendEvent.", mlog.Err(err))
		return false
	}

	return canSee
}

// canSeeUserCached answers the same question as Suite.UserCanSeeOtherUser, but
// reuses the connection user's view restrictions for webConnViewRestrictionsTime
// (they are also dropped by InvalidateCache when memberships change) and
// compares channel memberships in memory, so it costs no store query per
// guest connection once the restrictions are loaded.
func (wc *WebConn) canSeeUserCached(rctx request.CTX, otherUserID string) (bool, *model.AppError) {
	if wc.UserId == otherUserID {
		return true, nil
	}

	if wc.viewRestrictionsTime == 0 || model.GetMillis()-wc.viewRestrictionsTime > webConnViewRestrictionsTime {
		restrictions, err := wc.Suite.GetViewUsersRestrictions(rctx, wc.UserId)
		if err != nil {
			return false, err
		}
		channels := make(map[string]struct{})
		if restrictions != nil {
			for _, id := range restrictions.Channels {
				channels[id] = struct{}{}
			}
		}
		wc.viewRestrictions = restrictions
		wc.viewRestrictionChannels = channels
		wc.viewRestrictionsTime = model.GetMillis()
	}

	if wc.viewRestrictions == nil {
		return true, nil
	}

	// Team-wide visibility is rare; keep its exact semantics.
	if len(wc.viewRestrictions.Teams) > 0 {
		return wc.Suite.UserCanSeeOtherUser(rctx, wc.UserId, otherUserID)
	}

	if len(wc.viewRestrictionChannels) == 0 {
		return false, nil
	}

	// The store caches this per user and drops it, cluster-wide, on membership changes.
	otherChannels, err := wc.Platform.Store.Channel().GetAllChannelMembersForUser(rctx, otherUserID, true, true)
	if err != nil {
		return false, model.NewAppError("canSeeUserCached", "app.channel.get_channels.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return sharesChannel(otherChannels, wc.viewRestrictionChannels), nil
}

// sharesChannel reports whether the two channel sets intersect, walking the smaller one.
func sharesChannel(a map[string]string, b map[string]struct{}) bool {
	if len(b) < len(a) {
		for id := range b {
			if _, ok := a[id]; ok {
				return true
			}
		}
		return false
	}
	for id := range a {
		if _, ok := b[id]; ok {
			return true
		}
	}
	return false
}

// isPropertyFieldValuesClearedEvent reports whether msg is the field-wide
// property_values_updated event published when a field's values are cleared.
func isPropertyFieldValuesClearedEvent(msg *model.WebSocketEvent) bool {
	data := msg.GetData()
	if _, ok := data["object_type"]; ok {
		return false
	}
	if _, ok := data["target_id"]; ok {
		return false
	}
	fieldID, _ := data["field_id"].(string)
	values, _ := data["values"].(string)
	return fieldID != "" && values == "[]"
}

// ShouldSendEvent returns whether the message should be sent or not. channelKey
// is the event's channel ID decoded by model.DecodeId; the hub decodes it once
// per broadcast and drops events whose ID does not decode.
func (wc *WebConn) ShouldSendEvent(msg *model.WebSocketEvent, channelKey [16]byte) bool {
	// IMPORTANT: Do not send event if WebConn does not have a session and completed MFA
	if !wc.IsAuthenticated() {
		return false
	}

	// When the pump starts to get slow we'll drop non-critical
	// messages. We should skip those frames before they are
	// queued to wc.send buffered channel.
	if len(wc.send) >= sendSlowWarn {
		switch msg.EventType() {
		case model.WebsocketEventTyping,
			model.WebsocketEventStatusChange,
			model.WebsocketEventMultipleChannelsViewed:
			if wc.Active.Load() && time.Since(wc.lastLogTimeSlow) > websocketSuppressWarnThreshold {
				wc.Platform.logger.Warn(
					"websocket.slow: dropping message",
					mlog.String("user_id", wc.UserId),
					mlog.String("conn_id", wc.GetConnectionID()),
					mlog.String("type", msg.EventType()),
				)
				// Reset timer to now.
				wc.lastLogTimeSlow = time.Now()
			}
			return false
		}
	}

	// There are two checks here which differentiates between what to send to an admin user and what to send to a normal user.
	// For websocket events containing sensitive data, we split that to create two events:
	// 1. We sanitize all fields, and set ContainsSanitizedData to true. This goes to normal users.
	// 2. We don't sanitize, and set ContainsSensitiveData to true. This goes to admins.
	// Setting both ContainsSanitizedData and ContainsSensitiveData for the same event is a bug, and in that case
	// the event gets sent to no one. This is unit tested in TestWebConnShouldSendEvent.

	// If the event contains sanitized data, only send to users that don't have permission to
	// see sensitive data. Prevents admin clients from receiving events with bad data
	var hasReadPrivateDataPermission *bool
	sessionRoles := wc.getSessionRoles()
	sessionHasPermission := func(permissionId string) bool {
		if permissionId == model.PermissionManageSystem.Id {
			// Cache the manage_system lookup because multiple broadcast filters can require it.
			if hasReadPrivateDataPermission == nil {
				hasPermission := wc.Suite.RolesGrantPermission(sessionRoles, model.PermissionManageSystem.Id)
				hasReadPrivateDataPermission = &hasPermission
			}
			return *hasReadPrivateDataPermission
		}

		return wc.Suite.RolesGrantPermission(sessionRoles, permissionId)
	}

	if msg.GetBroadcast().ContainsSanitizedData {
		if sessionHasPermission(model.PermissionManageSystem.Id) {
			return false
		}
	}

	// If the event contains sensitive data, only send to users with permission to see it.
	// RequiredPermissions, when set, takes precedence over this fallback: it is the more
	// specific check, and ContainsSensitiveData is only kept alongside it so that nodes
	// running a version that predates RequiredPermissions still fail closed (sysadmin-only)
	// instead of broadcasting the event unfiltered during a mixed-version cluster rollout.
	if msg.GetBroadcast().ContainsSensitiveData && len(msg.GetBroadcast().RequiredPermissions) == 0 {
		if !sessionHasPermission(model.PermissionManageSystem.Id) {
			return false
		}
	}

	for _, permissionId := range msg.GetBroadcast().RequiredPermissions {
		if !sessionHasPermission(permissionId) {
			return false
		}
	}

	// If the event is destined to a specific connection
	if msg.GetBroadcast().ConnectionId != "" {
		return wc.GetConnectionID() == msg.GetBroadcast().ConnectionId
	}

	if wc.GetConnectionID() == msg.GetBroadcast().OmitConnectionId {
		return false
	}

	// If the event is destined to a specific user
	if msg.GetBroadcast().UserId != "" {
		return wc.UserId == msg.GetBroadcast().UserId
	}

	// if the user is omitted don't send the message
	if len(msg.GetBroadcast().OmitUsers) > 0 {
		if _, ok := msg.GetBroadcast().OmitUsers[wc.UserId]; ok {
			return false
		}
	}

	// Only report events to users who are in the channel for the event
	if chID := msg.GetBroadcast().ChannelId; chID != "" {
		// For typing/reaction_added/reaction_removed events, we don't send them to users
		// who don't have that channel or thread opened.
		if slices.Contains([]model.WebsocketEventType{
			model.WebsocketEventTyping,
			model.WebsocketEventReactionAdded,
			model.WebsocketEventReactionRemoved,
		}, msg.EventType()) && wc.notInChannel(chID) && wc.notInThread(chID) {
			return false
		}

		if wc.Platform.hubChannelIteration {
			// We don't need to do any further checks because this is already scoped
			// to channel members from web_hub.
			return true
		}

		if model.GetMillis()-wc.lastAllChannelMembersTime > webConnMemberCacheTime {
			wc.allChannelMembers = nil
			wc.lastAllChannelMembersTime = 0
		}

		if wc.allChannelMembers == nil {
			result, err := wc.Platform.Store.Channel().GetAllChannelMembersForUser(
				sqlstore.RequestContextWithMaster(request.EmptyContext(wc.Platform.logger)),
				wc.UserId,
				false,
				false,
			)
			if err != nil {
				mlog.Error("webhub.shouldSendEvent.", mlog.Err(err))
				return false
			}
			wc.allChannelMembers = newChannelSet(result)
			wc.lastAllChannelMembersTime = model.GetMillis()
		}

		return wc.allChannelMembers.has(channelKey)
	}

	// Only report events to users who are in the team for the event
	if msg.GetBroadcast().TeamId != "" {
		return wc.isMemberOfTeam(msg.GetBroadcast().TeamId)
	}

	if wc.GetSession().Props[model.SessionPropIsGuest] == "true" {
		return wc.ShouldSendEventToGuest(msg)
	}

	return true
}

func (wc *WebConn) notInChannel(val string) bool {
	return (wc.isSet(wc.GetActiveChannelID()) && val != wc.GetActiveChannelID())
}

func (wc *WebConn) notInThread(val string) bool {
	return (wc.isSet(wc.GetActiveRHSThreadChannelID()) && val != wc.GetActiveRHSThreadChannelID()) &&
		(wc.isSet(wc.GetActiveThreadViewThreadChannelID()) && val != wc.GetActiveThreadViewThreadChannelID())
}

// IsMemberOfTeam returns whether the user of the WebConn
// is a member of the given teamID or not.
func (wc *WebConn) isMemberOfTeam(teamID string) bool {
	currentSession := wc.GetSession()

	if currentSession == nil || currentSession.Token == "" {
		session, err := wc.Suite.GetSession(wc.GetSessionToken())
		if err != nil {
			if err.StatusCode >= http.StatusBadRequest && err.StatusCode < http.StatusInternalServerError {
				wc.Platform.logger.Debug("Invalid session.", mlog.Err(err))
			} else {
				wc.Platform.logger.Error("Could not get session", wc.sessionLogFields(err)...)
			}
			return false
		}
		wc.SetSession(session)
		currentSession = session
	}

	return currentSession.GetTeamByTeamId(teamID) != nil
}

func (wc *WebConn) logSocketErr(source string, err error) {
	// browsers will appear as CloseNoStatusReceived
	if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseNoStatusReceived) {
		wc.Platform.logger.Debug(source+": client side closed socket",
			mlog.String("user_id", wc.UserId),
			mlog.String("conn_id", wc.GetConnectionID()),
			mlog.String("origin_client", wc.originClient))
	} else {
		wc.Platform.logger.Debug(source+": closing websocket",
			mlog.String("user_id", wc.UserId),
			mlog.String("conn_id", wc.GetConnectionID()),
			mlog.String("origin_client", wc.originClient),
			mlog.Err(err))
	}
}
