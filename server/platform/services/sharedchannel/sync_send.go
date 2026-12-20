// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sharedchannel

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/platform/services/remotecluster"
)

type syncTask struct {
	id        string
	channelID string
	userID    string
	remoteID  string
	AddedAt   time.Time
	// existingMsg is used to add information to the task on creation
	// instead of waiting until the task is processed to fetch it. If
	// a new task with the same ID is scheduled, its existingMsg will
	// replace the previous one
	existingMsg *model.SyncMsg
	retryCount  int
	retryMsg    *model.SyncMsg
	schedule    time.Time
	// originRemoteID is the remote that initiated this change; it will be
	// skipped when syncing to prevent echo-back.
	originRemoteID string
	// catchUp marks tasks queued when this node becomes leader. They are processed
	// only when no other task is ready, so a large catch-up does not delay live changes.
	catchUp bool
}

func newSyncTask(channelID, userID string, remoteID string, existingMsg, retryMsg *model.SyncMsg) syncTask {
	var retryID string
	if retryMsg != nil {
		retryID = retryMsg.Id
	}

	// Generate a unique task ID
	taskID := channelID + userID + remoteID + retryID // combination of ids to avoid duplicates

	// For batch tasks, add a batch identifier to make the ID unique
	if existingMsg != nil && len(existingMsg.MembershipChanges) > 1 {
		batchID := model.NewId()[:8] // Use a short unique ID for the batch
		taskID = channelID + "batch" + batchID + remoteID + retryID
	}

	return syncTask{
		id:          taskID,
		channelID:   channelID,
		userID:      userID,
		remoteID:    remoteID, // empty means update all remote clusters
		existingMsg: existingMsg,
		retryMsg:    retryMsg,
		schedule:    time.Now(),
	}
}

// incRetry increments the retry counter and returns true if MaxRetries not exceeded.
func (st *syncTask) incRetry() bool {
	st.retryCount++
	return st.retryCount <= MaxRetries
}

// NotifyChannelChanged is called to indicate that a shared channel has been modified,
// thus triggering an update to all remote clusters.
func (scs *Service) NotifyChannelChanged(channelID string) {
	if rcs := scs.server.GetRemoteClusterService(); rcs == nil {
		return
	}

	task := newSyncTask(channelID, "", "", nil, nil)
	task.schedule = time.Now().Add(NotifyMinimumDelay)
	scs.addTask(task)
}

// NotifyUserProfileChanged is called to indicate that a user has modified their user
// profile (name, username, email, custom status, profile image)
func (scs *Service) NotifyUserProfileChanged(userID string) {
	if rcs := scs.server.GetRemoteClusterService(); rcs == nil {
		return
	}

	scusers, err := scs.server.GetStore().SharedChannel().GetUsersForUser(userID)
	if err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Failed to fetch shared channel users",
			mlog.String("user_id", userID),
			mlog.Err(err),
		)
		return
	}
	if len(scusers) == 0 {
		return
	}

	notified := make(map[string]struct{})

	for _, user := range scusers {
		// update every user + remote combination they belong to.
		// Redundant updates (ie. to same remote for multiple channels) will be
		// filtered out.

		combo := user.UserId + user.RemoteId
		if _, ok := notified[combo]; ok {
			continue
		}
		notified[combo] = struct{}{}
		task := newSyncTask(user.ChannelId, "", user.RemoteId, nil, nil)
		task.schedule = time.Now().Add(NotifyMinimumDelay)
		scs.addTask(task)
	}
}

// NotifyUserStatusChanged is called to indicate that a user has modified their status
func (scs *Service) NotifyUserStatusChanged(status *model.Status) {
	if rcs := scs.server.GetRemoteClusterService(); rcs == nil {
		return
	}

	if *scs.server.Config().ConnectedWorkspacesSettings.DisableSharedChannelsStatusSync {
		return
	}

	if status.UserId == "" {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Received invalid status for sync",
			mlog.String("user_id", status.UserId),
		)
		return
	}

	scusers, err := scs.server.GetStore().SharedChannel().GetUsersForUser(status.UserId)
	if err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Failed to fetch shared channel users",
			mlog.String("user_id", status.UserId),
			mlog.Err(err),
		)
		return
	}
	if len(scusers) == 0 {
		return
	}

	existingMsg := &model.SyncMsg{Statuses: []*model.Status{status}}
	notified := make(map[string]struct{})

	for _, user := range scusers {
		// update every user + remote combination they belong to.
		// Redundant updates (ie. to same remote for multiple channels) will be
		// filtered out.
		combo := user.UserId + user.RemoteId
		if _, ok := notified[combo]; ok {
			continue
		}
		notified[combo] = struct{}{}
		task := newSyncTask(user.ChannelId, user.UserId, user.RemoteId, existingMsg, nil)
		task.schedule = time.Now().Add(NotifyMinimumDelay)
		scs.addTask(task)
	}
}

func (scs *Service) SendPendingInvitesForRemote(rc *model.RemoteCluster) {
	if rcs := scs.server.GetRemoteClusterService(); rcs == nil {
		return
	}

	scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Processing pending invites for remote after reconnection",
		mlog.String("remote", rc.DisplayName),
		mlog.String("remote_id", rc.RemoteId),
	)

	opts := model.SharedChannelRemoteFilterOpts{
		RemoteId:         rc.RemoteId,
		ExcludeConfirmed: true,
	}
	scrs, err := scs.server.GetStore().SharedChannel().GetRemotes(0, 999999, opts)
	if err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Failed to fetch shared channel remotes for pending invites",
			mlog.String("remote", rc.DisplayName),
			mlog.String("remote_id", rc.RemoteId),
			mlog.Err(err),
		)
		return
	}

	for _, scr := range scrs {
		channel, err := scs.server.GetStore().Channel().Get(scr.ChannelId, true)
		if err != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Failed to fetch channel for pending invite",
				mlog.String("remote_id", scr.RemoteId),
				mlog.String("channel_id", scr.ChannelId),
				mlog.String("sharedchannelremote_id", scr.Id),
				mlog.Err(err),
			)
			continue
		}

		if err := scs.SendChannelInvite(channel, scr.CreatorId, rc); err != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Failed to send pending invite",
				mlog.String("remote_id", scr.RemoteId),
				mlog.String("channel_id", scr.ChannelId),
				mlog.String("sharedchannelremote_id", scr.Id),
				mlog.Err(err),
			)
			continue
		}

		scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Pending invite sent",
			mlog.String("remote", rc.DisplayName),
			mlog.String("remote_id", rc.RemoteId),
			mlog.String("channel_id", scr.ChannelId),
			mlog.String("sharedchannelremote_id", scr.Id),
		)
	}
}

// ForceSyncForRemote causes all channels shared with the remote to be synchronized.
func (scs *Service) ForceSyncForRemote(rc *model.RemoteCluster) {
	scs.forceSyncForRemote(rc, false)
}

func (scs *Service) forceSyncForRemote(rc *model.RemoteCluster, catchUp bool) {
	if rcs := scs.server.GetRemoteClusterService(); rcs == nil {
		return
	}

	// fetch all channels shared with this remote.
	opts := model.SharedChannelRemoteFilterOpts{
		RemoteId: rc.RemoteId,
	}
	scrs, err := scs.server.GetStore().SharedChannel().GetRemotes(0, 999999, opts)
	if err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Failed to fetch shared channel remotes",
			mlog.String("remote", rc.DisplayName),
			mlog.String("remote_id", rc.RemoteId),
			mlog.Err(err),
		)
		return
	}

	for _, scr := range scrs {
		task := newSyncTask(scr.ChannelId, "", rc.RemoteId, nil, nil)
		task.schedule = time.Now().Add(NotifyMinimumDelay)
		task.catchUp = catchUp
		scs.addTask(task)
	}
}

// addTask adds or re-adds a task to the queue.
func (scs *Service) addTask(task syncTask) {
	task.AddedAt = time.Now()

	scs.mux.Lock()
	if originalTask, ok := scs.tasks[task.id]; ok {
		// if the task was already scheduled, we only update the
		// existingMsg in case there is new information
		originalTask.existingMsg = task.existingMsg

		// originRemoteID identifies which remote initiated a change so processTask
		// can skip sending back to that remote. When multiple events merge within
		// the NotifyMinimumDelay window we can only safely skip a remote if every
		// merged event came from that same remote. If the origins differ (e.g.
		// remote-A join + remote-B join, or remote join + local join) we must clear
		// originRemoteID so the sync fans out to all remotes. The receiver is
		// idempotent, so the worst case is a redundant sync to the originating remote.
		if task.originRemoteID != originalTask.originRemoteID {
			originalTask.originRemoteID = ""
		}

		if !task.catchUp {
			originalTask.catchUp = false
		}
		scs.tasks[task.id] = originalTask
	} else {
		scs.tasks[task.id] = task
	}
	scs.mux.Unlock()

	// wake up the sync goroutine
	select {
	case scs.changeSignal <- struct{}{}:
	default:
		// that's ok, the sync routine is already busy
	}
}

// syncLoop runs on every node, via a dedicated goroutine, to wait for notifications of channel
// changes. The leader updates each remote based on those changes; other nodes send them to the leader.
func (scs *Service) syncLoop(done chan struct{}) {
	// create a timer to periodically check the task queue, but only if there is
	// a delayed task in the queue.
	delay := time.NewTimer(NotifyMinimumDelay)
	defer stopTimer(delay)

	// wait for channel changed signal and update for oldest task.
	for {
		select {
		case <-scs.changeSignal:
			if wait := scs.doSync(done); wait > 0 {
				stopTimer(delay)
				delay.Reset(wait)
			}
		case <-delay.C:
			if wait := scs.doSync(done); wait > 0 {
				delay.Reset(wait)
			}
		case <-done:
			return
		}
	}
}

func stopTimer(timer *time.Timer) {
	timer.Stop()
	select {
	case <-timer.C:
	default:
	}
}

// doSync checks the task queue for any tasks to be processed and processes, or sends to the
// leader, all that are ready, until done is closed. If any delayed tasks remain in queue then
// the duration until the next scheduled task is returned.
func (scs *Service) doSync(done <-chan struct{}) time.Duration {
	var task syncTask
	var ok bool
	var shortestWait time.Duration
	metrics := scs.server.GetMetrics()

	if metrics != nil {
		scs.mux.Lock()
		size := len(scs.tasks)
		scs.mux.Unlock()
		metrics.ObserveSharedChannelsQueueSize(int64(size))
	}

	for {
		select {
		case <-done:
			return 0
		default:
		}

		task, ok, shortestWait = scs.removeOldestTask()
		if !ok {
			break
		}

		if metrics != nil {
			metrics.ObserveSharedChannelsTaskInQueueDuration(time.Since(task.AddedAt).Seconds())
		}

		// Checked before each task so a node that loses leadership stops processing its backlog.
		if cluster := scs.server.GetCluster(); cluster != nil && !scs.server.IsLeader() {
			scs.sendTaskToCluster(cluster, task, false)
			continue
		}

		if err := scs.processTask(task); err != nil {
			// put task back into map so it will update again
			if task.incRetry() {
				task.schedule = time.Now().Add(SyncRetryDelay)
				scs.addTask(task)
			} else {
				scs.server.Log().Error("Failed to synchronize shared channel",
					mlog.String("channel_id", task.channelID),
					mlog.String("remote_id", task.remoteID),
					mlog.Err(err),
				)
			}
		}
	}
	return shortestWait
}

// clusterSyncTask is a sync task sent by a node that is not the leader. Only the leader queues it.
type clusterSyncTask struct {
	ID             string         `json:"id"`
	ChannelID      string         `json:"channel_id,omitempty"`
	UserID         string         `json:"user_id,omitempty"`
	RemoteID       string         `json:"remote_id,omitempty"`
	OriginRemoteID string         `json:"origin_remote_id,omitempty"`
	ExistingMsg    *model.SyncMsg `json:"existing_msg,omitempty"`
	RetryMsg       *model.SyncMsg `json:"retry_msg,omitempty"`
	RetryCount     int            `json:"retry_count,omitempty"`
	CatchUp        bool           `json:"catch_up,omitempty"`
	// Handoff marks tasks sent by a node that stopped its sync loop. The next leader may not
	// be elected yet, so other nodes hold them until the next leader change.
	Handoff bool `json:"handoff,omitempty"`
}

func (ct *clusterSyncTask) isValid() error {
	if ct.ID == "" {
		return errors.New("missing task id")
	}
	if ct.ChannelID == "" && ct.RemoteID == "" {
		return errors.New("task has neither a channel id nor a remote id")
	}
	for name, id := range map[string]string{"channel_id": ct.ChannelID, "remote_id": ct.RemoteID, "origin_remote_id": ct.OriginRemoteID} {
		if id != "" && !model.IsValidId(id) {
			return fmt.Errorf("invalid %s", name)
		}
	}
	if ct.RetryCount < 0 || ct.RetryCount > MaxRetries {
		return fmt.Errorf("invalid retry count %d", ct.RetryCount)
	}
	return nil
}

func (scs *Service) sendTaskToCluster(cluster einterfaces.ClusterInterface, task syncTask, handoff bool) {
	data, err := json.Marshal(clusterSyncTask{
		ID:             task.id,
		ChannelID:      task.channelID,
		UserID:         task.userID,
		RemoteID:       task.remoteID,
		OriginRemoteID: task.originRemoteID,
		ExistingMsg:    task.existingMsg,
		RetryMsg:       task.retryMsg,
		RetryCount:     task.retryCount,
		CatchUp:        task.catchUp,
		Handoff:        handoff,
	})
	if err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Failed to marshal sync task for the cluster leader",
			mlog.String("channel_id", task.channelID),
			mlog.String("remote_id", task.remoteID),
			mlog.Err(err),
		)
		return
	}

	cluster.SendClusterMessage(&model.ClusterMessage{
		Event:    model.ClusterEventSharedChannelSyncTask,
		SendType: model.ClusterSendReliable,
		Data:     data,
	})
}

// handOffTasks sends every queued task to the cluster. Called once the sync loop has stopped.
func (scs *Service) handOffTasks() {
	cluster := scs.server.GetCluster()
	if cluster == nil {
		return
	}

	scs.mux.Lock()
	tasks := scs.tasks
	scs.tasks = make(map[string]syncTask)
	scs.mux.Unlock()

	for _, task := range tasks {
		scs.sendTaskToCluster(cluster, task, true)
	}
}

// HandleClusterSyncTask queues a sync task sent by another node on the leader. Other nodes never
// send a received task on, or every node would rebroadcast every task.
func (scs *Service) HandleClusterSyncTask(msg *model.ClusterMessage) {
	var data clusterSyncTask
	if err := json.Unmarshal(msg.Data, &data); err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Failed to unmarshal sync task from cluster",
			mlog.Err(err),
		)
		return
	}
	if err := data.isValid(); err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Invalid sync task from cluster",
			mlog.String("channel_id", data.ChannelID),
			mlog.String("remote_id", data.RemoteID),
			mlog.Err(err),
		)
		return
	}

	task := syncTask{
		id:             data.ID,
		channelID:      data.ChannelID,
		userID:         data.UserID,
		remoteID:       data.RemoteID,
		originRemoteID: data.OriginRemoteID,
		existingMsg:    data.ExistingMsg,
		retryMsg:       data.RetryMsg,
		retryCount:     data.RetryCount,
		catchUp:        data.CatchUp,
		schedule:       time.Now(),
	}

	// The leader check and the hold share mux with takeHandoffTasks, so a task cannot be held
	// after this node has already taken its held tasks on becoming leader.
	scs.mux.Lock()
	leader := scs.server.IsLeader()
	stopped := scs.stopped
	if !leader && data.Handoff {
		scs.holdHandoffTask(task)
	}
	scs.mux.Unlock()

	// A handoff reaches every node and the others hold it, so a stopped leader drops it.
	if !leader || (stopped && data.Handoff) {
		return
	}
	if stopped {
		if cluster := scs.server.GetCluster(); cluster != nil {
			scs.sendTaskToCluster(cluster, task, true)
		}
		return
	}
	scs.addTask(task)
}

// removeOldestTask removes and returns the oldest task in the task map.
// A task coming in via NotifyChannelChanged must stay in queue for at least
// `NotifyMinimumDelay` to ensure we don't go nuts trying to sync during a bulk update.
// Catch-up tasks are returned only when no other task is ready.
// If no tasks are available then false is returned.
func (scs *Service) removeOldestTask() (syncTask, bool, time.Duration) {
	scs.mux.Lock()
	defer scs.mux.Unlock()

	var oldestTask, oldestCatchUpTask syncTask
	var oldestKey, oldestCatchUpKey string
	var shortestWait time.Duration

	for key, task := range scs.tasks {
		// check if task is ready
		if wait := time.Until(task.schedule); wait > 0 {
			if wait < shortestWait || shortestWait == 0 {
				shortestWait = wait
			}
			continue
		}
		// task is ready; check if it's the oldest ready task of its kind
		if task.catchUp {
			if oldestCatchUpKey == "" || task.AddedAt.Before(oldestCatchUpTask.AddedAt) {
				oldestCatchUpKey = key
				oldestCatchUpTask = task
			}
			continue
		}
		if oldestKey == "" || task.AddedAt.Before(oldestTask.AddedAt) {
			oldestKey = key
			oldestTask = task
		}
	}

	if oldestKey == "" {
		oldestKey = oldestCatchUpKey
		oldestTask = oldestCatchUpTask
	}

	if oldestKey != "" {
		delete(scs.tasks, oldestKey)
		return oldestTask, true, shortestWait
	}
	return oldestTask, false, shortestWait
}

// processTask updates one or more remote clusters with any new channel content.
func (scs *Service) processTask(task syncTask) error {
	// map is used to ensure remotes don't get sync'd twice, such as when
	// they have the autoinvited flag and have explicitly subscribed to a channel.
	remotesMap := make(map[string]*model.RemoteCluster)

	if task.remoteID == "" {
		filter := model.RemoteClusterQueryFilter{
			InChannel:     task.channelID,
			OnlyConfirmed: true,
		}
		remotes, err := scs.server.GetStore().RemoteCluster().GetAll(0, 999999, filter)
		if err != nil {
			return err
		}
		for _, r := range remotes {
			// Skip the remote that originated this membership change
			if task.originRemoteID != "" && r.RemoteId == task.originRemoteID {
				continue
			}
			remotesMap[r.RemoteId] = r
		}

		// add all confirmed remotes that have the autoinvited option.
		filter = model.RemoteClusterQueryFilter{
			RequireOptions: model.BitflagOptionAutoInvited,
			OnlyConfirmed:  true,
		}
		remotesAutoInvited, err := scs.server.GetStore().RemoteCluster().GetAll(0, 999999, filter)
		if err != nil {
			return err
		}
		for _, r := range remotesAutoInvited {
			// Skip the remote that originated this membership change
			if task.originRemoteID != "" && r.RemoteId == task.originRemoteID {
				continue
			}
			remotesMap[r.RemoteId] = r
		}
	} else {
		rc, err := scs.server.GetStore().RemoteCluster().Get(task.remoteID, false)
		if err != nil {
			// The remote cluster has been deleted or no longer exists; there is
			// nothing to sync, so drop the task rather than retrying and logging
			// an error on every change for the orphaned reference.
			if errors.Is(err, sql.ErrNoRows) {
				scs.selfHealOrphanedSharedChannelRemote(task.channelID, task.remoteID)
				return nil
			}
			return err
		}
		if !rc.IsOnline() {
			return fmt.Errorf("Failed updating shared channel '%s' for offline remote cluster '%s'", task.channelID, rc.DisplayName)
		}
		remotesMap[rc.RemoteId] = rc
	}

	for _, rc := range remotesMap {
		rtask := task
		rtask.remoteID = rc.RemoteId
		if err := scs.syncForRemote(rtask, rc); err != nil {
			// retry, spaced by SyncRetryDelay to avoid hammering the remote...
			if rtask.incRetry() {
				// A task with no specific remote fans out to every remote in this loop, and
				// each rtask is a copy that still carries the original (remote-less) task id.
				// Give the per-remote retry a distinct, remote-specific id so addTask (which
				// merges on id) keeps a separate retry task per failed remote instead of
				// collapsing them into one. Single-remote tasks already have a remote-specific
				// id, so leave those untouched (recomputing would grow the id on every retry).
				if task.remoteID == "" {
					rtask.id = task.id + rc.RemoteId
				}
				rtask.schedule = time.Now().Add(SyncRetryDelay)
				scs.addTask(rtask)
			} else {
				scs.server.Log().Error("Failed to synchronize shared channel for remote cluster",
					mlog.String("channel_id", rtask.channelID),
					mlog.String("remote", rc.DisplayName),
					mlog.Err(err),
				)
			}
		}
	}
	return nil
}

// selfHealOrphanedSharedChannelRemote handles a SharedChannelRemote row that still
// references a RemoteCluster which has been soft-deleted or removed. Left alone, the
// live SCR row (DeleteAt = 0) keeps getting picked up by the sync loop, spamming a log
// entry on every tick. Soft-deleting the orphaned SCR row stops the recurrence without
// requiring manual DB intervention.
func (scs *Service) selfHealOrphanedSharedChannelRemote(channelID, remoteID string) {
	scr, err := scs.server.GetStore().SharedChannel().GetRemoteByIds(channelID, remoteID)
	if err != nil {
		// The SCR row is already gone (or unreadable); nothing left to self-heal.
		scs.server.Log().Warn("Skipping sync for deleted remote cluster",
			mlog.String("channel_id", channelID),
			mlog.String("remote_id", remoteID),
			mlog.Err(err),
		)
		return
	}

	if scr.DeleteAt != 0 {
		// The SCR row is already soft-deleted, so there is nothing to heal. A deleted
		// remote no longer syncing is the expected steady state, so this is logged at
		// debug rather than warn to avoid noise.
		scs.server.Log().Debug("Skipping sync for deleted remote cluster",
			mlog.String("channel_id", channelID),
			mlog.String("remote_id", remoteID),
		)
		return
	}

	if _, err := scs.server.GetStore().SharedChannel().DeleteRemote(scr.Id); err != nil {
		scs.server.Log().Warn("Failed to self-heal orphaned shared channel remote for deleted remote cluster",
			mlog.String("channel_id", channelID),
			mlog.String("remote_id", remoteID),
			mlog.String("shared_channel_remote_id", scr.Id),
			mlog.Err(err),
		)
		return
	}

	scs.server.Log().Warn("Self-healed orphaned shared channel remote for deleted remote cluster",
		mlog.String("channel_id", channelID),
		mlog.String("remote_id", remoteID),
		mlog.String("shared_channel_remote_id", scr.Id),
	)
}

func (scs *Service) handlePostError(postId string, task syncTask, rc *model.RemoteCluster) {
	if task.retryMsg != nil && len(task.retryMsg.Posts) == 1 && task.retryMsg.Posts[0].Id == postId {
		// this was a retry for specific post that failed previously. Try again if within MaxRetries.
		if task.incRetry() {
			scs.addTask(task)
		} else {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "error syncing post",
				mlog.String("remote", rc.DisplayName),
				mlog.String("post_id", postId),
			)
		}
		return
	}

	// this post failed as part of a group of posts. Retry as an individual post.
	post, err := scs.server.GetStore().Post().GetSingle(request.EmptyContext(scs.server.Log()), postId, true)
	if err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "error fetching post for sync retry",
			mlog.String("remote", rc.DisplayName),
			mlog.String("post_id", postId),
			mlog.Err(err),
		)
		return
	}

	// Populate metadata for the retry post
	post = scs.app.PreparePostForClient(request.EmptyContext(scs.server.Log()), post, &model.PreparePostForClientOpts{IncludePriority: true})

	syncMsg := model.NewSyncMsg(task.channelID)
	syncMsg.Posts = []*model.Post{post}
	if values, err := scs.postPropertyValuesForSync(task.channelID, syncMsg.Posts); err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "error fetching post property values for sync retry",
			mlog.String("remote", rc.DisplayName),
			mlog.String("post_id", postId),
			mlog.Err(err),
		)
	} else {
		syncMsg.PostPropertyValues = values
	}

	retry := newSyncTask(task.channelID, task.userID, task.remoteID, nil, syncMsg)
	retry.catchUp = task.catchUp
	scs.addTask(retry)
}

func (scs *Service) handleStatusError(userId string, task syncTask, rc *model.RemoteCluster) {
	if task.retryMsg != nil && len(task.retryMsg.Statuses) == 1 && task.retryMsg.Statuses[0].UserId == userId {
		// this was a retry for specific status that failed previously. Try again if within MaxRetries.
		if task.incRetry() {
			scs.addTask(task)
		} else {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "error syncing status",
				mlog.String("remote", rc.DisplayName),
				mlog.String("user_id", userId),
			)
		}
		return
	}

	// this status failed as part of a group of statuses. Retry as an individual status.
	status, err := scs.server.GetStore().Status().Get(userId)
	if err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "error fetching status for sync retry",
			mlog.String("remote", rc.DisplayName),
			mlog.String("user_id", userId),
			mlog.Err(err),
		)
		return
	}

	syncMsg := model.NewSyncMsg(task.channelID)
	syncMsg.Statuses = []*model.Status{status}

	retry := newSyncTask(task.channelID, task.userID, task.remoteID, nil, syncMsg)
	retry.catchUp = task.catchUp
	scs.addTask(retry)
}

// notifyRemoteOffline creates an ephemeral post to the author for any posts created recently to remotes
// that are offline.
func (scs *Service) notifyRemoteOffline(posts []*model.Post, rc *model.RemoteCluster) {
	// only send one ephemeral post per author.
	notified := make(map[string]bool)

	// range the slice in reverse so the newest posts are visited first; this ensures an ephemeral
	// get added where it is mostly likely to be seen.
	for _, post := range slices.Backward(posts) {
		if didNotify := notified[post.UserId]; didNotify {
			continue
		}

		postCreateAt := model.GetTimeForMillis(post.CreateAt)

		if post.DeleteAt == 0 && post.UserId != "" && time.Since(postCreateAt) < NotifyRemoteOfflineThreshold {
			T := scs.getUserTranslations(post.UserId)
			ephemeral := &model.Post{
				ChannelId: post.ChannelId,
				Message:   T("sharedchannel.cannot_deliver_post", map[string]any{"Remote": rc.DisplayName}),
				CreateAt:  post.CreateAt + 1,
			}
			scs.app.SendEphemeralPost(request.EmptyContext(scs.server.Log()), post.UserId, ephemeral)

			notified[post.UserId] = true
		}
	}
}

// updateCursorForRemote is conditional so a cursor set during the batch, such as a plugin rewind, is kept.
func (scs *Service) updateCursorForRemote(sd *syncData) {
	cursor := sd.resultNextCursor

	updated, err := scs.server.GetStore().SharedChannel().UpdateRemoteCursorIfUnchanged(sd.scr.Id, sd.scr.UpdateAt, cursor)
	if err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "error updating cursor for shared channel remote",
			mlog.String("remote", sd.rc.DisplayName),
			mlog.Err(err),
		)
		return
	}
	if !updated {
		scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "cursor for remote changed during sync; keeping the stored cursor",
			mlog.String("remote_id", sd.rc.RemoteId),
			mlog.String("remote", sd.rc.DisplayName),
			mlog.String("channel_id", sd.task.channelID),
		)
		return
	}
	scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "updated cursor for remote",
		mlog.String("remote_id", sd.rc.RemoteId),
		mlog.String("remote", sd.rc.DisplayName),
		mlog.Int("last_post_create_at", cursor.LastPostCreateAt),
		mlog.String("last_post_create_id", cursor.LastPostCreateID),
		mlog.Int("last_post_update_at", cursor.LastPostUpdateAt),
		mlog.String("last_post_update_id", cursor.LastPostUpdateID),
	)
}

func (scs *Service) getUserTranslations(userId string) i18n.TranslateFunc {
	var locale string
	user, err := scs.server.GetStore().User().Get(request.EmptyContext(scs.server.Log()), userId)
	if err == nil {
		locale = user.Locale
	}

	locale = cmp.Or(locale, model.DefaultLocale)
	return i18n.GetUserTranslations(locale)
}

// shouldUserSync determines if a user needs to be synchronized.
// User should be synchronized if it has no entry in the SharedChannelUsers table for the specified channel,
// or there is an entry but the LastSyncAt is less than user.UpdateAt
func (scs *Service) shouldUserSync(user *model.User, channelID string, rc *model.RemoteCluster) (sync bool, syncImage bool, err error) {
	// don't sync users with the remote they originated from.
	if user.RemoteId != nil && *user.RemoteId == rc.RemoteId {
		return false, false, nil
	}

	scu, err := scs.server.GetStore().SharedChannel().GetSingleUser(user.Id, channelID, rc.RemoteId)
	if err != nil {
		if _, ok := err.(errNotFound); !ok {
			return false, false, err
		}

		// user not in the SharedChannelUsers table, so we must add them.
		scu = &model.SharedChannelUser{
			UserId:    user.Id,
			RemoteId:  rc.RemoteId,
			ChannelId: channelID,
		}
		if _, err = scs.server.GetStore().SharedChannel().SaveUser(scu); err != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Error adding user to shared channel users",
				mlog.String("user_id", user.Id),
				mlog.String("channel_id", channelID),
				mlog.String("remote_id", rc.RemoteId),
				mlog.Err(err),
			)
		} else {
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Added user to shared channel users",
				mlog.String("user_id", user.Id),
				mlog.String("channel_id", channelID),
				mlog.String("remote_id", rc.RemoteId),
			)
		}
		return true, true, nil
	}

	return user.UpdateAt > scu.LastSyncAt, user.LastPictureUpdate > scu.LastSyncAt, nil
}

func (scs *Service) syncProfileImage(user *model.User, channelID string, rc *model.RemoteCluster) {
	rcs := scs.server.GetRemoteClusterService()
	if rcs == nil {
		return
	}

	if rc.IsPlugin() {
		scs.sendProfileImageToPlugin(user, channelID, rc)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), ProfileImageSyncTimeout)
	defer cancel()

	rcs.SendProfileImage(ctx, user.Id, rc, scs.app, func(userId string, rc *model.RemoteCluster, resp *remotecluster.Response, err error) {
		if resp.IsSuccess() {
			scs.recordProfileImageSuccess(user.Id, channelID, rc.RemoteId)
			return
		}

		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Error synchronizing users profile image",
			mlog.String("user_id", user.Id),
			mlog.String("channel_id", channelID),
			mlog.String("remote_id", rc.RemoteId),
			mlog.Err(err),
		)
	})
}

func (scs *Service) sendProfileImageToPlugin(user *model.User, channelID string, rc *model.RemoteCluster) {
	if err := scs.app.OnSharedChannelsProfileImageSyncMsg(user, rc); err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Error synchronizing users profile image for plugin",
			mlog.String("user_id", user.Id),
			mlog.String("channel_id", channelID),
			mlog.String("remote_id", rc.RemoteId),
			mlog.Err(err),
		)
	}
	scs.recordProfileImageSuccess(user.Id, channelID, rc.RemoteId)
}

func (scs *Service) recordProfileImageSuccess(userID, channelID, remoteID string) {
	scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Users profile image synchronized",
		mlog.String("user_id", userID),
		mlog.String("channel_id", channelID),
		mlog.String("remote_id", remoteID),
	)

	// update LastSyncAt for user in SharedChannelUsers table
	if err := scs.server.GetStore().SharedChannel().UpdateUserLastSyncAt(userID, channelID, remoteID); err != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Error updating users LastSyncTime after profile image update",
			mlog.String("user_id", userID),
			mlog.String("channel_id", channelID),
			mlog.String("remote_id", remoteID),
			mlog.Err(err),
		)
	}
}
