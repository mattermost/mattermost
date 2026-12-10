// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"encoding/json"
	"fmt"
	"time"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const (
	sessionsCleanupDelay = 100 * time.Millisecond
)

// The sign-in record columns are NULL for sessions an older binary created,
// or created with the MultiAuthPolicy flag off.
var sessionSignInColumns = []string{
	"COALESCE(IdentityId, '') AS IdentityId",
	"COALESCE(ProviderId, '') AS ProviderId",
	"COALESCE(MfaMethod, '') AS MfaMethod",
	"COALESCE(SignedInAt, 0) AS SignedInAt",
	"COALESCE(CredentialType, '') AS CredentialType",
	"COALESCE(IdTokenCheck, '') AS IdTokenCheck",
	"COALESCE(AuthPolicyId, '') AS AuthPolicyId",
	"COALESCE(SessionPolicyId, '') AS SessionPolicyId",
	"COALESCE(ProviderSessionId, '') AS ProviderSessionId",
	"COALESCE(ConfirmedAt, 0) AS ConfirmedAt",
}

// nullIfEmpty and nullIfZero keep an unset optional column NULL, as an older
// binary leaves it.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullIfZero(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

type SqlSessionStore struct {
	*SqlStore

	sessionSelectQuery sq.SelectBuilder
}

func newSqlSessionStore(sqlStore *SqlStore) store.SessionStore {
	s := &SqlSessionStore{
		SqlStore: sqlStore,
	}

	s.sessionSelectQuery = s.getQueryBuilder().
		Select("Id", "Token", "CreateAt", "ExpiresAt", "LastActivityAt", "UserId", "DeviceId", "VoIPDeviceId", "Roles", "IsOAuth", "ExpiredNotify", "Props").
		Columns(sessionSignInColumns...).
		From("Sessions")

	return s
}

func (me SqlSessionStore) Save(rctx request.CTX, session *model.Session) (*model.Session, error) {
	if err := me.insertSession(me.GetMaster(), session); err != nil {
		return nil, err
	}
	if err := me.addTeamMembers(rctx, session); err != nil {
		return nil, err
	}
	return session, nil
}

func (me SqlSessionStore) SaveWithinLimit(rctx request.CTX, session *model.Session, limit int, refuseAtLimit bool) (_ *model.Session, _ []*model.Session, err error) {
	tx, err := me.GetMaster().Begin()
	if err != nil {
		return nil, nil, errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(tx, &err)

	// The lock is held until the transaction ends, so two sign-ins of one
	// person, on any node, cannot both count room for themselves.
	if _, err = tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "Sessions.limit:"+session.UserId); err != nil {
		return nil, nil, errors.Wrapf(err, "failed to lock the sessions of userId=%s", session.UserId)
	}
	active, err := me.activeSignInSessions(tx, session.UserId)
	if err != nil {
		return nil, nil, err
	}

	var ended []*model.Session
	if over := len(active) - limit + 1; over > 0 {
		if refuseAtLimit {
			return nil, nil, store.NewErrLimitExceeded("Sessions", len(active), "userId="+session.UserId)
		}
		ended = active[:over]
		ids := make([]string, 0, len(ended))
		for _, s := range ended {
			ids = append(ids, s.Id)
		}
		if _, err = tx.ExecBuilder(me.getQueryBuilder().Delete("Sessions").Where(sq.Eq{"Id": ids})); err != nil {
			return nil, nil, errors.Wrapf(err, "failed to end the least recently used Sessions of userId=%s", session.UserId)
		}
	}

	if err = me.insertSession(tx, session); err != nil {
		return nil, nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, nil, errors.Wrap(err, "commit_transaction")
	}

	if err = me.addTeamMembers(rctx, session); err != nil {
		return nil, nil, err
	}
	return session, ended, nil
}

func (me SqlSessionStore) GetActiveSignInSessions(userID string) ([]*model.Session, error) {
	return me.activeSignInSessions(me.GetMaster(), userID)
}

// activeSignInSessions reads the sessions a concurrent session limit counts.
// Token and emergency access sessions are told apart by their props.
func (me SqlSessionStore) activeSignInSessions(db sqlxExecutor, userID string) ([]*model.Session, error) {
	query := me.sessionSelectQuery.
		Where(sq.Eq{"UserId": userID, "IsOAuth": false}).
		Where(sq.Or{sq.LtOrEq{"ExpiresAt": 0}, sq.Gt{"ExpiresAt": model.GetMillis()}}).
		OrderBy("LastActivityAt", "CreateAt", "Id")

	var sessions []*model.Session
	if err := db.SelectBuilder(&sessions, query); err != nil {
		return nil, errors.Wrapf(err, "failed to find the active Sessions of userId=%s", userID)
	}
	active := sessions[:0]
	for _, s := range sessions {
		if !s.IsUserAccessToken() && s.Props[model.SessionPropEmergencyAccess] != "true" {
			active = append(active, s)
		}
	}
	return active, nil
}

func (me SqlSessionStore) insertSession(db sqlxExecutor, session *model.Session) error {
	if session.Id != "" {
		return store.NewErrInvalidInput("Session", "id", session.Id)
	}

	session.PreSave()

	if err := session.IsValid(); err != nil {
		return err
	}
	jsonProps, err := json.Marshal(session.Props)
	if err != nil {
		return errors.Wrap(err, "failed marshalling session props")
	}

	if me.IsBinaryParamEnabled() {
		jsonProps = AppendBinaryFlag(jsonProps)
	}

	query, args, err := me.getQueryBuilder().
		Insert("Sessions").
		Columns("Id", "Token", "CreateAt", "ExpiresAt", "LastActivityAt", "UserId", "DeviceId", "VoIPDeviceId", "Roles", "IsOAuth", "ExpiredNotify", "Props",
			"IdentityId", "ProviderId", "MfaMethod", "SignedInAt", "CredentialType", "IdTokenCheck", "AuthPolicyId", "SessionPolicyId", "ProviderSessionId", "ConfirmedAt").
		Values(session.Id, session.Token, session.CreateAt, session.ExpiresAt, session.LastActivityAt, session.UserId, session.DeviceId, session.VoIPDeviceId, session.Roles, session.IsOAuth, session.ExpiredNotify, jsonProps,
			nullIfEmpty(session.IdentityId), nullIfEmpty(session.ProviderId), nullIfEmpty(session.MfaMethod), nullIfZero(session.SignedInAt), nullIfEmpty(session.CredentialType),
			nullIfEmpty(session.IdTokenCheck), nullIfEmpty(session.AuthPolicyId), nullIfEmpty(session.SessionPolicyId), nullIfEmpty(session.ProviderSessionId), nullIfZero(session.ConfirmedAt)).
		ToSql()
	if err != nil {
		return errors.Wrap(err, "sessions_tosql")
	}
	if _, err = db.Exec(query, args...); err != nil {
		return errors.Wrapf(err, "failed to save Session with id=%s", session.Id)
	}
	return nil
}

func (me SqlSessionStore) addTeamMembers(rctx request.CTX, session *model.Session) error {
	teamMembers, err := me.Team().GetTeamsForUser(rctx, session.UserId, "", true)
	if err != nil {
		return errors.Wrapf(err, "failed to find TeamMembers for Session with userId=%s", session.UserId)
	}

	session.TeamMembers = make([]*model.TeamMember, 0, len(teamMembers))
	for _, tm := range teamMembers {
		if tm.DeleteAt == 0 {
			session.TeamMembers = append(session.TeamMembers, tm)
		}
	}
	return nil
}

func (me SqlSessionStore) Get(rctx request.CTX, sessionIdOrToken string) (*model.Session, error) {
	sessions := []*model.Session{}

	query := me.sessionSelectQuery.
		Where(sq.Or{
			sq.Eq{"Token": sessionIdOrToken},
			sq.Eq{"Id": sessionIdOrToken},
		}).
		Limit(1)

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "session_get_tosql")
	}

	err = me.DBXFromContext(rctx.Context()).Select(&sessions, sql, args...)
	if err != nil {
		return nil, errors.Wrap(err, "failed to find Sessions by id or token")
	}
	if len(sessions) == 0 {
		return nil, store.NewErrNotFound("Session", "sessionIdOrToken")
	}
	session := sessions[0]

	tempMembers, err := me.Team().GetTeamsForUser(
		RequestContextWithMaster(rctx),
		session.UserId, "", true)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find TeamMembers for Session with userId=%s", session.UserId)
	}
	sessions[0].TeamMembers = make([]*model.TeamMember, 0, len(tempMembers))
	for _, tm := range tempMembers {
		if tm.DeleteAt == 0 {
			sessions[0].TeamMembers = append(sessions[0].TeamMembers, tm)
		}
	}
	return session, nil
}

func (me SqlSessionStore) GetSessions(rctx request.CTX, userId string) ([]*model.Session, error) {
	sessions := []*model.Session{}

	query := me.sessionSelectQuery.
		Where(sq.Eq{"UserId": userId}).
		OrderBy("LastActivityAt DESC")

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "session_get_sessions_tosql")
	}

	err = me.GetReplica().Select(&sessions, sql, args...)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find Sessions with userId=%s", userId)
	}

	teamMembers, err := me.Team().GetTeamsForUser(rctx, userId, "", true)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find TeamMembers for Session with userId=%s", userId)
	}

	for _, session := range sessions {
		session.TeamMembers = make([]*model.TeamMember, 0, len(teamMembers))
		for _, tm := range teamMembers {
			if tm.DeleteAt == 0 {
				session.TeamMembers = append(session.TeamMembers, tm)
			}
		}
	}
	return sessions, nil
}

// GetLRUSessions gets the Least Recently Used sessions from the store. Note: the use of limit and offset
// are intentional; they are hardcoded from the app layer (i.e., will not result in a non-performant query).
func (me SqlSessionStore) GetLRUSessions(rctx request.CTX, userId string, limit uint64, offset uint64) ([]*model.Session, error) {
	builder := me.sessionSelectQuery.
		Where(sq.Eq{"UserId": userId}).
		OrderBy("LastActivityAt DESC").
		Limit(limit).
		Offset(offset)
	query, args, err := builder.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "get_lru_sessions_tosql")
	}

	var sessions []*model.Session
	if err := me.GetReplica().Select(&sessions, query, args...); err != nil {
		return nil, errors.Wrapf(err, "failed to find Sessions with userId=%s", userId)
	}
	return sessions, nil
}

func (me SqlSessionStore) GetScopedSessions(rctx request.CTX) ([]*model.Session, error) {
	builder := me.sessionSelectQuery.
		Where(sq.Expr("Props->>'" + model.SessionPropScope + "' IS NOT NULL")).
		Where(sq.Gt{"ExpiresAt": model.GetMillis()}).
		OrderBy("CreateAt")

	sessions := []*model.Session{}
	if err := me.GetMaster().SelectBuilder(&sessions, builder); err != nil {
		return nil, errors.Wrap(err, "failed to find scoped Sessions")
	}
	return sessions, nil
}

func (me SqlSessionStore) GetSessionsWithActiveDeviceIds(userId string) ([]*model.Session, error) {
	now := model.GetMillis()

	// Include sessions where EITHER token (standard or VoIP) is live.
	// The per-session dispatch picks the transport based on which is usable.
	builder := me.sessionSelectQuery.
		Where(sq.Eq{"UserId": userId}).
		Where(sq.NotEq{"ExpiresAt": 0}).
		Where(sq.GtOrEq{"ExpiresAt": now}).
		Where(sq.Or{
			sq.And{
				sq.NotEq{"DeviceId": ""},
				sq.Expr("DeviceId != COALESCE(Props->>'last_removed_device_id', '')"),
			},
			sq.And{
				sq.NotEq{"VoIPDeviceId": ""},
				sq.Expr("VoIPDeviceId != COALESCE(Props->>'last_removed_voip_device_id', '')"),
			},
		})

	sessions := []*model.Session{}

	if err := me.GetReplica().SelectBuilder(&sessions, builder); err != nil {
		return nil, errors.Wrapf(err, "failed to find Sessions with userId=%s", userId)
	}
	return sessions, nil
}

func (me SqlSessionStore) GetAllSessionsWithActiveDeviceIds() ([]*model.Session, error) {
	builder := me.sessionSelectQuery.
		Where(sq.NotEq{"DeviceId": ""}).
		Where("DeviceId != COALESCE(Props->>'last_removed_device_id', '')")

	sessions := []*model.Session{}
	if err := me.GetReplica().SelectBuilder(&sessions, builder); err != nil {
		return nil, errors.Wrap(err, "failed to find all sessions with active device IDs")
	}
	return sessions, nil
}

func (me SqlSessionStore) GetSessionsByLoginMethod(loginMethod string) ([]*model.Session, error) {
	builder := me.sessionSelectQuery.Where(sq.Expr("Props->>? = ?", model.SessionPropLoginMethod, loginMethod))

	sessions := []*model.Session{}
	// Master, not replica: an admin revoking right after an outage must not miss sessions created moments ago.
	if err := me.GetMaster().SelectBuilder(&sessions, builder); err != nil {
		return nil, errors.Wrapf(err, "failed to find sessions with login method %s", loginMethod)
	}
	return sessions, nil
}

func (me SqlSessionStore) GetSessionsByPasskeyId(userID, passkeyID string) ([]*model.Session, error) {
	// Filtering on UserId lets idx_sessions_user_id bound the scan to one user's sessions.
	builder := me.sessionSelectQuery.
		Where(sq.Eq{"UserId": userID}).
		Where(sq.Expr("Props->>? = ?", model.SessionPropPasskeyId, passkeyID))

	sessions := []*model.Session{}
	// Master, not replica: a session created moments ago must not be missed when its passkey is deleted.
	if err := me.GetMaster().SelectBuilder(&sessions, builder); err != nil {
		return nil, errors.Wrapf(err, "failed to find sessions of user %s started by passkey %s", userID, passkeyID)
	}
	return sessions, nil
}

func (me SqlSessionStore) GetMobileSessionMetadata() ([]*model.MobileSessionMetadata, error) {
	versionProp := model.SessionPropMobileVersion
	notificationDisabledProp := model.SessionPropDeviceNotificationDisabled
	platformQuery := "NULLIF(SPLIT_PART(deviceid, ':', 1), '')"

	query, args, err := me.getQueryBuilder().
		Select(fmt.Sprintf(
			"COUNT(userid) AS Count, COALESCE(%s,'N/A') AS Platform, COALESCE(props->>'%s','N/A') AS Version, COALESCE(props->>'%s','false') as NotificationDisabled",
			platformQuery,
			versionProp,
			notificationDisabledProp,
		)).
		From("Sessions").
		GroupBy("Platform", "Version", "NotificationDisabled").
		ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "sessions_tosql")
	}

	versions := []*model.MobileSessionMetadata{}
	err = me.GetReplica().Select(&versions, query, args...)
	if err != nil {
		return nil, errors.Wrap(err, "failed get mobile session metadata")
	}
	return versions, nil
}

func (me SqlSessionStore) GetSessionsExpired(thresholdMillis int64, mobileOnly bool, unnotifiedOnly bool) ([]*model.Session, error) {
	now := model.GetMillis()
	builder := me.sessionSelectQuery.
		Where(sq.NotEq{"ExpiresAt": 0}).
		Where(sq.Lt{"ExpiresAt": now}).
		Where(sq.Gt{"ExpiresAt": now - thresholdMillis})
	if mobileOnly {
		builder = builder.Where(sq.NotEq{"DeviceId": ""})
	}
	if unnotifiedOnly {
		builder = builder.Where(sq.NotEq{"ExpiredNotify": true})
	}

	query, args, err := builder.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "sessions_tosql")
	}

	sessions := []*model.Session{}

	err = me.GetReplica().Select(&sessions, query, args...)
	if err != nil {
		return nil, errors.Wrap(err, "failed to find Sessions")
	}
	return sessions, nil
}

func (me SqlSessionStore) UpdateExpiredNotify(sessionId string, notified bool) error {
	query, args, err := me.getQueryBuilder().
		Update("Sessions").
		Set("ExpiredNotify", notified).
		Where(sq.Eq{"Id": sessionId}).
		ToSql()
	if err != nil {
		return errors.Wrap(err, "sessions_tosql")
	}

	_, err = me.GetMaster().Exec(query, args...)
	if err != nil {
		return errors.Wrapf(err, "failed to update Session with id=%s", sessionId)
	}
	return nil
}

func (me SqlSessionStore) Remove(sessionIdOrToken string) error {
	_, err := me.GetMaster().Exec("DELETE FROM Sessions WHERE Id = ? Or Token = ?", sessionIdOrToken, sessionIdOrToken)
	if err != nil {
		return errors.Wrap(err, "failed to delete Session by id or token")
	}
	return nil
}

func (me SqlSessionStore) RemoveAllSessions() error {
	_, err := me.GetMaster().Exec("DELETE FROM Sessions")
	if err != nil {
		return errors.Wrap(err, "failed to delete all Sessions")
	}
	return nil
}

func (me SqlSessionStore) PermanentDeleteSessionsByUser(userId string) error {
	_, err := me.GetMaster().Exec("DELETE FROM Sessions WHERE UserId = ?", userId)
	if err != nil {
		return errors.Wrapf(err, "failed to delete Session with userId=%s", userId)
	}

	return nil
}

func (me SqlSessionStore) UpdateExpiresAt(sessionId string, time int64) error {
	_, err := me.GetMaster().Exec("UPDATE Sessions SET ExpiresAt = ?, ExpiredNotify = false WHERE Id = ?", time, sessionId)
	if err != nil {
		return errors.Wrapf(err, "failed to update Session with sessionId=%s", sessionId)
	}
	return nil
}

func (me SqlSessionStore) UpdateLastActivityAt(sessionId string, time int64) error {
	_, err := me.GetMaster().Exec("UPDATE Sessions SET LastActivityAt = ? WHERE Id = ?", time, sessionId)
	if err != nil {
		return errors.Wrapf(err, "failed to update Session with id=%s", sessionId)
	}
	return nil
}

func (me SqlSessionStore) UpdateRoles(userId, roles string) (string, error) {
	if len(roles) > model.UserRolesMaxLength {
		return "", fmt.Errorf("given session roles length (%d) exceeds max storage limit (%d)", len(roles), model.UserRolesMaxLength)
	}

	_, err := me.GetMaster().Exec("UPDATE Sessions SET Roles = ? WHERE UserId = ?", roles, userId)
	if err != nil {
		return "", errors.Wrapf(err, "failed to update Session with userId=%s and roles=%s", userId, roles)
	}
	return userId, nil
}

func (me SqlSessionStore) UpdateDeviceId(id string, deviceId string, voIPDeviceId string, expiresAt int64) error {
	query := "UPDATE Sessions SET DeviceId = ?, VoIPDeviceId = ?, ExpiresAt = ?, ExpiredNotify = false WHERE Id = ?"

	_, err := me.GetMaster().Exec(query, deviceId, voIPDeviceId, expiresAt, id)
	if err != nil {
		return errors.Wrapf(err, "failed to update Session with id=%s", id)
	}
	return nil
}

// GetForReevaluation returns, by Id after afterID, the live sessions an
// authentication policy decided, of userIDs when it is not empty. It reads
// the primary, so a session just changed is seen as it is now.
func (me SqlSessionStore) GetForReevaluation(afterID string, userIDs []string, now int64, limit int) ([]*model.Session, error) {
	query := me.sessionSelectQuery.
		Where(sq.Gt{"Id": afterID}).
		Where(sq.And{sq.NotEq{"AuthPolicyId": nil}, sq.NotEq{"AuthPolicyId": ""}}).
		Where(sq.Or{sq.Eq{"ExpiresAt": 0}, sq.Gt{"ExpiresAt": now}}).
		OrderBy("Id").
		Limit(uint64(limit))
	if len(userIDs) > 0 {
		query = query.Where(sq.Eq{"UserId": userIDs})
	}
	queryString, args, err := query.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "sessions_for_reevaluation_tosql")
	}
	sessions := []*model.Session{}
	if err := me.GetMaster().Select(&sessions, queryString, args...); err != nil {
		return nil, errors.Wrap(err, "failed to find sessions to re-evaluate")
	}
	return sessions, nil
}

// UpdateAuthPolicies sets the authentication and session policies that now
// decide a session.
func (me SqlSessionStore) UpdateAuthPolicies(sessionID, authPolicyID, sessionPolicyID string) error {
	query, args, err := me.getQueryBuilder().
		Update("Sessions").
		Set("AuthPolicyId", nullIfEmpty(authPolicyID)).
		Set("SessionPolicyId", nullIfEmpty(sessionPolicyID)).
		Where(sq.Eq{"Id": sessionID}).
		ToSql()
	if err != nil {
		return errors.Wrap(err, "sessions_update_auth_policies_tosql")
	}
	if _, err := me.GetMaster().Exec(query, args...); err != nil {
		return errors.Wrapf(err, "failed to update the policies of Session with id=%s", sessionID)
	}
	return nil
}

func (me SqlSessionStore) UpdateProps(session *model.Session) error {
	jsonProps, err := json.Marshal(session.Props)
	if err != nil {
		return errors.Wrap(err, "failed marshalling session props")
	}
	if me.IsBinaryParamEnabled() {
		jsonProps = AppendBinaryFlag(jsonProps)
	}
	query, args, err := me.getQueryBuilder().
		Update("Sessions").
		Set("Props", jsonProps).
		Where(sq.Eq{"Id": session.Id}).
		ToSql()
	if err != nil {
		errors.Wrap(err, "sessions_tosql")
	}
	_, err = me.GetMaster().Exec(query, args...)
	if err != nil {
		return errors.Wrap(err, "failed to update Session")
	}
	return nil
}

func (me SqlSessionStore) AnalyticsSessionCount() (int64, error) {
	var count int64
	query :=
		`SELECT
			COUNT(*)
		FROM
			Sessions
		WHERE ExpiresAt > ?`
	if err := me.GetReplica().Get(&count, query, model.GetMillis()); err != nil {
		return int64(0), errors.Wrap(err, "failed to count Sessions")
	}
	return count, nil
}

func (me SqlSessionStore) Cleanup(expiryTime int64, batchSize int64) error {
	query := "DELETE FROM Sessions WHERE Id IN (SELECT Id FROM Sessions WHERE ExpiresAt != 0 AND ? > ExpiresAt LIMIT ?)"

	var rowsAffected int64 = 1

	for rowsAffected > 0 {
		sqlResult, err := me.GetMaster().Exec(query, expiryTime, batchSize)
		if err != nil {
			return errors.Wrap(err, "unable to delete sessions")
		}
		var rowErr error
		rowsAffected, rowErr = sqlResult.RowsAffected()
		if rowErr != nil {
			return errors.Wrap(rowErr, "unable to delete sessions")
		}

		time.Sleep(sessionsCleanupDelay)
	}

	return nil
}
