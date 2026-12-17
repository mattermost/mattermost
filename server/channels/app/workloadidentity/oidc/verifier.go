// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package oidc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/sync/singleflight"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/trust"
)

const (
	DefaultClockSkew              = 60 * time.Second
	DefaultMaxExternalJWTLifetime = 24 * time.Hour
	maxDiscoverySize              = 1 << 20 // 1 MiB
	defaultJWKSTTL                = 5 * time.Minute
	kidRefreshCooldown            = 30 * time.Second
)

var allowedAsymmetricAlgs = map[string]bool{
	"RS256": true, "RS384": true, "RS512": true,
	"PS256": true, "PS384": true, "PS512": true,
	"ES256": true, "ES384": true, "ES512": true,
	"EdDSA": true,
}

type VerifyError struct {
	Reason string
	Err    error
}

func (e *VerifyError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Reason, e.Err)
	}
	return e.Reason
}

func (e *VerifyError) Unwrap() error { return e.Err }

type VerifiedToken struct {
	Issuer    string
	Subject   string
	Audience  []string
	TokenID   string // jti if present, else sha256(rawToken)
	IssuedAt  time.Time
	ExpiresAt time.Time
	Claims    map[string]any
}

type KeySource interface {
	GetKeyfunc(ctx context.Context, issuer *model.WorkloadIssuer) (jwt.Keyfunc, error)
	TestConnection(ctx context.Context, issuer *model.WorkloadIssuer) (int, error)
}

type HTTPClientFactory func() *http.Client

type cachedJWKS struct {
	set       *parsedJWKS
	fetchedAt time.Time
	updatedAt int64
}

type HTTPKeySource struct {
	clientFactory HTTPClientFactory
	cacheTTL      time.Duration

	mu             sync.RWMutex
	cache          map[string]*cachedJWKS
	refreshAttempt map[string]time.Time
	sf             singleflight.Group
}

func NewHTTPKeySource(factory HTTPClientFactory) *HTTPKeySource {
	if factory == nil {
		factory = func() *http.Client { return &http.Client{Timeout: 10 * time.Second} }
	}
	return &HTTPKeySource{
		clientFactory:  factory,
		cacheTTL:       defaultJWKSTTL,
		cache:          make(map[string]*cachedJWKS),
		refreshAttempt: make(map[string]time.Time),
	}
}

func (s *HTTPKeySource) Invalidate(issuerID string) {
	s.mu.Lock()
	delete(s.cache, issuerID)
	delete(s.refreshAttempt, issuerID)
	s.mu.Unlock()
}

func (s *HTTPKeySource) fetchJWKSBytes(ctx context.Context, issuer *model.WorkloadIssuer) ([]byte, error) {
	if issuer.KeySourceType == model.WorkloadKeySourceUploaded {
		if strings.TrimSpace(issuer.UploadedJWKS) == "" {
			return nil, &VerifyError{Reason: "Uploaded signing keys are empty"}
		}
		return []byte(issuer.UploadedJWKS), nil
	}

	client := s.clientFactory()
	jwksURL := issuer.JWKSURL

	if issuer.KeySourceType == model.WorkloadKeySourceDiscovery || jwksURL == "" {
		discoveryURL := strings.TrimRight(issuer.IssuerURL, "/") + "/.well-known/openid-configuration"
		body, err := httpGetLimited(ctx, client, discoveryURL)
		if err != nil {
			return nil, &VerifyError{Reason: "Could not fetch discovery document", Err: err}
		}
		var doc struct {
			Issuer  string `json:"issuer"`
			JWKSURI string `json:"jwks_uri"`
		}
		if err := json.Unmarshal(body, &doc); err != nil || doc.JWKSURI == "" {
			return nil, &VerifyError{Reason: "Discovery document missing jwks_uri", Err: err}
		}
		if doc.Issuer != "" && strings.TrimRight(doc.Issuer, "/") != strings.TrimRight(issuer.IssuerURL, "/") {
			return nil, &VerifyError{Reason: "Discovery document issuer does not match configured issuer URL"}
		}
		if !isValidJWKSURL(issuer.IssuerURL, doc.JWKSURI) {
			return nil, &VerifyError{Reason: "Discovery document jwks_uri has an invalid scheme"}
		}
		jwksURL = doc.JWKSURI
	}

	jwksBytes, err := httpGetLimited(ctx, client, jwksURL)
	if err != nil {
		return nil, &VerifyError{Reason: "Could not fetch signing keys", Err: err}
	}
	return jwksBytes, nil
}

func isValidJWKSURL(issuerURL, jwksURL string) bool {
	ju, err := url.Parse(jwksURL)
	if err != nil || ju.Host == "" {
		return false
	}
	if ju.Scheme == "https" {
		return true
	}
	if ju.Scheme == "http" {
		iu, ierr := url.Parse(issuerURL)
		return ierr == nil && iu.Scheme == "http"
	}
	return false
}

func (s *HTTPKeySource) getParsedJWKS(ctx context.Context, issuer *model.WorkloadIssuer, forceRefresh bool) (*parsedJWKS, error) {
	// Never cache unsaved draft issuers (e.g. from POST /issuers/test) to prevent unbounded map growth.
	if issuer.ID == "" {
		jwksBytes, err := s.fetchJWKSBytes(ctx, issuer)
		if err != nil {
			return nil, err
		}
		parsed, err := parseJWKS(jwksBytes)
		if err != nil {
			return nil, &VerifyError{Reason: "Invalid JWKS document", Err: err}
		}
		return parsed, nil
	}

	cacheKey := issuer.ID
	if !forceRefresh {
		s.mu.RLock()
		entry := s.cache[cacheKey]
		s.mu.RUnlock()
		if entry != nil && entry.updatedAt == issuer.UpdatedAt && time.Since(entry.fetchedAt) < s.cacheTTL {
			return entry.set, nil
		}
	}

	v, err, _ := s.sf.Do(cacheKey, func() (any, error) {
		jwksBytes, err := s.fetchJWKSBytes(ctx, issuer)
		if err != nil {
			return nil, err
		}
		parsed, err := parseJWKS(jwksBytes)
		if err != nil {
			return nil, &VerifyError{Reason: "Invalid JWKS document", Err: err}
		}
		s.mu.Lock()
		s.cache[cacheKey] = &cachedJWKS{
			set:       parsed,
			fetchedAt: time.Now(),
			updatedAt: issuer.UpdatedAt,
		}
		s.mu.Unlock()
		return parsed, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*parsedJWKS), nil
}

func (s *HTTPKeySource) GetKeyfunc(ctx context.Context, issuer *model.WorkloadIssuer) (jwt.Keyfunc, error) {
	parsed, err := s.getParsedJWKS(ctx, issuer, false)
	if err != nil {
		return nil, err
	}
	return func(tok *jwt.Token) (any, error) {
		key, kerr := parsed.keyfunc(tok)
		if kerr == nil || issuer.KeySourceType == model.WorkloadKeySourceUploaded {
			return key, kerr
		}
		// Refresh once on an unknown kid if the per-issuer cooldown has elapsed (handles key rotation
		// while preventing forged-kid traffic from amplifying outbound JWKS fetches).
		cacheKey := issuer.ID
		if cacheKey == "" {
			cacheKey = issuer.IssuerURL + "|" + string(issuer.KeySourceType)
		}
		now := time.Now()
		s.mu.Lock()
		entry := s.cache[cacheKey]
		lastAttempt := s.refreshAttempt[cacheKey]
		if (entry != nil && now.Sub(entry.fetchedAt) < kidRefreshCooldown) || (!lastAttempt.IsZero() && now.Sub(lastAttempt) < kidRefreshCooldown) {
			s.mu.Unlock()
			return nil, kerr
		}
		s.refreshAttempt[cacheKey] = now
		s.mu.Unlock()
		refreshed, rerr := s.getParsedJWKS(ctx, issuer, true)
		if rerr != nil {
			return nil, kerr
		}
		return refreshed.keyfunc(tok)
	}, nil
}

func (s *HTTPKeySource) TestConnection(ctx context.Context, issuer *model.WorkloadIssuer) (int, error) {
	parsed, err := s.getParsedJWKS(ctx, issuer, true)
	if err != nil {
		return 0, err
	}
	return len(parsed.keys), nil
}

func httpGetLimited(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxDiscoverySize))
}

// ParseUnverifiedIssuer extracts the iss claim without trusting the token.
func ParseUnverifiedIssuer(rawToken string) (string, error) {
	parser := jwt.NewParser()
	claims := jwt.MapClaims{}
	if _, _, err := parser.ParseUnverified(rawToken, claims); err != nil {
		return "", &VerifyError{Reason: "Malformed JWT", Err: err}
	}
	iss, _ := claims["iss"].(string)
	if iss == "" {
		return "", &VerifyError{Reason: "Token missing issuer"}
	}
	return iss, nil
}

type Verifier struct {
	keySource        KeySource
	nowFunc          func() time.Time
	clockSkew        time.Duration
	maxTokenLifetime time.Duration
}

func NewVerifier(ks KeySource, nowFunc func() time.Time) *Verifier {
	if nowFunc == nil {
		nowFunc = time.Now
	}
	return &Verifier{
		keySource:        ks,
		nowFunc:          nowFunc,
		clockSkew:        DefaultClockSkew,
		maxTokenLifetime: DefaultMaxExternalJWTLifetime,
	}
}

func (v *Verifier) Verify(ctx context.Context, rawToken string, issuer *model.WorkloadIssuer, expectedAudience string) (*VerifiedToken, error) {
	return v.VerifyWithAudienceRule(ctx, rawToken, issuer, trust.AudienceRule{
		Match:  model.WorkloadAudienceMatchExact,
		Values: []string{expectedAudience},
	})
}

func (v *Verifier) VerifyWithAudienceRule(ctx context.Context, rawToken string, issuer *model.WorkloadIssuer, audRule trust.AudienceRule) (*VerifiedToken, error) {
	if issuer == nil || !issuer.Enabled {
		return nil, &VerifyError{Reason: "Issuer is not enabled"}
	}
	normAud := trust.NormalizeAudienceRule(audRule)
	if len(normAud.Values) == 0 {
		return nil, &VerifyError{Reason: "Audience is required"}
	}

	allowedAlgs := effectiveAllowedAlgs(issuer.AllowedAlgs)

	// Pre-check header algorithm before fetching keys so alg:none / HS* fail fast with a clear reason.
	unverifiedClaims := jwt.MapClaims{}
	unverifiedTok, _, err := jwt.NewParser().ParseUnverified(rawToken, unverifiedClaims)
	if err != nil {
		return nil, &VerifyError{Reason: "Malformed JWT", Err: err}
	}
	alg, _ := unverifiedTok.Header["alg"].(string)
	if !isAllowedAlg(alg, allowedAlgs) {
		return nil, &VerifyError{Reason: fmt.Sprintf("Signing algorithm %q is not allowed", alg)}
	}

	kf, err := v.keySource.GetKeyfunc(ctx, issuer)
	if err != nil {
		return nil, err
	}

	claims := jwt.MapClaims{}
	parser := jwt.NewParser(
		jwt.WithValidMethods(allowedAlgs),
		jwt.WithTimeFunc(v.nowFunc),
		jwt.WithLeeway(v.clockSkew),
		jwt.WithIssuer(issuer.IssuerURL),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)

	_, err = parser.ParseWithClaims(rawToken, claims, kf)
	if err != nil {
		return nil, classifyJWTError(err)
	}

	aud, _ := claims.GetAudience()
	if !normAud.Matches(aud) {
		return nil, &VerifyError{Reason: "Audience does not match", Err: jwt.ErrTokenInvalidAudience}
	}

	if len(issuer.Constraints) > 0 {
		if ok, reason := trust.MatchClaimConditions(issuer.Constraints, claims); !ok {
			return nil, &VerifyError{Reason: reason}
		}
	}

	sub, err := claims.GetSubject()
	if err != nil || strings.TrimSpace(sub) == "" {
		return nil, &VerifyError{Reason: "Token missing subject"}
	}
	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil {
		return nil, &VerifyError{Reason: "Token missing expiry"}
	}
	var issuedAt time.Time
	if iat, iatErr := claims.GetIssuedAt(); iatErr == nil && iat != nil {
		issuedAt = iat.Time
	}
	if v.maxTokenLifetime > 0 {
		if exp.Time.Sub(v.nowFunc()) > v.maxTokenLifetime+v.clockSkew {
			return nil, &VerifyError{Reason: "Token lifetime exceeds maximum allowed"}
		}
		if !issuedAt.IsZero() && exp.Time.Sub(issuedAt) > v.maxTokenLifetime {
			return nil, &VerifyError{Reason: "Token lifetime exceeds maximum allowed"}
		}
	}

	tokenID, _ := claims["jti"].(string)
	if strings.TrimSpace(tokenID) == "" {
		sum := sha256.Sum256([]byte(rawToken))
		tokenID = "sha256:" + hex.EncodeToString(sum[:])
	}

	return &VerifiedToken{
		Issuer:    issuer.IssuerURL,
		Subject:   sub,
		Audience:  aud,
		TokenID:   tokenID,
		IssuedAt:  issuedAt,
		ExpiresAt: exp.Time,
		Claims:    claims,
	}, nil
}

func effectiveAllowedAlgs(configured []string) []string {
	if len(configured) == 0 {
		return []string{"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA"}
	}
	out := make([]string, 0, len(configured))
	for _, a := range configured {
		if allowedAsymmetricAlgs[a] {
			out = append(out, a)
		}
	}
	return out
}

func isAllowedAlg(alg string, allowed []string) bool {
	if !allowedAsymmetricAlgs[alg] {
		return false
	}
	return slices.Contains(allowed, alg)
}

func classifyJWTError(err error) *VerifyError {
	switch {
	case errors.Is(err, jwt.ErrTokenExpired):
		return &VerifyError{Reason: "Token has expired", Err: err}
	case errors.Is(err, jwt.ErrTokenNotValidYet):
		return &VerifyError{Reason: "Token is not yet valid", Err: err}
	case errors.Is(err, jwt.ErrTokenInvalidAudience):
		return &VerifyError{Reason: "Audience does not match", Err: err}
	case errors.Is(err, jwt.ErrTokenInvalidIssuer):
		return &VerifyError{Reason: "Issuer does not match", Err: err}
	case errors.Is(err, jwt.ErrTokenRequiredClaimMissing):
		return &VerifyError{Reason: "Token missing required claim (exp)", Err: err}
	case errors.Is(err, jwt.ErrTokenSignatureInvalid):
		return &VerifyError{Reason: "Token signature is invalid", Err: err}
	case errors.Is(err, jwt.ErrTokenUnverifiable):
		return &VerifyError{Reason: "Signing key not found", Err: err}
	default:
		return &VerifyError{Reason: "Token verification failed", Err: err}
	}
}
