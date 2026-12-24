// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

var (
	ErrEmptyDeviceId     = errors.New("device id is empty")
	ErrEmptyVoIPDeviceId = errors.New("voip device id is empty")
)

func (ps *PlatformService) CreateSession(rctx request.CTX, session *model.Session) (*model.Session, error) {
	session.Token = ""

	session, err := ps.Store.Session().Save(rctx, session)
	if err != nil {
		return nil, err
	}

	if err := ps.AddSessionToCache(session); err != nil {
		ps.Logger().Error("Failed to add session to cache", mlog.Err(err))
	}

	return session, nil
}

func (ps *PlatformService) GetSessionContext(rctx request.CTX, token string) (*model.Session, error) {
	return ps.Store.Session().Get(rctx, token)
}

func (ps *PlatformService) GetSessions(rctx request.CTX, userID string) ([]*model.Session, error) {
	return ps.Store.Session().GetSessions(rctx, userID)
}

func (ps *PlatformService) GetLRUSessions(rctx request.CTX, userID string, limit uint64, offset uint64) ([]*model.Session, error) {
	return ps.Store.Session().GetLRUSessions(rctx, userID, limit, offset)
}

func (ps *PlatformService) AddSessionToCache(session *model.Session) error {
	return ps.sessionCache.SetWithExpiry(session.Token, session, time.Duration(int64(*ps.Config().ServiceSettings.SessionCacheInMinutes))*time.Minute)
}

func (ps *PlatformService) RemoveSessionFromCache(token string) error {
	return ps.sessionCache.Remove(token)
}

func (ps *PlatformService) ClearUserSessionCacheLocal(userID string) {
	var toDelete []string
	// First, we iterate over the entire session cache.
	err := ps.sessionCache.Scan(func(keys []string) error {
		if len(keys) == 0 {
			return nil
		}

		// This always needs to be model.Session, not *model.Session.
		// Otherwise the msp unmarshaler will fail to work.
		toPass := allocateCacheTargets[model.Session](len(keys))
		errs := ps.sessionCache.GetMulti(keys, toPass)
		for i, err := range errs {
			if err != nil {
				if err != cache.ErrKeyNotFound {
					return err
				}
				continue
			}
			gotSession := toPass[i].(*model.Session)
			if gotSession == nil {
				ps.logger.Warn("Found nil session in ClearUserSessionCacheLocal. This is not expected")
				continue
			}
			// If we find the userID matches the passed userID,
			// we mark it up for deletion.
			if gotSession.UserId == userID {
				toDelete = append(toDelete, keys[i])
				if m := ps.metricsIFace; m != nil {
					m.IncrementMemCacheInvalidationCounterSession()
				}
			}
		}
		return nil
	})
	if err != nil {
		ps.logger.Warn("Error while scanning in ClearUserSessionCacheLocal", mlog.Err(err))
		return
	}
	// Now, we delete everything.
	err = ps.sessionCache.RemoveMulti(toDelete)
	if err != nil {
		ps.logger.Warn("Error while removing keys in ClearUserSessionCacheLocal", mlog.Err(err))
		return
	}
}

func (ps *PlatformService) ClearAllUsersSessionCacheLocal() error {
	return ps.sessionCache.Purge()
}

func (ps *PlatformService) ClearUserSessionCache(userID string) {
	ps.ClearSessionCacheForUserSkipClusterSend(userID)

	if ps.clusterIFace != nil {
		msg := &model.ClusterMessage{
			Event:    model.ClusterEventClearSessionCacheForUser,
			SendType: model.ClusterSendReliable,
			Data:     []byte(userID),
		}
		ps.clusterIFace.SendClusterMessage(msg)
	}
}

func (ps *PlatformService) ClearAllUsersSessionCache() error {
	// Mirrors the per-user shape: the SkipClusterSend helper handles the
	// local cache purge and the WebConn hub fan-out, then we broadcast to
	// peer nodes. The broadcast still runs on local-purge failure so peers
	// can act independently.
	err := ps.ClearSessionCacheForAllUsersSkipClusterSend()

	if ps.clusterIFace != nil {
		msg := &model.ClusterMessage{
			Event:    model.ClusterEventClearSessionCacheForAllUsers,
			SendType: model.ClusterSendReliable,
		}
		ps.clusterIFace.SendClusterMessage(msg)
	}
	return err
}

func (ps *PlatformService) invalidateSessionAttributes(sessionID string) {
	if !ps.Config().FeatureFlags.SessionAttributes || !model.MinimumEnterpriseAdvancedLicense(ps.License()) {
		return
	}
	if err := ps.Store.SessionAttribute().Invalidate(sessionID); err != nil {
		ps.logger.Warn("Failed to invalidate session attributes", mlog.String("session_id", sessionID), mlog.Err(err))
	}
}

func (ps *PlatformService) GetSession(rctx request.CTX, token string) (*model.Session, error) {
	if session := ps.GetCachedSession(token); session != nil {
		return session, nil
	}

	return ps.GetSessionContext(rctx, token)
}

// GetCachedSession returns the session cached under token, or nil when there is none.
func (ps *PlatformService) GetCachedSession(token string) *model.Session {
	var session model.Session
	if err := ps.sessionCache.Get(token, &session); err == nil {
		if m := ps.metricsIFace; m != nil {
			m.IncrementMemCacheHitCounterSession()
		}
	} else {
		if m := ps.metricsIFace; m != nil {
			m.IncrementMemCacheMissCounterSession()
		}
	}

	if session.Id == "" {
		return nil
	}
	return &session
}

func (ps *PlatformService) GetSessionByID(rctx request.CTX, sessionID string) (*model.Session, error) {
	return ps.Store.Session().Get(rctx, sessionID)
}

func (ps *PlatformService) RevokeSessionsFromAllUsers() error {
	// revoke tokens before sessions so they can't be used to relogin
	nErr := ps.Store.OAuth().RemoveAllAccessData()
	if nErr != nil {
		return fmt.Errorf("%s: %w", nErr.Error(), DeleteAllAccessDataError)
	}
	err := ps.Store.Session().RemoveAllSessions()
	if err != nil {
		return err
	}

	if err := ps.ClearAllUsersSessionCache(); err != nil {
		ps.logger.Error("Failed to clear session cache", mlog.Err(err))
	}
	if err := ps.Store.SessionAttribute().Clear(); err != nil {
		ps.logger.Error("Failed to clear session attribute cache", mlog.Err(err))
	}
	return nil
}

func (ps *PlatformService) RevokeOtherSessionsForDeviceId(rctx request.CTX, userID string, deviceId string, currentSessionId string) error {
	if deviceId == "" {
		return ErrEmptyDeviceId
	}
	sessions, err := ps.Store.Session().GetSessions(rctx, userID)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session.DeviceId == deviceId && session.Id != currentSessionId {
			rctx.Logger().Debug("Revoking sessionId for userId. Re-login with the same device Id", mlog.String("session_id", session.Id), mlog.String("user_id", userID))
			if err := ps.RevokeSession(rctx, session); err != nil {
				rctx.Logger().Warn("Could not revoke session for device", mlog.String("session_id", session.Id), mlog.Err(err))
			}
		}
	}

	return nil
}

func (ps *PlatformService) RevokeOtherSessionsForVoIPDeviceId(rctx request.CTX, userID string, voIPDeviceId string, currentSessionId string) error {
	if voIPDeviceId == "" {
		return ErrEmptyVoIPDeviceId
	}
	sessions, err := ps.Store.Session().GetSessions(rctx, userID)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session.VoIPDeviceId == voIPDeviceId && session.Id != currentSessionId {
			rctx.Logger().Debug("Revoking sessionId for userId. Re-login with the same VoIP device Id", mlog.String("session_id", session.Id), mlog.String("user_id", userID))
			if err := ps.RevokeSession(rctx, session); err != nil {
				rctx.Logger().Warn("Could not revoke session for VoIP device", mlog.String("session_id", session.Id), mlog.Err(err))
			}
		}
	}

	return nil
}

func (ps *PlatformService) RevokeSession(rctx request.CTX, session *model.Session) error {
	if session.IsOAuth {
		if err := ps.RevokeAccessToken(rctx, session.Token); err != nil {
			return err
		}
	} else {
		if err := ps.Store.Session().Remove(session.Id); err != nil {
			return fmt.Errorf("%s: %w", err.Error(), DeleteSessionError)
		}
	}

	ps.ClearUserSessionCache(session.UserId)
	ps.invalidateSessionAttributes(session.Id)

	return nil
}

func (ps *PlatformService) RevokeAccessToken(rctx request.CTX, token string) error {
	session, _ := ps.GetSession(rctx, token)

	schan := make(chan error, 1)
	go func() {
		schan <- ps.Store.Session().Remove(token)
		close(schan)
	}()

	if _, err := ps.Store.OAuth().GetAccessData(token); err != nil {
		return fmt.Errorf("%s: %w", err.Error(), GetTokenError)
	}

	if err := ps.Store.OAuth().RemoveAccessData(token); err != nil {
		return fmt.Errorf("%s: %w", err.Error(), DeleteTokenError)
	}

	if err := <-schan; err != nil {
		return fmt.Errorf("%s: %w", err.Error(), DeleteSessionError)
	}

	if session != nil {
		ps.ClearUserSessionCache(session.UserId)
	}

	return nil
}

// SetSessionExpireInHours sets the session's expiry the specified number of hours
// relative to either the session creation date or the current time, depending
// on the `ExtendSessionOnActivity` config setting.
func (ps *PlatformService) SetSessionExpireInHours(session *model.Session, hours int) {
	if session.CreateAt == 0 || *ps.Config().ServiceSettings.ExtendSessionLengthWithActivity {
		session.ExpiresAt = model.GetMillis() + (1000 * 60 * 60 * int64(hours))
	} else {
		session.ExpiresAt = session.CreateAt + (1000 * 60 * 60 * int64(hours))
	}
}

func (ps *PlatformService) ExtendSessionExpiry(session *model.Session, newExpiry int64) error {
	if err := ps.Store.Session().UpdateExpiresAt(session.Id, newExpiry); err != nil {
		return err
	}

	// Evict rather than re-add: the session may have been revoked since it was read, and
	// re-adding it would make it usable again. The next lookup reloads it from the database.
	// No need to invalidate cache for cluster as the session cache timeout ensures each node
	// will get an extended expiry within the next 10 minutes. Worst case is another node may
	// generate a redundant expiry update.
	session.ExpiresAt = newExpiry
	if err := ps.RemoveSessionFromCache(session.Token); err != nil {
		ps.Logger().Error("Failed to update session cache", mlog.Err(err))
	}

	return nil
}

func (ps *PlatformService) UpdateSessionsIsGuest(rctx request.CTX, user *model.User, isGuest bool) error {
	sessions, err := ps.GetSessions(rctx, user.Id)
	if err != nil {
		return err
	}

	_, err = ps.Store.Session().UpdateRoles(user.Id, user.GetRawRoles())
	if err != nil {
		return err
	}

	for _, session := range sessions {
		session.AddProp(model.SessionPropIsGuest, strconv.FormatBool(isGuest))
		err := ps.Store.Session().UpdateProps(session)
		if err != nil {
			rctx.Logger().Warn("Unable to update isGuest session", mlog.Err(err))
			continue
		}
		// Evict rather than re-add, for the same reason as in ExtendSessionExpiry.
		if err := ps.RemoveSessionFromCache(session.Token); err != nil {
			ps.Logger().Error("Failed to update session cache", mlog.Err(err))
		}
	}
	return nil
}

func (ps *PlatformService) RevokeAllSessions(rctx request.CTX, userID string) ([]*model.Session, error) {
	return ps.RevokeSessionsExcept(rctx, userID, "")
}

// RevokeSessionsExcept revokes all of the user's sessions except keepSessionID (empty keeps none),
// deletes the user's OAuth grants and authorization codes, and then removes any remaining orphaned
// OAuth sessions that may have been created from a concurrent refresh. Attempting to keep an OAuth session
// will not be honored, so only pass in a non-OAuth sessionID. Removed sessions are returned, even when there
// is an error so the caller can notify their devices.
func (ps *PlatformService) RevokeSessionsExcept(rctx request.CTX, userID, keepSessionID string) ([]*model.Session, error) {
	// List from master here and in removeOAuthSessions: a replica can miss a session inserted
	// just before the revocation, which would then survive it.
	rctx = store.RequestContextWithMaster(rctx)
	sessions, err := ps.Store.Session().GetSessions(rctx, userID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", err.Error(), GetSessionError)
	}

	// Clear the cache on every return: a removed session can still be cached.
	defer ps.ClearUserSessionCache(userID)

	var removed []*model.Session
	for _, session := range sessions {
		if session.Id == keepSessionID {
			continue
		}
		if session.IsOAuth {
			// GetTokenError means the grant row is no longer under this token, for example a
			// concurrent refresh moved it. Carry on: the user-wide grant delete and the OAuth
			// session removal after the loop clean up both.
			if err := ps.RevokeAccessToken(rctx, session.Token); err != nil && !errors.Is(err, GetTokenError) {
				return removed, err
			}
		} else {
			if err := ps.Store.Session().Remove(session.Id); err != nil {
				return removed, fmt.Errorf("%s: %w", err.Error(), DeleteSessionError)
			}
			ps.invalidateSessionAttributes(session.Id)
		}
		removed = append(removed, session)
	}

	// Remove every grant and auth code by user, including grants the loop can't reach by token
	// because their session row is already gone.
	if err := ps.Store.OAuth().PermanentDeleteAuthDataByUser(userID); err != nil {
		return removed, fmt.Errorf("%s: %w", err.Error(), DeleteTokenError)
	}
	if err := ps.Store.OAuth().RemoveAuthDataByUserId(userID); err != nil {
		return removed, fmt.Errorf("%s: %w", err.Error(), DeleteTokenError)
	}

	// List sessions again and remove the OAuth ones: a refresh that ran after the loop listed
	// sessions and before the grant delete created a new session the loop never saw. No OAuth
	// session has a grant now.
	swept, sweepErr := ps.removeOAuthSessions(rctx, userID)
	return append(removed, swept...), sweepErr
}

// removeOAuthSessions removes every OAuth session the user has, whether or not it still has a
// grant, so call it only after the user's grants are deleted. Returns the sessions it removed,
// also with an error.
func (ps *PlatformService) removeOAuthSessions(rctx request.CTX, userID string) ([]*model.Session, error) {
	sessions, err := ps.Store.Session().GetSessions(store.RequestContextWithMaster(rctx), userID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", err.Error(), GetSessionError)
	}

	var removed []*model.Session
	for _, session := range sessions {
		if !session.IsOAuth {
			continue
		}
		if err := ps.Store.Session().Remove(session.Id); err != nil {
			return removed, fmt.Errorf("%s: %w", err.Error(), DeleteSessionError)
		}
		ps.invalidateSessionAttributes(session.Id)
		removed = append(removed, session)
	}
	return removed, nil
}
