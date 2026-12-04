// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

type causeKind string

const (
	causeKindDelivery causeKind = "delivery"
	causeKindCall     causeKind = "call"
)

// causeClaims is what a cause token carries. PluginID is the only plugin that may use the token.
type causeClaims struct {
	Kind         causeKind `json:"k"`
	ID           string    `json:"i"`
	TraceID      string    `json:"t"`
	Hop          int       `json:"h"`
	PluginID     string    `json:"p"`
	OriginUserID string    `json:"o,omitempty"`
	// ExpiresAt is in Unix milliseconds.
	ExpiresAt int64 `json:"e"`
	// Path lists the links visited so far, for error messages.
	Path []string `json:"a,omitempty"`
}

// causeCodec mints and verifies cause tokens.
type causeCodec interface {
	mint(claims causeClaims) (model.EventCause, error)
	parse(cause model.EventCause) (causeClaims, error)
}

// hmacCauseCodec signs claims as base64url(json) + "." + base64url(HMAC-SHA256). The key is read
// on every use so that it can arrive after the bus is built; without one the codec refuses.
type hmacCauseCodec struct {
	key func() []byte
	now func() time.Time
}

func newHMACCauseCodec(key func() []byte, now func() time.Time) (*hmacCauseCodec, error) {
	if key == nil {
		random := make([]byte, 32)
		if _, err := rand.Read(random); err != nil {
			return nil, fmt.Errorf("failed to generate a cause key: %w", err)
		}
		key = func() []byte { return random }
	}
	return &hmacCauseCodec{key: key, now: now}, nil
}

func (c *hmacCauseCodec) sign(key []byte, payload string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (c *hmacCauseCodec) mint(claims causeClaims) (model.EventCause, error) {
	key := c.key()
	if len(key) == 0 {
		return "", model.ErrEventBusDisabled.Wrapf("the cause key is not available")
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("failed to encode cause claims: %w", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return model.EventCause(payload + "." + c.sign(key, payload)), nil
}

func (c *hmacCauseCodec) parse(cause model.EventCause) (causeClaims, error) {
	key := c.key()
	if len(key) == 0 {
		return causeClaims{}, model.ErrEventBusDisabled.Wrapf("the cause key is not available")
	}
	payload, sig, ok := strings.Cut(string(cause), ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(c.sign(key, payload))) {
		return causeClaims{}, model.ErrEventCauseInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return causeClaims{}, model.ErrEventCauseInvalid
	}
	var claims causeClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return causeClaims{}, model.ErrEventCauseInvalid
	}
	if c.now().UnixMilli() >= claims.ExpiresAt {
		return causeClaims{}, model.ErrEventCauseExpired.Wrapf("%s", pathString(claims.Path))
	}
	return claims, nil
}

func pathString(path []string) string {
	return strings.Join(path, " -> ")
}

// verifyCause parses a token and requires that it is bound to pluginID.
func (b *Bus) verifyCause(pluginID string, cause model.EventCause) (causeClaims, error) {
	claims, err := b.causes.parse(cause)
	if err != nil {
		return causeClaims{}, err
	}
	if claims.PluginID != pluginID {
		return causeClaims{}, model.ErrEventCauseInvalid.Wrapf("the cause belongs to another plugin")
	}
	return claims, nil
}

// refuse records the refusal and returns err.
func (b *Bus) refuse(limit string, err error) error {
	b.metrics.IncrementPluginEventRefusal(limit)
	return err
}

// admitEmit decides whether pluginID may emit event with cause, charges the limits, and returns
// the claims for the envelope. An empty cause starts a new trace, rate-limited per publisher;
// only a plugin granted the right may start it on behalf of a user, and that is audited.
// Delivery and call tokens may both be used to emit.
func (b *Bus) admitEmit(pluginID, event string, cause model.EventCause, opts *model.EmitOptions) (causeClaims, error) {
	link := pluginID + "/" + event

	if cause == "" {
		var originUserID string
		if opts != nil {
			originUserID = opts.OriginUserID
		}
		if originUserID != "" {
			if !b.hooks.CanActOnBehalf(pluginID) {
				return causeClaims{}, b.refuse("origin_user", model.ErrActingUserNotAllowed.Wrapf("%s may not start a chain on behalf of %s", pluginID, originUserID))
			}
			if !model.IsValidId(originUserID) || !b.hooks.UserIsActive(originUserID) {
				return causeClaims{}, b.refuse("origin_user", model.ErrActingUserInvalid.Wrapf("origin user %s", originUserID))
			}
		}
		if !b.rootLimiter.allow(pluginID) {
			return causeClaims{}, b.refuse("root_rate", model.ErrEventRootRateLimited.Wrapf("%s may start at most %.0f traces per second", pluginID, b.limits.RootRate))
		}
		next := causeClaims{TraceID: model.NewId(), PluginID: pluginID, OriginUserID: originUserID, Path: []string{link}}
		b.traces.charge(next.TraceID, b.limits.TraceEmitBudget, b.limits.TokenTTL)
		if originUserID != "" {
			b.hooks.AuditActOnBehalf(pluginID, event, originUserID, next.TraceID)
		}
		return next, nil
	}

	prev, err := b.verifyCause(pluginID, cause)
	if err != nil {
		return causeClaims{}, b.refuse("cause", err)
	}
	path := append(slices.Clone(prev.Path), link)
	if prev.Hop+1 >= b.limits.MaxDepth {
		return causeClaims{}, b.refuse("depth", model.ErrEventDepthExceeded.Wrapf("max depth %d reached: %s", b.limits.MaxDepth, pathString(path)))
	}
	if !b.traces.charge(prev.TraceID, b.limits.TraceEmitBudget, b.limits.TokenTTL) {
		return causeClaims{}, b.refuse("emit_budget", model.ErrEventBudgetExhausted.Wrapf("trace budget of %d emits spent: %s", b.limits.TraceEmitBudget, pathString(path)))
	}
	return causeClaims{
		TraceID:      prev.TraceID,
		Hop:          prev.Hop + 1,
		PluginID:     pluginID,
		OriginUserID: prev.OriginUserID,
		Path:         path,
	}, nil
}

// admitCall decides whether callerID may call target's action with cause, and returns the claims
// of the delivery token it came from, with the call added to the path. Only a delivery token
// bound to the caller is accepted, and each token may make a limited number of calls.
func (b *Bus) admitCall(callerID, targetID, action string, cause model.EventCause) (causeClaims, error) {
	link := callerID + ">" + targetID + "/" + action

	if cause == "" {
		return causeClaims{}, b.refuse("cause_required", model.ErrActionCauseRequired.Wrapf("%s", link))
	}
	prev, err := b.verifyCause(callerID, cause)
	if err != nil {
		return causeClaims{}, b.refuse("cause", err)
	}
	path := append(slices.Clone(prev.Path), link)
	if prev.Kind != causeKindDelivery {
		return causeClaims{}, b.refuse("call_token", model.ErrActionCallTokenNotAllowed.Wrapf("%s", pathString(path)))
	}
	ttl := time.UnixMilli(prev.ExpiresAt).Sub(b.now())
	if !b.calls.charge(prev.ID, b.limits.TokenCallLimit, max(ttl, time.Second)) {
		return causeClaims{}, b.refuse("call_limit", model.ErrActionCallLimitExceeded.Wrapf("delivery token allows %d action calls: %s", b.limits.TokenCallLimit, pathString(path)))
	}
	prev.Path = path
	return prev, nil
}
