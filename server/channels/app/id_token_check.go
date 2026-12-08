// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

const (
	idTokenCheckStatsKeyPrefix = "IdTokenCheckStats:"
	// idTokenWarningInterval is how often the warning that a provider's ID
	// tokens cannot be checked repeats.
	idTokenWarningInterval = time.Hour
)

// OAuthSignInRecord is the record of a GitLab, Google, Office 365 or OpenID
// Connect sign-in. The check of its ID token only warns: a token that does not
// verify still signs in, reporting no MFA. The provider's MFA counts only when
// the token verified and its acr or amr is in the admin's mapping. It is nil
// with the flag off, which skips the check.
func (a *App) OAuthSignInRecord(rctx request.CTX, service string, auth *OAuthAuthorization) *model.SignInRecord {
	if !a.MultiAuthPolicyEnabled() {
		return nil
	}
	rec := &model.SignInRecord{ProviderId: service, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaNone}

	result, checked := a.checkOAuthIDToken(rctx, service, auth)
	if !checked {
		return rec
	}
	rec.IdTokenCheck = result.Check
	if result.Check != model.IdTokenCheckVerified {
		a.noteIDTokenProblem(rctx, service, result)
		return rec
	}

	mapping, err := a.GetProviderMfaMapping(service)
	if err != nil {
		// Reporting no MFA can only refuse more, never admit more.
		rctx.Logger().Error("Could not read the provider's MFA mapping; the sign-in reports no MFA", mlog.String("service", service), mlog.Err(err))
		return rec
	}
	if (result.Acr != "" && slices.Contains(mapping.Acr, result.Acr)) ||
		slices.ContainsFunc(result.Amr, func(amr string) bool { return slices.Contains(mapping.Amr, amr) }) {
		rec.MfaMethod = model.SignInMfaProvider
	}
	return rec
}

// checkOAuthIDToken checks the sign-in's ID token. It reports false for a
// plain OAuth 2.0 sign-in, which has no ID token to check.
func (a *App) checkOAuthIDToken(rctx request.CTX, service string, auth *OAuthAuthorization) (einterfaces.OAuthIDTokenResult, bool) {
	if auth == nil || auth.IDToken == "" {
		if !a.isOpenIDSignIn(service) {
			return einterfaces.OAuthIDTokenResult{}, false
		}
		return einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckUnverifiable, Reason: "the provider returned no ID token"}, true
	}

	provider, appErr := a.getSSOProvider(service)
	verifier, ok := provider.(einterfaces.OAuthIDTokenVerifier)
	if appErr != nil || !ok {
		return einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckUnverifiable, Reason: "this server cannot check the provider's ID tokens"}, true
	}
	return verifier.CheckIDToken(rctx, einterfaces.OAuthIDTokenInput{
		Service: service,
		IDToken: auth.IDToken,
		Nonce:   auth.Nonce,
		Config:  a.Config(),
	}), true
}

func (a *App) isOpenIDSignIn(service string) bool {
	if service == model.ServiceOpenid {
		return true
	}
	sso := a.Config().GetSSOService(service)
	return sso != nil && slices.Contains(strings.Fields(model.SafeDereference(sso.Scope)), OpenIDScope)
}

// noteIDTokenProblem logs a token that did not verify and counts it for the
// provider. A failed token is logged every time, as it can mean an attack;
// unverifiable tokens come from the configuration, so their warning repeats
// only hourly.
func (a *App) noteIDTokenProblem(rctx request.CTX, service string, result einterfaces.OAuthIDTokenResult) {
	fields := []mlog.Field{mlog.String("service", service), mlog.String("reason", result.Reason)}
	switch result.Check {
	case model.IdTokenCheckFailed:
		rctx.Logger().Warn("An ID token failed its check; the sign-in continues and reports no MFA", fields...)
	case model.IdTokenCheckUnverifiable:
		if a.ch.idTokenChecks.allowWarning(service+":"+result.Reason, time.Now()) {
			rctx.Logger().Warn("The provider's ID tokens cannot be checked; its sign-ins report no MFA", fields...)
		}
	}
	a.ch.idTokenChecks.count(a, service, result, model.GetMillis())
}

// GetIdTokenCheckStats returns how many of the provider's sign-ins had an ID
// token that did not verify. Counts of sign-ins in the last moments may not
// be saved yet, and nodes saving at the same instant can lose a count.
func (a *App) GetIdTokenCheckStats(providerID string) (*model.IdTokenCheckStats, error) {
	sys, err := a.Srv().Store().System().GetByName(idTokenCheckStatsKeyPrefix + providerID)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return &model.IdTokenCheckStats{}, nil
		}
		return nil, err
	}
	var stats model.IdTokenCheckStats
	if err := json.Unmarshal([]byte(sys.Value), &stats); err != nil {
		return nil, err
	}
	return &stats, nil
}

// idTokenChecks counts ID tokens that did not verify, by provider, and saves
// the counts from a single goroutine, so a burst of failing sign-ins neither
// waits on the database nor piles up goroutines.
type idTokenChecks struct {
	mu       sync.Mutex
	pending  map[string]*model.IdTokenCheckStats
	flushing bool
	warned   map[string]time.Time
}

func (c *idTokenChecks) allowWarning(key string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if last, ok := c.warned[key]; ok && now.Sub(last) < idTokenWarningInterval {
		return false
	}
	if c.warned == nil {
		c.warned = make(map[string]time.Time)
	}
	c.warned[key] = now
	return true
}

func (c *idTokenChecks) count(a *App, service string, result einterfaces.OAuthIDTokenResult, at int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == nil {
		c.pending = make(map[string]*model.IdTokenCheckStats)
	}
	delta := c.pending[service]
	if delta == nil {
		delta = &model.IdTokenCheckStats{}
		c.pending[service] = delta
	}
	delta.Add(result.Check, result.Reason, at)
	if !c.flushing {
		c.flushing = true
		a.Srv().Go(func() { c.flush(a) })
	}
}

func (c *idTokenChecks) flush(a *App) {
	for {
		c.mu.Lock()
		pending := c.pending
		c.pending = nil
		if len(pending) == 0 {
			c.flushing = false
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()

		for service, delta := range pending {
			if err := a.saveIdTokenCheckStats(service, delta); err != nil {
				a.Log().Warn("Could not save the ID token check counts", mlog.String("service", service), mlog.Err(err))
			}
		}
	}
}

func (a *App) saveIdTokenCheckStats(service string, delta *model.IdTokenCheckStats) error {
	stats, err := a.GetIdTokenCheckStats(service)
	if _, unreadable := errors.AsType[*json.SyntaxError](err); unreadable {
		stats, err = &model.IdTokenCheckStats{}, nil
	}
	if err != nil {
		return err
	}
	stats.Merge(delta)
	b, err := json.Marshal(stats)
	if err != nil {
		return err
	}
	return a.Srv().Store().System().SaveOrUpdate(&model.System{Name: idTokenCheckStatsKeyPrefix + service, Value: string(b)})
}
