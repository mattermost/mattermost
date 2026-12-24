// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"maps"
	"net/http"
	"slices"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/config"
)

// setupMultiAuthPolicySettings runs at start. With the MultiAuthPolicy flag on
// it seeds the built-in policies, copies the MFA and Session Lengths settings
// into them the first time, and lays them over config. With the flag off it
// does nothing, so the server runs on config as after a binary rollback.
func (s *Server) setupMultiAuthPolicySettings() error {
	if !s.platform.MultiAuthPolicyEnabled() {
		return nil
	}
	policies := s.Store().AuthenticationPolicy()
	if err := policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()); err != nil {
		return errors.Wrap(err, "failed to seed the built-in authentication and session policies")
	}
	if err := s.copyRelease1ASettings(); err != nil {
		return err
	}
	s.platform.SetConfigOverlayWriter(&copiedSettingsWriter{srv: s})
	if err := s.loadAuthSettingsOverlay(); err != nil {
		return err
	}
	s.reportCopiedSettingsDrift()
	if err := s.loadAuthenticationPolicies(); err != nil {
		return err
	}
	s.authPolicies.startRefresh(s.refreshAuthSettings)
	return nil
}

// copyRelease1ASettings copies the Release 1A settings from the stored config,
// once across the cluster. Config is not written.
func (s *Server) copyRelease1ASettings() error {
	policies := s.Store().AuthenticationPolicy()
	_, err := policies.GetSettingsCopyRecord(model.SettingsCopyRelease1A)
	if err == nil {
		return nil
	}
	var nfErr *store.ErrNotFound
	if !errors.As(err, &nfErr) {
		return errors.Wrap(err, "failed to read the settings copy record")
	}

	applied, err := policies.ApplySettingsCopy(model.NewRelease1ASettingsCopy(s.platform.StoredConfig()))
	if err != nil {
		return errors.Wrap(err, "failed to copy the MFA and Session Lengths settings")
	}
	if applied {
		s.Log().Info("Copied the MFA and Session Lengths settings into the built-in policies; config keeps its values",
			mlog.Array("keys", model.Release1ACopiedSettings))
	}
	return nil
}

// loadAuthSettingsOverlay reads the built-in policies and lays the copied
// settings they hold over config.
func (s *Server) loadAuthSettingsOverlay() error {
	policies := s.Store().AuthenticationPolicy()
	defaultPolicy, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
	if err != nil {
		return errors.Wrap(err, "failed to read the Default authentication policy")
	}
	defaultSession, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
	if err != nil {
		return errors.Wrap(err, "failed to read the Default session policy")
	}
	ssoSession, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInSSO)
	if err != nil {
		return errors.Wrap(err, "failed to read the Single sign-on session policy")
	}
	overlay := config.Overlay(model.Release1ASettingsOverlay(defaultPolicy, defaultSession, ssoSession))
	return errors.Wrap(s.platform.SetConfigOverlay(overlay), "failed to lay the built-in policies over config")
}

// ReloadAuthSettings lays the built-in policies over config again on this node
// and tells the other nodes to do the same, after a change to them. The other
// nodes are told even when this one fails to read them.
func (a *App) ReloadAuthSettings() error {
	if !a.MultiAuthPolicyEnabled() {
		return nil
	}
	err := a.Srv().loadAuthSettingsOverlay()
	a.Srv().refreshAuthenticationPolicies()
	a.Srv().broadcastAuthSettingsChanged()
	return err
}

// refreshAuthSettings is run by the timer and after a change on another node.
// What cannot be read stays as it was last read.
func (s *Server) refreshAuthSettings() {
	if err := s.loadAuthSettingsOverlay(); err != nil {
		s.Log().Error("Failed to refresh the authentication settings; keeping the last values read", mlog.Err(err))
	}
	s.refreshAuthenticationPolicies()
}

// broadcastAuthSettingsChanged tells the other nodes to read the built-in
// policies and the ordered policies again.
func (s *Server) broadcastAuthSettingsChanged() {
	if cluster := s.platform.Cluster(); cluster != nil {
		cluster.SendClusterMessage(&model.ClusterMessage{
			Event:            model.ClusterEventAuthSettingsChanged,
			SendType:         model.ClusterSendReliable,
			WaitForAllToSend: true,
		})
	}
}

func (s *Server) clusterAuthSettingsChangedHandler(_ *model.ClusterMessage) {
	if !s.platform.MultiAuthPolicyEnabled() {
		return
	}
	s.refreshAuthSettings()
}

// copiedSettingsWriter saves a change to a copied setting, made by saving
// config through the API, mmctl or a plugin, into the built-in policies.
// Config keeps its value.
type copiedSettingsWriter struct {
	srv *Server
}

func (w *copiedSettingsWriter) WriteOverlay(changes config.Overlay) error {
	change, err := model.NewRelease1ASettingsChange(changes)
	if err != nil {
		return err
	}
	return w.srv.Store().AuthenticationPolicy().SaveCopiedSettings(model.SettingsCopyRelease1A, change)
}

func (w *copiedSettingsWriter) OverlayWritten(changes config.Overlay) {
	keys := slices.Sorted(maps.Keys(changes))
	w.srv.Log().Info("Saved settings copied into the built-in policies; config keeps its values", mlog.Array("keys", keys))
	w.srv.refreshAuthenticationPolicies()
	w.srv.broadcastAuthSettingsChanged()
}

const copiedSettingsDriftWarning = "Config holds values for settings copied into the database that differ from the database; they have no effect. Import them with mmctl or write the database values back to config."

// reportCopiedSettingsDrift warns about copied settings whose value in the
// stored config differs from the one copied or last synced. Such a value has
// no effect.
func (s *Server) reportCopiedSettingsDrift() {
	if !s.platform.MultiAuthPolicyEnabled() {
		return
	}
	record, err := s.Store().AuthenticationPolicy().GetSettingsCopyRecord(model.SettingsCopyRelease1A)
	if err != nil {
		s.Log().Error("Failed to read the settings copy record to compare it with config", mlog.Err(err))
		return
	}
	if drifted := record.DriftedSettings(s.platform.StoredConfig()); len(drifted) > 0 {
		s.Log().Warn(copiedSettingsDriftWarning, mlog.Array("keys", drifted))
	}
}

func (a *App) copiedSettingsRecord(where string) (*model.SettingsCopyRecord, error) {
	if !a.MultiAuthPolicyEnabled() {
		return nil, model.NewAppError(where, "app.copied_settings.disabled.app_error", nil, "", http.StatusNotFound)
	}
	record, err := a.Srv().Store().AuthenticationPolicy().GetSettingsCopyRecord(model.SettingsCopyRelease1A)
	if err != nil {
		var nfErr *store.ErrNotFound
		if errors.As(err, &nfErr) {
			return nil, model.NewAppError(where, "app.copied_settings.not_copied.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError(where, "app.copied_settings.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return record, nil
}

// GetCopiedSettingsStatus says which settings were copied into the database
// and which of them config holds a different value for.
func (a *App) GetCopiedSettingsStatus() (*model.CopiedSettingsStatus, error) {
	record, err := a.copiedSettingsRecord("GetCopiedSettingsStatus")
	if err != nil {
		return nil, err
	}
	return &model.CopiedSettingsStatus{
		CopiedKeys:  record.CopiedKeys,
		DriftedKeys: record.DriftedSettings(a.Srv().platform.StoredConfig()),
		CopiedAt:    record.CreateAt,
	}, nil
}

// ImportCopiedSettings takes the named copied settings from the stored config
// into the database, where they take effect on every node. Environment
// variables keep overriding them.
func (a *App) ImportCopiedSettings(keys []string) (*model.CopiedSettingsStatus, error) {
	const where = "ImportCopiedSettings"
	record, err := a.copiedSettingsRecord(where)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, model.NewAppError(where, "app.copied_settings.no_keys.app_error", nil, "", http.StatusBadRequest)
	}
	stored := model.Release1ASettingsValues(a.Srv().platform.StoredConfig())
	values := make(map[string]any, len(keys))
	fingerprints := make(map[string]string, len(keys))
	for _, key := range keys {
		if !slices.Contains(record.CopiedKeys, key) {
			return nil, model.NewAppError(where, "app.copied_settings.unknown_key.app_error", map[string]any{"Key": key}, "", http.StatusBadRequest)
		}
		values[key] = stored[key]
		fingerprints[key] = model.SettingsFingerprint(stored[key])
	}
	change, err := model.NewRelease1ASettingsChange(values)
	if err != nil {
		return nil, model.NewAppError(where, "app.copied_settings.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	change.Fingerprints = fingerprints
	if err = a.Srv().Store().AuthenticationPolicy().SaveCopiedSettings(record.Id, change); err != nil {
		return nil, model.NewAppError(where, "app.copied_settings.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if err = a.ReloadAuthSettings(); err != nil {
		return nil, model.NewAppError(where, "app.copied_settings.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return a.GetCopiedSettingsStatus()
}

// WriteBackCopiedSettings writes the database values of the copied settings
// into this node's stored config, so that a binary rollback or turning the
// MultiAuthPolicy flag off runs on them. Values from environment variables
// are not written. It is the only write of these keys to config, and only an
// admin starts it.
func (a *App) WriteBackCopiedSettings() (*model.CopiedSettingsStatus, error) {
	const where = "WriteBackCopiedSettings"
	record, err := a.copiedSettingsRecord(where)
	if err != nil {
		return nil, err
	}
	if err = a.Srv().loadAuthSettingsOverlay(); err != nil {
		return nil, model.NewAppError(where, "app.copied_settings.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if err = a.Srv().platform.WriteConfigOverlayToStore(record.CopiedKeys); err != nil {
		if errors.Is(err, config.ErrReadOnlyConfiguration) || errors.Is(err, config.ErrReadOnlyStore) {
			return nil, model.NewAppError(where, "app.copied_settings.read_only.app_error", nil, "", http.StatusForbidden).Wrap(err)
		}
		return nil, model.NewAppError(where, "app.copied_settings.write_back.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	stored := model.Release1ASettingsValues(a.Srv().platform.StoredConfig())
	change := &model.CopiedSettingsChange{Fingerprints: make(map[string]string, len(record.CopiedKeys))}
	for _, key := range record.CopiedKeys {
		change.Fingerprints[key] = model.SettingsFingerprint(stored[key])
	}
	if err = a.Srv().Store().AuthenticationPolicy().SaveCopiedSettings(record.Id, change); err != nil {
		return nil, model.NewAppError(where, "app.copied_settings.write_back.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.Log().Info("Wrote the settings copied into the database back to config", mlog.Array("keys", record.CopiedKeys))
	return a.GetCopiedSettingsStatus()
}
