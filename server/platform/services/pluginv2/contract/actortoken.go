// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

var (
	ErrActorTokenRequired    = errors.New("contract: actor token required")
	ErrActorTokenMalformed   = errors.New("contract: actor token malformed")
	ErrActorTokenInvalidSig  = errors.New("contract: actor token signature invalid")
	ErrActorTokenExpired     = errors.New("contract: actor token expired")
	ErrActorTokenPluginMatch = errors.New("contract: actor token not minted for this plugin")
)

// ActorClaims binds a Core-minted actor token to a specific plugin, acting user, request, and expiry.
type ActorClaims struct {
	KeyID        string   `json:"kid"`
	PluginID     string   `json:"pid"`
	ActingUserID string   `json:"uid"`
	SessionID    string   `json:"sid,omitempty"`
	RequestID    string   `json:"rid,omitempty"`
	Scopes       []string `json:"scp,omitempty"`
	ExpiresAt    int64    `json:"exp"`
}

// ActorTokenAuthority mints and verifies Core-signed actor tokens using cluster-shared
// rotating HMAC-SHA256 keys so a plugin can never spoof acting_user_id.
type ActorTokenAuthority struct {
	mu       sync.RWMutex
	activeID string
	keys     map[string][]byte
	nowFn    func() time.Time
}

func NewActorTokenAuthority(initialKeyID string, initialSecret []byte) *ActorTokenAuthority {
	if len(initialSecret) == 0 {
		initialSecret = make([]byte, 32)
		_, _ = rand.Read(initialSecret)
	}
	return &ActorTokenAuthority{
		activeID: initialKeyID,
		keys:     map[string][]byte{initialKeyID: append([]byte(nil), initialSecret...)},
		nowFn:    time.Now,
	}
}

// RotateKey adds a new active signing key while keeping the prior key valid for in-flight tokens.
func (a *ActorTokenAuthority) RotateKey(newKeyID string, secret []byte) {
	a.mu.Lock()
	a.keys[newKeyID] = append([]byte(nil), secret...)
	a.activeID = newKeyID
	a.mu.Unlock()
}

func (a *ActorTokenAuthority) Mint(pluginID, actingUserID, sessionID string, scopes []string, ttl time.Duration) (string, error) {
	return a.MintWithRequestID(pluginID, actingUserID, sessionID, "", scopes, ttl)
}

// MintWithRequestID mints a Core-signed actor token bound to (pluginID, actingUserID, requestID, exp).
func (a *ActorTokenAuthority) MintWithRequestID(pluginID, actingUserID, sessionID, requestID string, scopes []string, ttl time.Duration) (string, error) {
	a.mu.RLock()
	kid := a.activeID
	key := a.keys[kid]
	now := a.nowFn()
	a.mu.RUnlock()

	claims := ActorClaims{
		KeyID:        kid,
		PluginID:     pluginID,
		ActingUserID: actingUserID,
		SessionID:    sessionID,
		RequestID:    requestID,
		Scopes:       scopes,
		ExpiresAt:    now.Add(ttl).Unix(),
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	sig := computeHMAC(key, payload)
	return payload + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Verify validates signature, expiration, and exact plugin binding.
func (a *ActorTokenAuthority) Verify(token, expectedPluginID string) (*ActorClaims, error) {
	payload, sigB64, ok := strings.Cut(token, ".")
	if !ok || payload == "" || sigB64 == "" {
		return nil, ErrActorTokenMalformed
	}
	rawClaims, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil, ErrActorTokenMalformed
	}
	var claims ActorClaims
	if err := json.Unmarshal(rawClaims, &claims); err != nil {
		return nil, ErrActorTokenMalformed
	}
	gotSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, ErrActorTokenMalformed
	}

	a.mu.RLock()
	key, exists := a.keys[claims.KeyID]
	now := a.nowFn()
	a.mu.RUnlock()
	if !exists {
		return nil, ErrActorTokenInvalidSig
	}
	wantSig := computeHMAC(key, payload)
	if !hmac.Equal(gotSig, wantSig) {
		return nil, ErrActorTokenInvalidSig
	}
	if now.Unix() >= claims.ExpiresAt {
		return nil, ErrActorTokenExpired
	}
	if expectedPluginID != "" && claims.PluginID != expectedPluginID {
		return nil, ErrActorTokenPluginMatch
	}
	return &claims, nil
}

func computeHMAC(key []byte, payload string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}
