// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

const (
	registryApprover      = "registry"
	registryApprovalRetry = 10 * time.Second
)

// registeredEntry is the registry entry that a plugin's grant was last built from.
type registeredEntry struct {
	entry   *registry.PluginEntry
	retryAt time.Time // set if its approval could not be read or stored
}

// buildPluginV2Grant returns what Core enforces for a plugin. It depends only on the installed
// manifest and the current registry entry, either of which may be nil, so that a permission
// removed from both is gone.
func buildPluginV2Grant(manifest *model.Manifest, entry *registry.PluginEntry) contract.PluginGrant {
	var (
		mp      contract.ManifestPermissions
		qps     int
		secrets []string
	)
	if entry != nil {
		mp = manifestPermissionsFromRegistryEntry(entry)
		qps = entry.QPSLimit
		secrets = append(secrets, entry.DeclaredSecretKeys...)
	}
	if manifest != nil {
		// A v1 plugin in the runner has the whole v1 API, whatever its manifest says.
		if entry == nil || (manifest.IsV2() && entry.Runtime != registry.RuntimeRunner) {
			fromEntry := mp
			mp = ManifestPermissionsFromModel(manifest)
			// The registry decides whether the pod gets the database.
			if fromEntry.DatabaseAccess == contract.DatabaseAccessAllTables || mp.DatabaseAccess == "" {
				mp.DatabaseAccess = fromEntry.DatabaseAccess
				mp.IsolationLevel = databaseIsolation(mp.DatabaseAccess, mp.IsolationLevel == contract.IsolationShared)
			}
		}
		if qps <= 0 && manifest.Permissions != nil {
			qps = manifest.Permissions.QPSLimit
		}
		secrets = append(secrets, manifest.DeclaredSecretKeys()...)
	}

	scopes := make(map[string]struct{}, len(mp.Scopes))
	for _, sc := range mp.Scopes {
		scopes[sc] = struct{}{}
	}
	return contract.PluginGrant{
		PluginID:                 mp.PluginID,
		Scopes:                   scopes,
		QPSLimit:                 qps,
		DeclaredSecretKeys:       contract.NewDeclaredSecretKeys(secrets...),
		AllowedFilestorePrefixes: mp.AllowedFilestorePrefixes,
		Manifest:                 mp,
	}
}

func (s *Server) registerGrantFromRegistryEntryLocked(entry *registry.PluginEntry) {
	if s.pluginV2ScopedGateway == nil || entry == nil || entry.PluginID == "" {
		return
	}
	var manifest *model.Manifest
	if s.pluginV2GatewayBackend != nil {
		manifest = s.pluginV2GatewayBackend.manifest(entry.PluginID)
	}
	grant := buildPluginV2Grant(manifest, entry)
	s.pluginV2ScopedGateway.RegisterGrant(grant)

	registered := registeredEntry{entry: entry}
	if err := s.recordRegistryApproval(entry, grant.Manifest); err != nil {
		s.Log().Warn("Failed to record the approval of a plugin from the registry; will try again", mlog.String("plugin_id", entry.PluginID), mlog.Err(err))
		registered.retryAt = time.Now().Add(registryApprovalRetry)
	}
	if s.pluginV2GrantEntries == nil {
		s.pluginV2GrantEntries = make(map[string]registeredEntry)
	}
	s.pluginV2GrantEntries[entry.PluginID] = registered

	if s.pluginV2FilterStore == nil {
		return
	}
	for hookName, sf := range entry.StaticFilters {
		if sf.IsEmpty() {
			continue
		}
		s.pluginV2FilterStore.RegisterStatic(filters.HookFilterEntry{
			PluginID:   entry.PluginID,
			HookName:   hookName,
			Privileged: entry.Privileged,
			Static:     sf,
		})
	}
}

// refreshPluginV2Grant builds the grant again if the registry entry changed since the last call.
func (s *Server) refreshPluginV2Grant(reg registry.PluginRegistry, pluginID string) {
	entry, ok := reg.Get(pluginID)
	if !ok || entry == nil {
		return
	}
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	if s.pluginV2ScopedGateway == nil {
		return
	}
	last := s.pluginV2GrantEntries[entry.PluginID]
	_, hasGrant := s.pluginV2ScopedGateway.GetGrant(entry.PluginID)
	if hasGrant && last.entry == entry && (last.retryAt.IsZero() || time.Now().Before(last.retryAt)) {
		return
	}
	s.registerGrantFromRegistryEntryLocked(entry)
}

// SyncPluginV2GrantFromManifest updates what Core enforces for an installed plugin.
func (s *Server) SyncPluginV2GrantFromManifest(manifest *model.Manifest) {
	if manifest == nil || manifest.Id == "" {
		return
	}
	if err := s.ensurePluginV2Services(); err != nil {
		s.Log().Warn("Failed to ensure plugin v2 services while syncing manifest grant", mlog.String("plugin_id", manifest.Id), mlog.Err(err))
		return
	}

	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()

	if s.pluginV2GatewayBackend != nil {
		s.pluginV2GatewayBackend.SetManifest(manifest)
	}
	if s.pluginV2Registry != nil {
		if entry, ok := s.pluginV2Registry.Get(manifest.Id); ok {
			s.registerGrantFromRegistryEntryLocked(entry)
			return
		}
	}
	s.pluginV2ScopedGateway.RegisterGrant(buildPluginV2Grant(manifest, nil))
}

// recordRegistryApproval stores the approval that a registry entry carries. It is the only way
// to approve a plugin outside the approvals API. It approves exactly the permissions whose hash
// the entry names, and never overrides a decision of an admin.
func (s *Server) recordRegistryApproval(entry *registry.PluginEntry, mp contract.ManifestPermissions) error {
	if !entry.ConsentApproved || s.pluginV2Consent == nil {
		return nil
	}
	dec := s.pluginV2Consent.Evaluate(contract.SurfaceGitOpsCR, mp)
	if dec.Reason == contract.ReasonApprovalsUnavailable {
		return errors.New(dec.Reason)
	}
	if dec.Allowed || dec.Reason == contract.ReasonPrivilegedDisabled {
		return nil
	}

	sha := mp.PermissionsSHA256()
	refuse := func(reason string) error {
		s.Log().Warn("The registry does not approve this plugin; an admin must approve it",
			mlog.String("plugin_id", entry.PluginID),
			mlog.String("reason", reason),
			mlog.String("permissions_sha256", sha),
			mlog.String("registry_permissions_sha256", entry.PermissionsSHA256))
		return nil
	}
	if strings.ToLower(strings.TrimSpace(entry.PermissionsSHA256)) != sha {
		return refuse("permissions_sha256 in the registry is not the hash of the plugin's permissions")
	}
	if dec.RequiredTier == contract.TierPrivileged && !entry.PrivilegedApproved {
		return refuse("the plugin is Privileged and privileged_approved is not set")
	}
	recs, err := s.pluginV2Consent.ListApprovals(context.Background(), entry.PluginID)
	if err != nil {
		return err
	}
	if !registryMayApprove(recs, sha, time.Now()) {
		return refuse("an admin revoked the plugin, or its approval expired")
	}
	_, _, err = s.pluginV2Consent.UpdateApproval(context.Background(), entry.PluginID, sha, func(current *contract.ApprovalRecord) (contract.ApprovalRecord, error) {
		if current != nil && current.State != contract.ApprovalStatePending {
			return *current, nil // an admin decided meanwhile
		}
		return contract.ApprovalRecord{
			PluginID:               entry.PluginID,
			PermissionsSHA256:      sha,
			State:                  contract.ApprovalStateApproved,
			Tier:                   dec.RequiredTier,
			IsolationLevel:         mp.IsolationLevel,
			ApprovedBy:             registryApprover,
			PrivilegedAcknowledged: entry.PrivilegedApproved,
			ApprovalSource:         contract.ApprovalSourceRegistry,
			PluginName:             entry.PluginID,
			Permissions:            mp,
		}, nil
	})
	return err
}

// registryMayApprove reports whether the registry can approve sha. It can't if there already is a
// decision about sha. After an admin revoked any version of the plugin, an admin must approve it
// again first.
func registryMayApprove(recs []contract.ApprovalRecord, sha string, now time.Time) bool {
	var revoked, approvedByAdmin time.Time
	isRevoked := false
	for _, r := range recs {
		if r.PermissionsSHA256 == sha && r.State != contract.ApprovalStatePending {
			return false
		}
		switch {
		case r.Revoked || r.State == contract.ApprovalStateRevoked:
			isRevoked = true
			if r.ApprovedAt.After(revoked) {
				revoked = r.ApprovedAt
			}
		case r.IsValidAt(now) && r.ApprovedBy != registryApprover && r.ApprovedBy != contract.ApproverAutoStandard:
			if r.ApprovedAt.After(approvedByAdmin) {
				approvedByAdmin = r.ApprovedAt
			}
		}
	}
	return !isRevoked || approvedByAdmin.After(revoked)
}

// pluginV2ConsentStore tells the gateway whether the permissions it enforces are approved.
type pluginV2ConsentStore struct {
	scoped  *contract.ScopedGateway
	consent *contract.ConsentEvaluator
}

func (s *pluginV2ConsentStore) Check(pluginID string) error {
	grant, ok := s.scoped.GetGrant(pluginID)
	if !ok || s.consent == nil {
		return gateway.ErrConsentRequired
	}
	if !s.consent.EvaluateCall(grant.Manifest, grant.Manifest.PermissionsSHA256()).Allowed {
		return gateway.ErrConsentRequired
	}
	return nil
}

// relayPluginHTTP serves a request that a v1 plugin in the runner sends to another plugin.
func (a *App) relayPluginHTTP(ctx context.Context, callerPluginID, targetPluginID string, r *http.Request) (*http.Response, error) {
	r = r.WithContext(ctx)
	target := *r.URL
	// PluginHTTP takes the plugin ID from the path and decodes the rest.
	target.Path, target.RawPath = "/"+targetPluginID+"/"+strings.TrimPrefix(r.URL.EscapedPath(), "/"), ""
	r.URL = &target
	resp := NewPluginAPI(a, request.EmptyContext(a.Log()), &model.Manifest{Id: callerPluginID}).PluginHTTP(r)
	if resp == nil {
		return nil, fmt.Errorf("the request to plugin %q was canceled", targetPluginID)
	}
	return resp, nil
}
