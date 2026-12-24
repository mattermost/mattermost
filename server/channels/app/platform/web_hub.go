// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
	"iter"
	"maps"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jonboulle/clockwork"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const (
	broadcastQueueSize         = 4096
	inactiveConnReaperInterval = 5 * time.Minute
	sessionPolicyCheckInterval = 1 * time.Minute
)

type SuiteIFace interface {
	GetSession(token string) (*model.Session, *model.AppError)
	RolesGrantPermission(roleNames []string, permissionId string) bool
	HasPermissionToReadChannel(rctx request.CTX, userID string, channel *model.Channel) (bool, bool)
	HasPermissionToResolveChannelMention(rctx request.CTX, userID string, channel *model.Channel) bool
	HasPermissionToChannelAction(rctx request.CTX, userID string, roles string, channelID string, action string) bool
	HasChannelReadAccessByID(rctx request.CTX, userID string, channelID string) bool
	UserCanSeeOtherUser(rctx request.CTX, userID string, otherUserId string) (bool, *model.AppError)
	GetViewUsersRestrictions(rctx request.CTX, userID string) (*model.ViewUsersRestrictions, *model.AppError)
	MFARequired(rctx request.CTX, method string) *model.AppError
	MakeAuditRecord(rctx request.CTX, event string, initialStatus string) *model.AuditRecord
	LogAuditRec(rctx request.CTX, auditRec *model.AuditRecord, err error)
}

type webConnActivityMessage struct {
	userID       string
	sessionToken string
	activityAt   int64
}

type webConnDirectMessage struct {
	conn *WebConn
	msg  model.WebSocketMessage
}

type webConnSessionMessage struct {
	userID       string
	sessionToken string
	isRegistered chan bool
}

type webConnRegisterMessage struct {
	conn           *WebConn
	loadedChannels channelList
}

// webConnInvalidateUserMessage carries a user invalidation to the hub.
type webConnInvalidateUserMessage struct {
	userID         string
	loadedChannels channelList
	loadErr        error
}

type webConnCheckMessage struct {
	userID       string
	connectionID string
	result       chan webConnCheckResult
}

type webConnCheckResult struct {
	// conn holds the queues of the inactive connection, which has been removed from the hub so
	// the client can resume it. It is nil when there was no inactive connection to resume.
	conn *CheckConnResult

	// active is true when conn is nil because the connection is still registered to the user and
	// marked active, typically because the server is still waiting out its pong deadline.
	active bool
}

type webConnCountMessage struct {
	userID string
	result chan int
}

type webConnHasUserMessage struct {
	userID string
	result chan bool
}

type closeWebConnsMsg struct {
	SessionID       string `json:"session_id,omitempty"`
	UserID          string `json:"user_id,omitempty"`
	SessionPolicyID string `json:"session_policy_id,omitempty"`
	CheckOnly       bool   `json:"check_only,omitempty"`
}

var hubSemaphoreCount = runtime.NumCPU() * 4

// Hub is the central place to manage all websocket connections in the server.
// It handles different websocket events and sending messages to individual
// user connections.
type Hub struct {
	// connectionCount should be kept first.
	// See https://github.com/mattermost/mattermost-server/pull/7281
	connectionCount    int64
	platform           *PlatformService
	connectionIndex    int
	register           chan *webConnRegisterMessage
	unregister         chan *WebConn
	broadcast          chan *model.WebSocketEvent
	stop               chan struct{}
	didStop            chan struct{}
	invalidateUser     chan *webConnInvalidateUserMessage
	invalidateAll      chan struct{}
	invalidateAllCache chan struct{}
	activity           chan *webConnActivityMessage
	directMsg          chan *webConnDirectMessage
	explicitStop       bool
	checkRegistered    chan *webConnSessionMessage
	checkConn          chan *webConnCheckMessage
	connCount          chan *webConnCountMessage
	hasUser            chan *webConnHasUserMessage
	snapshotConns      chan chan []*WebConn
	closeConns         chan closeWebConnsMsg
	broadcastHooks     map[string]BroadcastHook

	// Hub-specific semaphore for limiting concurrent goroutines
	hubSemaphore chan struct{}

	// membershipMu is held from loading a user's channels until the hub receives them, so the hub
	// gets each user's lists in load order and this node runs one membership load per hub at a
	// time, as it did when the hub goroutine ran the loads. The hub goroutine must never take it:
	// the holder may be blocked sending to the hub, and the two would wait on each other forever.
	membershipMu sync.Mutex
}

// newWebHub creates a new Hub.
func newWebHub(ps *PlatformService) *Hub {
	return &Hub{
		platform:           ps,
		register:           make(chan *webConnRegisterMessage),
		unregister:         make(chan *WebConn),
		broadcast:          make(chan *model.WebSocketEvent, broadcastQueueSize),
		stop:               make(chan struct{}),
		didStop:            make(chan struct{}),
		invalidateUser:     make(chan *webConnInvalidateUserMessage),
		invalidateAll:      make(chan struct{}),
		invalidateAllCache: make(chan struct{}),
		activity:           make(chan *webConnActivityMessage),
		directMsg:          make(chan *webConnDirectMessage),
		checkRegistered:    make(chan *webConnSessionMessage),
		checkConn:          make(chan *webConnCheckMessage),
		connCount:          make(chan *webConnCountMessage),
		hasUser:            make(chan *webConnHasUserMessage),
		snapshotConns:      make(chan chan []*WebConn),
		closeConns:         make(chan closeWebConnsMsg, 128),
		hubSemaphore:       make(chan struct{}, hubSemaphoreCount),
	}
}

// hubStart starts all the hubs.
func (ps *PlatformService) hubStart(broadcastHooks map[string]BroadcastHook) {
	// After running some tests, we found using the same number of hubs
	// as CPUs to be the ideal in terms of performance.
	// https://github.com/mattermost/mattermost/pull/25798#issuecomment-1889386454
	numberOfHubs := runtime.NumCPU()
	// Read once: the hub index is built for one mode at start, so a live change
	// would leave the broadcast path and the index disagreeing until restart.
	ps.hubChannelIteration = *ps.Config().ServiceSettings.EnableWebHubChannelIteration
	ps.logger.Info("Starting websocket hubs", mlog.Int("number_of_hubs", numberOfHubs), mlog.Bool("channel_iteration", ps.hubChannelIteration))

	hubs := make([]*Hub, numberOfHubs)

	for i := range numberOfHubs {
		hubs[i] = newWebHub(ps)
		hubs[i].connectionIndex = i
		hubs[i].broadcastHooks = broadcastHooks
		hubs[i].Start()
	}
	// Assigning to the hubs slice without any mutex is fine because it is only assigned once
	// during the start of the program and always read from after that.
	ps.hubs = hubs
}

func (ps *PlatformService) InvalidateCacheForWebhook(webhookID string) {
	ps.Store.Webhook().InvalidateWebhookCache(webhookID)
}

// HubStop stops all the hubs.
func (ps *PlatformService) HubStop() {
	ps.logger.Info("stopping websocket hub connections")

	for _, hub := range ps.hubs {
		hub.Stop()
	}
}

// HubDrain closes active WebSocket connections across all hubs in equal batches
// over duration, sending close code 1001 (Going Away). Hubs remain running so
// other cluster nodes can still fetch dead queues for recently closed connections.
func (ps *PlatformService) HubDrain(ctx context.Context, duration time.Duration) {
	if len(ps.hubs) == 0 {
		return
	}

	ps.logger.Info("draining websocket hub connections", mlog.Duration("duration", duration))

	var wg sync.WaitGroup
	for _, hub := range ps.hubs {
		wg.Go(func() {
			hub.Drain(ctx, duration)
		})
	}
	wg.Wait()
}

// Drain closes the hub's active connections in equal batches over duration with
// close code 1001 (Going Away), stopping early if ctx is canceled.
func (h *Hub) Drain(ctx context.Context, duration time.Duration) {
	reply := make(chan []*WebConn, 1)
	select {
	case h.snapshotConns <- reply:
	case <-h.didStop:
		return
	case <-ctx.Done():
		return
	}

	var conns []*WebConn
	select {
	case conns = <-reply:
	case <-h.didStop:
		return
	case <-ctx.Done():
		return
	}

	var deadline time.Time
	if duration > 0 {
		deadline = time.Now().Add(duration)
	}
	drainConnections(ctx, conns, duration, time.Now, sleepWithContext, func(wc *WebConn) {
		wc.CloseWithGoingAway(deadline)
	})
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func drainConnections[T any](
	ctx context.Context,
	conns []T,
	duration time.Duration,
	nowFn func() time.Time,
	sleepFn func(context.Context, time.Duration) bool,
	closeFn func(T),
) {
	n := len(conns)
	if n == 0 || ctx.Err() != nil {
		return
	}

	if duration <= 0 {
		for _, c := range conns {
			if ctx.Err() != nil {
				return
			}
			closeFn(c)
		}
		return
	}

	numBatches := min(max(int(duration/time.Second), 1), n)
	startTime := nowFn()
	step := duration / time.Duration(numBatches)

	for i := range numBatches {
		if ctx.Err() != nil {
			return
		}
		start := i * n / numBatches
		end := (i + 1) * n / numBatches
		for _, c := range conns[start:end] {
			if ctx.Err() != nil {
				return
			}
			closeFn(c)
		}
		if i < numBatches-1 {
			nextBatchAt := startTime.Add(step * time.Duration(i+1))
			remaining := nextBatchAt.Sub(nowFn())
			if remaining > 0 && !sleepFn(ctx, remaining) {
				return
			}
		}
	}
}

// GetHubForUserId returns the hub for a given user id.
func (ps *PlatformService) GetHubForUserId(userID string) *Hub {
	if len(ps.hubs) == 0 {
		return nil
	}

	// TODO: check if caching the userID -> hub mapping
	// is worth the memory tradeoff.
	// https://mattermost.atlassian.net/browse/MM-26629.
	var hash maphash.Hash
	hash.SetSeed(ps.hashSeed)
	_, err := hash.WriteString(userID)
	if err != nil {
		ps.logger.Error("Unable to write userID to hash", mlog.String("user_id", userID), mlog.Err(err))
	}
	index := hash.Sum64() % uint64(len(ps.hubs))

	return ps.hubs[int(index)]
}

// HubRegister registers a connection to a hub.
func (ps *PlatformService) HubRegister(webConn *WebConn) error {
	hub := ps.GetHubForUserId(webConn.UserId)
	if hub != nil {
		if metrics := ps.metricsIFace; metrics != nil {
			metrics.IncrementWebSocketBroadcastUsersRegistered(strconv.Itoa(hub.connectionIndex), 1)
		}
		return hub.Register(webConn)
	}
	return nil
}

// HubUnregister unregisters a connection from a hub.
func (ps *PlatformService) HubUnregister(webConn *WebConn) {
	hub := ps.GetHubForUserId(webConn.UserId)
	if hub != nil {
		if metrics := ps.metricsIFace; metrics != nil {
			metrics.DecrementWebSocketBroadcastUsersRegistered(strconv.Itoa(hub.connectionIndex), 1)
		}
		hub.Unregister(webConn)
	}
}

func (ps *PlatformService) InvalidateCacheForChannel(channel *model.Channel) {
	ps.Store.Channel().InvalidateChannel(channel.Id)
	ps.Store.Channel().InvalidateChannelByName(channel.TeamId, channel.Name)
}

func (ps *PlatformService) InvalidateCacheForChannelMembers(channelID string) {
	ps.Store.User().InvalidateProfilesInChannelCache(channelID)
	ps.Store.Channel().InvalidateMemberCount(channelID)
	ps.Store.Channel().InvalidateGuestCount(channelID)
}

func (ps *PlatformService) InvalidateCacheForChannelMembersNotifyProps(channelID string) {
	ps.Store.Channel().InvalidateCacheForChannelMembersNotifyProps(channelID)
}

func (ps *PlatformService) InvalidateCacheForChannelPosts(channelID string) {
	ps.Store.Channel().InvalidatePinnedPostCount(channelID)
	ps.Store.Post().InvalidateLastPostTimeCache(channelID)
}

func (ps *PlatformService) InvalidateCacheForReadReceipts(postID string) {
	ps.Store.ReadReceipt().InvalidateReadReceiptForPostsCache(postID)
}

func (ps *PlatformService) InvalidateCacheForTemporaryPost(id string) {
	ps.Store.TemporaryPost().InvalidateTemporaryPost(id)
}

func (ps *PlatformService) InvalidateCacheForUser(userID string) {
	ps.InvalidateChannelCacheForUser(userID)
	ps.Store.User().InvalidateProfileCacheForUser(userID)
}

func (ps *PlatformService) invalidateWebConnSessionCacheForUser(userID string) {
	ps.invalidateWebConnSessionCacheForUserSkipClusterSend(userID)
	if ps.clusterIFace != nil {
		msg := &model.ClusterMessage{
			Event:    model.ClusterEventInvalidateWebConnCacheForUser,
			SendType: model.ClusterSendBestEffort,
			Data:     []byte(userID),
		}
		ps.clusterIFace.SendClusterMessage(msg)
	}
}

func (ps *PlatformService) InvalidateChannelCacheForUser(userID string) {
	ps.Store.Channel().InvalidateAllChannelMembersForUser(userID)
	ps.invalidateWebConnSessionCacheForUser(userID)
	ps.Store.User().InvalidateProfilesInChannelCacheByUser(userID)
}

func (ps *PlatformService) InvalidateCacheForUserTeams(userID string) {
	ps.invalidateWebConnSessionCacheForUser(userID)
	// This method has its own cluster broadcast hidden inside localcachelayer.
	ps.Store.Team().InvalidateAllTeamIdsForUser(userID)
}

// UpdateWebConnUserActivity sets the LastUserActivityAt of the hub for the given session.
func (ps *PlatformService) UpdateWebConnUserActivity(session model.Session, activityAt int64) {
	hub := ps.GetHubForUserId(session.UserId)
	if hub != nil {
		hub.UpdateActivity(session.UserId, session.Token, activityAt)
	}
}

// SessionIsRegistered determines if a specific session has been registered
func (ps *PlatformService) SessionIsRegistered(session model.Session) bool {
	hub := ps.GetHubForUserId(session.UserId)
	if hub != nil {
		return hub.IsRegistered(session.UserId, session.Token)
	}

	return false
}

// CheckWebConn returns the queues of a connection the client wants to resume. When there
// are none to resume from, it returns the reason the client must start a new connection.
func (ps *PlatformService) CheckWebConn(userID, connectionID string, seqNum int64) (res *CheckConnResult, failureReason string, isRemote bool) {
	if ps.Cluster() == nil || seqNum == 0 {
		res, failureReason = ps.checkLocalWebConn(userID, connectionID)
		return res, failureReason, false
	}

	// We need some extra care for HA
	// Check other nodes
	// If any nodes return with an aq and/or dq, use that.
	// If all nodes return empty, proceed with local case.
	// We have to do this because a client might reconnect with an older seq num to a node
	// which it had connected before. So checking its local queue will lead the server to believe
	// that there is no msg loss, whereas there is actually loss.
	queueMap, err := ps.Cluster().GetWSQueues(userID, connectionID, seqNum)
	if err != nil {
		// If there is an error we do not have enough data to say anything reliably.
		// Fall back to unreliable case.
		ps.Log().Error("Error while getting websocket queues",
			mlog.String("connection_id", connectionID),
			mlog.String("user_id", userID),
			mlog.Int("sequence_number", seqNum),
			mlog.Err(err))
		return nil, reconnectFailureClusterLookupFailed, false
	}

	connRes := &CheckConnResult{
		ConnectionID: connectionID,
		UserID:       userID,
	}
	var remoteReason string
	for _, queues := range queueMap {
		if queues == nil {
			continue
		}
		// At most one node normally holds the connection; if several report a status,
		// prefer old_conn_still_open so the reason doesn't depend on map iteration order.
		switch queues.Status {
		case model.WSQueuesStatusOldConnStillOpen:
			remoteReason = reconnectFailureOldConnStillOpen
		case model.WSQueuesStatusMissedEventsEvicted:
			remoteReason = cmp.Or(remoteReason, reconnectFailureMissedEventsEvicted)
		}
		if queues.ActiveQ == nil {
			continue
		}
		// parse the activeq
		aq := make(chan model.WebSocketMessage, sendQueueSize)
		for _, aqItem := range queues.ActiveQ {
			item, err := ps.UnmarshalAQItem(aqItem)
			if err != nil {
				ps.Log().Error("Error while unmarshalling websocket message from active queue",
					mlog.String("connection_id", connectionID),
					mlog.String("user_id", userID),
					mlog.Err(err))
				return nil, reconnectFailureClusterLookupFailed, false
			}
			// This cannot block because all send queues are of sendQueueSize at max.
			// TODO: There could be a case where there's severe message loss, and to
			// reliably get the messages, we need to get send queues from multiple nodes.
			// We leave that case for Redis.
			aq <- item
		}

		connRes.ActiveQueue = aq
		connRes.ReuseCount = queues.ReuseCount

		// parse the deadq
		if queues.DeadQ != nil {
			dq, dqPtr, err := ps.UnmarshalDQ(queues.DeadQ)
			if err != nil {
				ps.Log().Error("Error while unmarshalling websocket message from dead queue",
					mlog.String("connection_id", connectionID),
					mlog.String("user_id", userID),
					mlog.Err(err))
				return nil, reconnectFailureClusterLookupFailed, false
			}

			// We check if atleast one item has been written.
			// Length of dq is always guaranteed to be deadQueueSize.
			if dq[0] != nil {
				connRes.DeadQueue = dq
				connRes.DeadQueuePointer = dqPtr
			}
		}

		return connRes, "", false
	}

	res, failureReason = ps.checkLocalWebConn(userID, connectionID)
	if failureReason == reconnectFailureConnNotFound && remoteReason != "" {
		return nil, remoteReason, true
	}
	return res, failureReason, false
}

// checkLocalWebConn checks this node's hub for a given user's connection.
func (ps *PlatformService) checkLocalWebConn(userID, connectionID string) (res *CheckConnResult, failureReason string) {
	hub := ps.GetHubForUserId(userID)
	if hub == nil {
		return nil, reconnectFailureConnNotFound
	}

	res, active := hub.CheckConn(userID, connectionID)
	switch {
	case res != nil:
		return res, ""
	case active:
		return nil, reconnectFailureOldConnStillOpen
	}
	return nil, reconnectFailureConnNotFound
}

// WebConnCountForUser returns the number of active websocket connections
// for a given userID.
func (ps *PlatformService) WebConnCountForUser(userID string) int {
	hub := ps.GetHubForUserId(userID)
	if hub != nil {
		return hub.WebConnCountForUser(userID)
	}
	return 0
}

// loadChannelMembership loads the user's channel IDs from the primary.
func (ps *PlatformService) loadChannelMembership(userID string) (channelList, error) {
	cm, err := ps.Store.Channel().GetAllChannelMembersForUser(store.RequestContextWithMaster(request.EmptyContext(ps.logger)), userID, false, false)
	if err != nil {
		return channelList{}, fmt.Errorf("error getChannelMembersForUser: %w", err)
	}
	return newChannelList(cm), nil
}

// Register registers a connection to the hub.
func (h *Hub) Register(webConn *WebConn) error {
	select {
	case <-h.stop:
		return nil
	default:
	}
	var channels channelList
	if h.platform.hubChannelIteration {
		h.membershipMu.Lock()
		defer h.membershipMu.Unlock()
		var err error
		if channels, err = h.platform.loadChannelMembership(webConn.UserId); err != nil {
			return err
		}
	}
	wr := &webConnRegisterMessage{
		conn:           webConn,
		loadedChannels: channels,
	}
	select {
	case h.register <- wr:
	case <-h.stop:
	}
	return nil
}

// Unregister unregisters a connection from the hub.
func (h *Hub) Unregister(webConn *WebConn) {
	select {
	case h.unregister <- webConn:
	case <-h.stop:
	}
}

// Determines if a user's session is registered a connection from the hub.
func (h *Hub) IsRegistered(userID, sessionToken string) bool {
	ws := &webConnSessionMessage{
		userID:       userID,
		sessionToken: sessionToken,
		isRegistered: make(chan bool),
	}
	select {
	case h.checkRegistered <- ws:
		return <-ws.isRegistered
	case <-h.stop:
	}
	return false
}

// CheckConn removes and returns an inactive connection so it can be resumed. If the
// connection is instead still active, it is left in place and active is true.
func (h *Hub) CheckConn(userID, connectionID string) (res *CheckConnResult, active bool) {
	req := &webConnCheckMessage{
		userID:       userID,
		connectionID: connectionID,
		result:       make(chan webConnCheckResult),
	}
	select {
	case h.checkConn <- req:
		result := <-req.result
		return result.conn, result.active
	case <-h.stop:
	}
	return nil, false
}

func (h *Hub) WebConnCountForUser(userID string) int {
	req := &webConnCountMessage{
		userID: userID,
		result: make(chan int),
	}
	select {
	case h.connCount <- req:
		return <-req.result
	case <-h.stop:
	}
	return 0
}

// HasUser reports whether the hub holds any connection of the user, active or not.
func (h *Hub) HasUser(userID string) bool {
	req := &webConnHasUserMessage{
		userID: userID,
		result: make(chan bool),
	}
	select {
	case h.hasUser <- req:
		return <-req.result
	case <-h.stop:
	}
	return false
}

// Broadcast broadcasts the message to all connections in the hub.
func (h *Hub) Broadcast(message *model.WebSocketEvent) {
	// XXX: The hub nil check is because of the way we setup our tests. We call
	// `app.NewServer()` which returns a server, but only after that, we call
	// `wsapi.Init()` to initialize the hub.  But in the `NewServer` call
	// itself proceeds to broadcast some messages happily.  This needs to be
	// fixed once the wsapi cyclic dependency with server/app goes away.
	// And possibly, we can look into doing the hub initialization inside
	// NewServer itself.
	if h != nil && message != nil {
		if metrics := h.platform.metricsIFace; metrics != nil {
			metrics.IncrementWebSocketBroadcastBufferSize(strconv.Itoa(h.connectionIndex), 1)
		}
		select {
		case h.broadcast <- message:
		case <-h.stop:
		}
	}
}

// InvalidateUser invalidates the cache for the given user.
func (h *Hub) InvalidateUser(userID string) {
	msg := &webConnInvalidateUserMessage{userID: userID}
	if h.platform.hubChannelIteration {
		h.membershipMu.Lock()
		defer h.membershipMu.Unlock()
		if !h.HasUser(userID) {
			return
		}
		msg.loadedChannels, msg.loadErr = h.platform.loadChannelMembership(userID)
	}
	select {
	case h.invalidateUser <- msg:
	case <-h.stop:
	}
}

// InvalidateAll invalidates the cached session state of every WebConn
// registered with this hub. Global counterpart of InvalidateUser.
func (h *Hub) InvalidateAll() {
	select {
	case h.invalidateAll <- struct{}{}:
	case <-h.stop:
	}
}

// InvalidateAllCache is like InvalidateAll but keeps session tokens, so
// each WebConn reloads its session on next use.
func (h *Hub) InvalidateAllCache() {
	select {
	case h.invalidateAllCache <- struct{}{}:
	case <-h.stop:
	}
}

// UpdateActivity sets the LastUserActivityAt field for the connection
// of the user.
func (h *Hub) UpdateActivity(userID, sessionToken string, activityAt int64) {
	select {
	case h.activity <- &webConnActivityMessage{
		userID:       userID,
		sessionToken: sessionToken,
		activityAt:   activityAt,
	}:
	case <-h.stop:
	}
}

// SendMessage sends the given message to the given connection.
func (h *Hub) SendMessage(conn *WebConn, msg model.WebSocketMessage) {
	select {
	case h.directMsg <- &webConnDirectMessage{
		conn: conn,
		msg:  msg,
	}:
	case <-h.stop:
	}
}

// ProcessAsync executes a function with hub-specific concurrency control
func (h *Hub) ProcessAsync(f func()) {
	h.hubSemaphore <- struct{}{}
	go func() {
		defer func() {
			<-h.hubSemaphore
		}()

		// Add timeout protection
		done := make(chan struct{})
		go func() {
			defer close(done)
			f()
		}()

		select {
		case <-done:
			// Function completed normally
		case <-time.After(5 * time.Second):
			h.platform.Log().Warn("ProcessAsync function timed out after 5 seconds")
		}
	}()
}

// Stop stops the hub.
func (h *Hub) Stop() {
	close(h.stop)
	<-h.didStop
	// Ensure that all remaining elements are processed
	// before shutting down.
	for range hubSemaphoreCount {
		h.hubSemaphore <- struct{}{}
	}
}

func (h *Hub) recordPostDelivery(marker *model.PostDeliveryMarker, userID string) {
	if marker == nil || userID == "" || userID == marker.UserId || h.platform.postDeliveryRecorder == nil {
		return
	}
	h.platform.postDeliveryRecorder(marker, userID)
}

// broadcastToConn delivers msg to a single web connection, if it is still registered and
// should receive the event. A post delivery is recorded only when the event is actually
// enqueued onto the connection's send buffer — never before the ShouldSendEvent check, never
// for an event a broadcast hook rejected for this connection, and never on the default branch
// where the buffer is full and the connection is dropped.
func (h *Hub) broadcastToConn(connIndex *hubConnectionIndex, webConn *WebConn, msg *model.WebSocketEvent, channelKey [16]byte, marker *model.PostDeliveryMarker, broadcastHooks []string, broadcastHookArgs []map[string]any) {
	if !connIndex.Has(webConn) {
		return
	}
	if !webConn.ShouldSendEvent(msg, channelKey) {
		return
	}

	hooked := h.runBroadcastHooks(msg, webConn, broadcastHooks, broadcastHookArgs)
	if hooked.IsRejected() {
		return
	}

	select {
	case webConn.send <- hooked:
		h.recordPostDelivery(marker, webConn.UserId)
	default:
		// Don't log the warning if it's an inactive connection.
		if webConn.Active.Load() {
			mlog.Error("webhub.broadcast: cannot send, closing websocket for user",
				mlog.String("user_id", webConn.UserId),
				mlog.String("conn_id", webConn.GetConnectionID()))
		}
		closeAndRemoveConn(connIndex, webConn)
	}
}

// Start starts the hub.
func (h *Hub) Start() {
	var doStart func()
	var doRecoverableStart func()
	var doRecover func()

	doStart = func() {
		mlog.Debug("Hub is starting", mlog.Int("index", h.connectionIndex))

		ticker := time.NewTicker(inactiveConnReaperInterval)
		defer ticker.Stop()

		policyTicker := h.platform.sessionPolicyClockOrReal().NewTicker(h.platform.sessionPolicyCheckPeriod())
		defer policyTicker.Stop()

		connIndex := newHubConnectionIndex(inactiveConnReaperInterval, h.platform.hubChannelIteration)

		for {
			select {
			case webSessionMessage := <-h.checkRegistered:
				var isRegistered bool
				for conn := range connIndex.ForUser(webSessionMessage.userID) {
					if !conn.Active.Load() {
						continue
					}
					if conn.GetSessionToken() == webSessionMessage.sessionToken {
						isRegistered = true
					}
				}
				webSessionMessage.isRegistered <- isRegistered
			case req := <-h.checkConn:
				var res webConnCheckResult
				if conn := connIndex.RemoveInactiveByConnectionID(req.userID, req.connectionID); conn != nil {
					res.conn = &CheckConnResult{
						ConnectionID:     req.connectionID,
						UserID:           req.userID,
						ActiveQueue:      conn.send,
						DeadQueue:        conn.deadQueue,
						DeadQueuePointer: conn.deadQueuePointer,
						ReuseCount:       conn.reuseCount + 1,
					}
				} else if conn := connIndex.ForConnection(req.connectionID); conn != nil && conn.UserId == req.userID {
					res.active = conn.Active.Load()
				}
				req.result <- res
			case req := <-h.connCount:
				req.result <- connIndex.ForUserActiveCount(req.userID)
			case req := <-h.hasUser:
				req.result <- connIndex.HasUser(req.userID)
			case <-ticker.C:
				connIndex.RemoveInactiveConnections()
			case <-policyTicker.Chan():
				if h.platform.MultiAuthPolicyEnabled() {
					var toClose []*WebConn
					for conn := range connIndex.All() {
						if h.platform.connSessionEnded(conn) {
							toClose = append(toClose, conn)
						}
					}
					for _, conn := range toClose {
						closeConnSessionExpired(connIndex, conn)
					}
				}
			case req := <-h.closeConns:
				var toClose []*WebConn
				shouldClose := func(conn *WebConn) bool {
					if req.SessionID != "" && conn.SessionID() != req.SessionID {
						return false
					}
					if req.SessionPolicyID != "" && conn.SessionPolicyID() != req.SessionPolicyID {
						return false
					}
					if req.CheckOnly {
						return h.platform.connSessionEnded(conn)
					}
					return true
				}
				conns := maps.Keys(connIndex.All())
				if req.UserID != "" {
					conns = connIndex.ForUser(req.UserID)
				}
				for conn := range conns {
					if shouldClose(conn) {
						toClose = append(toClose, conn)
					}
				}
				for _, conn := range toClose {
					closeConnSessionExpired(connIndex, conn)
				}
			case webConnReg := <-h.register:
				if webConnReg.conn.sendClosed.Load() {
					continue
				}

				// Mark the current one as active.
				// There is no need to check if it was inactive or not,
				// we will anyways need to make it active.
				webConnReg.conn.Active.Store(true)

				connIndex.Add(webConnReg.conn, webConnReg.loadedChannels)
				atomic.StoreInt64(&h.connectionCount, int64(connIndex.AllActive()))

				if webConnReg.conn.IsBasicAuthenticated() && webConnReg.conn.reuseCount == 0 {
					// The hello message should only be sent when the reuseCount is 0.
					// i.e in server restart, or long timeout, or fresh connection case.
					// In case of seq number not found in dead queue, it is handled by
					// the webconn write pump.
					webConnReg.conn.send <- webConnReg.conn.createHelloMessage()
				}
			case webConn := <-h.unregister:
				// If already removed (via queue full), then removing again becomes a noop.
				// But if not removed, mark inactive.
				webConn.Active.Store(false)

				atomic.StoreInt64(&h.connectionCount, int64(connIndex.AllActive()))

				if webConn.UserId == "" {
					continue
				}

				conns := connIndex.ForUser(webConn.UserId)
				// areAllInactive also returns true if there are no connections,
				// which is intentional.
				if areAllInactive(conns) {
					userID := webConn.UserId
					h.ProcessAsync(func() {
						// If this is an HA setup, get count for this user
						// from other nodes.
						var clusterCnt int
						var appErr *model.AppError
						if h.platform.Cluster() != nil {
							clusterCnt, appErr = h.platform.Cluster().WebConnCountForUser(userID)
						}
						if appErr != nil {
							mlog.Error("Error in trying to get the webconn count from cluster", mlog.Err(appErr))
							// We take a conservative approach
							// and do not set status to offline in case
							// there's an error, rather than potentially
							// incorrectly setting status to offline.
							return
						}
						// Only set to offline if there are no
						// active connections in other nodes as well.
						if clusterCnt == 0 {
							h.platform.QueueSetStatusOffline(userID, false)
						}
					})
					continue
				}
				var latestActivity int64
				for conn := range conns {
					if !conn.Active.Load() {
						continue
					}
					if conn.lastUserActivityAt > latestActivity {
						latestActivity = conn.lastUserActivityAt
					}
				}

				if h.platform.isUserAway(latestActivity) {
					userID := webConn.UserId
					h.platform.Go(func() {
						h.platform.SetStatusLastActivityAt(userID, latestActivity)
					})
				}
			case inv := <-h.invalidateUser:
				userID := inv.userID
				for webConn := range connIndex.ForUser(userID) {
					webConn.InvalidateCache()
				}

				if !connIndex.fastIteration {
					continue
				}

				if inv.loadErr != nil {
					h.platform.Log().Error("Error while invalidating channel member cache", mlog.String("user_id", userID), mlog.Err(inv.loadErr))
					for webConn := range connIndex.ForUser(userID) {
						closeAndRemoveConn(connIndex, webConn)
					}
					continue
				}
				connIndex.InvalidateCMCacheForUser(userID, inv.loadedChannels)
			case <-h.invalidateAll:
				// Mirrors the invalidateUser arm across every conn,
				// also clearing the session token so the next
				// IsBasicAuthenticated check short-circuits instead
				// of re-fetching from the cache.
				for webConn := range connIndex.All() {
					webConn.InvalidateCache()
					webConn.SetSessionToken("")
				}
				if connIndex.fastIteration {
					connIndex.clearChannels()
				}
			case <-h.invalidateAllCache:
				for webConn := range connIndex.All() {
					webConn.InvalidateCache()
				}
			case activity := <-h.activity:
				for webConn := range connIndex.ForUser(activity.userID) {
					if !webConn.Active.Load() {
						continue
					}
					if webConn.GetSessionToken() == activity.sessionToken {
						webConn.lastUserActivityAt = activity.activityAt
					}
				}
			case directMsg := <-h.directMsg:
				if !connIndex.Has(directMsg.conn) {
					continue
				}
				select {
				case directMsg.conn.send <- directMsg.msg:
				default:
					// Don't log the warning if it's an inactive connection.
					if directMsg.conn.Active.Load() {
						mlog.Error("webhub.broadcast: cannot send, closing websocket for user",
							mlog.String("user_id", directMsg.conn.UserId),
							mlog.String("conn_id", directMsg.conn.GetConnectionID()))
					}
					closeAndRemoveConn(connIndex, directMsg.conn)
				}
			case msg := <-h.broadcast:
				if metrics := h.platform.metricsIFace; metrics != nil {
					metrics.DecrementWebSocketBroadcastBufferSize(strconv.Itoa(h.connectionIndex), 1)
				}

				// Remove the broadcast hook information before precomputing the JSON so that those aren't included in it
				msg, broadcastHooks, broadcastHookArgs := msg.WithoutBroadcastHooks()
				msg, deliveryMarker := msg.WithoutRecordPostDelivery()

				msg = msg.PrecomputeJSON()

				// Decoded once here; each connection's ShouldSendEvent uses it to check channel membership.
				channelKey, ok := model.DecodeId(msg.GetBroadcast().ChannelId)
				if !ok && msg.GetBroadcast().ChannelId != "" {
					// No channel the server made has such an ID, so no connection can be a member.
					mlog.Warn("webhub: event channel ID does not decode, dropping the event",
						mlog.String("channel_id", msg.GetBroadcast().ChannelId),
						mlog.String("event", string(msg.EventType())))
					continue
				}
				fastIteration := connIndex.fastIteration

				broadcast := func(webConn *WebConn) {
					h.broadcastToConn(connIndex, webConn, msg, channelKey, deliveryMarker, broadcastHooks, broadcastHookArgs)
				}

				// Quick return for a single connection.
				if webConn := connIndex.ForConnection(msg.GetBroadcast().ConnectionId); webConn != nil {
					broadcast(webConn)
					continue
				}

				var targetConns iter.Seq[*WebConn]
				if userID := msg.GetBroadcast().UserId; userID != "" {
					targetConns = connIndex.ForUser(userID)
				} else if channelID := msg.GetBroadcast().ChannelId; channelID != "" && fastIteration {
					targetConns = connIndex.ForChannel(channelKey)
				}
				if targetConns != nil {
					for webConn := range targetConns {
						broadcast(webConn)
					}
					continue
				}

				// There are multiple hubs in a system. So while supporting both channel based iteration and the old
				// method, there would be events scoped to a channel being sent to multiple hubs. And only one hub would
				// have the targetConns. Therefore, we need to stop here if channel based iteration is enabled, and it's a
				// channel-scoped event.
				if channelID := msg.GetBroadcast().ChannelId; channelID != "" && fastIteration {
					continue
				}

				for webConn := range connIndex.All() {
					broadcast(webConn)
				}
			case reply := <-h.snapshotConns:
				var active []*WebConn
				for webConn := range connIndex.All() {
					if webConn.Active.Load() {
						active = append(active, webConn)
					}
				}
				reply <- active
			case <-h.stop:
				for webConn := range connIndex.All() {
					webConn.Close()
					h.platform.SetStatusOffline(webConn.UserId, false, false)
				}

				h.explicitStop = true
				close(h.didStop)

				return
			}
		}
	}

	doRecoverableStart = func() {
		defer doRecover()
		doStart()
	}

	doRecover = func() {
		if !h.explicitStop {
			if r := recover(); r != nil {
				mlog.Error("Recovering from Hub panic.", mlog.Any("panic", r))
			} else {
				mlog.Error("Webhub stopped unexpectedly. Recovering.")
			}

			mlog.Error(string(debug.Stack()))

			go doRecoverableStart()
		}
	}

	go doRecoverableStart()
}

// areAllInactive returns whether all of the connections
// are inactive or not. It also returns true if there are
// no connections which is also intentional.
func areAllInactive(conns iter.Seq[*WebConn]) bool {
	for conn := range conns {
		if conn.Active.Load() {
			return false
		}
	}
	return true
}

// closeAndRemoveConn closes the send channel which will close the
// websocket connection, and then it removes the webConn from the conn index.
func closeAndRemoveConn(connIndex *hubConnectionIndex, conn *WebConn) {
	if !conn.sendClosed.CompareAndSwap(false, true) {
		return
	}
	close(conn.send)
	connIndex.Remove(conn)
}

func closeConnSessionExpired(connIndex *hubConnectionIndex, conn *WebConn) {
	conn.closeCode.Store(model.WebSocketCloseSessionExpired)
	closeAndRemoveConn(connIndex, conn)
}

func (ps *PlatformService) SetSessionEndChecker(fn func(*model.Session) string) {
	if fn == nil {
		ps.sessionEndChecker.Store(nil)
		return
	}
	ps.sessionEndChecker.Store(&fn)
}

// connSessionEnded reports whether the connection's session must end now. The
// connection's copy misses activity over HTTP or on another node, so a session
// that looks over is read again first.
func (ps *PlatformService) connSessionEnded(conn *WebConn) bool {
	session := conn.GetSession()
	if session == nil || ps.checkSessionEnd(session) == "" {
		return false
	}
	latest, err := ps.Store.Session().Get(request.EmptyContext(ps.Log()), session.Id)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return true
		}
		ps.Log().Warn("Could not read a session that looks over; it is checked again later", mlog.String("session_id", session.Id), mlog.Err(err))
		return false
	}
	conn.SetSession(latest)
	return ps.checkSessionEnd(latest) != ""
}

func (ps *PlatformService) checkSessionEnd(session *model.Session) string {
	fn := ps.sessionEndChecker.Load()
	if fn == nil {
		return ""
	}
	return (*fn)(session)
}

func (ps *PlatformService) SetSessionPolicyClock(clock clockwork.Clock, interval time.Duration) {
	ps.sessionPolicyClock.Store(&clock)
	ps.sessionPolicyInterval.Store(int64(interval))
}

func (ps *PlatformService) sessionPolicyClockOrReal() clockwork.Clock {
	if c := ps.sessionPolicyClock.Load(); c != nil {
		return *c
	}
	return clockwork.NewRealClock()
}

func (ps *PlatformService) sessionPolicyCheckPeriod() time.Duration {
	if d := time.Duration(ps.sessionPolicyInterval.Load()); d > 0 {
		return d
	}
	return sessionPolicyCheckInterval
}

func (ps *PlatformService) closeWebConnsLocal(req closeWebConnsMsg) {
	hubs := ps.hubs
	if req.UserID != "" {
		hub := ps.GetHubForUserId(req.UserID)
		if hub == nil {
			return
		}
		hubs = []*Hub{hub}
	}
	for _, hub := range hubs {
		select {
		case hub.closeConns <- req:
		case <-hub.stop:
		}
	}
}

func (ps *PlatformService) broadcastCloseWebConns(req closeWebConnsMsg) {
	ps.closeWebConnsLocal(req)
	if ps.clusterIFace == nil {
		return
	}
	data, err := json.Marshal(req)
	if err != nil {
		ps.Log().Error("Failed to marshal closeWebConnsMsg", mlog.Err(err))
		return
	}
	ps.clusterIFace.SendClusterMessage(&model.ClusterMessage{
		Event:            model.ClusterEventCloseWebConns,
		SendType:         model.ClusterSendBestEffort,
		WaitForAllToSend: false,
		Data:             data,
	})
}

func (ps *PlatformService) CloseWebConnsForSession(userID, sessionID string) {
	if sessionID == "" {
		return
	}
	ps.broadcastCloseWebConns(closeWebConnsMsg{UserID: userID, SessionID: sessionID})
}

func (ps *PlatformService) RevalidateWebConnsForSessionPolicy(sessionPolicyID string) {
	if sessionPolicyID == "" {
		return
	}
	ps.broadcastCloseWebConns(closeWebConnsMsg{SessionPolicyID: sessionPolicyID, CheckOnly: true})
}

// hubConnectionIndex provides fast addition, removal, and iteration of web connections.
// It requires 4 functionalities which need to be very fast:
// - check if a connection exists or not.
// - get all connections for a given userID.
// - get all connections for a given channelID.
// - get all connections.
type hubConnectionIndex struct {
	// byUserId stores the set of connections for a given userID
	byUserId map[string]map[*WebConn]struct{}
	// byChannelKey stores the set of connections for each channel, by the channel ID's decoded key
	byChannelKey map[[16]byte]connSet
	// byConnection serves the dual purpose of storing the channelIDs
	// and also to get all connections
	byConnection   map[*WebConn]channelList
	byConnectionId map[string]*WebConn
	// staleThreshold is the limit beyond which inactive connections
	// will be deleted.
	staleThreshold time.Duration

	fastIteration bool
}

func newHubConnectionIndex(interval time.Duration, fastIteration bool) *hubConnectionIndex {
	return &hubConnectionIndex{
		byUserId:       make(map[string]map[*WebConn]struct{}),
		byChannelKey:   make(map[[16]byte]connSet),
		byConnection:   make(map[*WebConn]channelList),
		byConnectionId: make(map[string]*WebConn),
		staleThreshold: interval,
		fastIteration:  fastIteration,
	}
}

func (i *hubConnectionIndex) Add(wc *WebConn, channels channelList) {
	if i.fastIteration {
		i.addToChannels(channels, wc)
	}

	// Initialize the user's map if it doesn't exist
	if _, ok := i.byUserId[wc.UserId]; !ok {
		i.byUserId[wc.UserId] = make(map[*WebConn]struct{})
	}
	i.byUserId[wc.UserId][wc] = struct{}{}
	i.byConnection[wc] = channels
	i.byConnectionId[wc.GetConnectionID()] = wc
}

func (i *hubConnectionIndex) Remove(wc *WebConn) {
	channels, ok := i.byConnection[wc]
	if !ok {
		return
	}

	// Remove from byUserId
	if userConns, ok := i.byUserId[wc.UserId]; ok {
		delete(userConns, wc)
		if len(userConns) == 0 {
			delete(i.byUserId, wc.UserId)
		}
	}

	if i.fastIteration {
		i.removeFromChannels(channels, wc)
	}

	delete(i.byConnection, wc)
	delete(i.byConnectionId, wc.GetConnectionID())
}

func (i *hubConnectionIndex) InvalidateCMCacheForUser(userID string, channels channelList) {
	// Get all connections for this user
	conns := i.ForUser(userID)

	// Remove all user connections from existing channels
	for conn := range conns {
		if previous, ok := i.byConnection[conn]; ok {
			i.removeFromChannels(previous, conn)
		}
	}

	// Add connections to new channels
	for conn := range conns {
		i.addToChannels(channels, conn)
		if _, ok := i.byConnection[conn]; ok {
			// The user's connections all share this one list. That is safe because lists are only
			// replaced, never modified in place; modifying it would change every connection's list.
			i.byConnection[conn] = channels
		}
	}
}

func (i *hubConnectionIndex) Has(wc *WebConn) bool {
	_, ok := i.byConnection[wc]
	return ok
}

// HasUser reports whether any connection of the user, active or not, is in the index.
func (i *hubConnectionIndex) HasUser(id string) bool {
	return len(i.byUserId[id]) > 0
}

// ForUser returns all connections for a user ID.
func (i *hubConnectionIndex) ForUser(id string) iter.Seq[*WebConn] {
	return maps.Keys(i.byUserId[id])
}

// ForChannel returns all connections for the channel with the given decoded key.
func (i *hubConnectionIndex) ForChannel(channelKey [16]byte) iter.Seq[*WebConn] {
	set := i.byChannelKey[channelKey]
	return set.all()
}

// removeFromChannel removes wc from the channel's set and drops the set once it is empty.
func (i *hubConnectionIndex) addToChannels(channels channelList, wc *WebConn) {
	for _, channelKey := range channels {
		addToConnSet(i.byChannelKey, channelKey, wc)
	}
}

func (i *hubConnectionIndex) removeFromChannels(channels channelList, wc *WebConn) {
	for _, channelKey := range channels {
		removeFromConnSet(i.byChannelKey, channelKey, wc)
	}
}

func addToConnSet[K comparable](m map[K]connSet, k K, wc *WebConn) {
	set := m[k]
	set.add(wc)
	m[k] = set
}

// removeFromConnSet removes wc from the channel's set and drops the set once it is empty.
func removeFromConnSet[K comparable](m map[K]connSet, k K, wc *WebConn) {
	set, ok := m[k]
	if !ok {
		return
	}
	set.remove(wc)
	if set.len() == 0 {
		delete(m, k)
		return
	}
	m[k] = set
}

// channelList is a connection's channels, as decoded keys.
type channelList [][16]byte

func newChannelList(cm map[string]string) channelList {
	l := make(channelList, 0, len(cm))
	for channelID := range cm {
		channelKey, ok := model.DecodeId(channelID)
		if !ok {
			mlog.Warn("webhub: channel ID does not decode, its events will not be delivered", mlog.String("channel_id", channelID))
			continue
		}
		l = append(l, channelKey)
	}
	return l
}

const connSetSmallMax = 64

// connSet holds a channel's connections: a slice while there are at most connSetSmallMax, a map beyond that.
type connSet struct {
	small []*WebConn
	large map[*WebConn]struct{}
}

func (s *connSet) add(wc *WebConn) {
	if s.large != nil {
		s.large[wc] = struct{}{}
		return
	}
	if slices.Contains(s.small, wc) {
		return
	}
	if len(s.small) < connSetSmallMax {
		s.small = append(s.small, wc)
		return
	}
	s.large = make(map[*WebConn]struct{}, 2*connSetSmallMax)
	for _, c := range s.small {
		s.large[c] = struct{}{}
	}
	s.large[wc] = struct{}{}
	s.small = nil
}

func (s *connSet) remove(wc *WebConn) {
	if s.large != nil {
		delete(s.large, wc)
		return
	}
	if i := slices.Index(s.small, wc); i >= 0 {
		s.small = slices.Delete(s.small, i, i+1)
	}
}

func (s *connSet) len() int {
	return len(s.small) + len(s.large)
}

// all yields the set's connections. The slice is walked from the end, so the hub can remove the
// connection it is visiting: remove shifts down only the elements after it, which were already visited.
func (s *connSet) all() iter.Seq[*WebConn] {
	if s.large != nil {
		return maps.Keys(s.large)
	}
	small := s.small
	return func(yield func(*WebConn) bool) {
		// slices.Backward would be a second closure on every channel event, 36 allocations more per event.
		// The loop is written as i > 0 over small[i-1] so that go fix's slicesbackward does not rewrite it.
		for i := len(small); i > 0; i-- {
			if wc := small[i-1]; wc != nil && !yield(wc) {
				return
			}
		}
	}
}

// clearChannels empties the channel-routing index in one shot. Intended
// for paths that have already invalidated every conn registered with
// the hub: any broadcast addressed to a channel will be filtered out
// upstream by ShouldSendEvent, so the routing entries are dead weight
// until conns either re-handshake or fully reconnect (both of which
// repopulate the index via Add).
func (i *hubConnectionIndex) clearChannels() {
	clear(i.byChannelKey)
}

// ForUserActiveCount returns the number of active connections for a userID
func (i *hubConnectionIndex) ForUserActiveCount(id string) int {
	cnt := 0
	for conn := range i.ForUser(id) {
		if conn.Active.Load() {
			cnt++
		}
	}
	return cnt
}

// ForConnection returns the connection from its ID.
func (i *hubConnectionIndex) ForConnection(id string) *WebConn {
	return i.byConnectionId[id]
}

// All returns the full webConn index.
func (i *hubConnectionIndex) All() map[*WebConn]channelList {
	return i.byConnection
}

// RemoveInactiveByConnectionID removes an inactive connection for the given
// userID and connectionID.
func (i *hubConnectionIndex) RemoveInactiveByConnectionID(userID, connectionID string) *WebConn {
	// To handle empty sessions.
	if userID == "" {
		return nil
	}
	for conn := range i.ForUser(userID) {
		if conn.GetConnectionID() == connectionID && !conn.Active.Load() {
			i.Remove(conn)
			return conn
		}
	}
	return nil
}

// RemoveInactiveConnections removes all inactive connections whose lastUserActivityAt
// exceeded staleThreshold.
func (i *hubConnectionIndex) RemoveInactiveConnections() {
	now := model.GetMillis()
	for conn := range i.byConnection {
		if !conn.Active.Load() && now-conn.lastUserActivityAt > i.staleThreshold.Milliseconds() {
			i.Remove(conn)
		}
	}
}

// AllActive returns the number of active connections.
// This is only called during register/unregister so we can take
// a bit of perf hit here.
func (i *hubConnectionIndex) AllActive() int {
	cnt := 0
	for conn := range i.byConnection {
		if conn.Active.Load() {
			cnt++
		}
	}
	return cnt
}
