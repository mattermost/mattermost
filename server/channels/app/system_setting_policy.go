// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"

	"golang.org/x/sync/singleflight"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const systemSettingPolicySearchPageSize = 200

type cachedSystemSettingPolicy struct {
	ID    string
	Roles []string
	// FieldIDs holds every id_<id> token in the expressions, so it can also hold
	// the property group ID.
	FieldIDs            map[string]struct{}
	AnyField            bool
	SessionAttributes   map[string]struct{}
	AnySessionAttribute bool
}

var (
	expressionIDTokenPattern          = regexp.MustCompile(`id_([a-z0-9]{26})`)
	expressionAttributesByNamePattern = regexp.MustCompile(`\buser\s*\.\s*attributes\b`)
	expressionSessionRootPattern      = regexp.MustCompile(`\buser\s*\.\s*session\b`)
	expressionSessionAttributePattern = regexp.MustCompile(`\buser\s*\.\s*session\s*\.\s*([A-Za-z_][A-Za-z0-9_]*)`)
)

// A user.attributes reference counts as reading every field, and a
// user.session reference other than user.session.<name> as reading every
// session attribute.
func (p *cachedSystemSettingPolicy) addExpressionReferences(expr string) {
	for _, match := range expressionIDTokenPattern.FindAllStringSubmatch(expr, -1) {
		p.FieldIDs[match[1]] = struct{}{}
	}
	if expressionAttributesByNamePattern.MatchString(expr) {
		p.AnyField = true
	}

	named := expressionSessionAttributePattern.FindAllStringSubmatch(expr, -1)
	for _, match := range named {
		p.SessionAttributes[match[1]] = struct{}{}
	}
	if len(expressionSessionRootPattern.FindAllStringIndex(expr, -1)) > len(named) {
		p.AnySessionAttribute = true
	}
}

func (p *cachedSystemSettingPolicy) referencesField(fieldIDs []string) bool {
	if p.AnyField && len(fieldIDs) > 0 {
		return true
	}
	for _, id := range fieldIDs {
		if _, ok := p.FieldIDs[id]; ok {
			return true
		}
	}
	return false
}

func (p *cachedSystemSettingPolicy) referencesSessionAttribute(names []string) bool {
	if p.AnySessionAttribute && len(names) > 0 {
		return true
	}
	for _, name := range names {
		if _, ok := p.SessionAttributes[name]; ok {
			return true
		}
	}
	return false
}

func newCachedSystemSettingPolicy(p *model.AccessControlPolicy) (cachedSystemSettingPolicy, bool) {
	item := cachedSystemSettingPolicy{
		ID:                p.ID,
		Roles:             slices.Clone(p.Roles),
		FieldIDs:          map[string]struct{}{},
		SessionAttributes: map[string]struct{}{},
	}

	seenKeys := make(map[string]struct{})
	for _, r := range p.Rules {
		if r.Expression == "" {
			continue
		}
		vals := r.Values()
		contributes := false
		for _, action := range r.Actions {
			if _, seen := seenKeys[action]; seen {
				continue
			}
			def, ok := model.LookupSystemSettingDefinition(action)
			if !ok {
				continue
			}
			rawVal, hasVal := vals[action]
			if !hasVal {
				continue
			}
			if _, err := def.FormatClientValue(rawVal); err != nil {
				continue
			}
			seenKeys[action] = struct{}{}
			contributes = true
		}
		if contributes {
			item.addExpressionReferences(r.Expression)
		}
	}

	return item, len(seenKeys) > 0
}

type systemSettingPolicyCacheEntries struct {
	generation uint64
	policies   []cachedSystemSettingPolicy
}

type systemSettingPolicyCache struct {
	mu         sync.Mutex
	entries    atomic.Pointer[systemSettingPolicyCacheEntries]
	group      singleflight.Group
	generation atomic.Uint64
}

func newSystemSettingPolicyCache() *systemSettingPolicyCache {
	return &systemSettingPolicyCache{}
}

func (c *systemSettingPolicyCache) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation.Add(1)
	c.entries.Store(nil)
}

func (c *systemSettingPolicyCache) current() (*systemSettingPolicyCacheEntries, bool) {
	cached := c.entries.Load()
	if cached == nil || cached.generation != c.generation.Load() {
		return nil, false
	}
	return cached, true
}

func (c *systemSettingPolicyCache) Get(rctx request.CTX, policyStore store.AccessControlPolicyStore) ([]cachedSystemSettingPolicy, error) {
	if entries, ok := c.current(); ok {
		return entries.policies, nil
	}

	// Reload from the primary so a cache miss right after a save/delete cannot
	// cache stale replica rows.
	bgCtx := store.RequestContextWithMaster(rctx.WithContext(context.WithoutCancel(rctx.Context())))
	gen := c.generation.Load()
	flightKey := fmt.Sprintf("system_setting_policies\x00%d", gen)

	val, err, _ := c.group.Do(flightKey, func() (any, error) {
		if entries, ok := c.current(); ok {
			return entries, nil
		}

		items := []cachedSystemSettingPolicy{}
		search := model.AccessControlPolicySearch{
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Limit: systemSettingPolicySearchPageSize,
		}
		for {
			policies, _, loadErr := policyStore.SearchPolicies(bgCtx, search)
			if loadErr != nil {
				return nil, loadErr
			}

			for _, p := range policies {
				if item, ok := newCachedSystemSettingPolicy(p); ok {
					items = append(items, item)
				}
			}

			if len(policies) < systemSettingPolicySearchPageSize {
				break
			}
			search.Cursor = model.AccessControlPolicyCursor{ID: policies[len(policies)-1].ID}
		}

		entries := &systemSettingPolicyCacheEntries{generation: gen, policies: items}
		c.mu.Lock()
		if c.generation.Load() == gen {
			c.entries.Store(entries)
		}
		c.mu.Unlock()
		return entries, nil
	})
	if err != nil {
		return nil, err
	}
	return val.(*systemSettingPolicyCacheEntries).policies, nil
}

func (ch *Channels) handleClusterInvalidateSystemSettingPolicies(_ *model.ClusterMessage) {
	if ch.systemSettingPoliciesCache != nil {
		ch.systemSettingPoliciesCache.Invalidate()
	}
}

func (ch *Channels) invalidateSystemSettingPolicyCache() {
	if ch.systemSettingPoliciesCache != nil {
		ch.systemSettingPoliciesCache.Invalidate()
	}
	if ch.srv != nil && ch.srv.Platform().Cluster() != nil {
		ch.srv.Platform().Cluster().SendClusterMessage(&model.ClusterMessage{
			Event:            model.ClusterEventInvalidateCacheForSystemSettingPolicies,
			SendType:         model.ClusterSendReliable,
			WaitForAllToSend: true,
		})
	}
}

func (a *App) invalidateSystemSettingPolicyCache() {
	a.Srv().Channels().invalidateSystemSettingPolicyCache()
}

func systemSettingPoliciesEnabled(cfg *model.Config) bool {
	return cfg.FeatureFlags != nil &&
		cfg.FeatureFlags.SystemSettingPolicies &&
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl != nil &&
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl
}

func (a *App) systemSettingPoliciesEvaluated() bool {
	return systemSettingPoliciesEnabled(a.Config()) &&
		model.MinimumEnterpriseAdvancedLicense(a.License()) &&
		a.Srv().Channels().AccessControl != nil
}

func systemSettingRoleChain(role string, isBot bool) []string {
	if isBot || role == "" {
		return nil
	}
	switch role {
	case model.SystemAdminRoleId:
		return []string{model.SystemAdminRoleId, model.SystemUserRoleId}
	case model.SystemUserRoleId, model.SystemGuestRoleId:
		return []string{role}
	default:
		return nil
	}
}

// EvaluateClientConfigOverrides returns the ClientConfig overrides for the session attached to rctx.
func (a *App) EvaluateClientConfigOverrides(rctx request.CTX) (map[string]string, error) {
	overrides, _, err := a.evaluateClientConfigOverrides(rctx)
	return overrides, err
}

// The bool reports whether any policy targets the session's role chain.
func (a *App) evaluateClientConfigOverrides(rctx request.CTX) (map[string]string, bool, error) {
	if !a.systemSettingPoliciesEvaluated() {
		return map[string]string{}, false, nil
	}
	acs := a.Srv().Channels().AccessControl

	session := rctx.Session()
	if session == nil || session.UserId == "" {
		return map[string]string{}, false, nil
	}

	systemRole := ResolveSystemRole(session.Roles)
	hasPolicies, appErr := acs.RoleHasSystemSettingPolicies(rctx, systemRole, session.IsBotUser())
	if appErr != nil {
		return nil, false, appErr
	}
	if !hasPolicies {
		return map[string]string{}, false, nil
	}

	subject, appErr := a.BuildAccessControlSubjectForSession(rctx, "")
	if appErr != nil {
		return nil, true, appErr
	}

	overrides, appErr := acs.EvaluateSystemSettingPolicies(rctx, *subject)
	if appErr != nil {
		return nil, true, appErr
	}

	return overrides, true, nil
}

func (a *App) publishSystemSettingPolicyUpdate(targetRoles []string) {
	messageWs := model.NewWebSocketEvent(model.WebsocketEventConfigChanged, "", "", "", nil, "")
	messageWs.Add("config", a.Srv().Platform().ClientConfigWithComputed())
	useSystemSettingPolicyHook(messageWs, targetRoles)
	a.Publish(messageWs)
}
