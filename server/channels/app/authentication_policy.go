// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/sessionpolicy"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const authPolicyRefreshInterval = 5 * time.Minute

// ErrAuthenticationPoliciesUnavailable is returned when this node has never
// read the policies. A sign-in that needs them is refused.
var ErrAuthenticationPoliciesUnavailable = errors.New("the authentication policies have not been read")

// authPolicyCache holds the last ordered policy list this node read. A failed
// read keeps it, so the node enforces the last saved policies rather than
// none.
type authPolicyCache struct {
	mut             sync.RWMutex
	policies        []*model.AuthenticationPolicy
	sessionPolicies []*model.SessionPolicy
	refreshTask     *model.ScheduledTask

	// effective is worked out from sessionPolicies and the config it was
	// worked out with; generation tells a list read since from the one it used.
	effective     map[string]*model.SessionPolicy
	effectiveFrom *model.Config
	generation    uint64
}

func (c *authPolicyCache) get() []*model.AuthenticationPolicy {
	c.mut.RLock()
	defer c.mut.RUnlock()
	return c.policies
}

func (c *authPolicyCache) set(policies []*model.AuthenticationPolicy) {
	c.mut.Lock()
	defer c.mut.Unlock()
	c.policies = policies
}

func (c *authPolicyCache) getSessionPolicies() []*model.SessionPolicy {
	c.mut.RLock()
	defer c.mut.RUnlock()
	return c.sessionPolicies
}

func (c *authPolicyCache) setSessionPolicies(policies []*model.SessionPolicy) {
	c.mut.Lock()
	defer c.mut.Unlock()
	c.sessionPolicies = policies
	c.effective = nil
	c.generation++
}

// effectiveSessionPolicies gives, by ID, the limits that apply under each
// session policy last read, with cfg's values for the built-in ones. It is nil
// before the first read.
func (c *authPolicyCache) effectiveSessionPolicies(cfg *model.Config) map[string]*model.SessionPolicy {
	c.mut.RLock()
	effective, from, policies, generation := c.effective, c.effectiveFrom, c.sessionPolicies, c.generation
	c.mut.RUnlock()
	if policies == nil || (effective != nil && from == cfg) {
		return effective
	}
	effective = sessionpolicy.Effective(sessionpolicy.AllWithConfigValues(policies, cfg, nil))
	c.mut.Lock()
	defer c.mut.Unlock()
	if c.generation == generation {
		c.effective, c.effectiveFrom = effective, cfg
	}
	return effective
}

func (c *authPolicyCache) startRefresh(refresh func()) {
	c.mut.Lock()
	defer c.mut.Unlock()
	if c.refreshTask != nil {
		c.refreshTask.Cancel()
	}
	c.refreshTask = model.CreateRecurringTask("Refresh authentication policies", refresh, authPolicyRefreshInterval)
}

func (c *authPolicyCache) stopRefresh() {
	c.mut.Lock()
	defer c.mut.Unlock()
	if c.refreshTask != nil {
		c.refreshTask.Cancel()
		c.refreshTask = nil
	}
}

// loadAuthenticationPolicies reads the ordered authentication policies and the
// session policies into this node's cache. On error the cache keeps what it
// had.
func (s *Server) loadAuthenticationPolicies() error {
	policies, err := s.Store().AuthenticationPolicy().GetAll()
	if err != nil {
		return errors.Wrap(err, "failed to read the authentication policies")
	}
	sessionPolicies, err := s.Store().AuthenticationPolicy().GetAllSessionPolicies()
	if err != nil {
		return errors.Wrap(err, "failed to read the session policies")
	}
	s.authPolicies.set(policies)
	s.authPolicies.setSessionPolicies(sessionPolicies)
	return nil
}

func (s *Server) refreshAuthenticationPolicies() {
	if err := s.loadAuthenticationPolicies(); err != nil {
		s.Log().Error("Failed to refresh the authentication policies; keeping the last ones read", mlog.Err(err))
	}
}

// authenticationPolicies returns the ordered policies this node enforces: the
// last list read. The list is shared; callers must not change it.
func (s *Server) authenticationPolicies() ([]*model.AuthenticationPolicy, error) {
	if policies := s.authPolicies.get(); policies != nil {
		return policies, nil
	}
	if err := s.loadAuthenticationPolicies(); err != nil {
		return nil, errors.Wrap(ErrAuthenticationPoliciesUnavailable, err.Error())
	}
	return s.authPolicies.get(), nil
}

func findPolicy(policies []*model.AuthenticationPolicy, id string) *model.AuthenticationPolicy {
	i := slices.IndexFunc(policies, func(p *model.AuthenticationPolicy) bool { return p.Id == id })
	if i < 0 {
		return nil
	}
	return policies[i]
}

func isStoreErr[T error](err error) bool {
	var target T
	return errors.As(err, &target)
}

func (a *App) checkAuthPoliciesEnabled(where string) error {
	if !a.MultiAuthPolicyEnabled() {
		return model.NewAppError(where, "app.authentication_policy.disabled.app_error", nil, "", http.StatusNotFound)
	}
	return nil
}

// GetAuthenticationPolicies returns every policy in order, read from the
// database.
func (a *App) GetAuthenticationPolicies() ([]*model.AuthenticationPolicy, error) {
	if err := a.checkAuthPoliciesEnabled("GetAuthenticationPolicies"); err != nil {
		return nil, err
	}
	policies, err := a.Srv().Store().AuthenticationPolicy().GetAll()
	if err != nil {
		return nil, model.NewAppError("GetAuthenticationPolicies", "app.authentication_policy.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return policies, nil
}

func (a *App) GetAuthenticationPolicy(id string) (*model.AuthenticationPolicy, error) {
	if err := a.checkAuthPoliciesEnabled("GetAuthenticationPolicy"); err != nil {
		return nil, err
	}
	return a.getAuthenticationPolicy("GetAuthenticationPolicy", id)
}

func (a *App) getAuthenticationPolicy(where, id string) (*model.AuthenticationPolicy, error) {
	policy, err := a.Srv().Store().AuthenticationPolicy().Get(id)
	if err != nil {
		if isStoreErr[*store.ErrNotFound](err) {
			return nil, model.NewAppError(where, "app.authentication_policy.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError(where, "app.authentication_policy.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return policy, nil
}

// checkAuthenticationPolicy checks what the license must provide for policy
// to be saved: authentication policies, and the tier its expressions need.
func (a *App) checkAuthenticationPolicy(where string, policy *model.AuthenticationPolicy) error {
	license := a.Srv().License()
	if !model.AuthenticationPoliciesLicensed(license) {
		return model.NewAppError(where, "app.authentication_policy.license.app_error", nil, "", http.StatusForbidden)
	}
	if a.Srv().AuthenticationPolicy == nil {
		return model.NewAppError(where, "app.authentication_policy.unavailable.app_error", nil, "", http.StatusNotImplemented)
	}
	if err := a.Srv().AuthenticationPolicy.CheckPolicy(policy, license); err != nil {
		if errors.Is(err, model.ErrAuthenticationPolicyTier) {
			return model.NewAppError(where, "app.authentication_policy.tier.app_error", nil, "", http.StatusForbidden).Wrap(err)
		}
		return model.NewAppError(where, "app.authentication_policy.expression.app_error",
			map[string]any{"Reason": err.Error()}, "", http.StatusBadRequest).Wrap(err)
	}
	if policy.SessionPolicyId != "" {
		if _, err := a.Srv().Store().AuthenticationPolicy().GetSessionPolicy(policy.SessionPolicyId); err != nil {
			if isStoreErr[*store.ErrNotFound](err) {
				return sessionPolicyNotFound(where, err)
			}
			return model.NewAppError(where, "app.authentication_policy.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}
	return nil
}

func sessionPolicyNotFound(where string, err error) error {
	return model.NewAppError(where, "app.authentication_policy.session_policy_not_found.app_error", nil, "", http.StatusBadRequest).Wrap(err)
}

// CreateAuthenticationPolicy adds policy just above the Default policy.
func (a *App) CreateAuthenticationPolicy(rctx request.CTX, policy *model.AuthenticationPolicy) (*model.AuthenticationPolicy, error) {
	const where = "CreateAuthenticationPolicy"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	policy = policy.Clone()
	policy.Id = model.NewId()
	policy.CreateAt = model.GetMillis()
	policy.UpdateAt = policy.CreateAt
	if appErr := policy.IsValid(); appErr != nil {
		return nil, appErr
	}
	if err := a.checkAuthenticationPolicy(where, policy); err != nil {
		return nil, err
	}
	saved, err := a.Srv().Store().AuthenticationPolicy().Save(policy)
	if err != nil {
		if isStoreErr[*store.ErrInvalidInput](err) {
			return nil, sessionPolicyNotFound(where, err)
		}
		return nil, model.NewAppError(where, "app.authentication_policy.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.authenticationPoliciesChanged(rctx)
	return saved, nil
}

// UpdateAuthenticationPolicy changes a policy an admin created. Built-in
// policies are changed where their settings live. Turning a policy off and
// nothing else needs no license, so an expired or lower license still allows
// it.
func (a *App) UpdateAuthenticationPolicy(rctx request.CTX, policy *model.AuthenticationPolicy) (*model.AuthenticationPolicy, error) {
	const where = "UpdateAuthenticationPolicy"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	old, err := a.getAuthenticationPolicy(where, policy.Id)
	if err != nil {
		return nil, err
	}
	if old.BuiltIn != "" {
		return nil, model.NewAppError(where, "app.authentication_policy.built_in.app_error", nil, "", http.StatusBadRequest)
	}
	policy = policy.Clone()
	policy.Position = old.Position
	policy.CreateAt = old.CreateAt
	policy.UpdateAt = model.GetMillis()
	if appErr := policy.IsValid(); appErr != nil {
		return nil, appErr
	}
	if !policy.OnlyTurnsOff(old) {
		if checkErr := a.checkAuthenticationPolicy(where, policy); checkErr != nil {
			return nil, checkErr
		}
	}
	updated, err := a.Srv().Store().AuthenticationPolicy().Update(policy)
	if err != nil {
		if isStoreErr[*store.ErrNotFound](err) {
			return nil, model.NewAppError(where, "app.authentication_policy.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		if isStoreErr[*store.ErrInvalidInput](err) {
			return nil, sessionPolicyNotFound(where, err)
		}
		return nil, model.NewAppError(where, "app.authentication_policy.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.authenticationPoliciesChanged(rctx)
	return updated, nil
}

// DeleteAuthenticationPolicy removes a policy an admin created. It needs no
// license, so an expired or lower license still allows it.
func (a *App) DeleteAuthenticationPolicy(rctx request.CTX, id string) error {
	const where = "DeleteAuthenticationPolicy"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return err
	}
	old, err := a.getAuthenticationPolicy(where, id)
	if err != nil {
		return err
	}
	if old.BuiltIn != "" {
		return model.NewAppError(where, "app.authentication_policy.built_in.app_error", nil, "", http.StatusBadRequest)
	}
	if err := a.Srv().Store().AuthenticationPolicy().Delete(id); err != nil {
		if isStoreErr[*store.ErrNotFound](err) {
			return model.NewAppError(where, "app.authentication_policy.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return model.NewAppError(where, "app.authentication_policy.delete.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.authenticationPoliciesChanged(rctx)
	return nil
}

// ReorderAuthenticationPolicies puts the policies admins created in the order
// of ids. Emergency access stays first and Default last.
func (a *App) ReorderAuthenticationPolicies(rctx request.CTX, ids []string) ([]*model.AuthenticationPolicy, error) {
	const where = "ReorderAuthenticationPolicies"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	if !model.AuthenticationPoliciesLicensed(a.Srv().License()) {
		return nil, model.NewAppError(where, "app.authentication_policy.license.app_error", nil, "", http.StatusForbidden)
	}
	if err := a.Srv().Store().AuthenticationPolicy().Reorder(ids); err != nil {
		if isStoreErr[*store.ErrInvalidInput](err) {
			return nil, model.NewAppError(where, "app.authentication_policy.order.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		return nil, model.NewAppError(where, "app.authentication_policy.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.authenticationPoliciesChanged(rctx)
	return a.GetAuthenticationPolicies()
}

// authenticationPoliciesChanged reads the policies again on this node, tells
// the other nodes to do the same and re-evaluates everyone's sessions in the
// background. The change is saved, so a failed read here is left to the
// timer.
func (a *App) authenticationPoliciesChanged(rctx request.CTX) {
	a.Srv().refreshAuthenticationPolicies()
	a.Srv().broadcastAuthSettingsChanged()
	a.requestSessionReevaluation(rctx, nil)
}
