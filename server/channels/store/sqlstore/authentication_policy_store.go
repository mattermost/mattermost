// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"database/sql"
	"encoding/json"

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
		var settings string
		if settings, err = jsonText(p.Settings); err != nil {
			return errors.Wrap(err, "failed to encode authentication policy settings")
		}
		query := s.getQueryBuilder().
			Insert("AuthenticationPolicies").
			Columns("Id", "Name", "Position", "Mode", "BuiltIn", "Who", "NamedAccountIds", "ExtraConditions", "MfaRequired",
				"MfaMethods", "IfNoMethod", "AllowedProviderIds", "SessionPolicyId", "Settings", "CreateAt", "UpdateAt").
			Values(p.Id, p.Name, p.Position, p.Mode, p.BuiltIn, p.Who, stringList(p.NamedAccountIds), stringList(p.ExtraConditions),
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

func (s *SqlAuthenticationPolicyStore) GetBuiltIn(builtIn string) (*model.AuthenticationPolicy, error) {
	query := s.getQueryBuilder().
		Select("Id", "Name", "Position", "Mode", "BuiltIn", "Who", "NamedAccountIds::text AS NamedAccountIds",
			"ExtraConditions::text AS ExtraConditions", "MfaRequired", "MfaMethods::text AS MfaMethods", "IfNoMethod",
			"AllowedProviderIds::text AS AllowedProviderIds", "SessionPolicyId", "Settings::text AS Settings", "CreateAt", "UpdateAt").
		From("AuthenticationPolicies").
		Where(sq.Eq{"BuiltIn": builtIn})
	var row authenticationPolicyRow
	if err := s.GetMaster().GetBuilder(&row, query); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("AuthenticationPolicy", "BuiltIn="+builtIn)
		}
		return nil, errors.Wrapf(err, "failed to get the %s authentication policy", builtIn)
	}
	return row.toModel()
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

// SaveCopiedSettings writes a change to copied settings into the built-in
// policies, and its fingerprints into the copy record, in one transaction.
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
