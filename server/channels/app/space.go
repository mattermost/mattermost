// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/properties"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// A space is an ordinary open or private channel that carries the "space" value of the system-level
// channel attribute named "type". The channels that belong to it point at it through
// Channel.SpaceId. A space never changes who can access its children.
//
// The attribute is shared with the Boards plugin and locked against users, so the value is written
// by core itself, through the property service and not through the access-controlled property API.
// See properties.EnsureChannelTypeField.

const (
	// spaceChannelIDsCacheTTL bounds how long a node trusts its set of space channel IDs when an
	// invalidation message never reaches it. Creating or deleting a space invalidates the set on
	// every node, so this is only a safety net.
	spaceChannelIDsCacheTTL = 10 * time.Minute

	spaceChannelIDsCacheKey = "space_channel_ids"

	// clusterEventInvalidateSpaceChannelIDs tells the other nodes to drop their set of space
	// channel IDs.
	clusterEventInvalidateSpaceChannelIDs = model.ClusterEvent("inv_space_channel_ids")
)

// doSetupChannelTypeField makes sure that the channel type attribute can mark spaces and remembers
// the IDs of the attribute and of its space option. It runs on every startup and does nothing when
// the attribute is in place.
//
// With Spaces off it only looks the attribute up, so that spaces that exist stay recognizable, and
// never creates or changes the field. The field is then created the first time a space is created.
// A field that cannot hold the space option, such as one of another type, is logged and left as it
// is, which leaves Spaces unable to mark channels, rather than stopping the server.
func (s *Server) doSetupChannelTypeField() error {
	rctx := request.EmptyContext(s.Log())

	if !s.Config().FeatureFlags.Spaces {
		field, err := s.propertyService.FindChannelTypeField(rctx)
		if err != nil {
			if errors.Is(err, properties.ErrChannelTypeFieldUnusable) {
				rctx.Logger().Error("The channel type attribute cannot be used to mark spaces", mlog.Err(err))
				return nil
			}
			return err
		}
		if field != nil {
			s.Channels().channelTypeField.Store(field)
		}
		return nil
	}

	if _, err := s.ensureChannelTypeField(rctx); err != nil {
		if errors.Is(err, properties.ErrChannelTypeFieldUnusable) {
			rctx.Logger().Error("The channel type attribute cannot be used to mark spaces, so Spaces cannot mark channels", mlog.Err(err))
			return nil
		}
		return err
	}
	return nil
}

// ensureChannelTypeField finds, creates or repairs the channel type attribute and remembers its IDs.
func (s *Server) ensureChannelTypeField(rctx request.CTX) (*properties.ChannelTypeField, error) {
	ch := s.Channels()
	ch.channelTypeEnsureMu.Lock()
	defer ch.channelTypeEnsureMu.Unlock()

	field, err := s.propertyService.EnsureChannelTypeField(rctx)
	if err != nil {
		return nil, err
	}
	ch.channelTypeField.Store(field)
	return field, nil
}

// spaceChannelTypeField returns the channel type attribute. When it is not known yet and create is
// set, it is found or created now, which is how Spaces works on a server that turned the feature on
// after it started. Without create, nil is returned for an unknown attribute.
func (a *App) spaceChannelTypeField(rctx request.CTX, create bool) (*properties.ChannelTypeField, error) {
	if field := a.Channels().channelTypeField.Load(); field != nil {
		return field, nil
	}
	if !create {
		return nil, nil
	}

	field, err := a.Srv().ensureChannelTypeField(rctx)
	if err != nil {
		return nil, model.NewAppError("spaceChannelTypeField", "app.space.field_unavailable.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return field, nil
}

func (a *App) spacesEnabled() bool {
	return a.Config().FeatureFlags.Spaces
}

func spacesNotEnabledError(where string) error {
	return model.NewAppError(where, "app.space.not_enabled.app_error", nil, "", http.StatusForbidden)
}

// getSpaceChannelIDSet returns the set of the IDs of every space channel, archived ones included.
// It is read from the property store when not cached and cached for every node's benefit until a
// space is created or deleted.
func (a *App) getSpaceChannelIDSet(rctx request.CTX) (map[string]bool, error) {
	field, appErr := a.spaceChannelTypeField(rctx, a.spacesEnabled())
	if appErr != nil {
		return nil, appErr
	}
	if field == nil {
		return map[string]bool{}, nil
	}

	srv := a.Srv()
	var set map[string]bool
	if err := srv.spaceChannelIDsCache.Get(spaceChannelIDsCacheKey, &set); err == nil && set != nil {
		return set, nil
	}

	generation := srv.spaceCacheGeneration.Load()
	ids, err := srv.propertyService.ChannelIDsWithChannelType(rctx, &properties.ChannelTypeField{GroupID: field.GroupID, FieldID: field.FieldID}, field.SpaceOptionID)
	if err != nil {
		return nil, model.NewAppError("getSpaceChannelIDSet", "app.space.get_ids.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	set = make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}

	// An invalidation that landed while the database was being read could have been missed by the
	// read, so the set is cached only when none did.
	srv.cacheSpaceChannelIDsIfCurrent(rctx, generation, set)
	return set, nil
}

// invalidateSpaceChannelIDs drops the cached set of space channel IDs on this node and on every
// other node of the cluster.
func (a *App) invalidateSpaceChannelIDs() {
	a.Srv().invalidateLocalSpaceChannelIDs()

	if cluster := a.Cluster(); cluster != nil && *a.Config().ClusterSettings.Enable {
		cluster.SendClusterMessage(&model.ClusterMessage{
			Event:    clusterEventInvalidateSpaceChannelIDs,
			SendType: model.ClusterSendReliable,
		})
	}
}

// cacheSpaceChannelIDsIfCurrent stores the set read while the generation was the given one, unless an
// invalidation happened since. The check and the store are one step with respect to
// invalidateLocalSpaceChannelIDs, so an invalidation cannot land between them and leave a stale set.
func (s *Server) cacheSpaceChannelIDsIfCurrent(rctx request.CTX, generation uint64, set map[string]bool) {
	s.spaceCacheMu.Lock()
	defer s.spaceCacheMu.Unlock()

	if s.spaceCacheGeneration.Load() != generation {
		return
	}
	if err := s.spaceChannelIDsCache.SetWithDefaultExpiry(spaceChannelIDsCacheKey, set); err != nil {
		rctx.Logger().Warn("Failed to cache the space channel IDs", mlog.Err(err))
	}
}

func (s *Server) invalidateLocalSpaceChannelIDs() {
	s.spaceCacheMu.Lock()
	defer s.spaceCacheMu.Unlock()

	s.spaceCacheGeneration.Add(1)
	if err := s.spaceChannelIDsCache.Remove(spaceChannelIDsCacheKey); err != nil {
		s.Log().Warn("Failed to invalidate the space channel IDs cache", mlog.Err(err))
	}
}

func (s *Server) clusterInvalidateSpaceChannelIDsHandler(_ *model.ClusterMessage) {
	s.invalidateLocalSpaceChannelIDs()
}

// IsSpaceChannel reports whether the channel is a space. It is false for every channel while no
// space exists.
func (a *App) IsSpaceChannel(rctx request.CTX, channelID string) (bool, error) {
	set, appErr := a.getSpaceChannelIDSet(rctx)
	if appErr != nil {
		return false, appErr
	}
	return set[channelID], nil
}

// GetSpaceIDs returns which of the channels are spaces: the result has an entry set to true for
// each channel that is a space and none for the others.
func (a *App) GetSpaceIDs(rctx request.CTX, channelIDs []string) (map[string]bool, error) {
	set, appErr := a.getSpaceChannelIDSet(rctx)
	if appErr != nil {
		return nil, appErr
	}

	spaces := make(map[string]bool)
	for _, id := range channelIDs {
		if set[id] {
			spaces[id] = true
		}
	}
	return spaces, nil
}

// CreateSpace creates an open or private channel and marks it as a space. The creator becomes its
// first member, as for any channel. If the channel cannot be marked it is deleted again and an
// error is returned.
func (a *App) CreateSpace(rctx request.CTX, channel *model.Channel, creatorID string) (*model.Channel, error) {
	if !a.spacesEnabled() {
		return nil, spacesNotEnabledError("CreateSpace")
	}
	if channel == nil || (channel.Type != model.ChannelTypeOpen && channel.Type != model.ChannelTypePrivate) {
		return nil, model.NewAppError("CreateSpace", "app.space.create.invalid_type.app_error", nil, "", http.StatusBadRequest)
	}
	if channel.SpaceId != "" {
		return nil, model.NewAppError("CreateSpace", "app.space.nested.app_error", nil, "", http.StatusBadRequest)
	}

	// Resolved before the channel exists, so that a server that cannot mark spaces does not create
	// and delete a channel for every attempt.
	field, appErr := a.spaceChannelTypeField(rctx, true)
	if appErr != nil {
		return nil, appErr
	}

	created, createErr := a.createChannelWithUser(rctx, channel, creatorID, nil, true)
	if createErr != nil {
		return nil, createErr
	}

	if err := a.Srv().propertyService.SetChannelTypeValue(rctx, field, created.Id, field.SpaceOptionID, creatorID); err != nil {
		if deleteErr := a.PermanentDeleteChannel(rctx, created); deleteErr != nil {
			rctx.Logger().Error("Failed to remove a channel that could not be marked as a space",
				mlog.String("channel_id", created.Id),
				mlog.Err(deleteErr))
		}
		return nil, model.NewAppError("CreateSpace", "app.space.create.mark.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	a.invalidateSpaceChannelIDs()
	a.publishSpaceUpdated(created.TeamId, created.Id)

	return created, nil
}

// ValidateSpaceChild checks that the channel can be a child of the space: the space is a live space
// channel, and the child is a live open or private channel of the same team that is neither the
// space itself nor a space. It does not check who may do it.
func (a *App) ValidateSpaceChild(rctx request.CTX, space, child *model.Channel) error {
	if space == nil || child == nil {
		return model.NewAppError("ValidateSpaceChild", "app.space.validate_child.missing.app_error", nil, "", http.StatusBadRequest)
	}

	isSpace, appErr := a.IsSpaceChannel(rctx, space.Id)
	if appErr != nil {
		return appErr
	}
	if !isSpace {
		return model.NewAppError("ValidateSpaceChild", "app.space.validate_child.not_a_space.app_error", nil, "", http.StatusBadRequest)
	}
	if space.DeleteAt != 0 {
		return model.NewAppError("ValidateSpaceChild", "app.space.validate_child.space_archived.app_error", nil, "", http.StatusBadRequest)
	}

	if child.Id == space.Id {
		return model.NewAppError("ValidateSpaceChild", "app.space.validate_child.same_channel.app_error", nil, "", http.StatusBadRequest)
	}
	if child.DeleteAt != 0 {
		return model.NewAppError("ValidateSpaceChild", "app.space.validate_child.child_archived.app_error", nil, "", http.StatusBadRequest)
	}
	if child.Type != model.ChannelTypeOpen && child.Type != model.ChannelTypePrivate {
		return model.NewAppError("ValidateSpaceChild", "app.space.validate_child.child_type.app_error", nil, "", http.StatusBadRequest)
	}
	if child.TeamId != space.TeamId {
		return model.NewAppError("ValidateSpaceChild", "app.space.validate_child.different_team.app_error", nil, "", http.StatusBadRequest)
	}

	childIsSpace, appErr := a.IsSpaceChannel(rctx, child.Id)
	if appErr != nil {
		return appErr
	}
	if childIsSpace {
		return model.NewAppError("ValidateSpaceChild", "app.space.validate_child.child_is_space.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

// SetChannelsSpace makes the channels, that belong to no space, children of the space and returns the
// IDs of the ones it changed. The caller has already validated the channels with ValidateSpaceChild
// and checked that the user may do this. A channel that was put in a space after the caller looked is
// left where it is and is not in the result, so the caller reports it. When the space was archived
// after the caller looked, nothing is added to it and the archived error is returned instead (the write is one statement, so it adds all or none of the
// channels that are still free).
func (a *App) SetChannelsSpace(rctx request.CTX, spaceID string, channelIDs []string) ([]string, error) {
	if !a.spacesEnabled() {
		return nil, spacesNotEnabledError("SetChannelsSpace")
	}
	if !model.IsValidId(spaceID) {
		return nil, model.NewAppError("SetChannelsSpace", "app.space.invalid_id.app_error", nil, "", http.StatusBadRequest)
	}
	if len(channelIDs) == 0 {
		return []string{}, nil
	}

	changed, err := a.Srv().Store().Channel().SetSpaceIdIfCurrent(channelIDs, "", spaceID)
	if err != nil {
		return nil, model.NewAppError("SetChannelsSpace", "app.space.set_children.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if len(changed) > 0 {
		a.publishSpaceChildrenChanged(rctx, spaceID, changed)
	}
	if len(changed) == 0 {
		if err := a.checkSpaceStillLive(spaceID); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

// checkSpaceStillLive returns the error that explains why a write into the space changed nothing when
// the space was archived or deleted after the caller looked at it: the store only attaches channels to
// a space that is live. It returns nil while the space is live.
func (a *App) checkSpaceStillLive(spaceID string) error {
	space, err := a.Srv().Store().Channel().Get(spaceID, false)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return model.NewAppError("checkSpaceStillLive", "app.space.validate_child.not_a_space.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		return model.NewAppError("checkSpaceStillLive", "app.channel.get.find.app_error", map[string]any{"channel_id": spaceID}, "", http.StatusInternalServerError).Wrap(err)
	}
	if space.DeleteAt != 0 {
		return model.NewAppError("checkSpaceStillLive", "app.space.validate_child.space_archived.app_error", nil, "", http.StatusBadRequest)
	}
	return nil
}

// RemoveChannelFromSpace takes the channel out of the space expectedSpaceID and reports whether it did.
// It is false when the channel is no longer in that space, because another request moved or removed it
// after the caller looked.
func (a *App) RemoveChannelFromSpace(rctx request.CTX, channelID, expectedSpaceID string) (bool, error) {
	if !model.IsValidId(expectedSpaceID) {
		return false, model.NewAppError("RemoveChannelFromSpace", "app.space.invalid_id.app_error", nil, "", http.StatusBadRequest)
	}

	removed, err := a.Srv().Store().Channel().ClearSpaceIdForChannel(channelID, expectedSpaceID)
	if err != nil {
		return false, model.NewAppError("RemoveChannelFromSpace", "app.space.set_children.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if !removed {
		return false, nil
	}

	a.publishSpaceChildrenChanged(rctx, expectedSpaceID, []string{channelID})
	return true, nil
}

// ChangeChannelSpace moves the channel from the space it was seen in, channel.SpaceId, to spaceID, where
// an empty spaceID takes it out of its space. The caller has checked who may do it. The write only
// happens while the channel is still in the space it was seen in, and a 409 is returned when it is not.
func (a *App) ChangeChannelSpace(rctx request.CTX, channel *model.Channel, spaceID string) error {
	if !a.spacesEnabled() {
		return spacesNotEnabledError("ChangeChannelSpace")
	}

	expectedSpaceID := channel.SpaceId
	if spaceID == expectedSpaceID {
		return nil
	}

	var changed bool
	if spaceID == "" {
		var err error
		changed, err = a.RemoveChannelFromSpace(rctx, channel.Id, expectedSpaceID)
		if err != nil {
			return err
		}
	} else {
		target := channel.DeepCopy()
		target.SpaceId = spaceID
		if err := a.validateChannelSpaceChange(rctx, channel, target); err != nil {
			return err
		}

		ids, err := a.Srv().Store().Channel().SetSpaceIdIfCurrent([]string{channel.Id}, expectedSpaceID, spaceID)
		if err != nil {
			return model.NewAppError("ChangeChannelSpace", "app.space.set_children.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		changed = len(ids) == 1
		if changed {
			a.publishSpaceChildrenChanged(rctx, spaceID, ids)
			if expectedSpaceID != "" {
				a.publishSpaceUpdated(channel.TeamId, expectedSpaceID)
			}
		}
	}

	if !changed {
		if spaceID != "" {
			if err := a.checkSpaceStillLive(spaceID); err != nil {
				return err
			}
		}
		return model.NewAppError("ChangeChannelSpace", "app.space.child_changed.app_error", nil, "", http.StatusConflict)
	}
	return nil
}

// publishSpaceChildrenChanged tells clients that the channels changed space and that the space's
// team has to look at it again. The channel caches were already invalidated by the store when the
// space was written.
func (a *App) publishSpaceChildrenChanged(rctx request.CTX, spaceID string, channelIDs []string) {
	teamID := ""
	channels, err := a.Srv().Store().Channel().GetMany(channelIDs, false)
	if err != nil {
		rctx.Logger().Warn("Failed to read the channels whose space changed, so their update is not broadcast",
			mlog.String("space_id", spaceID),
			mlog.Err(err))
	}
	for _, channel := range channels {
		teamID = channel.TeamId
		a.publishChannelUpdated(rctx, channel)
	}

	if teamID == "" {
		if space, err := a.Srv().Store().Channel().Get(spaceID, true); err == nil {
			teamID = space.TeamId
		}
	}
	a.publishSpaceUpdated(teamID, spaceID)
}

// publishChannelUpdated broadcasts the channel_updated event the way UpdateChannel does.
func (a *App) publishChannelUpdated(rctx request.CTX, channel *model.Channel) {
	channelJSON, err := json.Marshal(channel)
	if err != nil {
		rctx.Logger().Warn("Failed to encode a channel for its update event",
			mlog.String("channel_id", channel.Id),
			mlog.Err(err))
		return
	}

	message := model.NewWebSocketEvent(model.WebsocketEventChannelUpdated, "", channel.Id, "", nil, "")
	message.Add("channel", string(channelJSON))
	a.Publish(message)
}

// publishSpaceUpdated tells the team's clients that a space, or the channels in it, changed.
func (a *App) publishSpaceUpdated(teamID, spaceID string) {
	message := model.NewWebSocketEvent(model.WebsocketEventSpaceUpdated, teamID, "", "", nil, "")
	message.Add("space_id", spaceID)
	a.Publish(message)
}

// GetSpaceSummariesForUser returns the live spaces of the team that the user can see: public
// spaces, private spaces the user is a member of, and the spaces that channels the user is a member
// of belong to, even when the space is private and the user is not in it. Those are returned with
// IsMember false and without their purpose, and a client shows them as a label that cannot be
// opened. Archived spaces are left out, so that their children show up on their own.
//
// The caller has checked that the user may see the team.
func (a *App) GetSpaceSummariesForUser(rctx request.CTX, teamID, userID string) ([]*model.SpaceSummary, error) {
	summaries := []*model.SpaceSummary{}
	if !a.spacesEnabled() {
		return summaries, nil
	}

	spaceSet, appErr := a.getSpaceChannelIDSet(rctx)
	if appErr != nil {
		return nil, appErr
	}
	if len(spaceSet) == 0 {
		return summaries, nil
	}

	memberChannels, err := a.Srv().Store().Channel().GetChannels(teamID, userID, &model.ChannelSearchOpts{})
	if err != nil {
		return nil, model.NewAppError("GetSpaceSummariesForUser", "app.space.get_summaries.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	memberOf := make(map[string]bool, len(memberChannels))
	referenced := make(map[string]bool)
	for _, channel := range memberChannels {
		memberOf[channel.Id] = true
		if channel.SpaceId != "" && spaceSet[channel.SpaceId] {
			referenced[channel.SpaceId] = true
		}
	}

	// One read of every space that exists, from the channel cache of the store where it can, rather
	// than a lookup per space. The set holds the spaces of every team; the team filter below drops
	// the others.
	spaceIDs := make([]string, 0, len(spaceSet))
	for id := range spaceSet {
		spaceIDs = append(spaceIDs, id)
	}
	spaces, err := a.Srv().Store().Channel().GetChannelsByIds(spaceIDs, false)
	if err != nil {
		return nil, model.NewAppError("GetSpaceSummariesForUser", "app.space.get_summaries.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	for _, space := range spaces {
		if space.DeleteAt != 0 || space.TeamId != teamID {
			continue
		}
		isMember := memberOf[space.Id]

		switch space.Type {
		case model.ChannelTypeOpen:
		case model.ChannelTypePrivate:
			if !isMember && !referenced[space.Id] {
				continue
			}
		default:
			continue
		}

		summary := &model.SpaceSummary{
			Id:          space.Id,
			TeamId:      space.TeamId,
			Name:        space.Name,
			DisplayName: space.DisplayName,
			Type:        space.Type,
			Purpose:     space.Purpose,
			IsMember:    isMember,
		}
		if space.Type == model.ChannelTypePrivate && !isMember {
			summary.Purpose = ""
		}
		summaries = append(summaries, summary)
	}

	slices.SortFunc(summaries, func(x, y *model.SpaceSummary) int {
		if c := strings.Compare(strings.ToLower(x.DisplayName), strings.ToLower(y.DisplayName)); c != 0 {
			return c
		}
		return strings.Compare(x.Id, y.Id)
	})

	return summaries, nil
}

// validateChannelSpaceChange refuses an update that puts a channel into a space it cannot belong
// to. Only a change of space is judged: a channel keeps the space it has.
func (a *App) validateChannelSpaceChange(rctx request.CTX, oldChannel, channel *model.Channel) error {
	if channel.SpaceId == "" || channel.SpaceId == oldChannel.SpaceId {
		return nil
	}
	if !a.spacesEnabled() {
		return spacesNotEnabledError("UpdateChannel")
	}

	space, err := a.Srv().Store().Channel().Get(channel.SpaceId, true)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return model.NewAppError("UpdateChannel", "app.space.validate_child.not_a_space.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		return model.NewAppError("UpdateChannel", "app.channel.get.find.app_error", map[string]any{"channel_id": channel.SpaceId}, "", http.StatusInternalServerError).Wrap(err)
	}

	return a.ValidateSpaceChild(rctx, space, channel)
}

// cleanupDeletedSpace runs after a channel was permanently deleted, when it was a space: its
// children no longer belong to anything, and the channel is no longer marked.
func (a *App) cleanupDeletedSpace(rctx request.CTX, channel *model.Channel) {
	if err := a.Srv().Store().Channel().ClearSpaceId(channel.Id); err != nil {
		rctx.Logger().Error("Failed to remove the channels of a deleted space from it",
			mlog.String("space_id", channel.Id),
			mlog.Err(err))
	}

	if field := a.Channels().channelTypeField.Load(); field != nil {
		if err := a.Srv().propertyService.ClearChannelTypeValue(rctx, field, channel.Id); err != nil {
			rctx.Logger().Error("Failed to clear the type of a deleted space",
				mlog.String("space_id", channel.Id),
				mlog.Err(err))
		}
	}

	a.invalidateSpaceChannelIDs()
	a.publishSpaceUpdated(channel.TeamId, channel.Id)
}

// maxMovedChannelSpaceAttempts bounds how often removeMovedChannelFromSpace follows a channel that other
// requests keep moving between spaces.
const maxMovedChannelSpaceAttempts = 3

// removeMovedChannelFromSpace takes a channel that is about to move to another team out of its space,
// and leaves channel.SpaceId empty. The space is read from the database, as the channel the caller
// holds may be older than the last change of its space. Each attempt only clears the space it read, so
// a request that moved the channel meanwhile is not undone: the next attempt reads the space it is in
// now.
func (a *App) removeMovedChannelFromSpace(rctx request.CTX, channel *model.Channel) error {
	for range maxMovedChannelSpaceAttempts {
		current, err := a.Srv().Store().Channel().Get(channel.Id, false)
		if err != nil {
			return model.NewAppError("removeMovedChannelFromSpace", "app.channel.get.find.app_error", map[string]any{"channel_id": channel.Id}, "", http.StatusInternalServerError).Wrap(err)
		}
		channel.SpaceId = current.SpaceId
		if channel.SpaceId == "" {
			return nil
		}

		removed, err := a.RemoveChannelFromSpace(rctx, channel.Id, channel.SpaceId)
		if err != nil {
			return err
		}
		if removed {
			channel.SpaceId = ""
			return nil
		}
	}

	return model.NewAppError("removeMovedChannelFromSpace", "app.space.child_changed.app_error", nil, "", http.StatusConflict)
}

// releaseSpaceChildrenOnMove is called after a channel moved to another team. A space cannot contain
// channels of another team, so a moved space lets go of its children, which stay in the team it
// left. A moved child leaves its space through removeMovedChannelFromSpace before it is written.
func (a *App) releaseSpaceChildrenOnMove(rctx request.CTX, channel *model.Channel, previousTeamID string) {
	isSpace, appErr := a.IsSpaceChannel(rctx, channel.Id)
	if appErr != nil {
		rctx.Logger().Warn("Failed to check whether a moved channel is a space, so its children keep pointing at it",
			mlog.String("channel_id", channel.Id),
			mlog.Err(appErr))
		return
	}
	if !isSpace {
		return
	}

	if err := a.Srv().Store().Channel().ClearSpaceId(channel.Id); err != nil {
		rctx.Logger().Error("Failed to remove the channels of a moved space from it",
			mlog.String("space_id", channel.Id),
			mlog.Err(err))
	}
	a.publishSpaceUpdated(previousTeamID, channel.Id)
	a.publishSpaceUpdated(channel.TeamId, channel.Id)
}

// isSpaceChannelForPosts reports whether system posts and notices have to be left out of the channel
// because it is a space. A failed lookup is logged and answered with false: the posts it guards are
// cosmetic, so a database error should not fail a join, a rename or an archive. The paths that must
// not let a post through, CreatePost and the import, ask IsSpaceChannel themselves and fail on an error.
func (a *App) isSpaceChannelForPosts(rctx request.CTX, channel *model.Channel) bool {
	if channel == nil {
		return false
	}
	return a.isSpaceChannelIDForPosts(rctx, channel.Id, channel.Type)
}

// isSpaceChannelIDForPosts is isSpaceChannelForPosts for a channel known by its ID. A space is an
// open or private channel, so no lookup is made for another type, when it is known.
func (a *App) isSpaceChannelIDForPosts(rctx request.CTX, channelID string, channelType model.ChannelType) bool {
	if channelID == "" || (channelType != "" && channelType != model.ChannelTypeOpen && channelType != model.ChannelTypePrivate) {
		return false
	}

	isSpace, err := a.IsSpaceChannel(rctx, channelID)
	if err != nil {
		rctx.Logger().Warn("Failed to check whether a channel is a space, so it is treated as a channel",
			mlog.String("channel_id", channelID),
			mlog.Err(err))
		return false
	}
	return isSpace
}

// checkNoPostInSpace refuses a post in a space. Unlike the system post helpers it fails when the
// lookup does, so that an error cannot let a message into a space.
func (a *App) checkNoPostInSpace(rctx request.CTX, channel *model.Channel) error {
	if channel.Type != model.ChannelTypeOpen && channel.Type != model.ChannelTypePrivate {
		return nil
	}

	isSpace, err := a.IsSpaceChannel(rctx, channel.Id)
	if err != nil {
		return err
	}
	if isSpace {
		return model.NewAppError("CreatePost", "api.post.create_post.space.app_error", nil, "", http.StatusBadRequest)
	}
	return nil
}

// checkNoPostInSpaceByID is checkNoPostInSpace for a channel known by its ID. A channel that cannot be
// read is an error as well, so that a post is never let through on a failed lookup.
func (a *App) checkNoPostInSpaceByID(rctx request.CTX, channelID string) error {
	channel, err := a.Srv().Store().Channel().Get(channelID, true)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return model.NewAppError("CreatePost", "app.channel.get.existing.app_error", map[string]any{"channel_id": channelID}, "", http.StatusNotFound).Wrap(err)
		}
		return model.NewAppError("CreatePost", "app.channel.get.find.app_error", map[string]any{"channel_id": channelID}, "", http.StatusInternalServerError).Wrap(err)
	}
	return a.checkNoPostInSpace(rctx, channel)
}

// ExcludeSpaceChannels returns the channels without the spaces among them. A failed lookup is an
// error and never a list that still holds spaces.
func (a *App) ExcludeSpaceChannels(rctx request.CTX, channels model.ChannelList) (model.ChannelList, error) {
	if len(channels) == 0 {
		return channels, nil
	}

	set, err := a.getSpaceChannelIDSet(rctx)
	if err != nil {
		return nil, err
	}
	if len(set) == 0 {
		return channels, nil
	}

	kept := make(model.ChannelList, 0, len(channels))
	for _, channel := range channels {
		if !set[channel.Id] {
			kept = append(kept, channel)
		}
	}
	return kept, nil
}

// ExcludeSpaceChannelsWithTeamData is ExcludeSpaceChannels for a list that carries team data.
func (a *App) ExcludeSpaceChannelsWithTeamData(rctx request.CTX, channels model.ChannelListWithTeamData) (model.ChannelListWithTeamData, error) {
	if len(channels) == 0 {
		return channels, nil
	}

	set, err := a.getSpaceChannelIDSet(rctx)
	if err != nil {
		return nil, err
	}
	if len(set) == 0 {
		return channels, nil
	}

	kept := make(model.ChannelListWithTeamData, 0, len(channels))
	for _, channel := range channels {
		if !set[channel.Id] {
			kept = append(kept, channel)
		}
	}
	return kept, nil
}

// ExcludeSpaceChannelMembers returns the memberships without the ones of spaces.
func (a *App) ExcludeSpaceChannelMembers(rctx request.CTX, members model.ChannelMembers) (model.ChannelMembers, error) {
	if len(members) == 0 {
		return members, nil
	}

	set, err := a.getSpaceChannelIDSet(rctx)
	if err != nil {
		return nil, err
	}
	if len(set) == 0 {
		return members, nil
	}

	kept := make(model.ChannelMembers, 0, len(members))
	for _, member := range members {
		if !set[member.ChannelId] {
			kept = append(kept, member)
		}
	}
	return kept, nil
}

// ExcludeSpaceChannelIDs returns the IDs without the ones of spaces.
func (a *App) ExcludeSpaceChannelIDs(rctx request.CTX, channelIDs []string) ([]string, error) {
	if len(channelIDs) == 0 {
		return channelIDs, nil
	}

	set, err := a.getSpaceChannelIDSet(rctx)
	if err != nil {
		return nil, err
	}
	if len(set) == 0 {
		return channelIDs, nil
	}

	kept := make([]string, 0, len(channelIDs))
	for _, id := range channelIDs {
		if !set[id] {
			kept = append(kept, id)
		}
	}
	return kept, nil
}

// spaceChannelIDsToExclude returns the IDs of every space, sorted so that a query built from them is
// the same each time, for the store queries that can leave channels out by ID.
func (a *App) spaceChannelIDsToExclude(rctx request.CTX) ([]string, error) {
	set, err := a.getSpaceChannelIDSet(rctx)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}
