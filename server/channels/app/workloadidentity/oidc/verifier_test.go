// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package oidc

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/testissuer"
)

func TestVerifier_Table(t *testing.T) {
	srv, err := testissuer.New()
	require.NoError(t, err)
	defer srv.Close()

	_, err = srv.AddECDSAKey("ec-key-1")
	require.NoError(t, err)

	now := time.Now().Truncate(time.Second)
	issuer := &model.WorkloadIssuer{
		ID:              "iss-1",
		Name:            "Test Issuer",
		Template:        model.WorkloadIssuerTemplateGenericOIDC,
		IssuerURL:       srv.IssuerURL(),
		KeySourceType:   model.WorkloadKeySourceDiscovery,
		AllowedAlgs:     []string{"RS256", "ES256"},
		DefaultAudience: "https://mm.example.com",
		Enabled:         true,
	}

	v := NewVerifier(NewHTTPKeySource(nil), func() time.Time { return now })

	baseClaims := func() jwt.MapClaims {
		return jwt.MapClaims{
			"sub": "repo:mattermost/mattermost:ref:refs/heads/main",
			"aud": "https://mm.example.com",
			"exp": now.Add(5 * time.Minute).Unix(),
			"nbf": now.Add(-10 * time.Second).Unix(),
			"iat": now.Unix(),
			"jti": "tok-123",
		}
	}

	tests := []struct {
		name           string
		mint           func() (string, error)
		expectedAud    string
		wantErr        bool
		wantReasonPart string
		wantTokenID    string
	}{
		{
			name: "valid RS256 token with jti",
			mint: func() (string, error) {
				return srv.MintToken(baseClaims())
			},
			expectedAud: "https://mm.example.com",
			wantErr:     false,
			wantTokenID: "tok-123",
		},
		{
			name: "valid ES256 token without jti falls back to sha256",
			mint: func() (string, error) {
				c := baseClaims()
				delete(c, "jti")
				return srv.MintTokenWithKID("ec-key-1", c)
			},
			expectedAud: "https://mm.example.com",
			wantErr:     false,
		},
		{
			name: "unpublished key signature refused",
			mint: func() (string, error) {
				return srv.MintUnpublishedKeyToken(baseClaims())
			},
			expectedAud:    "https://mm.example.com",
			wantErr:        true,
			wantReasonPart: "signature",
		},
		{
			name: "unknown key ID refused",
			mint: func() (string, error) {
				_, addErr := srv.AddRSAKey("ephemeral-kid")
				if addErr != nil {
					return "", addErr
				}
				tok, mintErr := srv.MintTokenWithKID("ephemeral-kid", baseClaims())
				srv.RemoveKey("ephemeral-kid")
				return tok, mintErr
			},
			expectedAud:    "https://mm.example.com",
			wantErr:        true,
			wantReasonPart: "Signing key not found",
		},
		{
			name: "wrong audience refused",
			mint: func() (string, error) {
				c := baseClaims()
				c["aud"] = "https://other.example.com"
				return srv.MintToken(c)
			},
			expectedAud:    "https://mm.example.com",
			wantErr:        true,
			wantReasonPart: "Audience",
		},
		{
			name: "expired token refused",
			mint: func() (string, error) {
				c := baseClaims()
				c["exp"] = now.Add(-2 * time.Minute).Unix()
				return srv.MintToken(c)
			},
			expectedAud:    "https://mm.example.com",
			wantErr:        true,
			wantReasonPart: "expired",
		},
		{
			name: "not-yet-valid nbf refused",
			mint: func() (string, error) {
				c := baseClaims()
				c["nbf"] = now.Add(2 * time.Minute).Unix()
				return srv.MintToken(c)
			},
			expectedAud:    "https://mm.example.com",
			wantErr:        true,
			wantReasonPart: "not yet valid",
		},
		{
			name: "alg none refused",
			mint: func() (string, error) {
				return srv.MintNoneAlgToken(baseClaims())
			},
			expectedAud:    "https://mm.example.com",
			wantErr:        true,
			wantReasonPart: "not allowed",
		},
		{
			name: "HS256 signed with RSA public key refused",
			mint: func() (string, error) {
				return srv.MintHS256WithPublicKeyToken(baseClaims())
			},
			expectedAud:    "https://mm.example.com",
			wantErr:        true,
			wantReasonPart: "not allowed",
		},
		{
			name: "missing exp refused",
			mint: func() (string, error) {
				c := baseClaims()
				delete(c, "exp")
				return srv.MintToken(c)
			},
			expectedAud:    "https://mm.example.com",
			wantErr:        true,
			wantReasonPart: "exp",
		},
		{
			name: "missing sub refused",
			mint: func() (string, error) {
				c := baseClaims()
				delete(c, "sub")
				return srv.MintToken(c)
			},
			expectedAud:    "https://mm.example.com",
			wantErr:        true,
			wantReasonPart: "subject",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := tc.mint()
			require.NoError(t, err)

			got, err := v.Verify(context.Background(), raw, issuer, tc.expectedAud)
			if tc.wantErr {
				require.Error(t, err)
				var ve *VerifyError
				require.ErrorAs(t, err, &ve)
				assert.Contains(t, ve.Reason, tc.wantReasonPart)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, issuer.IssuerURL, got.Issuer)
			assert.Equal(t, "repo:mattermost/mattermost:ref:refs/heads/main", got.Subject)
			assert.Equal(t, now, got.IssuedAt)
			if tc.wantTokenID != "" {
				assert.Equal(t, tc.wantTokenID, got.TokenID)
			} else {
				assert.Contains(t, got.TokenID, "sha256:")
			}
		})
	}
}

func TestUploadedJWKSAndDiagnose(t *testing.T) {
	srv, err := testissuer.New()
	require.NoError(t, err)
	defer srv.Close()

	_, err = srv.AddECDSAKey("k8s-ec")
	require.NoError(t, err)
	jwksJSON, err := srv.JWKSJSON()
	require.NoError(t, err)

	now := time.Now().Truncate(time.Second)
	issuer := &model.WorkloadIssuer{
		ID:              "iss-k8s",
		Name:            "K8s",
		Template:        model.WorkloadIssuerTemplateKubernetes,
		IssuerURL:       "https://kubernetes.default.svc.cluster.local",
		KeySourceType:   model.WorkloadKeySourceUploaded,
		UploadedJWKS:    string(jwksJSON),
		AllowedAlgs:     []string{"ES256"},
		DefaultAudience: "https://mm.example.com",
		Enabled:         true,
	}

	ks := NewHTTPKeySource(nil)
	count, err := ks.TestConnection(context.Background(), issuer)
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	tok, err := srv.MintTokenWithKID("k8s-ec", jwt.MapClaims{
		"iss": issuer.IssuerURL,
		"sub": "system:serviceaccount:ci:deployer",
		"aud": "https://mm.example.com",
		"iat": now.Unix(),
		"exp": now.Add(5 * time.Minute).Unix(),
	})
	require.NoError(t, err)

	v := NewVerifier(ks, func() time.Time { return now })
	cfg := &model.WorkloadOIDCMethodConfig{
		IssuerID:     issuer.ID,
		SubjectMatch: model.WorkloadSubjectMatchExact,
		SubjectValue: "system:serviceaccount:ci:deployer",
		Audience:     "https://mm.example.com",
	}
	checks := v.Diagnose(context.Background(), tok, issuer, "https://mm.example.com", cfg)
	assert.True(t, ChecksPassed(checks))

	// Excessive external JWT lifetime (48h > 24h cap) must be refused by both Verify and Diagnose.
	longTok, err := srv.MintTokenWithKID("k8s-ec", jwt.MapClaims{
		"iss": issuer.IssuerURL,
		"sub": "system:serviceaccount:ci:deployer",
		"aud": "https://mm.example.com",
		"iat": now.Unix(),
		"exp": now.Add(48 * time.Hour).Unix(),
	})
	require.NoError(t, err)
	_, verr := v.Verify(context.Background(), longTok, issuer, "https://mm.example.com")
	require.Error(t, verr)
	var ve *VerifyError
	require.ErrorAs(t, verr, &ve)
	assert.Contains(t, ve.Reason, "lifetime")
	longChecks := v.Diagnose(context.Background(), longTok, issuer, "https://mm.example.com", cfg)
	assert.False(t, ChecksPassed(longChecks))
}

func TestVerifierHardening(t *testing.T) {
	srv, err := testissuer.New()
	require.NoError(t, err)
	defer srv.Close()

	_, err = srv.AddECDSAKey("ec-1")
	require.NoError(t, err)
	jwksJSON, err := srv.JWKSJSON()
	require.NoError(t, err)

	now := time.Now().Truncate(time.Second)
	issuer := &model.WorkloadIssuer{
		ID:            "iss-hard",
		Name:          "Hardened",
		IssuerURL:     "https://idp.example.com",
		KeySourceType: model.WorkloadKeySourceUploaded,
		UploadedJWKS:  string(jwksJSON),
		AllowedAlgs:   []string{"ES256"},
		Enabled:       true,
	}
	ks := NewHTTPKeySource(nil)
	v := NewVerifier(ks, func() time.Time { return now })

	// 1. Future iat + exp > 24h from now must be refused (blocks future-iat lifetime bypass).
	futureTok, err := srv.MintTokenWithKID("ec-1", jwt.MapClaims{
		"iss": issuer.IssuerURL,
		"sub": "svc:a",
		"aud": "https://mm.example.com",
		"iat": now.Add(365 * 24 * time.Hour).Unix(),
		"exp": now.Add(365*24*time.Hour + time.Hour).Unix(),
	})
	require.NoError(t, err)
	_, err = v.Verify(context.Background(), futureTok, issuer, "https://mm.example.com")
	require.Error(t, err)

	// 2. Discovery jwks_uri scheme validation.
	assert.True(t, isValidJWKSURL("https://idp.example.com", "https://idp.example.com/jwks"))
	assert.False(t, isValidJWKSURL("https://idp.example.com", "http://idp.example.com/jwks"))
	assert.True(t, isValidJWKSURL("http://127.0.0.1:9999", "http://127.0.0.1:9999/jwks"))

	// 3. Mixed JWKS skips unsupported individual keys while keeping valid signing keys.
	mixedJWKS := `{"keys":[{"kty":"oct","kid":"sym","k":"abc"},{"kty":"RSA","kid":"tiny","n":"AQAB","e":"AQAB"},` + string(jwksJSON)[len(`{"keys":[`):]
	parsed, err := parseJWKS([]byte(mixedJWKS))
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(parsed.keys), 1)

	// 4. Unsaved draft issuer (ID == "") is never inserted into HTTPKeySource.cache.
	draft := *issuer
	draft.ID = ""
	n, err := ks.TestConnection(context.Background(), &draft)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	ks.mu.RLock()
	_, cached := ks.cache[""]
	ks.mu.RUnlock()
	assert.False(t, cached)
}
