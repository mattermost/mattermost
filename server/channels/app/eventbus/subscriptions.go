// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"cmp"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// SetSubscriptions validates subs and swaps them in whole for the plugin's current set. An empty
// set removes the plugin's queue. Deliveries already queued for removed subscriptions are dropped
// when dequeued.
func (b *Bus) SetSubscriptions(pluginID string, subs []model.EventSubscription, opts model.SubscriptionOptions) error {
	if !b.isEnabled() {
		return model.ErrEventBusDisabled
	}
	isActive, err := b.checkActive(pluginID)
	if err != nil {
		return err
	}
	if !b.hooks.Implements(pluginID, plugin.OnEventID) {
		return model.ErrSubscriberHookMissing
	}
	if opts.QueueSize < 0 || opts.QueueSize > model.SubscriptionQueueSizeMax {
		return model.ErrEventSubscriptionInvalid.Wrapf("queue size must be between 0 and %d", model.SubscriptionQueueSizeMax)
	}
	if opts.Workers < 0 || opts.Workers > model.SubscriptionWorkersMax {
		return model.ErrEventSubscriptionInvalid.Wrapf("workers must be between 0 and %d", model.SubscriptionWorkersMax)
	}
	if err := model.ValidateEventSubscriptions(subs); err != nil {
		return err
	}

	normalized := make([]*model.EventSubscription, 0, len(subs))
	for _, sub := range subs {
		n, err := b.normalizeSubscription(pluginID, sub)
		if err != nil {
			return err
		}
		normalized = append(normalized, n)
	}

	resolve := func() queueOptions {
		settings := b.settings()
		return queueOptions{
			size:    b.clampOption(opts.QueueSize, b.queueSize, settings.MaxQueueSize),
			workers: b.clampOption(opts.Workers, 1, settings.MaxWorkers),
		}
	}
	if !b.subs.set(pluginID, normalized, resolve, isActive, func(prevDone <-chan struct{}, qopts queueOptions) *queue {
		return newQueue(pluginID, qopts, b.limits, b.metrics, prevDone, b.deliver)
	}) {
		return model.ErrPluginNotActive.Wrapf("%s", pluginID)
	}
	return nil
}

// clampOption returns requested, or fallback when it is unset, capped at the admin maximum.
func (b *Bus) clampOption(requested, fallback, maximum int) int {
	if requested <= 0 {
		requested = fallback
	}
	return min(requested, maximum)
}

// normalizeSubscription copies sub and checks its filters against the declared fields when the
// pattern names a registered event the plugin may see. Filters on other patterns are checked when
// matching, so the error never reveals an event hidden from the plugin.
func (b *Bus) normalizeSubscription(pluginID string, sub model.EventSubscription) (*model.EventSubscription, error) {
	pattern, err := model.ParseEventPattern(sub.Event)
	if err != nil {
		return nil, model.ErrEventSubscriptionInvalid.Wrapf("subscription %q: %v", sub.ID, err)
	}

	var declared map[string]model.EventValueType
	if pattern.Kind == model.EventPatternExact {
		if event, ok := b.registry.event(pattern.Publisher, pattern.Name); ok && (event.PublisherID == pluginID || event.IsVisibleTo(pluginID)) {
			declared = make(map[string]model.EventValueType, len(event.Fields))
			for _, field := range event.Fields {
				declared[field.Key] = field.Type
			}
		}
	}

	filters := make(map[string]model.EventValue, len(sub.Filters))
	for key, value := range sub.Filters {
		fieldType := value.Type
		if declared != nil {
			var ok bool
			if fieldType, ok = declared[key]; !ok {
				return nil, model.ErrEventSubscriptionInvalid.Wrapf("subscription %q filters on undeclared field %q", sub.ID, key)
			}
		}
		if err := value.Validate(fieldType, model.EventTextMaxRunes, false); err != nil {
			return nil, model.ErrEventSubscriptionInvalid.Wrapf("subscription %q filter %q: %v", sub.ID, key, err)
		}
		filters[key] = value
	}
	sub.Filters = filters

	return &sub, nil
}

type subscriber struct {
	byID  map[string]*model.EventSubscription
	queue *queue
	opts  queueOptions
}

type subRef struct {
	pluginID string
	sub      *model.EventSubscription
}

// subscriptionIndex is rebuilt whole on every change, so matching never sees a partial update.
type subscriptionIndex struct {
	exact     map[string][]subRef // publisher/name
	group     map[string][]subRef // publisher/group
	publisher map[string][]subRef // publisher
	all       []subRef
}

type subscriptionSet struct {
	mu          sync.RWMutex
	subscribers map[string]*subscriber
	// retired holds the done channel of each plugin's last closed queue, whose worker may still be
	// mid-delivery. The plugin's next queue waits for it. Closing a queue releases its pending
	// deliveries, so only the in-progress call is held until then.
	retired map[string]<-chan struct{}
	index   subscriptionIndex
	metrics Metrics
}

func newSubscriptionSet(metrics Metrics) *subscriptionSet {
	s := &subscriptionSet{subscribers: map[string]*subscriber{}, retired: map[string]<-chan struct{}{}, metrics: metrics}
	s.rebuildIndex()
	return s
}

// retire closes the plugin's queue and removes it. The caller must hold the write lock.
func (s *subscriptionSet) retire(pluginID string) {
	existing := s.subscribers[pluginID]
	if existing == nil {
		return
	}
	existing.queue.close()
	s.metrics.ResetPluginEventSubscriber(pluginID)
	s.retired[pluginID] = existing.queue.done
	delete(s.subscribers, pluginID)
	s.rebuildIndex()
}

// set reports false, changing nothing, if isActive fails. It is checked under the write lock,
// which drop also takes, so a call racing with deactivation can't start a queue after the drop.
// set resolves the queue options under the lock, so a delayed call can't install options from
// caps an admin has since lowered.
func (s *subscriptionSet) set(pluginID string, subs []*model.EventSubscription, resolve func() queueOptions, isActive func() bool, newQueue func(prevDone <-chan struct{}, opts queueOptions) *queue) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !isActive() {
		return false
	}
	opts := resolve()
	if len(subs) == 0 {
		s.retire(pluginID)
		return true
	}
	existing := s.subscribers[pluginID]
	// New queue options replace the queue, dropping what is pending.
	if existing != nil && existing.opts != opts {
		s.retire(pluginID)
		existing = nil
	}

	// A subscription kept unchanged keeps its pointer, which is how current tells it apart from
	// one that was removed and then restored.
	byID := make(map[string]*model.EventSubscription, len(subs))
	for _, sub := range subs {
		if existing != nil {
			if cur, ok := existing.byID[sub.ID]; ok && cur.Equal(sub) {
				sub = cur
			}
		}
		byID[sub.ID] = sub
	}
	if existing == nil {
		prev := s.retired[pluginID]
		delete(s.retired, pluginID)
		existing = &subscriber{queue: newQueue(prev, opts), opts: opts}
		s.subscribers[pluginID] = existing
	}
	existing.byID = byID
	s.rebuildIndex()
	return true
}

func (s *subscriptionSet) drop(pluginID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.retire(pluginID)
}

func (s *subscriptionSet) dropAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for pluginID, existing := range s.subscribers {
		existing.queue.close()
		s.metrics.ResetPluginEventSubscriber(pluginID)
	}
	s.subscribers = map[string]*subscriber{}
	s.retired = map[string]<-chan struct{}{}
	s.rebuildIndex()
}

// rebuildIndex must be called with the write lock held.
func (s *subscriptionSet) rebuildIndex() {
	index := subscriptionIndex{
		exact:     map[string][]subRef{},
		group:     map[string][]subRef{},
		publisher: map[string][]subRef{},
	}
	for pluginID, existing := range s.subscribers {
		for _, sub := range existing.byID {
			ref := subRef{pluginID: pluginID, sub: sub}
			// Patterns were validated by SetSubscriptions.
			pattern, _ := model.ParseEventPattern(sub.Event)
			switch pattern.Kind {
			case model.EventPatternExact:
				key := pattern.Publisher + "/" + pattern.Name
				index.exact[key] = append(index.exact[key], ref)
			case model.EventPatternGroup:
				key := pattern.Publisher + "/" + pattern.Group
				index.group[key] = append(index.group[key], ref)
			case model.EventPatternPublisher:
				index.publisher[pattern.Publisher] = append(index.publisher[pattern.Publisher], ref)
			case model.EventPatternAll:
				index.all = append(index.all, ref)
			}
		}
	}
	s.index = index
}

type subscriberMatch struct {
	pluginID string
	queue    *queue
	matched  []*model.EventSubscription
}

// match returns one entry per subscriber with every subscription the envelope matches.
func (s *subscriptionSet) match(env *eventEnvelope) []subscriberMatch {
	s.mu.RLock()
	defer s.mu.RUnlock()

	candidates := slices.Concat(
		s.index.exact[env.fullName()],
		s.index.publisher[env.PublisherID],
		s.index.all,
	)
	if env.Group != "" {
		candidates = append(candidates, s.index.group[env.PublisherID+"/"+env.Group]...)
	}

	byPlugin := map[string]*subscriberMatch{}
	for _, ref := range candidates {
		if !subscriptionMatches(ref, env) {
			continue
		}
		m := byPlugin[ref.pluginID]
		if m == nil {
			m = &subscriberMatch{pluginID: ref.pluginID, queue: s.subscribers[ref.pluginID].queue}
			byPlugin[ref.pluginID] = m
		}
		m.matched = append(m.matched, ref.sub)
	}

	matches := make([]subscriberMatch, 0, len(byPlugin))
	for _, pluginID := range slices.Sorted(maps.Keys(byPlugin)) {
		m := byPlugin[pluginID]
		slices.SortFunc(m.matched, func(a, b *model.EventSubscription) int {
			return cmp.Compare(a.ID, b.ID)
		})
		matches = append(matches, *m)
	}
	return matches
}

func subscriptionMatches(ref subRef, env *eventEnvelope) bool {
	if ref.pluginID == env.PublisherID && !ref.sub.IncludeOwn {
		return false
	}
	if ref.pluginID != env.PublisherID && !env.isVisibleTo(ref.pluginID) {
		return false
	}
	for key, want := range ref.sub.Filters {
		got, ok := env.Payload[key]
		if !ok || !got.Equal(want) {
			return false
		}
	}
	return true
}

// current returns the IDs of the matched subscriptions the plugin has held unchanged since the
// delivery was queued.
func (s *subscriptionSet) current(pluginID string, matched []*model.EventSubscription) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	existing := s.subscribers[pluginID]
	if existing == nil {
		return nil
	}
	var ids []string
	for _, sub := range matched {
		if existing.byID[sub.ID] == sub {
			ids = append(ids, sub.ID)
		}
	}
	return ids
}

// dispatch is the transport consumer: it matches the envelope and queues one delivery per
// subscriber without blocking.
func (b *Bus) dispatch(env *eventEnvelope) {
	matches := b.subs.match(env)
	b.metrics.ObservePluginEventFanout(env.PublisherID, env.fullName(), len(matches))
	for _, m := range matches {
		ids := make([]string, len(m.matched))
		for i, sub := range m.matched {
			ids[i] = sub.ID
		}
		causeID := model.NewId()
		cause, err := b.causes.mint(causeClaims{
			Kind:         causeKindDelivery,
			ID:           causeID,
			TraceID:      env.TraceID,
			Hop:          env.Hop,
			PluginID:     m.pluginID,
			OriginUserID: env.OriginUserID,
			OriginBy:     env.OriginUserSetBy,
			ExpiresAt:    env.ExpiresAt,
			Path:         env.Path,
		})
		if err != nil {
			b.logger.LogM(mlog.MlvlPluginEventBusError, "Dropped event delivery because its cause could not be minted",
				mlog.String("subscriber", m.pluginID),
				mlog.String("event", env.fullName()),
				mlog.Err(err),
			)
			continue
		}
		d := &model.EventDelivery{
			ID:              env.ID + ":" + m.pluginID,
			EnvelopeID:      env.ID,
			Event:           env.fullName(),
			PublisherID:     env.PublisherID,
			Version:         env.Version,
			Payload:         maps.Clone(env.Payload),
			SubscriptionIDs: ids,
			TraceID:         env.TraceID,
			Hop:             env.Hop,
			OriginUserID:    env.OriginUserID,
			Cause:           cause,
			EmittedAt:       env.EmittedAt,
			OriginUserSetBy: env.OriginUserSetBy,
		}
		reason := m.queue.tryEnqueue(&queuedDelivery{delivery: d, matched: m.matched, size: env.Size, enqueuedAt: time.Now(), causeID: causeID})
		if reason != "" {
			if m.queue.isStuck() {
				reason = dropStuck
			}
			b.metrics.IncrementPluginEventDrop(m.pluginID, d.Event, reason)
			b.logger.LogM(mlog.MlvlPluginEventBusWarn, "Dropped event delivery because the subscriber queue is full",
				mlog.String("reason", reason),
				mlog.String("subscriber", m.pluginID),
				mlog.String("event", d.Event),
				mlog.String("delivery_id", d.ID),
				mlog.String("trace_id", d.TraceID),
			)
			continue
		}
		if b.tracing() {
			b.trace("Queued plugin event delivery",
				mlog.String("subscriber", m.pluginID),
				mlog.String("event", d.Event),
				mlog.String("delivery_id", d.ID),
				mlog.String("trace_id", d.TraceID),
				mlog.Int("hop", d.Hop),
			)
		}
	}
}
