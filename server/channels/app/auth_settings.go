// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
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
	return s.loadAuthSettingsOverlay()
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
// and tells the other nodes to do the same, after a change to them.
func (a *App) ReloadAuthSettings() error {
	if !a.MultiAuthPolicyEnabled() {
		return nil
	}
	if err := a.Srv().loadAuthSettingsOverlay(); err != nil {
		return err
	}
	if a.Cluster() != nil {
		a.Cluster().SendClusterMessage(&model.ClusterMessage{
			Event:            model.ClusterEventAuthSettingsChanged,
			SendType:         model.ClusterSendReliable,
			WaitForAllToSend: true,
		})
	}
	return nil
}

// clusterAuthSettingsChangedHandler keeps the overlay this node has if the
// policies cannot be read, so the node enforces the last values it read.
func (s *Server) clusterAuthSettingsChangedHandler(_ *model.ClusterMessage) {
	if !s.platform.MultiAuthPolicyEnabled() {
		return
	}
	if err := s.loadAuthSettingsOverlay(); err != nil {
		s.Log().Error("Failed to reload the authentication settings after a change on another node; keeping the last values read", mlog.Err(err))
	}
}
