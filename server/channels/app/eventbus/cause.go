// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

type causeKind string

const (
	causeKindDelivery causeKind = "delivery"
	causeKindCall     causeKind = "call"
	// causeKindRoot marks the claims of an action call that starts a new chain. It is never minted.
	causeKindRoot causeKind = "root"
)

// causeTokenVersion prefixes every token, so the format and claims can change later.
const causeTokenVersion = "v1"

// causeClaims is what a cause token carries. PluginID is the only plugin that may use the token.
type causeClaims struct {
	Kind         causeKind `json:"k"`
	ID           string    `json:"i"`
	TraceID      string    `json:"t"`
	Hop          int       `json:"h"`
	PluginID     string    `json:"p"`
	OriginUserID string    `json:"o,omitempty"`
	// OriginBy is the plugin that started the chain on behalf of OriginUserID.
	OriginBy string `json:"ob,omitempty"`
	// ExpiresAt is in Unix milliseconds.
	ExpiresAt int64 `json:"e"`
	// Path lists the links visited so far, for error messages.
	Path []string `json:"a,omitempty"`
}

// causeCodec mints and verifies cause tokens.
type causeCodec interface {
	// ready reports ErrEventCauseKeyUnavailable until tokens can be minted and parsed.
	ready() error
	mint(claims causeClaims) (model.EventCause, error)
	parse(cause model.EventCause) (causeClaims, error)
}

// hmacCauseCodec formats tokens as version "." key ID "." base64url(json) "." base64url(HMAC-SHA256),
// signing everything before the signature. The key ID names the key that signed the token, so the
// key can be rotated later. The key is read on every use so that it can arrive after the bus is
// built; without one the codec refuses.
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

func (c *hmacCauseCodec) ready() error {
	if len(c.key()) == 0 {
		return model.ErrEventCauseKeyUnavailable
	}
	return nil
}

func (c *hmacCauseCodec) sign(key []byte, payload string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// keyID derives a short public identifier from the key.
func keyID(key []byte) string {
	sum := sha256.Sum256(append([]byte("event-cause-key-id:"), key...))
	return base64.RawURLEncoding.EncodeToString(sum[:6])
}

func (c *hmacCauseCodec) mint(claims causeClaims) (model.EventCause, error) {
	key := c.key()
	if len(key) == 0 {
		return "", model.ErrEventCauseKeyUnavailable
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("failed to encode cause claims: %w", err)
	}
	signed := causeTokenVersion + "." + keyID(key) + "." + base64.RawURLEncoding.EncodeToString(raw)
	return model.EventCause(signed + "." + c.sign(key, signed)), nil
}

func (c *hmacCauseCodec) parse(cause model.EventCause) (causeClaims, error) {
	key := c.key()
	if len(key) == 0 {
		return causeClaims{}, model.ErrEventCauseKeyUnavailable
	}
	parts := strings.SplitN(string(cause), ".", 5)
	if len(parts) != 4 || parts[0] != causeTokenVersion {
		return causeClaims{}, model.ErrEventCauseInvalid.Wrapf("unsupported cause format")
	}
	if parts[1] != keyID(key) {
		return causeClaims{}, model.ErrEventCauseInvalid.Wrapf("the cause was signed with another key")
	}
	if !hmac.Equal([]byte(parts[3]), []byte(c.sign(key, strings.Join(parts[:3], ".")))) {
		return causeClaims{}, model.ErrEventCauseInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[2])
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

// Admission checks, as reported to metrics and in refusals.
const (
	limitOriginUser  = "origin_user"
	limitRootRate    = "root_rate"
	limitCause       = "cause"
	limitDepth       = "depth"
	limitEmitBudget  = "emit_budget"
	limitCallToken   = "call_token"
	limitCallLimit   = "call_limit"
	limitTargetStuck = "target_stuck"
)

// refuse records that pluginID was refused by limit, and returns err. Refusals that point to a
// loop or a runaway fan-out are logged as warnings, the rest at debug level.
func (b *Bus) refuse(pluginID, limit, traceID string, path []string, err error) error {
	b.metrics.IncrementPluginEventRefusal(pluginID, limit)

	var errorID string
	if busErr, ok := errors.AsType[*model.EventBusError](err); ok {
		errorID = busErr.ID
	}
	b.refusals.add(Refusal{
		At:       b.now().UnixMilli(),
		PluginID: pluginID,
		Limit:    limit,
		ErrorID:  errorID,
		TraceID:  traceID,
		Path:     path,
	})

	levels := mlog.MlvlPluginEventBusDebug
	switch limit {
	case limitDepth, limitEmitBudget, limitCallLimit:
		levels = mlog.MlvlPluginEventBusWarn
	}
	b.logger.LogM(levels, "Refused a plugin event bus call",
		mlog.String("plugin_id", pluginID),
		mlog.String("limit", limit),
		mlog.String("trace_id", traceID),
		mlog.String("path", pathString(path)),
		mlog.Err(err),
	)
	return err
}

// admitRoot charges the rate limit for a new trace that pluginID starts with link.
func (b *Bus) admitRoot(pluginID, link string) error {
	settings := b.settings()
	if !b.rootLimiter.allow(pluginID, settings.RootRate, settings.RootBurst) {
		return b.refuse(pluginID, limitRootRate, "", []string{link}, model.ErrEventRootRateLimited.Wrapf("%s may start at most %g traces per second", pluginID, settings.RootRate))
	}
	return nil
}

// admitOriginUser checks that pluginID may start the chain at path on behalf of userID.
func (b *Bus) admitOriginUser(pluginID, userID string, path []string) error {
	if !b.hooks.CanActOnBehalf(pluginID) {
		return b.refuse(pluginID, limitOriginUser, "", path, model.ErrActingUserNotAllowed.Wrapf("%s may not start a chain on behalf of %s", pluginID, userID))
	}
	if !model.IsValidId(userID) || !b.hooks.UserIsActive(userID) {
		return b.refuse(pluginID, limitOriginUser, "", path, model.ErrActingUserInvalid.Wrapf("origin user %s", userID))
	}
	return nil
}

// admitEmit decides whether pluginID may emit event with cause, charges the limits, and returns
// the claims for the envelope. An empty cause starts a new trace, rate-limited per plugin; only
// a plugin granted the right may start it on behalf of a user, and that is audited.
// Delivery and call tokens may both be used to emit.
func (b *Bus) admitEmit(pluginID, event string, cause model.EventCause, opts *model.EmitOptions) (causeClaims, error) {
	link := pluginID + "/" + event

	if cause == "" {
		var originUserID string
		if opts != nil {
			originUserID = opts.OriginUserID
		}
		if originUserID != "" {
			if err := b.admitOriginUser(pluginID, originUserID, []string{link}); err != nil {
				return causeClaims{}, err
			}
		}
		if err := b.admitRoot(pluginID, link); err != nil {
			return causeClaims{}, err
		}
		next := causeClaims{
			TraceID:      model.NewId(),
			PluginID:     pluginID,
			OriginUserID: originUserID,
			ExpiresAt:    b.now().Add(b.limits.TokenTTL).UnixMilli(),
			Path:         []string{link},
		}
		b.traces.charge(next.TraceID, b.limits.TraceEmitBudget, b.limits.TokenTTL)
		if originUserID != "" {
			next.OriginBy = pluginID
			b.hooks.AuditActOnBehalf(pluginID, event, originUserID, next.TraceID)
		}
		return next, nil
	}

	prev, err := b.verifyCause(pluginID, cause)
	if err != nil {
		return causeClaims{}, b.refuse(pluginID, limitCause, "", []string{link}, err)
	}
	path := append(slices.Clone(prev.Path), link)
	if prev.Hop+1 >= b.limits.MaxDepth {
		return causeClaims{}, b.refuse(pluginID, limitDepth, prev.TraceID, path, model.ErrEventDepthExceeded.Wrapf("max depth %d reached: %s", b.limits.MaxDepth, pathString(path)))
	}
	if !b.traces.charge(prev.TraceID, b.limits.TraceEmitBudget, b.untilExpiry(prev.ExpiresAt)) {
		return causeClaims{}, b.refuse(pluginID, limitEmitBudget, prev.TraceID, path, model.ErrEventBudgetExhausted.Wrapf("trace budget of %d emits spent: %s", b.limits.TraceEmitBudget, pathString(path)))
	}
	return causeClaims{
		TraceID:      prev.TraceID,
		Hop:          prev.Hop + 1,
		PluginID:     pluginID,
		OriginUserID: prev.OriginUserID,
		OriginBy:     prev.OriginBy,
		ExpiresAt:    prev.ExpiresAt,
		Path:         path,
	}, nil
}

// untilExpiry is how long a trace expiring at expiresAt has left, at least a second so that a
// counter for it is never created already expired.
func (b *Bus) untilExpiry(expiresAt int64) time.Duration {
	return max(time.UnixMilli(expiresAt).Sub(b.now()), time.Second)
}

// admitCall decides whether callerID may call target's action with cause, and returns the claims
// of the delivery token it came from, with the call added to the path. An empty cause starts a
// new trace, sharing the rate limit of root emits. Otherwise only a delivery token bound to the
// caller is accepted, and each token may make a limited number of calls.
func (b *Bus) admitCall(callerID, targetID, action string, cause model.EventCause) (causeClaims, error) {
	link := callerID + ">" + targetID + "/" + action

	if cause == "" {
		if err := b.admitRoot(callerID, link); err != nil {
			return causeClaims{}, err
		}
		return causeClaims{
			Kind:      causeKindRoot,
			TraceID:   model.NewId(),
			PluginID:  callerID,
			ExpiresAt: b.now().Add(b.limits.TokenTTL).UnixMilli(),
			Path:      []string{link},
		}, nil
	}
	prev, err := b.verifyCause(callerID, cause)
	if err != nil {
		return causeClaims{}, b.refuse(callerID, limitCause, "", []string{link}, err)
	}
	path := append(slices.Clone(prev.Path), link)
	if prev.Kind != causeKindDelivery {
		return causeClaims{}, b.refuse(callerID, limitCallToken, prev.TraceID, path, model.ErrActionCallTokenNotAllowed.Wrapf("%s", pathString(path)))
	}
	if !b.calls.charge(prev.ID, b.limits.TokenCallLimit, b.untilExpiry(prev.ExpiresAt)) {
		return causeClaims{}, b.refuse(callerID, limitCallLimit, prev.TraceID, path, model.ErrActionCallLimitExceeded.Wrapf("delivery token allows %d action calls: %s", b.limits.TokenCallLimit, pathString(path)))
	}
	prev.Path = path
	return prev, nil
}
