// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/throttled/throttled/v2"
	"github.com/throttled/throttled/v2/store/memstore"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/exchange"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/oidc"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/policy"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

const (
	wiWebhookRefKeySystemName = "workload_identity_webhook_ref_key"
	wiIPRatePerSec            = 20
	wiIPRateBurst             = 60
	wiPairRatePerSec          = 10
	wiPairRateBurst           = 30
	wiTargetRatePerSec        = 50
	wiTargetRateBurst         = 100
	wiUnauthRateStoreSize     = 65536
	wiSessionPolicyCacheTTL   = 15 * time.Second
	wiSessionPolicyCacheMax   = 4096
	wiBulkInvalidateWorkers   = 8
	wiSyncInvalidateThreshold = 25
	WorkloadIdentityMaxBody   = 1 << 20 // 1 MiB
)

type wiSessionPolicyCacheEntry struct {
	allowedCIDRs      []string
	identityExpiresAt int64
	expiresAt         time.Time
}

type workloadIdentityRuntime struct {
	keySource     *oidc.HTTPKeySource
	verifier      *oidc.Verifier
	ipLimiter     *throttled.GCRARateLimiterCtx
	pairLimiter   *throttled.GCRARateLimiterCtx
	targetLimiter *throttled.GCRARateLimiterCtx

	sessionPolicyMu    sync.RWMutex
	sessionPolicyCache map[string]wiSessionPolicyCacheEntry

	defaultPolicyEnsured atomic.Bool

	hmacMu  sync.Mutex
	hmacKey []byte
}

func newWIRateLimiter(perSec, burst int) *throttled.GCRARateLimiterCtx {
	ms, err := memstore.NewCtx(wiUnauthRateStoreSize)
	if err != nil {
		return nil
	}
	limiter, err := throttled.NewGCRARateLimiterCtx(ms, throttled.RateQuota{
		MaxRate:  throttled.PerSec(perSec),
		MaxBurst: burst,
	})
	if err != nil {
		return nil
	}
	return limiter
}

func (a *App) getWorkloadIdentityRuntime() *workloadIdentityRuntime {
	srv := a.Srv()
	srv.wiRuntimeMu.Lock()
	defer srv.wiRuntimeMu.Unlock()

	if srv.wiRuntime != nil {
		return srv.wiRuntime
	}

	ks := oidc.NewHTTPKeySource(func() *http.Client {
		// Enforce AllowedUntrustedInternalConnections SSRF protections on all OIDC discovery & JWKS fetches.
		c := srv.HTTPService().MakeClient(false)
		c.Timeout = 10 * time.Second
		return c
	})

	srv.wiRuntime = &workloadIdentityRuntime{
		keySource:          ks,
		verifier:           oidc.NewVerifier(ks, nil),
		ipLimiter:          newWIRateLimiter(wiIPRatePerSec, wiIPRateBurst),
		pairLimiter:        newWIRateLimiter(wiPairRatePerSec, wiPairRateBurst),
		targetLimiter:      newWIRateLimiter(wiTargetRatePerSec, wiTargetRateBurst),
		sessionPolicyCache: make(map[string]wiSessionPolicyCacheEntry),
	}
	return srv.wiRuntime
}

func (a *App) WorkloadIdentityKeySource() *oidc.HTTPKeySource {
	return a.getWorkloadIdentityRuntime().keySource
}

func (a *App) WorkloadIdentityVerifier() *oidc.Verifier {
	return a.getWorkloadIdentityRuntime().verifier
}

func (a *App) WorkloadIdentityExchangeService(rctx request.CTX) *exchange.Service {
	rt := a.getWorkloadIdentityRuntime()
	adapter := &wiStoreAdapter{
		rctx:  rctx,
		store: a.Srv().Store().WorkloadIdentity(),
	}
	return exchange.NewService(exchange.Config{
		Issuers:     adapter,
		Identities:  adapter,
		Methods:     adapter,
		Bindings:    adapter,
		Tokens:      adapter,
		Activity:    adapter,
		Replay:      adapter,
		Policies:    adapter,
		Owners:      &wiOwnerDirectory{app: a, rctx: rctx},
		Verifier:    rt.verifier,
		TokenIssuer: &wiTokenIssuer{app: a, rctx: rctx},
		Audit:       &wiAuditLogger{app: a, rctx: rctx},
		Notifier:    &wiStatusNotifier{app: a, rctx: rctx},
	})
}

// CheckWorkloadIdentityRateLimit applies per-IP GCRA rate limiting to unauthenticated workload identity routes.
func (a *App) CheckWorkloadIdentityRateLimit(r *http.Request) bool {
	return a.CheckWorkloadIdentityRateLimitForTarget(r, "")
}

// CheckWorkloadIdentityRateLimitForTarget enforces per-IP, per-(IP,target), and per-target
// GCRA rate limits so one noisy NAT client cannot starve sibling workloads and distributed
// traffic cannot flood a single client_id or webhook binding_id.
func (a *App) CheckWorkloadIdentityRateLimitForTarget(r *http.Request, targetKey string) bool {
	rt := a.getWorkloadIdentityRuntime()
	ip := utils.GetIPAddress(r, a.Config().ServiceSettings.TrustedProxyIPHeader)
	if ip == "" {
		ip = r.RemoteAddr
	}
	if rt.ipLimiter != nil {
		if limited, _, err := rt.ipLimiter.RateLimitCtx(r.Context(), "wi:ip:"+ip, 1); err == nil && limited {
			return false
		}
	}
	if targetKey != "" {
		if rt.pairLimiter != nil {
			if limited, _, err := rt.pairLimiter.RateLimitCtx(r.Context(), "wi:pair:"+ip+":"+targetKey, 1); err == nil && limited {
				return false
			}
		}
		if rt.targetLimiter != nil {
			if limited, _, err := rt.targetLimiter.RateLimitCtx(r.Context(), "wi:obj:"+targetKey, 1); err == nil && limited {
				return false
			}
		}
	}
	return true
}

// CheckWorkloadIdentityTargetRateLimit enforces only the per-(IP,target) and per-target buckets
// after the caller has already passed CheckWorkloadIdentityRateLimit(r) prior to body parsing.
func (a *App) CheckWorkloadIdentityTargetRateLimit(r *http.Request, targetKey string) bool {
	if targetKey == "" {
		return true
	}
	rt := a.getWorkloadIdentityRuntime()
	ip := utils.GetIPAddress(r, a.Config().ServiceSettings.TrustedProxyIPHeader)
	if ip == "" {
		ip = r.RemoteAddr
	}
	if rt.pairLimiter != nil {
		if limited, _, err := rt.pairLimiter.RateLimitCtx(r.Context(), "wi:pair:"+ip+":"+targetKey, 1); err == nil && limited {
			return false
		}
	}
	if rt.targetLimiter != nil {
		if limited, _, err := rt.targetLimiter.RateLimitCtx(r.Context(), "wi:obj:"+targetKey, 1); err == nil && limited {
			return false
		}
	}
	return true
}

// InvalidateWorkloadSessionPolicyCache evicts one identity's cached CIDR/status decision,
// or all entries when identityID is empty.
func (a *App) InvalidateWorkloadSessionPolicyCache(identityID string) {
	rt := a.getWorkloadIdentityRuntime()
	rt.sessionPolicyMu.Lock()
	defer rt.sessionPolicyMu.Unlock()
	if identityID == "" {
		clear(rt.sessionPolicyCache)
		return
	}
	delete(rt.sessionPolicyCache, identityID)
}

// CheckWorkloadSessionCIDR enforces identity liveness, expiry, and the governing policy's AllowedCIDRs
// on every request served by a cached workload identity session (exchanged tokens and governed static PATs).
func (a *App) CheckWorkloadSessionCIDR(rctx request.CTX, session *model.Session) *model.AppError {
	identityID := session.Props[model.SessionPropWorkloadIdentityId]
	if identityID == "" {
		return nil
	}

	rt := a.getWorkloadIdentityRuntime()
	now := time.Now()
	nowMs := now.UnixMilli()

	rt.sessionPolicyMu.RLock()
	entry, hit := rt.sessionPolicyCache[identityID]
	rt.sessionPolicyMu.RUnlock()

	if hit && now.Before(entry.expiresAt) {
		if entry.identityExpiresAt > 0 && nowMs >= entry.identityExpiresAt {
			return model.NewAppError("CheckWorkloadSessionCIDR", "api.context.invalid_session.error", nil, "workload_identity_expired", http.StatusUnauthorized)
		}
		if len(entry.allowedCIDRs) > 0 && !policy.AddressAllowed(rctx.IPAddress(), entry.allowedCIDRs) {
			return model.NewAppError("CheckWorkloadSessionCIDR", "api.context.invalid_session.error", nil, "workload_identity_cidr_refused", http.StatusUnauthorized)
		}
		return nil
	}

	ws := a.Srv().Store().WorkloadIdentity()
	ident, err := ws.GetIdentity(rctx, identityID)
	if err != nil || ident == nil {
		return model.NewAppError("CheckWorkloadSessionCIDR", "api.context.invalid_session.error", nil, "workload_identity_not_found", http.StatusUnauthorized)
	}
	if ident.Status == model.WorkloadIdentityStatusSuspended || ident.Status == model.WorkloadIdentityStatusDisabled {
		return model.NewAppError("CheckWorkloadSessionCIDR", "api.context.invalid_session.error", nil, "workload_identity_not_active", http.StatusUnauthorized)
	}
	if ident.ExpiresAt > 0 && nowMs >= ident.ExpiresAt {
		return model.NewAppError("CheckWorkloadSessionCIDR", "api.context.invalid_session.error", nil, "workload_identity_expired", http.StatusUnauthorized)
	}
	pols, err := ws.ListPolicies(rctx)
	if err != nil {
		return model.NewAppError("CheckWorkloadSessionCIDR", "api.context.invalid_session.error", nil, "workload_policy_lookup_failed", http.StatusUnauthorized)
	}
	selected, err := a.WorkloadIdentityDecidingPolicy(rctx, pols, ident, model.TargetKindBotLogin)
	if err != nil {
		return model.NewAppError("CheckWorkloadSessionCIDR", "api.context.invalid_session.error", nil, "workload_policy_selection_failed", http.StatusUnauthorized)
	}

	var cidrs []string
	if selected != nil && selected.Mode == model.WorkloadPolicyModeEnforce && len(selected.AllowedCIDRs) > 0 {
		cidrs = slices.Clone(selected.AllowedCIDRs)
	}

	rt.sessionPolicyMu.Lock()
	if len(rt.sessionPolicyCache) >= wiSessionPolicyCacheMax {
		clear(rt.sessionPolicyCache)
	}
	rt.sessionPolicyCache[identityID] = wiSessionPolicyCacheEntry{
		allowedCIDRs:      cidrs,
		identityExpiresAt: ident.ExpiresAt,
		expiresAt:         now.Add(wiSessionPolicyCacheTTL),
	}
	rt.sessionPolicyMu.Unlock()

	if len(cidrs) > 0 && !policy.AddressAllowed(rctx.IPAddress(), cidrs) {
		return model.NewAppError("CheckWorkloadSessionCIDR", "api.context.invalid_session.error", nil, "workload_identity_cidr_refused", http.StatusUnauthorized)
	}
	return nil
}

// WorkloadIdentityInvalidateBotSessions clears cached bot sessions for one identity so method
// or policy changes take effect immediately on the next request without revoking valid tokens.
func (a *App) WorkloadIdentityInvalidateBotSessions(rctx request.CTX, identityID string) {
	a.InvalidateWorkloadSessionPolicyCache(identityID)
	ident, err := a.Srv().Store().WorkloadIdentity().GetIdentity(rctx, identityID)
	if err != nil || ident == nil || ident.BotUserID == "" {
		return
	}
	_ = a.RevokeAllSessions(rctx, ident.BotUserID)
}

// WorkloadIdentityInvalidateAllBotSessions clears cached bot sessions for all workload identities
// with bot accounts so policy tightenings (max age, expiry, allowed methods, CIDRs) apply immediately.
// Small installs run synchronously; large installs fan out asynchronously with bounded concurrency.
func (a *App) WorkloadIdentityInvalidateAllBotSessions(rctx request.CTX) {
	a.InvalidateWorkloadSessionPolicyCache("")
	identities, err := a.Srv().Store().WorkloadIdentity().ListIdentities(rctx)
	if err != nil {
		return
	}
	seen := make(map[string]struct{}, len(identities))
	botUserIDs := make([]string, 0, len(identities))
	for _, ident := range identities {
		if ident.BotUserID == "" {
			continue
		}
		if _, dup := seen[ident.BotUserID]; dup {
			continue
		}
		seen[ident.BotUserID] = struct{}{}
		botUserIDs = append(botUserIDs, ident.BotUserID)
	}
	if len(botUserIDs) == 0 {
		return
	}

	run := func(ctx request.CTX) {
		workers := min(wiBulkInvalidateWorkers, len(botUserIDs))
		ch := make(chan string, len(botUserIDs))
		for _, uid := range botUserIDs {
			ch <- uid
		}
		close(ch)

		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for uid := range ch {
					_ = a.RevokeAllSessions(ctx, uid)
				}
			}()
		}
		wg.Wait()
	}

	if len(botUserIDs) <= wiSyncInvalidateThreshold {
		run(rctx)
		return
	}

	bgCtx := request.EmptyContext(a.Log().With(mlog.String("component", "workload_identity_session_invalidation")))
	a.Srv().Go(func() {
		run(bgCtx)
	})
}

// EnsureWorkloadIdentityDefaultPolicy ensures the built-in Default policy exists.
// Must only be called when FeatureFlags.WorkloadIdentities is enabled.
func (a *App) EnsureWorkloadIdentityDefaultPolicy(rctx request.CTX) error {
	rt := a.getWorkloadIdentityRuntime()
	if rt.defaultPolicyEnsured.Load() {
		return nil
	}
	if err := a.Srv().Store().WorkloadIdentity().EnsureDefaultPolicy(rctx); err != nil {
		return err
	}
	rt.defaultPolicyEnsured.Store(true)
	return nil
}

func (a *App) WorkloadIdentityExchange(rctx request.CTX, req exchange.Request) (*exchange.Response, error) {
	if err := a.EnsureWorkloadIdentityDefaultPolicy(rctx); err != nil {
		return nil, exchange.ErrInvalidGrant
	}
	return a.WorkloadIdentityExchangeService(rctx).Exchange(rctx.Context(), req)
}

func (a *App) WorkloadIdentityPresentWebhook(rctx request.CTX, bindingID, token, remoteAddr string) (*model.WorkloadTargetBinding, error) {
	if err := a.EnsureWorkloadIdentityDefaultPolicy(rctx); err != nil {
		return nil, exchange.ErrInvalidGrant
	}
	return a.WorkloadIdentityExchangeService(rctx).Present(rctx.Context(), exchange.PresentRequest{
		BindingID:     bindingID,
		Token:         token,
		RemoteAddress: remoteAddr,
	})
}

func (a *App) WorkloadIdentityPresentWebhookClientCredentials(rctx request.CTX, bindingID, clientID, clientSecret, remoteAddr string) (*model.WorkloadTargetBinding, error) {
	if err := a.EnsureWorkloadIdentityDefaultPolicy(rctx); err != nil {
		return nil, exchange.ErrInvalidGrant
	}
	return a.WorkloadIdentityExchangeService(rctx).Present(rctx.Context(), exchange.PresentRequest{
		BindingID:     bindingID,
		ClientID:      clientID,
		ClientSecret:  clientSecret,
		RemoteAddress: remoteAddr,
	})
}

// CheckIncomingWebhookWorkloadAuth enforces IncomingWebhook.UseWorkloadIdentity on POST /hooks/{id}.
// Returns (true, nil) if the webhook requires workload auth and passed, (true, appErr) if it failed
// with an opaque 401, or (false, nil) if the webhook is a legacy/unmanaged webhook.
// Webhooks marked UseWorkloadIdentity fail closed even if FeatureFlags.WorkloadIdentities is off.
func (a *App) CheckIncomingWebhookWorkloadAuth(rctx request.CTX, hookID string, r *http.Request) (bool, *model.AppError) {
	hook, appErr := a.GetIncomingWebhook(hookID)
	if appErr != nil {
		// Let HandleIncomingWebhook report standard missing-webhook error.
		return false, nil
	}
	if !hook.UseWorkloadIdentity {
		if a.Config().FeatureFlags.IsWorkloadIdentitiesEnabled() {
			if binding, err := a.Srv().Store().WorkloadIdentity().GetBindingByTargetRef(rctx, model.TargetKindIncomingWebhook, hook.Id); err == nil && binding != nil {
				now := model.GetMillis()
				if !binding.Enabled {
					return true, model.NewAppError("CheckIncomingWebhookWorkloadAuth", "api.workload_identity.unauthorized.app_error", nil, "", http.StatusUnauthorized)
				}
				if ident, iErr := a.Srv().Store().WorkloadIdentity().GetIdentity(rctx, binding.IdentityID); iErr == nil && ident != nil {
					if ident.Status == model.WorkloadIdentityStatusSuspended || ident.Status == model.WorkloadIdentityStatusDisabled || (ident.ExpiresAt > 0 && now >= ident.ExpiresAt) {
						return true, model.NewAppError("CheckIncomingWebhookWorkloadAuth", "api.workload_identity.unauthorized.app_error", nil, "", http.StatusUnauthorized)
					}
				}
				_ = a.Srv().Store().WorkloadIdentity().RecordBindingUse(rctx, binding.ID, true, now)
			}
		}
		return false, nil
	}

	if !a.Config().FeatureFlags.IsWorkloadIdentitiesEnabled() {
		return true, model.NewAppError("CheckIncomingWebhookWorkloadAuth", "api.workload_identity.unauthorized.app_error", nil, "", http.StatusUnauthorized)
	}

	if !a.CheckWorkloadIdentityRateLimitForTarget(r, hook.Id) {
		return true, model.NewAppError("CheckIncomingWebhookWorkloadAuth", "api.workload_identity.unauthorized.app_error", nil, "", http.StatusUnauthorized)
	}

	binding, err := a.Srv().Store().WorkloadIdentity().GetBindingByTargetRef(rctx, model.TargetKindIncomingWebhook, hook.Id)
	if err != nil {
		return true, model.NewAppError("CheckIncomingWebhookWorkloadAuth", "api.workload_identity.unauthorized.app_error", nil, "", http.StatusUnauthorized)
	}

	bearer := extractBearerToken(r.Header.Get("Authorization"))
	if bearer == "" {
		return true, model.NewAppError("CheckIncomingWebhookWorkloadAuth", "api.workload_identity.unauthorized.app_error", nil, "", http.StatusUnauthorized)
	}

	remoteAddr := utils.GetIPAddress(r, a.Config().ServiceSettings.TrustedProxyIPHeader)
	if _, err := a.WorkloadIdentityPresentWebhook(rctx, binding.ID, bearer, remoteAddr); err != nil {
		return true, model.NewAppError("CheckIncomingWebhookWorkloadAuth", "api.workload_identity.unauthorized.app_error", nil, "", http.StatusUnauthorized)
	}
	_ = a.Srv().Store().WorkloadIdentity().RecordBindingUse(rctx, binding.ID, false, model.GetMillis())
	return true, nil
}

func extractBearerToken(header string) string {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

// RunWorkloadIdentityGovernance reconciles all identities and prunes expired issued tokens and replay JTIs.
func (a *App) RunWorkloadIdentityGovernance() error {
	if !a.Config().FeatureFlags.IsWorkloadIdentitiesEnabled() {
		return nil
	}
	rctx := request.EmptyContext(a.Log().With(mlog.String("component", "workload_identity_governance")))
	if err := a.EnsureWorkloadIdentityDefaultPolicy(rctx); err != nil {
		return err
	}
	if err := a.WorkloadIdentityExchangeService(rctx).ReconcileAll(rctx.Context()); err != nil {
		return err
	}
	now := model.GetMillis()
	if _, err := a.Srv().Store().WorkloadIdentity().DeleteExpiredTokens(rctx, now-int64(24*time.Hour/time.Millisecond)); err != nil {
		rctx.Logger().Warn("Failed to prune expired workload issued tokens", mlog.Err(err))
	}
	if _, err := a.Srv().Store().WorkloadIdentity().DeleteExpiredReplayJTIs(rctx, now); err != nil {
		rctx.Logger().Warn("Failed to prune expired workload replay JTIs", mlog.Err(err))
	}
	if _, err := a.Srv().Store().WorkloadIdentity().DeleteExpiredActivity(rctx, now-int64(90*24*time.Hour/time.Millisecond)); err != nil {
		rctx.Logger().Warn("Failed to prune expired workload activity events", mlog.Err(err))
	}
	return nil
}

// ReconcileWorkloadIdentitiesForOwner immediately reconciles every workload identity owned by userID.
func (a *App) ReconcileWorkloadIdentitiesForOwner(rctx request.CTX, userID string) {
	if !a.Config().FeatureFlags.IsWorkloadIdentitiesEnabled() {
		return
	}
	ids, err := a.Srv().Store().WorkloadIdentity().ListIdentitiesByOwner(rctx, userID)
	if err != nil || len(ids) == 0 {
		return
	}
	_ = a.EnsureWorkloadIdentityDefaultPolicy(rctx)
	svc := a.WorkloadIdentityExchangeService(rctx)
	for _, id := range ids {
		ident, gerr := a.Srv().Store().WorkloadIdentity().GetIdentity(rctx, id)
		if gerr != nil {
			continue
		}
		if rerr := svc.Reconcile(rctx.Context(), ident); rerr != nil {
			rctx.Logger().Warn("Failed to reconcile workload identity after owner change", mlog.String("identity_id", id), mlog.Err(rerr))
		}
	}
}

func (a *App) WorkloadIdentitySuspend(rctx request.CTX, identityID string, byAdmin bool) (*model.WorkloadIdentity, *model.AppError) {
	ws := a.Srv().Store().WorkloadIdentity()
	ident, err := ws.GetIdentity(rctx, identityID)
	if err != nil {
		return nil, wiStoreErrToAppErr("WorkloadIdentitySuspend", err)
	}
	now := model.GetMillis()
	ident.Status = model.WorkloadIdentityStatusSuspended
	if byAdmin {
		ident.StatusReason = "Suspended by an administrator"
		ident.SuspendedByAdmin = true
	} else {
		ident.StatusReason = "Suspended by an owner"
	}
	ident.UpdatedAt = now
	if err = ws.UpdateIdentity(rctx, ident); err != nil {
		return nil, wiStoreErrToAppErr("WorkloadIdentitySuspend", err)
	}
	if err = a.WorkloadIdentityExchangeService(rctx).RevokeIdentityTokens(rctx.Context(), ident.ID); err != nil {
		return nil, model.NewAppError("WorkloadIdentitySuspend", "api.workload_identity.revoke_tokens.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	a.InvalidateWorkloadSessionPolicyCache(ident.ID)
	updated, err := ws.GetIdentity(rctx, identityID)
	if err != nil {
		return ident, nil
	}
	return updated, nil
}

func (a *App) WorkloadIdentityResume(rctx request.CTX, identityID string, byAdmin bool) (*model.WorkloadIdentity, *model.AppError) {
	ws := a.Srv().Store().WorkloadIdentity()
	ident, err := ws.GetIdentity(rctx, identityID)
	if err != nil {
		return nil, wiStoreErrToAppErr("WorkloadIdentityResume", err)
	}
	if ident.SuspendedByAdmin && !byAdmin {
		return nil, model.NewAppError("WorkloadIdentityResume", "api.workload_identity.admin_required.app_error", nil, "only an administrator can resume an admin-suspended identity", http.StatusForbidden)
	}
	ident.SuspendedByAdmin = false
	ident.Status = model.WorkloadIdentityStatusActive
	ident.StatusReason = ""
	ident.UpdatedAt = model.GetMillis()
	if err := ws.UpdateIdentity(rctx, ident); err != nil {
		return nil, wiStoreErrToAppErr("WorkloadIdentityResume", err)
	}
	if err := a.EnsureWorkloadIdentityDefaultPolicy(rctx); err != nil {
		return nil, model.NewAppError("WorkloadIdentityResume", "api.workload_identity.internal.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	if err := a.WorkloadIdentityExchangeService(rctx).Reconcile(rctx.Context(), ident); err != nil {
		return nil, model.NewAppError("WorkloadIdentityResume", "api.workload_identity.internal.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	a.InvalidateWorkloadSessionPolicyCache(ident.ID)
	return ident, nil
}

func (a *App) WorkloadIdentityRevokeAllTokens(rctx request.CTX, identityID string) *model.AppError {
	if _, err := a.Srv().Store().WorkloadIdentity().GetIdentity(rctx, identityID); err != nil {
		return wiStoreErrToAppErr("WorkloadIdentityRevokeAllTokens", err)
	}
	if err := a.WorkloadIdentityExchangeService(rctx).RevokeIdentityTokens(rctx.Context(), identityID); err != nil {
		return model.NewAppError("WorkloadIdentityRevokeAllTokens", "api.workload_identity.revoke_tokens.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	a.InvalidateWorkloadSessionPolicyCache(identityID)
	return nil
}

// WorkloadIdentityInlineCreateBot creates a bot account with UseWorkloadIdentity=true and no static token.
func (a *App) WorkloadIdentityInlineCreateBot(rctx request.CTX, creatorID, username, displayName, description string) (*model.Bot, *model.AppError) {
	bot := &model.Bot{
		Username:            strings.TrimSpace(username),
		DisplayName:         strings.TrimSpace(displayName),
		Description:         strings.TrimSpace(description),
		OwnerId:             creatorID,
		UseWorkloadIdentity: true,
	}
	return a.CreateBot(rctx, bot)
}

// WorkloadIdentityWebhookOptions carries full incoming webhook configuration for inline creation.
type WorkloadIdentityWebhookOptions struct {
	ChannelID     string
	DisplayName   string
	Description   string
	Username      string
	IconURL       string
	ChannelLocked bool
	// LegacySecretURL leaves UseWorkloadIdentity=false so the /hooks/{id} secret URL works as a webhook_secret credential.
	LegacySecretURL bool
}

// WorkloadIdentityInlineCreateWebhook creates a new incoming webhook for a workload identity.
func (a *App) WorkloadIdentityInlineCreateWebhook(rctx request.CTX, creatorID string, opts WorkloadIdentityWebhookOptions) (*model.IncomingWebhook, *model.AppError) {
	ch, appErr := a.GetChannel(rctx, opts.ChannelID)
	if appErr != nil {
		return nil, appErr
	}
	hook := &model.IncomingWebhook{
		ChannelId:           ch.Id,
		DisplayName:         strings.TrimSpace(opts.DisplayName),
		Description:         strings.TrimSpace(opts.Description),
		Username:            strings.TrimSpace(opts.Username),
		IconURL:             strings.TrimSpace(opts.IconURL),
		ChannelLocked:       opts.ChannelLocked,
		UseWorkloadIdentity: !opts.LegacySecretURL,
	}
	return a.CreateIncomingWebhookForChannel(creatorID, ch, hook)
}

// WorkloadIdentityRotateWebhookBinding creates a replacement incoming webhook with UseWorkloadIdentity=true,
// points the binding at the new webhook, and deletes the old webhook so the legacy URL stops working immediately.
func (a *App) WorkloadIdentityRotateWebhookBinding(rctx request.CTX, actorID, identityID, bindingID string) (*model.WorkloadTargetBinding, *model.AppError) {
	ws := a.Srv().Store().WorkloadIdentity()
	binding, err := ws.GetBinding(rctx, bindingID)
	if err != nil {
		return nil, wiStoreErrToAppErr("WorkloadIdentityRotateWebhookBinding", err)
	}
	if binding.IdentityID != identityID || binding.Kind != model.TargetKindIncomingWebhook {
		return nil, model.NewAppError("WorkloadIdentityRotateWebhookBinding", "api.workload_identity.invalid_binding.app_error", nil, "", http.StatusBadRequest)
	}

	oldHook, appErr := a.GetIncomingWebhook(binding.TargetRef)
	if appErr != nil {
		return nil, appErr
	}
	ch, appErr := a.GetChannel(rctx, oldHook.ChannelId)
	if appErr != nil {
		return nil, appErr
	}

	newHook, appErr := a.CreateIncomingWebhookForChannel(actorID, ch, &model.IncomingWebhook{
		ChannelId:           oldHook.ChannelId,
		DisplayName:         oldHook.DisplayName,
		Description:         oldHook.Description,
		Username:            oldHook.Username,
		IconURL:             oldHook.IconURL,
		ChannelLocked:       oldHook.ChannelLocked,
		UseWorkloadIdentity: true,
	})
	if appErr != nil {
		return nil, appErr
	}

	oldHookID := binding.TargetRef
	binding.TargetRef = newHook.Id
	binding.UpdatedAt = model.GetMillis()
	if err := ws.UpdateBinding(rctx, binding); err != nil {
		_ = a.DeleteIncomingWebhook(newHook.Id)
		return nil, wiStoreErrToAppErr("WorkloadIdentityRotateWebhookBinding", err)
	}

	if delErr := a.DeleteIncomingWebhook(oldHookID); delErr != nil {
		rctx.Logger().Warn("Failed to delete rotated incoming webhook", mlog.Err(delErr))
	}
	binding.LegacyURLActive = false
	return binding, nil
}

// WorkloadIdentityPopulateBindingViews sets computed fields like LegacyURLActive and masks raw webhook IDs.
func (a *App) WorkloadIdentityPopulateBindingViews(bindings []*model.WorkloadTargetBinding) []*model.WorkloadTargetBinding {
	out := make([]*model.WorkloadTargetBinding, 0, len(bindings))
	for _, b := range bindings {
		out = append(out, a.WorkloadIdentityPopulateBindingView(b))
	}
	return out
}

// WorkloadIdentityPopulateBindingView sets computed fields like LegacyURLActive and masks raw webhook IDs on one binding.
func (a *App) WorkloadIdentityPopulateBindingView(b *model.WorkloadTargetBinding) *model.WorkloadTargetBinding {
	cp := *b
	if cp.Kind == model.TargetKindIncomingWebhook {
		if hook, appErr := a.GetIncomingWebhook(cp.TargetRef); appErr == nil && hook != nil {
			cp.LegacyURLActive = !hook.UseWorkloadIdentity
		}
		cp.TargetRef = model.MaskTargetRef(cp.Kind, cp.TargetRef)
	}
	return &cp
}

// isActiveGovernedStaticBotToken checks whether a static bot PAT is explicitly governed as an enabled
// static_token method on an active WorkloadIdentity and permitted by its policy.
func (a *App) isActiveGovernedStaticBotToken(rctx request.CTX, ident *model.WorkloadIdentity, token *model.UserAccessToken) (string, bool) {
	if ident.TokensRevokedBefore > 0 && token.CreateAt <= ident.TokensRevokedBefore {
		return "", false
	}
	ws := a.Srv().Store().WorkloadIdentity()
	// Verify an enabled bot_login binding exists and allows static_token if constrained.
	if bindings, bErr := ws.ListBindingsByIdentity(rctx, ident.ID); bErr == nil {
		for _, b := range bindings {
			if b.Kind != model.TargetKindBotLogin {
				continue
			}
			if !b.Enabled {
				return "", false
			}
			if len(b.Constraints.AllowedMethodTypes) > 0 && !slices.Contains(b.Constraints.AllowedMethodTypes, model.WorkloadAuthMethodStaticToken) {
				return "", false
			}
		}
	}
	methods, err := ws.ListMethodsByIdentity(rctx, ident.ID)
	if err != nil {
		return "", false
	}
	now := model.GetMillis()
	for _, m := range methods {
		if m.Type != model.WorkloadAuthMethodStaticToken || !m.Enabled || m.StaticConfig == nil {
			continue
		}
		if m.StaticConfig.TokenID != token.Id {
			continue
		}
		if m.ExpiresAt > 0 && m.ExpiresAt <= now {
			return "", false
		}
		_, decision, evalErr := a.EvaluateStaticTokenCompliance(rctx, ident, m, false)
		if evalErr != nil {
			return "", false
		}
		if decision.ReportOnlyRefusal() {
			_ = ws.RecordActivityGrouped(rctx, &model.WorkloadActivityEvent{
				ID:               model.NewId(),
				Timestamp:        now,
				IdentityID:       ident.ID,
				IdentityName:     ident.Name,
				MethodID:         m.ID,
				MethodName:       m.Name,
				TargetKind:       model.TargetKindBotLogin,
				TargetRef:        ident.BotUserID,
				Result:           model.WorkloadActivityResultAllowed,
				PolicyID:         decision.PolicyID,
				PolicyName:       decision.PolicyName,
				ReportOnlyResult: "would_refuse",
				ReportOnlyReason: decision.Reason(),
				Address:          rctx.IPAddress(),
				Count:            1,
			}, exchange.ActivityGroupWindow.Milliseconds())
		}
		if decision.Enforced() {
			_ = ws.RecordActivityGrouped(rctx, &model.WorkloadActivityEvent{
				ID:           model.NewId(),
				Timestamp:    now,
				IdentityID:   ident.ID,
				IdentityName: ident.Name,
				MethodID:     m.ID,
				MethodName:   m.Name,
				TargetKind:   model.TargetKindBotLogin,
				TargetRef:    ident.BotUserID,
				Result:       model.WorkloadActivityResultRefused,
				Reason:       decision.Reason(),
				PolicyID:     decision.PolicyID,
				PolicyName:   decision.PolicyName,
				Address:      rctx.IPAddress(),
				Count:        1,
			}, exchange.ActivityGroupWindow.Milliseconds())
			return "", false
		}
		_ = ws.RecordMethodUse(rctx, m.ID, now, rctx.IPAddress())
		return m.ID, true
	}
	return "", false
}

// WorkloadIdentityPrimaryTargetKind resolves the primary target kind for an identity from its bot or bindings.
func (a *App) WorkloadIdentityPrimaryTargetKind(rctx request.CTX, identity *model.WorkloadIdentity) model.TargetKind {
	if identity.BotUserID != "" {
		return model.TargetKindBotLogin
	}
	bindings, err := a.Srv().Store().WorkloadIdentity().ListBindingsByIdentity(rctx, identity.ID)
	if err == nil {
		for _, b := range bindings {
			if b.Kind == model.TargetKindBotLogin {
				return model.TargetKindBotLogin
			}
		}
		for _, b := range bindings {
			if b.Kind == model.TargetKindIncomingWebhook {
				return model.TargetKindIncomingWebhook
			}
		}
		for _, b := range bindings {
			if b.Kind == model.TargetKindPluginTrigger {
				return model.TargetKindPluginTrigger
			}
		}
	}
	return model.TargetKindBotLogin
}

// WorkloadIdentityDecidingPolicy returns the policy governing an identity for a target kind.
func (a *App) WorkloadIdentityDecidingPolicy(rctx request.CTX, policies []*model.WorkloadPolicy, identity *model.WorkloadIdentity, target model.TargetKind) (*model.WorkloadPolicy, error) {
	ownersDir := &wiOwnerDirectory{app: a, rctx: rctx}
	_, groups, err := ownersDir.ActiveOwners(rctx.Context(), identity.ID)
	if err != nil {
		return nil, err
	}
	return policy.Select(policies, policy.Subject{
		Identity:    identity,
		OwnerGroups: groups,
		TargetKind:  target,
	}), nil
}

// WorkloadIdentitySetBotEnforcement toggles UseWorkloadIdentity on an identity's bot.
// Enabling enforcement revokes all existing non-workload static PATs on the bot.
func (a *App) WorkloadIdentitySetBotEnforcement(rctx request.CTX, identityID string, enforce bool) (*model.Bot, *model.AppError) {
	ws := a.Srv().Store().WorkloadIdentity()
	ident, err := ws.GetIdentity(rctx, identityID)
	if err != nil {
		return nil, wiStoreErrToAppErr("WorkloadIdentitySetBotEnforcement", err)
	}
	if ident.BotUserID == "" {
		return nil, model.NewAppError("WorkloadIdentitySetBotEnforcement", "api.workload_identity.no_bot.app_error", nil, "", http.StatusBadRequest)
	}
	bot, err := a.Srv().Store().Bot().Get(ident.BotUserID, false)
	if err != nil {
		return nil, model.NewAppError("WorkloadIdentitySetBotEnforcement", "app.bot.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	bot.UseWorkloadIdentity = enforce
	updated, err := a.Srv().Store().Bot().Update(bot)
	if err != nil {
		return nil, model.NewAppError("WorkloadIdentitySetBotEnforcement", "app.bot.update.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if enforce {
		// Preserve PATs governed by an enabled static_token auth method on this identity.
		governedTokenIDs := make(map[string]struct{})
		if methods, mErr := ws.ListMethodsByIdentity(rctx, ident.ID); mErr == nil {
			for _, m := range methods {
				if m.Type == model.WorkloadAuthMethodStaticToken && m.Enabled && m.StaticConfig != nil && m.StaticConfig.TokenID != "" {
					governedTokenIDs[m.StaticConfig.TokenID] = struct{}{}
				}
			}
		}
		for page := 0; ; page++ {
			toks, tErr := a.Srv().Store().UserAccessToken().GetByUser(ident.BotUserID, page, 200)
			if tErr != nil || len(toks) == 0 {
				break
			}
			for _, tok := range toks {
				if tok.WorkloadIdentityId == "" {
					if _, governed := governedTokenIDs[tok.Id]; governed {
						continue
					}
					_ = a.RevokeUserAccessToken(rctx, tok)
				}
			}
			if len(toks) < 200 {
				break
			}
		}
		_ = a.RevokeAllSessions(rctx, ident.BotUserID)
	}
	return updated, nil
}

// WorkloadIdentitySetWebhookEnforcement toggles UseWorkloadIdentity on a webhook binding without rotating its ID.
func (a *App) WorkloadIdentitySetWebhookEnforcement(rctx request.CTX, identityID, bindingID string, enforce bool) (*model.WorkloadTargetBinding, *model.AppError) {
	ws := a.Srv().Store().WorkloadIdentity()
	binding, err := ws.GetBinding(rctx, bindingID)
	if err != nil {
		return nil, wiStoreErrToAppErr("WorkloadIdentitySetWebhookEnforcement", err)
	}
	if binding.IdentityID != identityID || binding.Kind != model.TargetKindIncomingWebhook {
		return nil, model.NewAppError("WorkloadIdentitySetWebhookEnforcement", "api.workload_identity.invalid_binding.app_error", nil, "", http.StatusBadRequest)
	}
	hook, appErr := a.GetIncomingWebhook(binding.TargetRef)
	if appErr != nil {
		return nil, appErr
	}
	if _, appErr := a.SetIncomingWebhookWorkloadIdentity(hook, enforce); appErr != nil {
		return nil, appErr
	}
	return a.WorkloadIdentityPopulateBindingView(binding), nil
}

// EnforceWorkloadBotTokenExpiryPolicy validates a newly minted static bot token against the
// server's MaximumPersonalAccessTokenLifetimeDays policy.
func (a *App) EnforceWorkloadBotTokenExpiryPolicy(rctx request.CTX, botUserID string, candidate *model.UserAccessToken) *model.AppError {
	botUser, appErr := a.GetUser(rctx, botUserID)
	if appErr != nil {
		return appErr
	}
	return a.enforceUserAccessTokenExpiryPolicy(rctx, botUser, candidate)
}

// WorkloadIdentityGenerateClientSecret creates a CSPRNG client_secret (256-bit), display prefix, and SHA-256 hash.
func WorkloadIdentityGenerateClientSecret() (secret, prefix, hash string, err error) {
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return "", "", "", err
	}
	secret = "wis_" + base64.RawURLEncoding.EncodeToString(raw)
	prefix = secret[:12]
	sum := sha256.Sum256([]byte(secret))
	return secret, prefix, "sha256:" + hex.EncodeToString(sum[:]), nil
}

// HydrateBotWorkloadIdentities attaches a read-only WorkloadIdentitySummary to each managed bot.
func (a *App) HydrateBotWorkloadIdentities(rctx request.CTX, bots []*model.Bot) {
	if len(bots) == 0 || !a.Config().FeatureFlags.IsWorkloadIdentitiesEnabled() {
		return
	}
	ws := a.Srv().Store().WorkloadIdentity()
	identities, err := ws.ListIdentities(rctx)
	if err != nil {
		return
	}
	byBot := make(map[string]*model.WorkloadIdentity, len(identities))
	for _, ident := range identities {
		if ident.BotUserID != "" {
			byBot[ident.BotUserID] = ident
		}
	}
	for _, b := range bots {
		if b == nil {
			continue
		}
		ident, ok := byBot[b.UserId]
		if !ok {
			continue
		}
		b.WorkloadIdentity = a.buildWorkloadSummary(rctx, ident, "", b.UseWorkloadIdentity)
	}
}

// HydrateWebhookWorkloadIdentities attaches a read-only WorkloadIdentitySummary to each managed incoming webhook.
func (a *App) HydrateWebhookWorkloadIdentities(rctx request.CTX, hooks []*model.IncomingWebhook) {
	if len(hooks) == 0 || !a.Config().FeatureFlags.IsWorkloadIdentitiesEnabled() {
		return
	}
	ws := a.Srv().Store().WorkloadIdentity()
	bindings, err := ws.ListBindingsByKind(rctx, model.TargetKindIncomingWebhook)
	if err != nil || len(bindings) == 0 {
		return
	}
	byHook := make(map[string]*model.WorkloadTargetBinding, len(bindings))
	for _, b := range bindings {
		byHook[b.TargetRef] = b
	}
	identCache := make(map[string]*model.WorkloadIdentity)
	for _, h := range hooks {
		if h == nil {
			continue
		}
		b, ok := byHook[h.Id]
		if !ok {
			continue
		}
		ident, cached := identCache[b.IdentityID]
		if !cached {
			var gErr error
			ident, gErr = ws.GetIdentity(rctx, b.IdentityID)
			if gErr != nil {
				continue
			}
			identCache[b.IdentityID] = ident
		}
		h.WorkloadIdentity = a.buildWorkloadSummary(rctx, ident, b.ID, h.UseWorkloadIdentity)
	}
}

func (a *App) buildWorkloadSummary(rctx request.CTX, ident *model.WorkloadIdentity, bindingID string, enforced bool) *model.WorkloadIdentitySummary {
	var methodTypes []model.WorkloadAuthMethodType
	if methods, err := a.Srv().Store().WorkloadIdentity().ListMethodsByIdentity(rctx, ident.ID); err == nil {
		for _, m := range methods {
			if m.Enabled && !slices.Contains(methodTypes, m.Type) {
				methodTypes = append(methodTypes, m.Type)
			}
		}
	}
	return &model.WorkloadIdentitySummary{
		IdentityID:   ident.ID,
		IdentityName: ident.Name,
		Status:       ident.Status,
		AuthMethods:  methodTypes,
		BindingID:    bindingID,
		Enforced:     enforced,
	}
}

// CheckLegacyCreationWorkloadPolicy enforces or audits WorkloadPolicy rules on legacy bot/webhook creation endpoints.
func (a *App) CheckLegacyCreationWorkloadPolicy(rctx request.CTX, targetKind model.TargetKind, methodType model.WorkloadAuthMethodType) *model.AppError {
	if !a.Config().FeatureFlags.IsWorkloadIdentitiesEnabled() {
		return nil
	}
	_ = a.EnsureWorkloadIdentityDefaultPolicy(rctx)
	ws := a.Srv().Store().WorkloadIdentity()
	policies, err := ws.ListPolicies(rctx)
	if err != nil {
		return model.NewAppError("CheckLegacyCreationWorkloadPolicy", "api.workload_identity.policy_error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	syntheticIdent := &model.WorkloadIdentity{ID: "", Name: "legacy-create"}
	var ownerGroups []string
	if userID := rctx.Session().UserId; userID != "" {
		if groups, gerr := a.Srv().Store().Group().GetByUser(userID, model.GroupSearchOpts{}); gerr == nil {
			groupSet := make(map[string]struct{}, len(groups))
			for _, g := range groups {
				if g.Id != "" {
					groupSet[g.Id] = struct{}{}
				}
				if g.Name != nil && *g.Name != "" {
					groupSet[*g.Name] = struct{}{}
				}
			}
			for name := range groupSet {
				ownerGroups = append(ownerGroups, name)
			}
		}
	}
	selected := policy.Select(policies, policy.Subject{
		Identity:    syntheticIdent,
		OwnerGroups: ownerGroups,
		TargetKind:  targetKind,
	})
	if selected == nil {
		return nil
	}
	syntheticMethod := &model.WorkloadAuthMethod{
		Type:      methodType,
		CreatedAt: model.GetMillis(),
	}
	dec := policy.Evaluate(selected, policy.Subject{
		Identity:      syntheticIdent,
		OwnerGroups:   ownerGroups,
		Method:        syntheticMethod,
		TargetKind:    targetKind,
		Address:       rctx.IPAddress(),
		SkipCIDRCheck: true,
		NowMillis:     model.GetMillis(),
	})
	if dec.ReportOnlyRefusal() {
		_ = ws.RecordActivity(rctx, &model.WorkloadActivityEvent{
			ID:               model.NewId(),
			Timestamp:        model.GetMillis(),
			TargetKind:       targetKind,
			Result:           model.WorkloadActivityResultAllowed,
			PolicyID:         selected.ID,
			PolicyName:       selected.Name,
			Address:          rctx.IPAddress(),
			Count:            1,
			ReportOnlyResult: "would_refuse",
			ReportOnlyReason: dec.Reason(),
		})
		return nil
	}
	if dec.Enforced() {
		_ = ws.RecordActivity(rctx, &model.WorkloadActivityEvent{
			ID:         model.NewId(),
			Timestamp:  model.GetMillis(),
			TargetKind: targetKind,
			Result:     model.WorkloadActivityResultRefused,
			Reason:     dec.Reason(),
			PolicyID:   selected.ID,
			PolicyName: selected.Name,
			Address:    rctx.IPAddress(),
			Count:      1,
		})
		return model.NewAppError("CheckLegacyCreationWorkloadPolicy", "api.workload_identity.policy_refused.app_error", map[string]any{"Policy": selected.Name}, dec.Reason(), http.StatusForbidden)
	}
	return nil
}

// WorkloadIdentityHandleVerifiedWebhook dispatches an already-authenticated workload webhook call,
// recording federated telemetry, supporting ActAsBot, and falling back to an active identity owner if the original hook creator was deactivated.
func (a *App) WorkloadIdentityHandleVerifiedWebhook(rctx request.CTX, binding *model.WorkloadTargetBinding, req *model.IncomingWebhookRequest) *model.AppError {
	_ = a.Srv().Store().WorkloadIdentity().RecordBindingUse(rctx, binding.ID, false, model.GetMillis())

	hook, appErr := a.GetIncomingWebhook(binding.TargetRef)
	if appErr != nil {
		return appErr
	}

	// If ActAsBot is requested (or original hook creator is deactivated), resolve a live posting user from the identity.
	postUserID := hook.UserId
	ident, iErr := a.Srv().Store().WorkloadIdentity().GetIdentity(rctx, binding.IdentityID)
	if iErr == nil && ident != nil {
		if req.Props == nil {
			req.Props = make(model.StringInterface)
		}
		req.Props["workload_identity_id"] = ident.ID
		req.Props["workload_identity_name"] = ident.Name

		if binding.Constraints.ActAsBot && ident.BotUserID != "" {
			postUserID = ident.BotUserID
		} else if u, uErr := a.GetUser(rctx, hook.UserId); uErr != nil || u == nil || u.DeleteAt != 0 {
			if ident.BotUserID != "" {
				postUserID = ident.BotUserID
			} else if owners, oErr := a.Srv().Store().WorkloadIdentity().ListOwners(rctx, ident.ID); oErr == nil {
				for _, o := range owners {
					if ou, ouErr := a.GetUser(rctx, o.UserID); ouErr == nil && ou != nil && ou.DeleteAt == 0 {
						postUserID = ou.Id
						break
					}
				}
			}
		}
	}

	overrideUserID := ""
	if postUserID != hook.UserId {
		overrideUserID = postUserID
	}

	allowedChannels := make([]string, 0, 1+len(binding.Constraints.AllowedChannelIDs))
	allowedChannels = append(allowedChannels, hook.ChannelId)
	for _, cid := range binding.Constraints.AllowedChannelIDs {
		if cid != "" && !slices.Contains(allowedChannels, cid) {
			allowedChannels = append(allowedChannels, cid)
		}
	}

	return a.HandleIncomingWebhookWithOptions(rctx, binding.TargetRef, req, overrideUserID, allowedChannels)
}

// WorkloadIdentityAudit logs an administrative workload identity audit record.
func (a *App) WorkloadIdentityAudit(rctx request.CTX, eventName, actorID string, meta map[string]any) {
	rec := a.MakeAuditRecord(rctx, eventName, model.AuditStatusSuccess)
	if actorID != "" {
		rec.AddMeta("actor_id", actorID)
	}
	for k, v := range meta {
		rec.AddMeta(k, v)
	}
	a.LogAuditRec(rctx, rec, nil)
}

// WorkloadIdentityWebhookHMACRef returns a deterministic opaque ref for an unmanaged webhook ID
// so raw /hooks/{id} values are never exposed in JSON, the DOM, or logs.
func (a *App) WorkloadIdentityWebhookHMACRef(webhookID string) (string, error) {
	key, err := a.getWorkloadIdentityHMACKey()
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("wi-hook-ref:" + webhookID))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18]), nil
}

func (a *App) getWorkloadIdentityHMACKey() ([]byte, error) {
	rt := a.getWorkloadIdentityRuntime()
	rt.hmacMu.Lock()
	defer rt.hmacMu.Unlock()

	if len(rt.hmacKey) > 0 {
		return rt.hmacKey, nil
	}

	if sys, err := a.Srv().Store().System().GetByName(wiWebhookRefKeySystemName); err == nil && sys != nil && sys.Value != "" {
		if decoded, derr := hex.DecodeString(sys.Value); derr == nil && len(decoded) >= 32 {
			rt.hmacKey = decoded
			return rt.hmacKey, nil
		}
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	encoded := hex.EncodeToString(raw)
	// Use Save (INSERT, not upsert) so concurrent HA cold starts converge on the winning node's key.
	if err := a.Srv().Store().System().Save(&model.System{
		Name:  wiWebhookRefKeySystemName,
		Value: encoded,
	}); err != nil {
		if sys, gerr := a.Srv().Store().System().GetByName(wiWebhookRefKeySystemName); gerr == nil && sys != nil && sys.Value != "" {
			if decoded, derr := hex.DecodeString(sys.Value); derr == nil && len(decoded) >= 32 {
				rt.hmacKey = decoded
				return rt.hmacKey, nil
			}
		}
		return nil, err
	}
	rt.hmacKey = raw
	return rt.hmacKey, nil
}

// EvaluateStaticTokenCompliance evaluates policy compliance for an adopted static bot token method,
// measuring age from UserAccessTokens.CreateAt when available (falling back to method.CreatedAt).
// Pass skipCIDRCheck=true for admin-time creation/adoption checks where no workload caller IP exists yet.
func (a *App) EvaluateStaticTokenCompliance(rctx request.CTX, ident *model.WorkloadIdentity, m *model.WorkloadAuthMethod, skipCIDRCheck bool) (createdAt int64, decision policy.Decision, err error) {
	createdAt = m.CreatedAt
	if m.StaticConfig != nil && m.StaticConfig.TokenID != "" {
		if pat, perr := a.Srv().Store().UserAccessToken().Get(m.StaticConfig.TokenID); perr == nil && pat != nil && pat.CreateAt > 0 {
			createdAt = pat.CreateAt
		}
	}
	_ = a.EnsureWorkloadIdentityDefaultPolicy(rctx)
	pols, err := a.Srv().Store().WorkloadIdentity().ListPolicies(rctx)
	if err != nil {
		return createdAt, policy.Decision{}, err
	}
	_, groups, _ := (&wiOwnerDirectory{app: a, rctx: rctx}).ActiveOwners(rctx.Context(), ident.ID)
	selected := policy.Select(pols, policy.Subject{
		Identity:    ident,
		OwnerGroups: groups,
		TargetKind:  model.TargetKindBotLogin,
	})
	if selected == nil {
		return createdAt, policy.Decision{}, nil
	}
	decision = policy.Evaluate(selected, policy.Subject{
		Identity:                  ident,
		OwnerGroups:               groups,
		Method:                    m,
		TargetKind:                model.TargetKindBotLogin,
		Address:                   rctx.IPAddress(),
		SkipCIDRCheck:             skipCIDRCheck,
		NowMillis:                 model.GetMillis(),
		StaticCredentialCreatedAt: createdAt,
	})
	return createdAt, decision, nil
}

func wiStoreErrToAppErr(where string, err error) *model.AppError {
	if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
		return model.NewAppError(where, "api.workload_identity.not_found.app_error", nil, err.Error(), http.StatusNotFound)
	}
	if _, ok := errors.AsType[*store.ErrConflict](err); ok {
		return model.NewAppError(where, "api.workload_identity.conflict.app_error", nil, err.Error(), http.StatusConflict)
	}
	return model.NewAppError(where, "api.workload_identity.internal.app_error", nil, err.Error(), http.StatusInternalServerError)
}

// --- Adapters bridging core Store / App to exchange interfaces ---

type wiStoreAdapter struct {
	rctx  request.CTX
	store store.WorkloadIdentityStore
}

func (w *wiStoreAdapter) GetIssuerByURL(_ context.Context, issuerURL string) (*model.WorkloadIssuer, error) {
	return w.store.GetIssuerByURL(w.rctx, issuerURL)
}

func (w *wiStoreAdapter) GetIdentity(_ context.Context, id string) (*model.WorkloadIdentity, error) {
	return w.store.GetIdentity(w.rctx, id)
}

func (w *wiStoreAdapter) ListIdentities(_ context.Context) ([]*model.WorkloadIdentity, error) {
	return w.store.ListIdentities(w.rctx)
}

func (w *wiStoreAdapter) UpdateIdentity(_ context.Context, identity *model.WorkloadIdentity) error {
	return w.store.UpdateIdentity(w.rctx, identity)
}

func (w *wiStoreAdapter) RecordIdentityAuthenticated(_ context.Context, id string, authenticatedAt int64) error {
	return w.store.RecordIdentityAuthenticated(w.rctx, id, authenticatedAt)
}

func (w *wiStoreAdapter) UpdateIdentityStatus(_ context.Context, id string, status model.WorkloadIdentityStatus, reason string, degradedSince, updatedAt int64) error {
	return w.store.UpdateIdentityStatus(w.rctx, id, status, reason, degradedSince, updatedAt)
}

func (w *wiStoreAdapter) UpdateIdentityRevokedBefore(_ context.Context, id string, revokedBefore, updatedAt int64) error {
	return w.store.UpdateIdentityRevokedBefore(w.rctx, id, revokedBefore, updatedAt)
}

func (w *wiStoreAdapter) GetMethodByClientID(_ context.Context, clientID string) (*model.WorkloadAuthMethod, error) {
	return w.store.GetMethodByClientID(w.rctx, clientID)
}

func (w *wiStoreAdapter) ListMethodsByIdentity(_ context.Context, identityID string) ([]*model.WorkloadAuthMethod, error) {
	return w.store.ListMethodsByIdentity(w.rctx, identityID)
}

func (w *wiStoreAdapter) UpdateMethod(_ context.Context, method *model.WorkloadAuthMethod) error {
	return w.store.UpdateMethod(w.rctx, method)
}

func (w *wiStoreAdapter) RecordMethodUse(_ context.Context, id string, usedAt int64, address string) error {
	return w.store.RecordMethodUse(w.rctx, id, usedAt, address)
}

func (w *wiStoreAdapter) RecordMethodError(_ context.Context, id string, errMsg string) error {
	return w.store.RecordMethodError(w.rctx, id, errMsg)
}

func (w *wiStoreAdapter) GetBinding(_ context.Context, id string) (*model.WorkloadTargetBinding, error) {
	return w.store.GetBinding(w.rctx, id)
}

func (w *wiStoreAdapter) ListBindingsByIdentity(_ context.Context, identityID string) ([]*model.WorkloadTargetBinding, error) {
	return w.store.ListBindingsByIdentity(w.rctx, identityID)
}

func (w *wiStoreAdapter) ListPolicies(_ context.Context) ([]*model.WorkloadPolicy, error) {
	return w.store.ListPolicies(w.rctx)
}

func (w *wiStoreAdapter) CreateIssuedToken(_ context.Context, tok *model.WorkloadIssuedToken) error {
	return w.store.CreateIssuedToken(w.rctx, tok)
}

func (w *wiStoreAdapter) ListActiveTokensByIdentity(_ context.Context, identityID string, nowMillis int64) ([]*model.WorkloadIssuedToken, error) {
	return w.store.ListActiveTokensByIdentity(w.rctx, identityID, nowMillis)
}

func (w *wiStoreAdapter) MarkAllIdentityTokensRevoked(_ context.Context, identityID string, revokedAt int64) error {
	return w.store.MarkAllIdentityTokensRevoked(w.rctx, identityID, revokedAt)
}

func (w *wiStoreAdapter) RecordActivity(_ context.Context, event *model.WorkloadActivityEvent) error {
	return w.store.RecordActivity(w.rctx, event)
}

func (w *wiStoreAdapter) RecordActivityGrouped(_ context.Context, event *model.WorkloadActivityEvent, window time.Duration) error {
	return w.store.RecordActivityGrouped(w.rctx, event, window.Milliseconds())
}

func (w *wiStoreAdapter) Claim(_ context.Context, issuerID, tokenID string, ttl time.Duration) (bool, error) {
	now := model.GetMillis()
	return w.store.ClaimReplayJTI(w.rctx, issuerID, tokenID, now, now+ttl.Milliseconds())
}

type wiTokenIssuer struct {
	app  *App
	rctx request.CTX
}

func (t *wiTokenIssuer) IssueBotToken(_ context.Context, identityID, botUserID, description string, expiresAtMillis int64) (*exchange.IssuedBotCredential, error) {
	tok := &model.UserAccessToken{
		Token:              model.NewId(),
		UserId:             botUserID,
		Description:        description,
		ExpiresAt:          expiresAtMillis,
		CreateAt:           model.GetMillis(),
		WorkloadIdentityId: identityID,
	}
	saved, err := t.app.Srv().Store().UserAccessToken().Save(tok)
	if err != nil {
		return nil, err
	}
	return &exchange.IssuedBotCredential{
		TokenID: saved.Id,
		Token:   saved.Token,
	}, nil
}

func (t *wiTokenIssuer) RevokeBotToken(_ context.Context, tokenID string) error {
	tok, appErr := t.app.GetUserAccessToken(tokenID, false)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return nil
		}
		return appErr
	}
	if revErr := t.app.RevokeUserAccessToken(t.rctx, tok); revErr != nil {
		if revErr.StatusCode == http.StatusNotFound {
			return nil
		}
		return revErr
	}
	return nil
}

func (t *wiTokenIssuer) RevokeBotSessions(_ context.Context, botUserID string) error {
	if botUserID == "" {
		return nil
	}
	if appErr := t.app.RevokeAllSessions(t.rctx, botUserID); appErr != nil {
		return appErr
	}
	return nil
}

type wiOwnerDirectory struct {
	app  *App
	rctx request.CTX
}

func (d *wiOwnerDirectory) ActiveOwners(ctx context.Context, identityID string) (int, []string, error) {
	active, _, groups, err := d.OwnerCounts(ctx, identityID)
	return active, groups, err
}

func (d *wiOwnerDirectory) OwnerCounts(_ context.Context, identityID string) (int, int, []string, error) {
	owners, err := d.app.Srv().Store().WorkloadIdentity().ListOwners(d.rctx, identityID)
	if err != nil {
		return 0, 0, nil, err
	}
	active := 0
	total := len(owners)
	groupSet := make(map[string]struct{})
	for _, o := range owners {
		u, uerr := d.app.Srv().Store().User().Get(d.rctx, o.UserID)
		if uerr != nil || u == nil || u.DeleteAt != 0 {
			continue
		}
		active++
		if groups, gerr := d.app.Srv().Store().Group().GetByUser(o.UserID, model.GroupSearchOpts{}); gerr == nil {
			for _, g := range groups {
				if g.Id != "" {
					groupSet[g.Id] = struct{}{}
				}
				if g.Name != nil && *g.Name != "" {
					groupSet[*g.Name] = struct{}{}
				}
			}
		}
	}
	groups := make([]string, 0, len(groupSet))
	for g := range groupSet {
		groups = append(groups, g)
	}
	return active, total, groups, nil
}

type wiStatusNotifier struct {
	app  *App
	rctx request.CTX
}

func (n *wiStatusNotifier) OnStatusChange(_ context.Context, identity *model.WorkloadIdentity, prevStatus, newStatus model.WorkloadIdentityStatus, reason string, activeOwners, totalOwners int) {
	if identity == nil || prevStatus == newStatus {
		return
	}
	n.app.InvalidateWorkloadSessionPolicyCache(identity.ID)
	now := model.GetMillis()
	activityResult := model.WorkloadActivityResultRefused
	auditEvent := model.AuditEventWorkloadIdentitySuspend
	switch newStatus {
	case model.WorkloadIdentityStatusActive:
		activityResult = model.WorkloadActivityResultAllowed
		auditEvent = model.AuditEventWorkloadIdentityResume
	case model.WorkloadIdentityStatusDegraded:
		auditEvent = model.AuditEventWorkloadIdentityUpdate
	}
	_ = n.app.Srv().Store().WorkloadIdentity().RecordActivity(n.rctx, &model.WorkloadActivityEvent{
		ID:           model.NewId(),
		IdentityID:   identity.ID,
		IdentityName: identity.Name,
		MethodName:   "owner_governance",
		Result:       activityResult,
		Reason:       reason,
		Timestamp:    now,
		Count:        1,
	})
	n.app.WorkloadIdentityAudit(n.rctx, auditEvent, "system", map[string]any{
		"identity_id":   identity.ID,
		"identity_name": identity.Name,
		"prev_status":   string(prevStatus),
		"new_status":    string(newStatus),
		"reason":        reason,
		"active_owners": activeOwners,
		"total_owners":  totalOwners,
	})

	if newStatus != model.WorkloadIdentityStatusDegraded && (newStatus != model.WorkloadIdentityStatusSuspended || identity.SuspendedByAdmin) {
		return
	}

	systemBot, appErr := n.app.GetSystemBot(n.rctx)
	if appErr != nil || systemBot == nil {
		n.rctx.Logger().Warn("Unable to load system bot for workload identity owner notification", mlog.Err(appErr))
		return
	}

	siteURL := ""
	if cfg := n.app.Config(); cfg != nil && cfg.ServiceSettings.SiteURL != nil {
		siteURL = strings.TrimRight(*cfg.ServiceSettings.SiteURL, "/")
	}
	consoleLink := siteURL + "/admin_console/integrations/workload_identities/" + identity.ID

	owners, err := n.app.Srv().Store().WorkloadIdentity().ListOwners(n.rctx, identity.ID)
	if err != nil {
		return
	}

	notified := make(map[string]struct{})
	sendDM := func(userID, message string) {
		if userID == "" || userID == systemBot.UserId {
			return
		}
		if _, seen := notified[userID]; seen {
			return
		}
		notified[userID] = struct{}{}
		ch, chErr := n.app.GetOrCreateDirectChannel(n.rctx, userID, systemBot.UserId)
		if chErr != nil {
			n.rctx.Logger().Warn("Unable to create DM channel for workload identity notification", mlog.String("user_id", userID), mlog.Err(chErr))
			return
		}
		if _, _, pErr := n.app.CreatePost(n.rctx, &model.Post{
			UserId:    systemBot.UserId,
			ChannelId: ch.Id,
			Message:   message,
		}, ch, model.CreatePostFlags{}); pErr != nil {
			n.rctx.Logger().Warn("Unable to send workload identity owner notification", mlog.String("user_id", userID), mlog.Err(pErr))
		}
	}

	if newStatus == model.WorkloadIdentityStatusDegraded {
		msg := fmt.Sprintf(
			":warning: **Workload Identity Warning:** `%s` is now in a **warning (degraded)** state (%s). Please review its owners in Integrations → Workload Identities and assign a replacement owner so it is not suspended.",
			identity.Name, reason,
		)
		for _, o := range owners {
			if u, uErr := n.app.Srv().Store().User().Get(n.rctx, o.UserID); uErr == nil && u != nil && u.DeleteAt == 0 {
				sendDM(u.Id, msg)
			}
		}
		return
	}

	// Suspended due to owner liveness (e.g. all owners deactivated or grace period expired).
	ownerMsg := fmt.Sprintf(
		":no_entry: **Workload Identity Suspended:** `%s` has been automatically **suspended** (%s) and its active credentials have been revoked. Assign an active owner in Integrations → Workload Identities to restore it.",
		identity.Name, reason,
	)
	for _, o := range owners {
		if u, uErr := n.app.Srv().Store().User().Get(n.rctx, o.UserID); uErr == nil && u != nil && u.DeleteAt == 0 {
			sendDM(u.Id, ownerMsg)
		}
	}
	adminMsg := fmt.Sprintf(
		":no_entry: **Workload Identity Suspended:** `%s` has been automatically **suspended** (%s) and its active credentials have been revoked. Assign an active owner in the System Console to restore it.\n\nManage identities: %s",
		identity.Name, reason, consoleLink,
	)
	if admins, aErr := n.app.Srv().Store().User().GetAllProfiles(&model.UserGetOptions{Role: model.SystemAdminRoleId, Active: true, Page: 0, PerPage: 25}); aErr == nil {
		for _, admin := range admins {
			sendDM(admin.Id, adminMsg)
		}
	}
}

type wiAuditLogger struct {
	app  *App
	rctx request.CTX
}

func (l *wiAuditLogger) LogExchange(_ context.Context, identityID, methodID, result, reason, address string) {
	status := model.AuditStatusSuccess
	if result != "allowed" {
		status = model.AuditStatusFail
	}
	rec := l.app.MakeAuditRecord(l.rctx, model.AuditEventWorkloadTokenExchange, status)
	rec.AddMeta("identity_id", identityID)
	if methodID != "" {
		rec.AddMeta("method_id", methodID)
	}
	if reason != "" {
		rec.AddMeta("reason", reason)
	}
	if address != "" {
		rec.AddMeta("remote_address", address)
	}
	l.app.LogAuditRec(l.rctx, rec, nil)
}
