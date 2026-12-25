// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package eventbus lets plugins publish typed events, subscribe to each other's events, and
// call each other's actions. It holds per-node state only and reaches plugins through
// HookInvoker, so it never depends on the app layer.
package eventbus

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	DefaultQueueSize = 1000

	localConsumer = "local"
)

// HookInvoker is how the bus reaches plugins. The app layer implements it.
type HookInvoker interface {
	IsActive(pluginID string) bool
	// IsStarting reports whether the plugin is active but its OnActivate hasn't returned yet. Its
	// hooks can't be called until then.
	IsStarting(pluginID string) bool
	Implements(pluginID string, hookID int) bool
	OnEvent(pluginID string, d *model.EventDelivery) error
	// OnActionCall returns the target's *model.AppError as is; any other error is a failure of the
	// target or of the transport.
	OnActionCall(pluginID string, call *model.ActionCall) (*model.ActionResult, error)
	BotUserID(pluginID string) (string, error)
	UserIsActive(userID string) bool
	// CanActOnBehalf reports whether an admin granted the plugin the right to act on behalf of
	// users.
	CanActOnBehalf(pluginID string) bool
	// AuditActOnBehalf records that the plugin started a trace on behalf of userID by emitting event.
	AuditActOnBehalf(pluginID, event, userID, traceID string)
	// AuditActionOnBehalf records that callerID had targetID run an action as userID, and the
	// call's result. userID is the trace's origin user, including on a call that starts a trace on
	// its behalf, or a user the caller was granted to act as.
	AuditActionOnBehalf(callerID, targetID, action, userID, traceID, result string)
}

// Metrics receives the bus's metrics. Every method must be cheap and non-blocking. Events are
// named publisher/name.
type Metrics interface {
	IncrementPluginEventEmit(publisher, event string)
	IncrementPluginEventDelivery(subscriber, event string)
	IncrementPluginEventDrop(subscriber, event, reason string)
	IncrementPluginEventTimeout(subscriber, event string)
	// IncrementPluginEventRefusal counts an emit or action call refused by an admission check.
	IncrementPluginEventRefusal(pluginID, limit string)
	// IncrementPluginEventActionCall counts an action call by its result, one of the ActionResult* values.
	IncrementPluginEventActionCall(caller, target, action, result string)
	// ObservePluginEventActionCallDuration observes how long a call that reached the target took,
	// up to its timeout.
	ObservePluginEventActionCallDuration(target, action string, seconds float64)
	// ObservePluginEventFanout observes how many subscribers matched an emitted event when it was
	// dispatched, whether or not their deliveries were then queued.
	ObservePluginEventFanout(publisher, event string, subscribers int)
	ObservePluginEventQueueWait(subscriber string, seconds float64)
	// ObservePluginEventDeliveryLatency observes the time from emit until OnEvent returned or timed out.
	ObservePluginEventDeliveryLatency(subscriber, event string, seconds float64)
	SetPluginEventQueueDepth(subscriber string, depth int)
	SetPluginEventStuckCalls(subscriber string, calls int)
	// SetPluginEventStuckActionCalls reports the target's action calls past their timeout that have
	// not returned.
	SetPluginEventStuckActionCalls(target string, calls int)
	// ResetPluginEventSubscriber removes the subscriber's gauges once its queue is gone.
	ResetPluginEventSubscriber(subscriber string)
}

// Results of an action call, as reported to metrics.
const (
	ActionResultOK          = "ok"
	ActionResultRefused     = "refused"
	ActionResultTargetError = "target_error"
	ActionResultFailed      = "failed"
	ActionResultTimeout     = "timeout"
)

type noopMetrics struct{}

func (noopMetrics) IncrementPluginEventEmit(string, string)                       {}
func (noopMetrics) IncrementPluginEventDelivery(string, string)                   {}
func (noopMetrics) IncrementPluginEventDrop(string, string, string)               {}
func (noopMetrics) IncrementPluginEventTimeout(string, string)                    {}
func (noopMetrics) IncrementPluginEventRefusal(string, string)                    {}
func (noopMetrics) IncrementPluginEventActionCall(string, string, string, string) {}
func (noopMetrics) ObservePluginEventActionCallDuration(string, string, float64)  {}
func (noopMetrics) ObservePluginEventFanout(string, string, int)                  {}
func (noopMetrics) ObservePluginEventQueueWait(string, float64)                   {}
func (noopMetrics) ObservePluginEventDeliveryLatency(string, string, float64)     {}
func (noopMetrics) SetPluginEventQueueDepth(string, int)                          {}
func (noopMetrics) SetPluginEventStuckCalls(string, int)                          {}
func (noopMetrics) SetPluginEventStuckActionCalls(string, int)                    {}
func (noopMetrics) ResetPluginEventSubscriber(string)                             {}

type Options struct {
	Hooks  HookInvoker
	Logger *mlog.Logger
	// Enabled gates every operation except DropPlugin. Nil means always enabled.
	Enabled func() bool
	// QueueSize is the number of deliveries each subscriber may have pending. Zero means DefaultQueueSize.
	QueueSize int
	// CauseKey returns the key that signs cause tokens, shared by every node in the cluster. It may
	// return nothing until the key is loaded; the bus refuses to mint or verify until then. Nil
	// means a random key, valid on this node only.
	CauseKey func() []byte
	Limits   Limits
	// Settings returns the limits an admin can change while the server runs. Nil means the
	// defaults.
	Settings func() Settings
	Metrics  Metrics
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

type Bus struct {
	hooks     HookInvoker
	logger    *mlog.Logger
	enabled   func() bool
	queueSize int
	causes    causeCodec
	limits    Limits
	settings  func() Settings
	metrics   Metrics
	now       func() time.Time

	traces      *expiringCounter
	calls       *expiringCounter
	rootLimiter *rootLimiter
	// stuckActions counts, per target plugin, action calls past their timeout that have not
	// returned.
	stuckActions *keyCounter
	// handling counts, per delivery cause ID, OnEvent calls that have not returned.
	handling *keyCounter
	refusals refusalLog

	registry    *registry
	subs        *subscriptionSet
	transport   eventTransport
	unsubscribe func()
}

func New(opts Options) (*Bus, error) {
	if opts.Hooks == nil {
		return nil, fmt.Errorf("event bus requires a hook invoker")
	}
	if opts.Logger == nil {
		return nil, fmt.Errorf("event bus requires a logger")
	}
	if opts.QueueSize <= 0 {
		opts.QueueSize = DefaultQueueSize
	}

	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Metrics == nil {
		opts.Metrics = noopMetrics{}
	}
	limits := opts.Limits.withDefaults()
	settings := opts.Settings
	if settings == nil {
		settings = func() Settings { return Settings{} }
	}
	causes, err := newHMACCauseCodec(opts.CauseKey, opts.Now)
	if err != nil {
		return nil, err
	}

	b := &Bus{
		hooks:     opts.Hooks,
		logger:    opts.Logger,
		enabled:   opts.Enabled,
		queueSize: opts.QueueSize,
		causes:    causes,
		limits:    limits,
		settings:  func() Settings { return settings().withDefaults() },
		metrics:   opts.Metrics,
		now:       opts.Now,

		traces:       newExpiringCounter(opts.Now),
		calls:        newExpiringCounter(opts.Now),
		rootLimiter:  newRootLimiter(opts.Now),
		stuckActions: newKeyCounter(opts.Metrics.SetPluginEventStuckActionCalls),
		handling:     newKeyCounter(nil),
		registry:     newRegistry(),
		subs:         newSubscriptionSet(opts.Metrics),
		transport:    newMemoryTransport(),
	}

	unsubscribe, err := b.transport.Subscribe(localConsumer, b.dispatch)
	if err != nil {
		return nil, fmt.Errorf("failed to subscribe to the event transport: %w", err)
	}
	b.unsubscribe = unsubscribe

	return b, nil
}

// Close stops every subscriber queue and detaches from the transport.
func (b *Bus) Close() {
	b.unsubscribe()
	b.subs.dropAll()
}

func (b *Bus) isEnabled() bool {
	return b.enabled == nil || b.enabled()
}

// checkActive reports ErrPluginNotActive for a call still in flight after the plugin was dropped,
// and returns the check to repeat under the lock that the drop takes.
func (b *Bus) checkActive(pluginID string) (func() bool, error) {
	isActive := func() bool { return b.hooks.IsActive(pluginID) }
	if !isActive() {
		return nil, model.ErrPluginNotActive.Wrapf("%s", pluginID)
	}
	return isActive, nil
}

func checkPublisher(pluginID string) error {
	if model.IsReservedPluginID(pluginID) {
		return model.ErrEventDescriptorInvalid.Wrapf("publisher ID %q is reserved", pluginID)
	}
	return nil
}

func (b *Bus) RegisterGroup(pluginID string, group model.EventGroup) error {
	if !b.isEnabled() {
		return model.ErrEventBusDisabled
	}
	if err := checkPublisher(pluginID); err != nil {
		return err
	}
	isActive, err := b.checkActive(pluginID)
	if err != nil {
		return err
	}
	return b.registry.registerGroup(pluginID, group, isActive)
}

func (b *Bus) RegisterEvent(pluginID string, event model.EventDescriptor) error {
	if !b.isEnabled() {
		return model.ErrEventBusDisabled
	}
	if err := checkPublisher(pluginID); err != nil {
		return err
	}
	isActive, err := b.checkActive(pluginID)
	if err != nil {
		return err
	}
	return b.registry.registerEvent(pluginID, event, isActive)
}

func (b *Bus) RegisterAction(pluginID string, action model.ActionDescriptor) error {
	if !b.isEnabled() {
		return model.ErrEventBusDisabled
	}
	if err := checkPublisher(pluginID); err != nil {
		return err
	}
	isActive, err := b.checkActive(pluginID)
	if err != nil {
		return err
	}
	if !b.hooks.Implements(pluginID, plugin.OnActionCallID) {
		return model.ErrActionHookMissing
	}
	return b.registry.registerAction(pluginID, action, isActive)
}

// Emit validates the payload against the plugin's registered event and publishes it. It
// returns without waiting on any subscriber.
func (b *Bus) Emit(pluginID, name string, payload map[string]model.EventValue, cause model.EventCause, opts *model.EmitOptions) error {
	if !b.isEnabled() {
		return model.ErrEventBusDisabled
	}

	event, ok := b.registry.event(pluginID, name)
	if !ok {
		return model.ErrEventNotRegistered.Wrapf("%s/%s", pluginID, name)
	}

	normalized, err := model.ValidateEventPayload(event.Fields, payload)
	if err != nil {
		return model.ErrEventPayloadInvalid.Wrapf("%s: %v", event.FullName(), err)
	}

	size, err := encodedSize(normalized)
	if err != nil {
		return model.ErrEventPayloadInvalid.Wrapf("%s: %v", event.FullName(), err)
	}

	// Without the key the deliveries couldn't carry a cause, so the emit fails instead of every
	// delivery being dropped.
	if err = b.causes.ready(); err != nil {
		return err
	}
	claims, err := b.admitEmit(pluginID, event.Name, cause, opts)
	if err != nil {
		return err
	}

	env := &eventEnvelope{
		ID:                 model.NewId(),
		PublisherID:        pluginID,
		Name:               event.Name,
		Group:              event.Group,
		Version:            event.Version,
		Visibility:         event.Visibility,
		AllowedSubscribers: event.AllowedSubscribers,
		Payload:            normalized,
		Size:               size,
		TraceID:            claims.TraceID,
		Hop:                claims.Hop,
		OriginUserID:       claims.OriginUserID,
		OriginUserSetBy:    claims.OriginBy,
		Path:               claims.Path,
		EmittedAt:          model.GetMillis(),
		ExpiresAt:          claims.ExpiresAt,
	}

	if err := b.transport.Publish(env); err != nil {
		return fmt.Errorf("failed to publish event %s: %w", event.FullName(), err)
	}
	b.metrics.IncrementPluginEventEmit(pluginID, env.fullName())
	if b.tracing() {
		b.trace("Emitted plugin event",
			mlog.String("event", env.fullName()),
			mlog.String("envelope_id", env.ID),
			mlog.String("trace_id", env.TraceID),
			mlog.Int("hop", env.Hop),
			mlog.String("origin_user_id", env.OriginUserID),
			mlog.String("path", pathString(env.Path)),
		)
	}
	return nil
}

// Catalog returns the groups, events and actions callerID may see.
func (b *Bus) Catalog(callerID string) (*model.EventCatalog, error) {
	if !b.isEnabled() {
		return nil, model.ErrEventBusDisabled
	}
	return b.registry.catalog(callerID)
}

// DropPlugin removes everything the plugin registered, its subscriptions, and its queue along
// with any pending deliveries. It runs whether or not the bus is enabled.
func (b *Bus) DropPlugin(pluginID string) {
	b.registry.drop(pluginID)
	b.subs.drop(pluginID)
	b.rootLimiter.drop(pluginID)
}

func encodedSize(payload map[string]model.EventValue) (int, error) {
	encoded, err := json.Marshal(payload)
	return len(encoded), err
}
