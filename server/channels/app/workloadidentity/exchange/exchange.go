// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package exchange

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/oidc"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/policy"
)

const (
	GrantTypeTokenExchange     = "urn:ietf:params:oauth:grant-type:token-exchange"
	GrantTypeClientCredentials = "client_credentials"
	TokenTypeJWT               = "urn:ietf:params:oauth:token-type:jwt"
	IssuedTokenTypeAccess      = "urn:ietf:params:oauth:token-type:access_token"

	DefaultTokenLifetime = 15 * time.Minute
	MaxTokenLifetime     = 1 * time.Hour
	MinTokenLifetime     = 15 * time.Second

	// ActivityGroupWindow is how long repeated calls to one target share an activity row.
	ActivityGroupWindow = 10 * time.Minute
)

// ErrInvalidGrant is the single opaque error returned to callers on every refusal.
var ErrInvalidGrant = errors.New("invalid_grant")

type IssuedBotCredential struct {
	TokenID string
	Token   string
}

type TokenIssuer interface {
	IssueBotToken(ctx context.Context, identityID, botUserID, description string, expiresAtMillis int64) (*IssuedBotCredential, error)
	RevokeBotToken(ctx context.Context, tokenID string) error
	RevokeBotSessions(ctx context.Context, botUserID string) error
}

type AuditLogger interface {
	LogExchange(ctx context.Context, identityID, methodID, result, reason, address string)
}

type Request struct {
	ClientID         string
	ClientSecret     string
	SubjectToken     string
	SubjectTokenType string
	GrantType        string
	RemoteAddress    string
}

type Response struct {
	AccessToken     string `json:"access_token"`
	IssuedTokenType string `json:"issued_token_type"`
	TokenType       string `json:"token_type"`
	ExpiresIn       int64  `json:"expires_in"`
}

type Service struct {
	issuers     IssuerStore
	identities  IdentityStore
	methods     MethodStore
	bindings    BindingStore
	tokens      IssuedTokenStore
	activity    ActivityStore
	replay      ReplayStore
	policies    PolicyStore
	owners      OwnerDirectory
	verifier    *oidc.Verifier
	tokenIssuer TokenIssuer
	audit       AuditLogger
	notifier    StatusNotifier
	clock       Clock
}

type Config struct {
	Issuers     IssuerStore
	Identities  IdentityStore
	Methods     MethodStore
	Bindings    BindingStore
	Tokens      IssuedTokenStore
	Activity    ActivityStore
	Replay      ReplayStore
	Policies    PolicyStore
	Owners      OwnerDirectory
	Verifier    *oidc.Verifier
	TokenIssuer TokenIssuer
	Audit       AuditLogger
	Notifier    StatusNotifier
	Clock       Clock
}

func NewService(cfg Config) *Service {
	clk := cfg.Clock
	if clk == nil {
		clk = RealClock{}
	}
	return &Service{
		issuers:     cfg.Issuers,
		identities:  cfg.Identities,
		methods:     cfg.Methods,
		bindings:    cfg.Bindings,
		tokens:      cfg.Tokens,
		activity:    cfg.Activity,
		replay:      cfg.Replay,
		policies:    cfg.Policies,
		owners:      cfg.Owners,
		verifier:    cfg.Verifier,
		tokenIssuer: cfg.TokenIssuer,
		audit:       cfg.Audit,
		notifier:    cfg.Notifier,
		clock:       clk,
	}
}

// Exchange implements RFC 8693 token exchange (OIDC JWT) and OAuth2 client_credentials exchange.
func (s *Service) Exchange(ctx context.Context, req Request) (*Response, error) {
	if req.GrantType == GrantTypeClientCredentials {
		return s.exchangeClientCredentials(ctx, req)
	}

	// Reject malformed/unattributed token requests without writing unauthenticated rows to wi_activity_events.
	if req.GrantType != GrantTypeTokenExchange || req.SubjectTokenType != TokenTypeJWT || req.ClientID == "" || req.SubjectToken == "" {
		return nil, ErrInvalidGrant
	}
	if _, err := s.identities.GetIdentity(ctx, req.ClientID); err != nil {
		return nil, ErrInvalidGrant
	}

	a := s.newAttempt(model.TargetKindBotLogin, req.ClientID, req.RemoteAddress, false)

	adm, ref := s.admit(ctx, a, req.ClientID, model.TargetKindBotLogin)
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}
	identity := adm.identity
	if identity.BotUserID == "" {
		return nil, a.refuse(ctx, refusal{reason: "Workload identity has no bot account"})
	}
	botBinding, ref := s.enabledBinding(ctx, identity.ID, model.TargetKindBotLogin, "No enabled bot login target binding")
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}
	if len(botBinding.Constraints.AllowedMethodTypes) > 0 && !slices.Contains(botBinding.Constraints.AllowedMethodTypes, model.WorkloadAuthMethodOIDCFederation) {
		return nil, a.refuse(ctx, refusal{reason: "Authentication method type is not allowed for this target binding"})
	}
	a.event.TargetRef = botBinding.TargetRef

	pr, ref := s.checkToken(ctx, a, adm, req.SubjectToken, model.TargetKindBotLogin)
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}
	if err := s.persistPins(ctx, pr); err != nil {
		return nil, a.refuse(ctx, refusal{reason: "Failed to persist pinned immutable IDs", methodID: pr.method.ID})
	}

	// Single use: each external token exchanges at most once.
	ttl := max(pr.verified.ExpiresAt.Sub(a.now)+oidc.DefaultClockSkew, time.Minute)
	claimed, err := s.replay.Claim(ctx, pr.issuer.ID, pr.verified.TokenID, ttl)
	if err != nil {
		return nil, a.refuse(ctx, refusal{reason: "Replay store unavailable", methodID: pr.method.ID})
	}
	if !claimed {
		return nil, a.refuse(ctx, refusal{reason: "Token already used", methodID: pr.method.ID})
	}

	lifetime := tokenLifetime(adm.policy, botBinding.Constraints.MaxTokenLifetimeSecs)
	expiresAtMs := a.now.Add(lifetime).UnixMilli()
	cred, err := s.tokenIssuer.IssueBotToken(ctx, identity.ID, identity.BotUserID, fmt.Sprintf("workload:%s:%s", identity.ID, pr.method.ID), expiresAtMs)
	if err != nil {
		return nil, a.refuse(ctx, refusal{reason: "Failed to issue bot credential", methodID: pr.method.ID})
	}

	issued := &model.WorkloadIssuedToken{
		ID:              model.NewId(),
		IdentityID:      identity.ID,
		MethodID:        pr.method.ID,
		TargetBindingID: botBinding.ID,
		ExternalTokenID: cred.TokenID,
		BotUserID:       identity.BotUserID,
		IssuedAt:        a.nowMs(),
		ExpiresAt:       expiresAtMs,
	}
	if err := s.tokens.CreateIssuedToken(ctx, issued); err != nil {
		_ = s.tokenIssuer.RevokeBotToken(ctx, cred.TokenID)
		return nil, a.refuse(ctx, refusal{reason: "Failed to record issued token", methodID: pr.method.ID})
	}

	s.noteUse(ctx, identity, pr, req.RemoteAddress)
	a.allow(ctx)

	return &Response{
		AccessToken:     cred.Token,
		IssuedTokenType: IssuedTokenTypeAccess,
		TokenType:       "Bearer",
		ExpiresIn:       int64(lifetime.Seconds()),
	}, nil
}

func (s *Service) exchangeClientCredentials(ctx context.Context, req Request) (*Response, error) {
	if req.ClientID == "" || req.ClientSecret == "" {
		return nil, ErrInvalidGrant
	}

	method, err := s.methods.GetMethodByClientID(ctx, req.ClientID)
	if err != nil || method == nil || method.ClientCredentialsConfig == nil {
		// Do not persist unauthenticated unknown client_id rows into wi_activity_events.
		return nil, ErrInvalidGrant
	}
	a := s.newAttempt(model.TargetKindBotLogin, method.IdentityID, req.RemoteAddress, false)
	a.event.MethodID = method.ID
	a.event.MethodName = method.Name
	a.event.IdentityID = method.IdentityID

	if !method.Enabled {
		return nil, a.refuse(ctx, refusal{reason: "Authentication method is disabled", methodID: method.ID})
	}
	if method.ExpiresAt > 0 && method.ExpiresAt <= a.nowMs() {
		return nil, a.refuse(ctx, refusal{reason: "Authentication method has expired", methodID: method.ID})
	}

	cfg := method.ClientCredentialsConfig
	secretMatch := verifyClientSecret(cfg.SecretHash, req.ClientSecret)
	if !secretMatch && cfg.PreviousSecretHash != "" && cfg.PreviousSecretExpiresAt > a.nowMs() {
		secretMatch = verifyClientSecret(cfg.PreviousSecretHash, req.ClientSecret)
	}
	if !secretMatch {
		return nil, a.refuse(ctx, refusal{reason: "Invalid client_secret", methodID: method.ID})
	}

	adm, ref := s.admit(ctx, a, method.IdentityID, model.TargetKindBotLogin)
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}
	identity := adm.identity
	if identity.BotUserID == "" {
		return nil, a.refuse(ctx, refusal{reason: "Workload identity has no bot account", methodID: method.ID})
	}
	botBinding, ref := s.enabledBinding(ctx, identity.ID, model.TargetKindBotLogin, "No enabled bot login target binding")
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}
	if len(botBinding.Constraints.AllowedMethodTypes) > 0 && !slices.Contains(botBinding.Constraints.AllowedMethodTypes, model.WorkloadAuthMethodClientCredentials) {
		return nil, a.refuse(ctx, refusal{reason: "Authentication method type is not allowed for this target binding", methodID: method.ID})
	}
	a.event.TargetRef = botBinding.TargetRef
	a.event.SubjectTruncated = model.TruncateWorkloadSubject("client:" + req.ClientID)

	live, lerr := s.tokens.ListActiveTokensByIdentity(ctx, identity.ID, a.nowMs())
	if lerr != nil {
		return nil, a.refuse(ctx, refusal{reason: "Failed to count live tokens", methodID: method.ID})
	}
	activeTokensCount := len(live)

	credCreatedAt := method.CreatedAt
	if cfg.PreviousSecretHash != "" && method.UpdatedAt > credCreatedAt {
		credCreatedAt = method.UpdatedAt
	}
	subj := policy.Subject{
		Identity:                  identity,
		Method:                    method,
		TargetKind:                model.TargetKindBotLogin,
		Address:                   req.RemoteAddress,
		NowMillis:                 a.nowMs(),
		ActiveTokens:              activeTokensCount,
		StaticCredentialCreatedAt: credCreatedAt,
	}
	for _, rp := range adm.reportPolicies {
		rdec := policy.Evaluate(rp, subj)
		if rdec.ReportOnlyRefusal() {
			a.event.PolicyID = rdec.PolicyID
			a.event.PolicyName = rdec.PolicyName
			a.event.ReportOnlyResult = "would_refuse"
			a.event.ReportOnlyReason = rdec.Reason()
			break
		}
	}
	if adm.policy != nil {
		dec := policy.Evaluate(adm.policy, subj)
		if a.event.ReportOnlyResult == "" {
			a.event.PolicyID = dec.PolicyID
			a.event.PolicyName = dec.PolicyName
		}
		if dec.Enforced() {
			a.event.PolicyID = dec.PolicyID
			a.event.PolicyName = dec.PolicyName
			return nil, a.refuse(ctx, refusal{reason: dec.Reason(), methodID: method.ID})
		}
	}

	lifetime := tokenLifetime(adm.policy, botBinding.Constraints.MaxTokenLifetimeSecs)
	expiresAtMs := a.now.Add(lifetime).UnixMilli()
	cred, err := s.tokenIssuer.IssueBotToken(ctx, identity.ID, identity.BotUserID, fmt.Sprintf("workload:%s:%s", identity.ID, method.ID), expiresAtMs)
	if err != nil {
		return nil, a.refuse(ctx, refusal{reason: "Failed to issue bot credential", methodID: method.ID})
	}

	issued := &model.WorkloadIssuedToken{
		ID:              model.NewId(),
		IdentityID:      identity.ID,
		MethodID:        method.ID,
		TargetBindingID: botBinding.ID,
		ExternalTokenID: cred.TokenID,
		BotUserID:       identity.BotUserID,
		IssuedAt:        a.nowMs(),
		ExpiresAt:       expiresAtMs,
	}
	if err := s.tokens.CreateIssuedToken(ctx, issued); err != nil {
		_ = s.tokenIssuer.RevokeBotToken(ctx, cred.TokenID)
		return nil, a.refuse(ctx, refusal{reason: "Failed to record issued token", methodID: method.ID})
	}

	_ = s.methods.RecordMethodUse(ctx, method.ID, a.nowMs(), req.RemoteAddress)
	s.recordIdentityAuthenticated(ctx, identity, a.nowMs())
	a.allow(ctx)

	return &Response{
		AccessToken:     cred.Token,
		IssuedTokenType: IssuedTokenTypeAccess,
		TokenType:       "Bearer",
		ExpiresIn:       int64(lifetime.Seconds()),
	}, nil
}

func verifyClientSecret(storedHash, candidate string) bool {
	if storedHash == "" || candidate == "" {
		return false
	}
	if hexDigest, ok := strings.CutPrefix(storedHash, "sha256:"); ok {
		sum := sha256.Sum256([]byte(candidate))
		actual := hex.EncodeToString(sum[:])
		return subtle.ConstantTimeCompare([]byte(hexDigest), []byte(actual)) == 1
	}
	return bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(candidate)) == nil
}

// enabledBinding returns the identity's first enabled binding of a kind.
func (s *Service) enabledBinding(ctx context.Context, identityID string, kind model.TargetKind, missing string) (*model.WorkloadTargetBinding, *refusal) {
	bindings, err := s.bindings.ListBindingsByIdentity(ctx, identityID)
	if err != nil {
		return nil, &refusal{reason: "Failed to load target bindings"}
	}
	for _, b := range bindings {
		if b.Enabled && b.Kind == kind {
			return b, nil
		}
	}
	return nil, &refusal{reason: missing}
}

// noteUse records that a verified method was used, and when the identity last authenticated.
func (s *Service) noteUse(ctx context.Context, identity *model.WorkloadIdentity, pr *proof, address string) {
	_ = s.methods.RecordMethodUse(ctx, pr.method.ID, pr.nowMs, address)
	s.recordIdentityAuthenticated(ctx, identity, pr.nowMs)
}

func (s *Service) recordIdentityAuthenticated(ctx context.Context, identity *model.WorkloadIdentity, nowMs int64) {
	identity.LastAuthenticated = nowMs
	identity.UpdatedAt = nowMs
	if pu, ok := s.identities.(identityPartialUpdater); ok {
		_ = pu.RecordIdentityAuthenticated(ctx, identity.ID, nowMs)
		return
	}
	_ = s.identities.UpdateIdentity(ctx, identity)
}

// tokenLifetime is the policy default, capped by the policy maximum, the binding's own cap, and the global limits.
func tokenLifetime(p *model.WorkloadPolicy, bindingCapSecs int) time.Duration {
	lifetime := DefaultTokenLifetime
	if p != nil {
		lifetime = time.Duration(policy.Lifetime(p, bindingCapSecs)) * time.Second
	} else if bindingCapSecs > 0 {
		lifetime = min(lifetime, time.Duration(bindingCapSecs)*time.Second)
	}
	lifetime = min(lifetime, MaxTokenLifetime)
	return max(lifetime, MinTokenLifetime)
}
