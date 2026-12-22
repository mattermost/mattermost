// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"database/sql"
	"encoding/json"
	"slices"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type SqlAuthenticationPolicyStore struct {
	*SqlStore
}

func newSqlAuthenticationPolicyStore(sqlStore *SqlStore) store.AuthenticationPolicyStore {
	return &SqlAuthenticationPolicyStore{SqlStore: sqlStore}
}

// authenticationPolicyRow is a row as read, with its JSON columns as text.
type authenticationPolicyRow struct {
	Id                 string
	Name               string
	Position           int
	Mode               string
	BuiltIn            string
	Who                string
	NamedAccountIds    string
	ExtraConditions    string
	MfaRequired        bool
	MfaMethods         string
	IfNoMethod         string
	AllowedProviderIds string
	SessionPolicyId    string
	Settings           string
	CreateAt           int64
	UpdateAt           int64
}

var authenticationPolicyColumns = []string{
	"Id", "Name", "Position", "Mode", "BuiltIn", "Who", "NamedAccountIds", "ExtraConditions", "MfaRequired",
	"MfaMethods", "IfNoMethod", "AllowedProviderIds", "SessionPolicyId", "Settings", "CreateAt", "UpdateAt",
}

var sessionPolicyColumns = []string{
	"Id", "Name", "BuiltIn", "MaxLengthWebHours", "MaxLengthDesktopHours", "MaxLengthMobileHours", "IdleTimeoutMinutes",
	"ExtendWithActivity", "TerminateOnPasswordChange", "MaxAgeHours", "MaxConcurrentSessions", "WhenLimitReached",
	"AccessTokens", "CreateAt", "UpdateAt",
}

func jsonText(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func stringList(list model.StringArray) model.StringArray {
	if list == nil {
		return model.StringArray{}
	}
	return list
}

func conditionList(list []model.AuthenticationPolicyCondition) (string, error) {
	if list == nil {
		list = []model.AuthenticationPolicyCondition{}
	}
	return jsonText(list)
}

func (row *authenticationPolicyRow) toModel() (*model.AuthenticationPolicy, error) {
	policy := &model.AuthenticationPolicy{
		Id:              row.Id,
		Name:            row.Name,
		Position:        row.Position,
		Mode:            row.Mode,
		BuiltIn:         row.BuiltIn,
		Who:             row.Who,
		MfaRequired:     row.MfaRequired,
		IfNoMethod:      row.IfNoMethod,
		SessionPolicyId: row.SessionPolicyId,
		CreateAt:        row.CreateAt,
		UpdateAt:        row.UpdateAt,
	}
	for _, field := range []struct {
		text string
		dest any
	}{
		{row.NamedAccountIds, &policy.NamedAccountIds},
		{row.ExtraConditions, &policy.ExtraConditions},
		{row.MfaMethods, &policy.MfaMethods},
		{row.AllowedProviderIds, &policy.AllowedProviderIds},
		{row.Settings, &policy.Settings},
	} {
		if err := json.Unmarshal([]byte(field.text), field.dest); err != nil {
			return nil, errors.Wrapf(err, "failed to read authentication policy id=%s", row.Id)
		}
	}
	return policy, nil
}

func (s *SqlAuthenticationPolicyStore) SeedBuiltIns(authPolicies []*model.AuthenticationPolicy, sessionPolicies []*model.SessionPolicy) (err error) {
	tx, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "failed to start transaction")
	}
	defer finalizeTransactionX(tx, &err)

	for _, p := range authPolicies {
		if p.BuiltIn == "" {
			return errors.Errorf("authentication policy %q is not built in", p.Name)
		}
		var settings, conditions string
		if settings, err = jsonText(p.Settings); err != nil {
			return errors.Wrap(err, "failed to encode authentication policy settings")
		}
		if conditions, err = conditionList(p.ExtraConditions); err != nil {
			return errors.Wrap(err, "failed to encode authentication policy conditions")
		}
		query := s.getQueryBuilder().
			Insert("AuthenticationPolicies").
			Columns(authenticationPolicyColumns...).
			Values(p.Id, p.Name, p.Position, p.Mode, p.BuiltIn, p.Who, stringList(p.NamedAccountIds), conditions,
				p.MfaRequired, stringList(p.MfaMethods), p.IfNoMethod, stringList(p.AllowedProviderIds), p.SessionPolicyId, settings,
				p.CreateAt, p.UpdateAt).
			Suffix("ON CONFLICT (BuiltIn) WHERE BuiltIn <> '' DO NOTHING")
		if _, err = tx.ExecBuilder(query); err != nil {
			return errors.Wrapf(err, "failed to seed the %s authentication policy", p.BuiltIn)
		}
	}

	for _, p := range sessionPolicies {
		if p.BuiltIn == "" {
			return errors.Errorf("session policy %q is not built in", p.Name)
		}
		query := s.getQueryBuilder().
			Insert("SessionPolicies").
			Columns(sessionPolicyColumns...).
			Values(p.Id, p.Name, p.BuiltIn, p.MaxLengthWebHours, p.MaxLengthDesktopHours, p.MaxLengthMobileHours,
				p.IdleTimeoutMinutes, p.ExtendWithActivity, p.TerminateOnPasswordChange, p.MaxAgeHours,
				p.MaxConcurrentSessions, p.WhenLimitReached, p.AccessTokens, p.CreateAt, p.UpdateAt).
			Suffix("ON CONFLICT (BuiltIn) WHERE BuiltIn <> '' DO NOTHING")
		if _, err = tx.ExecBuilder(query); err != nil {
			return errors.Wrapf(err, "failed to seed the %s session policy", p.BuiltIn)
		}
	}

	return errors.Wrap(tx.Commit(), "failed to commit the built-in policies")
}

func (s *SqlAuthenticationPolicyStore) authenticationPolicySelect() sq.SelectBuilder {
	return s.getQueryBuilder().
		Select("Id", "Name", "Position", "Mode", "BuiltIn", "Who", "NamedAccountIds::text AS NamedAccountIds",
			"ExtraConditions::text AS ExtraConditions", "MfaRequired", "MfaMethods::text AS MfaMethods", "IfNoMethod",
			"AllowedProviderIds::text AS AllowedProviderIds", "SessionPolicyId", "Settings::text AS Settings", "CreateAt", "UpdateAt").
		From("AuthenticationPolicies")
}

func (s *SqlAuthenticationPolicyStore) GetBuiltIn(builtIn string) (*model.AuthenticationPolicy, error) {
	query := s.authenticationPolicySelect().Where(sq.Eq{"BuiltIn": builtIn})
	var row authenticationPolicyRow
	if err := s.GetMaster().GetBuilder(&row, query); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("AuthenticationPolicy", "BuiltIn="+builtIn)
		}
		return nil, errors.Wrapf(err, "failed to get the %s authentication policy", builtIn)
	}
	return row.toModel()
}

func (s *SqlAuthenticationPolicyStore) GetAll() ([]*model.AuthenticationPolicy, error) {
	var rows []authenticationPolicyRow
	if err := s.GetMaster().SelectBuilder(&rows, s.authenticationPolicySelect().OrderBy("Position", "CreateAt")); err != nil {
		return nil, errors.Wrap(err, "failed to get the authentication policies")
	}
	policies := make([]*model.AuthenticationPolicy, 0, len(rows))
	for i := range rows {
		policy, err := rows[i].toModel()
		if err != nil {
			return nil, err
		}
		policies = append(policies, policy)
	}
	return policies, nil
}

func (s *SqlAuthenticationPolicyStore) Get(id string) (*model.AuthenticationPolicy, error) {
	var row authenticationPolicyRow
	if err := s.GetMaster().GetBuilder(&row, s.authenticationPolicySelect().Where(sq.Eq{"Id": id})); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("AuthenticationPolicy", id)
		}
		return nil, errors.Wrapf(err, "failed to get the authentication policy id=%s", id)
	}
	return row.toModel()
}

// policyOrder is the order of the policies as locked by lockPolicyOrder.
type policyOrder struct {
	emergencyAccess string
	custom          []string
	defaultPolicy   string
}

// lockPolicyOrder locks the policies until tx ends, so that changes to the
// order are made one at a time. The Default row is locked first, by its own
// statement: a statement that waited for a lock still reads the rows of the
// snapshot it started with, so the order is read only once the lock is held.
func (s *SqlAuthenticationPolicyStore) lockPolicyOrder(tx *sqlxTxWrapper) (*policyOrder, error) {
	var locked []string
	lockDefault := s.getQueryBuilder().Select("Id").From("AuthenticationPolicies").
		Where(sq.Eq{"BuiltIn": model.AuthenticationPolicyBuiltInDefault}).Suffix("FOR UPDATE")
	if err := tx.SelectBuilder(&locked, lockDefault); err != nil {
		return nil, errors.Wrap(err, "failed to lock the authentication policies")
	}
	if len(locked) == 0 {
		return nil, errors.New("the built-in authentication policies are missing")
	}

	var rows []struct {
		Id      string
		BuiltIn string
	}
	query := s.getQueryBuilder().Select("Id", "BuiltIn").From("AuthenticationPolicies").
		OrderBy("Position", "CreateAt").Suffix("FOR UPDATE")
	if err := tx.SelectBuilder(&rows, query); err != nil {
		return nil, errors.Wrap(err, "failed to lock the authentication policies")
	}
	order := &policyOrder{}
	for _, row := range rows {
		switch row.BuiltIn {
		case model.AuthenticationPolicyBuiltInEmergencyAccess:
			order.emergencyAccess = row.Id
		case model.AuthenticationPolicyBuiltInDefault:
			order.defaultPolicy = row.Id
		default:
			order.custom = append(order.custom, row.Id)
		}
	}
	if order.emergencyAccess == "" || order.defaultPolicy == "" {
		return nil, errors.New("the built-in authentication policies are missing")
	}
	return order, nil
}

// writePolicyOrder sets the positions: Emergency access first, the policies
// admins created in order, Default last.
func (s *SqlAuthenticationPolicyStore) writePolicyOrder(tx *sqlxTxWrapper, order *policyOrder) error {
	ids := append(append([]string{order.emergencyAccess}, order.custom...), order.defaultPolicy)
	for position, id := range ids {
		update := s.getQueryBuilder().Update("AuthenticationPolicies").Set("Position", position).Where(sq.Eq{"Id": id})
		if err := execOneRow(tx, update); err != nil {
			return errors.Wrapf(err, "failed to move the authentication policy id=%s", id)
		}
	}
	return nil
}

func (s *SqlAuthenticationPolicyStore) Save(policy *model.AuthenticationPolicy) (_ *model.AuthenticationPolicy, err error) {
	if policy.BuiltIn != "" {
		return nil, store.NewErrInvalidInput("AuthenticationPolicy", "BuiltIn", policy.BuiltIn)
	}
	conditions, err := conditionList(policy.ExtraConditions)
	if err != nil {
		return nil, errors.Wrap(err, "failed to encode authentication policy conditions")
	}

	tx, err := s.GetMaster().Begin()
	if err != nil {
		return nil, errors.Wrap(err, "failed to start transaction")
	}
	defer finalizeTransactionX(tx, &err)

	order, err := s.lockPolicyOrder(tx)
	if err != nil {
		return nil, err
	}
	if err = s.lockAttachedSessionPolicy(tx, policy.SessionPolicyId); err != nil {
		return nil, err
	}
	insert := s.getQueryBuilder().
		Insert("AuthenticationPolicies").
		Columns(authenticationPolicyColumns...).
		Values(policy.Id, policy.Name, len(order.custom)+1, policy.Mode, "", policy.Who, stringList(policy.NamedAccountIds), conditions,
			policy.MfaRequired, stringList(policy.MfaMethods), policy.IfNoMethod, stringList(policy.AllowedProviderIds),
			policy.SessionPolicyId, "{}", policy.CreateAt, policy.UpdateAt)
	if _, err = tx.ExecBuilder(insert); err != nil {
		return nil, errors.Wrapf(err, "failed to save the authentication policy id=%s", policy.Id)
	}
	order.custom = append(order.custom, policy.Id)
	if err = s.writePolicyOrder(tx, order); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, errors.Wrap(err, "failed to commit the authentication policy")
	}
	saved := policy.Clone()
	saved.Position = len(order.custom)
	return saved, nil
}

// lockAttachedSessionPolicy keeps the session policy a policy attaches from
// being deleted until tx ends.
func (s *SqlAuthenticationPolicyStore) lockAttachedSessionPolicy(tx *sqlxTxWrapper, id string) error {
	if id == "" {
		return nil
	}
	var found string
	query := s.getQueryBuilder().Select("Id").From("SessionPolicies").Where(sq.Eq{"Id": id}).Suffix("FOR SHARE")
	if err := tx.GetBuilder(&found, query); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.NewErrInvalidInput("AuthenticationPolicy", "SessionPolicyId", id)
		}
		return errors.Wrapf(err, "failed to lock the session policy id=%s", id)
	}
	return nil
}

func (s *SqlAuthenticationPolicyStore) Update(policy *model.AuthenticationPolicy) (_ *model.AuthenticationPolicy, err error) {
	conditions, err := conditionList(policy.ExtraConditions)
	if err != nil {
		return nil, errors.Wrap(err, "failed to encode authentication policy conditions")
	}
	update := s.getQueryBuilder().Update("AuthenticationPolicies").
		Set("Name", policy.Name).
		Set("Mode", policy.Mode).
		Set("Who", policy.Who).
		Set("ExtraConditions", conditions).
		Set("MfaRequired", policy.MfaRequired).
		Set("MfaMethods", stringList(policy.MfaMethods)).
		Set("IfNoMethod", policy.IfNoMethod).
		Set("AllowedProviderIds", stringList(policy.AllowedProviderIds)).
		Set("SessionPolicyId", policy.SessionPolicyId).
		Set("UpdateAt", policy.UpdateAt).
		Where(sq.Eq{"Id": policy.Id, "BuiltIn": ""})

	tx, err := s.GetMaster().Begin()
	if err != nil {
		return nil, errors.Wrap(err, "failed to start transaction")
	}
	defer finalizeTransactionX(tx, &err)

	if err = s.lockAttachedSessionPolicy(tx, policy.SessionPolicyId); err != nil {
		return nil, err
	}
	result, err := tx.ExecBuilder(update)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to update the authentication policy id=%s", policy.Id)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return nil, errors.Wrapf(err, "failed to update the authentication policy id=%s", policy.Id)
	}
	if rows != 1 {
		return nil, store.NewErrNotFound("AuthenticationPolicy", policy.Id)
	}
	if err = tx.Commit(); err != nil {
		return nil, errors.Wrap(err, "failed to commit the authentication policy")
	}
	return s.Get(policy.Id)
}

func (s *SqlAuthenticationPolicyStore) UpdateEmergencyAccess(policy *model.AuthenticationPolicy) (*model.AuthenticationPolicy, error) {
	update := s.getQueryBuilder().Update("AuthenticationPolicies").
		Set("Mode", policy.Mode).
		Set("NamedAccountIds", stringList(policy.NamedAccountIds)).
		Set("MfaRequired", policy.MfaRequired).
		Set("MfaMethods", stringList(policy.MfaMethods)).
		Set("IfNoMethod", policy.IfNoMethod).
		Set("AllowedProviderIds", stringList(policy.AllowedProviderIds)).
		Set("UpdateAt", policy.UpdateAt).
		Where(sq.Eq{"BuiltIn": model.AuthenticationPolicyBuiltInEmergencyAccess})
	result, err := s.GetMaster().ExecBuilder(update)
	if err != nil {
		return nil, errors.Wrap(err, "failed to update the Emergency access policy")
	}
	if rows, err := result.RowsAffected(); err != nil {
		return nil, errors.Wrap(err, "failed to update the Emergency access policy")
	} else if rows != 1 {
		return nil, store.NewErrNotFound("AuthenticationPolicy", model.AuthenticationPolicyBuiltInEmergencyAccess)
	}
	return s.GetBuiltIn(model.AuthenticationPolicyBuiltInEmergencyAccess)
}

func (s *SqlAuthenticationPolicyStore) Delete(id string) (err error) {
	tx, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "failed to start transaction")
	}
	defer finalizeTransactionX(tx, &err)

	order, err := s.lockPolicyOrder(tx)
	if err != nil {
		return err
	}
	i := slices.Index(order.custom, id)
	if i < 0 {
		return store.NewErrNotFound("AuthenticationPolicy", id)
	}
	if _, err = tx.ExecBuilder(s.getQueryBuilder().Delete("AuthenticationPolicies").Where(sq.Eq{"Id": id, "BuiltIn": ""})); err != nil {
		return errors.Wrapf(err, "failed to delete the authentication policy id=%s", id)
	}
	order.custom = slices.Delete(order.custom, i, i+1)
	if err = s.writePolicyOrder(tx, order); err != nil {
		return err
	}
	return errors.Wrap(tx.Commit(), "failed to commit the authentication policy deletion")
}

func (s *SqlAuthenticationPolicyStore) Reorder(ids []string) (err error) {
	tx, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "failed to start transaction")
	}
	defer finalizeTransactionX(tx, &err)

	order, err := s.lockPolicyOrder(tx)
	if err != nil {
		return err
	}
	if len(ids) != len(order.custom) || !sameIds(ids, order.custom) {
		return store.NewErrInvalidInput("AuthenticationPolicy", "Ids", ids)
	}
	order.custom = ids
	if err = s.writePolicyOrder(tx, order); err != nil {
		return err
	}
	return errors.Wrap(tx.Commit(), "failed to commit the authentication policy order")
}

// sameIds reports whether a and b, of the same length, hold the same IDs, each
// once.
func sameIds(a, b []string) bool {
	seen := make(map[string]bool, len(a))
	for _, id := range a {
		if seen[id] || !slices.Contains(b, id) {
			return false
		}
		seen[id] = true
	}
	return true
}

func (s *SqlAuthenticationPolicyStore) GetSessionPolicy(id string) (*model.SessionPolicy, error) {
	query := s.getQueryBuilder().Select(sessionPolicyColumns...).From("SessionPolicies").Where(sq.Eq{"Id": id})
	var policy model.SessionPolicy
	if err := s.GetMaster().GetBuilder(&policy, query); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("SessionPolicy", id)
		}
		return nil, errors.Wrapf(err, "failed to get the session policy id=%s", id)
	}
	return &policy, nil
}

func (s *SqlAuthenticationPolicyStore) GetBuiltInSessionPolicy(builtIn string) (*model.SessionPolicy, error) {
	query := s.getQueryBuilder().
		Select(sessionPolicyColumns...).
		From("SessionPolicies").
		Where(sq.Eq{"BuiltIn": builtIn})
	var policy model.SessionPolicy
	if err := s.GetMaster().GetBuilder(&policy, query); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("SessionPolicy", "BuiltIn="+builtIn)
		}
		return nil, errors.Wrapf(err, "failed to get the %s session policy", builtIn)
	}
	return &policy, nil
}

func (s *SqlAuthenticationPolicyStore) GetAllSessionPolicies() ([]*model.SessionPolicy, error) {
	query := s.getQueryBuilder().
		Select(sessionPolicyColumns...).
		From("SessionPolicies").
		OrderBy(
			"CASE BuiltIn WHEN '"+model.SessionPolicyBuiltInDefault+"' THEN 0 WHEN '"+model.SessionPolicyBuiltInSSO+"' THEN 1 ELSE 2 END",
			"CreateAt", "Id")
	policies := []*model.SessionPolicy{}
	if err := s.GetMaster().SelectBuilder(&policies, query); err != nil {
		return nil, errors.Wrap(err, "failed to get the session policies")
	}
	return policies, nil
}

func (s *SqlAuthenticationPolicyStore) SaveSessionPolicy(policy *model.SessionPolicy) (*model.SessionPolicy, error) {
	insert := s.getQueryBuilder().
		Insert("SessionPolicies").
		Columns(sessionPolicyColumns...).
		Values(policy.Id, policy.Name, "", policy.MaxLengthWebHours, policy.MaxLengthDesktopHours, policy.MaxLengthMobileHours,
			policy.IdleTimeoutMinutes, policy.ExtendWithActivity, policy.TerminateOnPasswordChange, policy.MaxAgeHours,
			policy.MaxConcurrentSessions, policy.WhenLimitReached, policy.AccessTokens, policy.CreateAt, policy.UpdateAt)
	if _, err := s.GetMaster().ExecBuilder(insert); err != nil {
		return nil, errors.Wrapf(err, "failed to save the session policy id=%s", policy.Id)
	}
	return s.GetSessionPolicy(policy.Id)
}

func (s *SqlAuthenticationPolicyStore) UpdateSessionPolicy(policy *model.SessionPolicy) (*model.SessionPolicy, error) {
	update := s.getQueryBuilder().Update("SessionPolicies").
		Set("Name", policy.Name).
		Set("MaxLengthWebHours", policy.MaxLengthWebHours).
		Set("MaxLengthDesktopHours", policy.MaxLengthDesktopHours).
		Set("MaxLengthMobileHours", policy.MaxLengthMobileHours).
		Set("IdleTimeoutMinutes", policy.IdleTimeoutMinutes).
		Set("ExtendWithActivity", policy.ExtendWithActivity).
		Set("TerminateOnPasswordChange", policy.TerminateOnPasswordChange).
		Set("MaxAgeHours", policy.MaxAgeHours).
		Set("MaxConcurrentSessions", policy.MaxConcurrentSessions).
		Set("WhenLimitReached", policy.WhenLimitReached).
		Set("AccessTokens", policy.AccessTokens).
		Set("UpdateAt", policy.UpdateAt).
		Where(sq.Eq{"Id": policy.Id, "BuiltIn": policy.BuiltIn})
	result, err := s.GetMaster().ExecBuilder(update)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to update the session policy id=%s", policy.Id)
	}
	if rows, rowsErr := result.RowsAffected(); rowsErr != nil {
		return nil, errors.Wrapf(rowsErr, "failed to update the session policy id=%s", policy.Id)
	} else if rows != 1 {
		return nil, store.NewErrNotFound("SessionPolicy", policy.Id)
	}
	return s.GetSessionPolicy(policy.Id)
}

func (s *SqlAuthenticationPolicyStore) DeleteSessionPolicy(id string) (err error) {
	tx, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "failed to start transaction")
	}
	defer finalizeTransactionX(tx, &err)

	var builtIn string
	lock := s.getQueryBuilder().Select("BuiltIn").From("SessionPolicies").Where(sq.Eq{"Id": id}).Suffix("FOR UPDATE")
	if err = tx.GetBuilder(&builtIn, lock); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.NewErrNotFound("SessionPolicy", id)
		}
		return errors.Wrapf(err, "failed to get the session policy id=%s", id)
	}
	if builtIn != "" {
		return store.NewErrInvalidInput("SessionPolicy", "BuiltIn", builtIn)
	}
	var attached int64
	count := s.getQueryBuilder().Select("COUNT(*)").From("AuthenticationPolicies").Where(sq.Eq{"SessionPolicyId": id})
	if err = tx.GetBuilder(&attached, count); err != nil {
		return errors.Wrapf(err, "failed to count the policies attaching the session policy id=%s", id)
	}
	if attached > 0 {
		return store.NewErrConflict("SessionPolicy", errors.Errorf("attached to %d authentication policies", attached), "id="+id)
	}
	if _, err = tx.ExecBuilder(s.getQueryBuilder().Delete("SessionPolicies").Where(sq.Eq{"Id": id})); err != nil {
		return errors.Wrapf(err, "failed to delete the session policy id=%s", id)
	}
	if err = tx.Commit(); err != nil {
		return errors.Wrap(err, "failed to commit the session policy delete")
	}
	return nil
}

func (s *SqlAuthenticationPolicyStore) GetSettingsCopyRecord(id string) (*model.SettingsCopyRecord, error) {
	query := s.getQueryBuilder().
		Select("Id", "CopiedKeys::text AS CopiedKeys", "Fingerprints::text AS Fingerprints", "CreateAt").
		From("SettingsCopyRecords").
		Where(sq.Eq{"Id": id})
	var row struct {
		Id           string
		CopiedKeys   string
		Fingerprints string
		CreateAt     int64
	}
	if err := s.GetMaster().GetBuilder(&row, query); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("SettingsCopyRecord", id)
		}
		return nil, errors.Wrapf(err, "failed to get settings copy record id=%s", id)
	}
	record := &model.SettingsCopyRecord{Id: row.Id, CreateAt: row.CreateAt}
	if err := json.Unmarshal([]byte(row.CopiedKeys), &record.CopiedKeys); err != nil {
		return nil, errors.Wrapf(err, "failed to read settings copy record id=%s", id)
	}
	if err := json.Unmarshal([]byte(row.Fingerprints), &record.Fingerprints); err != nil {
		return nil, errors.Wrapf(err, "failed to read settings copy record id=%s", id)
	}
	return record, nil
}

func (s *SqlAuthenticationPolicyStore) ApplySettingsCopy(settingsCopy *model.SettingsCopy) (applied bool, err error) {
	record := settingsCopy.Record
	copiedKeys, err := jsonText(record.CopiedKeys)
	if err != nil {
		return false, errors.Wrap(err, "failed to encode the copied keys")
	}
	fingerprints, err := jsonText(record.Fingerprints)
	if err != nil {
		return false, errors.Wrap(err, "failed to encode the copy fingerprints")
	}
	settings, err := jsonText(settingsCopy.DefaultSettings)
	if err != nil {
		return false, errors.Wrap(err, "failed to encode the Default policy settings")
	}

	tx, err := s.GetMaster().Begin()
	if err != nil {
		return false, errors.Wrap(err, "failed to start transaction")
	}
	defer finalizeTransactionX(tx, &err)

	// A node that loses the race waits here for the winner's commit, then
	// inserts nothing.
	result, err := tx.ExecBuilder(s.getQueryBuilder().
		Insert("SettingsCopyRecords").
		Columns("Id", "CopiedKeys", "Fingerprints", "CreateAt").
		Values(record.Id, copiedKeys, fingerprints, record.CreateAt).
		Suffix("ON CONFLICT (Id) DO NOTHING"))
	if err != nil {
		return false, errors.Wrap(err, "failed to save the settings copy record")
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, errors.Wrap(err, "failed to save the settings copy record")
	}
	if rows == 0 {
		return false, nil
	}

	now := model.GetMillis()
	updates := []sq.UpdateBuilder{
		s.getQueryBuilder().Update("AuthenticationPolicies").
			Set("Settings", settings).
			Set("UpdateAt", now).
			Where(sq.Eq{"BuiltIn": model.AuthenticationPolicyBuiltInDefault}),
		s.sessionPolicyCopy(model.SessionPolicyBuiltInDefault, &settingsCopy.DefaultSession, now),
		s.sessionPolicyCopy(model.SessionPolicyBuiltInSSO, &settingsCopy.SSOSession, now),
	}
	for _, update := range updates {
		result, err = tx.ExecBuilder(update)
		if err != nil {
			return false, errors.Wrap(err, "failed to copy settings into a built-in policy")
		}
		if rows, err = result.RowsAffected(); err != nil {
			return false, errors.Wrap(err, "failed to copy settings into a built-in policy")
		}
		if rows != 1 {
			return false, errors.New("a built-in policy to copy settings into is missing")
		}
	}

	if err = tx.Commit(); err != nil {
		return false, errors.Wrap(err, "failed to commit the settings copy")
	}
	return true, nil
}

func (s *SqlAuthenticationPolicyStore) sessionPolicyCopy(builtIn string, p *model.SessionPolicy, now int64) sq.UpdateBuilder {
	return s.getQueryBuilder().Update("SessionPolicies").
		Set("MaxLengthWebHours", p.MaxLengthWebHours).
		Set("MaxLengthDesktopHours", p.MaxLengthDesktopHours).
		Set("MaxLengthMobileHours", p.MaxLengthMobileHours).
		Set("IdleTimeoutMinutes", p.IdleTimeoutMinutes).
		Set("ExtendWithActivity", p.ExtendWithActivity).
		Set("TerminateOnPasswordChange", p.TerminateOnPasswordChange).
		Set("UpdateAt", now).
		Where(sq.Eq{"BuiltIn": builtIn})
}

// SaveCopiedSettings writes the change in one transaction.
// A new web length moves the desktop length with it while the two are equal,
// as config has a single web length for both.
func (s *SqlAuthenticationPolicyStore) SaveCopiedSettings(id string, change *model.CopiedSettingsChange) (err error) {
	now := model.GetMillis()
	var updates []sq.UpdateBuilder

	settings, err := json.Marshal(change.DefaultSettings)
	if err != nil {
		return errors.Wrap(err, "failed to encode the Default policy settings")
	}
	if string(settings) != "{}" {
		updates = append(updates, s.getQueryBuilder().Update("AuthenticationPolicies").
			Set("Settings", sq.Expr("Settings || ?::jsonb", string(settings))).
			Set("UpdateAt", now).
			Where(sq.Eq{"BuiltIn": model.AuthenticationPolicyBuiltInDefault}))
	}
	if update, ok := s.sessionPolicyChange(model.SessionPolicyBuiltInDefault, &change.DefaultSession, now); ok {
		updates = append(updates, update)
	}
	if update, ok := s.sessionPolicyChange(model.SessionPolicyBuiltInSSO, &change.SSOSession, now); ok {
		updates = append(updates, update)
	}

	var fingerprints []byte
	if len(change.Fingerprints) > 0 {
		if fingerprints, err = json.Marshal(change.Fingerprints); err != nil {
			return errors.Wrap(err, "failed to encode the copy fingerprints")
		}
	}
	if len(updates) == 0 && fingerprints == nil {
		return nil
	}

	tx, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "failed to start transaction")
	}
	defer finalizeTransactionX(tx, &err)

	for _, update := range updates {
		if err = execOneRow(tx, update); err != nil {
			return errors.Wrap(err, "failed to save copied settings into a built-in policy")
		}
	}
	if fingerprints != nil {
		err = execOneRow(tx, s.getQueryBuilder().Update("SettingsCopyRecords").
			Set("Fingerprints", sq.Expr("Fingerprints || ?::jsonb", string(fingerprints))).
			Where(sq.Eq{"Id": id}))
		if err != nil {
			return errors.Wrap(err, "failed to save the copy fingerprints")
		}
	}

	if err = tx.Commit(); err != nil {
		return errors.Wrap(err, "failed to commit the copied settings")
	}
	return nil
}

func (s *SqlAuthenticationPolicyStore) sessionPolicyChange(builtIn string, p *model.SessionPolicy, now int64) (sq.UpdateBuilder, bool) {
	update := s.getQueryBuilder().Update("SessionPolicies")
	changed := false
	set := func(column string, value any) {
		update = update.Set(column, value)
		changed = true
	}
	if p.MaxLengthWebHours != nil {
		// Postgres evaluates every SET expression against the old row.
		set("MaxLengthDesktopHours", sq.Expr("CASE WHEN MaxLengthDesktopHours IS NOT DISTINCT FROM MaxLengthWebHours THEN ? ELSE MaxLengthDesktopHours END", *p.MaxLengthWebHours))
		set("MaxLengthWebHours", *p.MaxLengthWebHours)
	}
	if p.MaxLengthMobileHours != nil {
		set("MaxLengthMobileHours", *p.MaxLengthMobileHours)
	}
	if p.IdleTimeoutMinutes != nil {
		set("IdleTimeoutMinutes", *p.IdleTimeoutMinutes)
	}
	if p.ExtendWithActivity != nil {
		set("ExtendWithActivity", *p.ExtendWithActivity)
	}
	if p.TerminateOnPasswordChange != nil {
		set("TerminateOnPasswordChange", *p.TerminateOnPasswordChange)
	}
	return update.Set("UpdateAt", now).Where(sq.Eq{"BuiltIn": builtIn}), changed
}

func execOneRow(tx *sqlxTxWrapper, update sq.UpdateBuilder) error {
	result, err := tx.ExecBuilder(update)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return errors.New("the row to update is missing")
	}
	return nil
}
