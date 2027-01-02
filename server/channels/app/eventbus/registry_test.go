// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

func createItemAction() model.ActionDescriptor {
	return model.ActionDescriptor{
		Type:    "create_item",
		Label:   "Create item",
		Fields:  []model.EventField{{Key: "title"}},
		Results: []model.EventField{{Key: "item_id"}},
	}
}

func TestRegistry(t *testing.T) {
	t.Run("the server sets the publisher ID", func(t *testing.T) {
		tb := newTestBus(t, 0)
		require.NoError(t, tb.RegisterGroup(publisherID, model.EventGroup{PublisherID: "spoofed", Name: "items", Label: "Items"}))
		event := itemEvent("item_created", "items")
		event.PublisherID = "spoofed"
		require.NoError(t, tb.RegisterEvent(publisherID, event))
		action := createItemAction()
		action.PublisherID = "spoofed"
		require.NoError(t, tb.RegisterAction(publisherID, action))

		catalog, err := tb.Catalog(subscriberID)
		require.NoError(t, err)
		require.Len(t, catalog.Groups, 1)
		require.Len(t, catalog.Events, 1)
		require.Len(t, catalog.Actions, 1)
		assert.Equal(t, publisherID, catalog.Groups[0].PublisherID)
		assert.Equal(t, publisherID, catalog.Events[0].PublisherID)
		assert.Equal(t, publisherID, catalog.Actions[0].PublisherID)
	})

	t.Run("no plugin can register under the core publisher ID", func(t *testing.T) {
		tb := newTestBus(t, 0)
		core := model.CoreServerPluginID
		for _, id := range []string{core, strings.ToUpper(core)} {
			require.ErrorIs(t, tb.RegisterGroup(id, model.EventGroup{Name: "items", Label: "Items"}), model.ErrEventDescriptorInvalid)
			require.ErrorIs(t, tb.RegisterEvent(id, itemEvent("item_created", "")), model.ErrEventDescriptorInvalid)
			require.ErrorIs(t, tb.RegisterAction(id, createItemAction()), model.ErrEventDescriptorInvalid)
		}

		require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "core", Event: core + "/*"}}, model.SubscriptionOptions{}),
			"plugins may still subscribe to core events")
	})

	t.Run("an inactive plugin can't register or subscribe", func(t *testing.T) {
		tb := newTestBus(t, 0)
		tb.hooks.setInactive(publisherID, true)
		err := tb.RegisterGroup(publisherID, model.EventGroup{Name: "items", Label: "Items"})
		require.ErrorIs(t, err, model.ErrPluginNotActive)
		err = tb.RegisterEvent(publisherID, itemEvent("item_created", ""))
		require.ErrorIs(t, err, model.ErrPluginNotActive)
		err = tb.RegisterAction(publisherID, createItemAction())
		require.ErrorIs(t, err, model.ErrPluginNotActive)
		err = tb.SetSubscriptions(publisherID, []model.EventSubscription{{ID: "s", Event: "*"}}, model.SubscriptionOptions{})
		require.ErrorIs(t, err, model.ErrPluginNotActive)

		catalog, err := tb.Catalog(publisherID)
		require.NoError(t, err)
		assert.Empty(t, catalog.Groups)
		assert.Empty(t, catalog.Events)
		assert.Empty(t, catalog.Actions)
	})

	t.Run("the active check runs under the lock that drop takes", func(t *testing.T) {
		tb := newTestBus(t, 0)
		// It reports active only while the lock is held, so the call succeeds only if the check
		// can't interleave with a drop.
		heldBy := func(mu *sync.RWMutex) func() bool {
			return func() bool {
				if mu.TryLock() {
					mu.Unlock()
					return false
				}
				return true
			}
		}
		require.NoError(t, tb.registry.registerGroup(publisherID, model.EventGroup{Name: "items", Label: "Items"}, heldBy(&tb.registry.mu)))
		require.NoError(t, tb.registry.registerEvent(publisherID, itemEvent("item_created", "items"), heldBy(&tb.registry.mu)))
		require.NoError(t, tb.registry.registerAction(publisherID, createItemAction(), heldBy(&tb.registry.mu)))
		opts := func() queueOptions { return queueOptions{size: 1, workers: 1} }
		assert.True(t, tb.subs.set(subscriberID, []*model.EventSubscription{{ID: "s", Event: "*"}}, opts, heldBy(&tb.subs.mu), func(prevDone <-chan struct{}, qopts queueOptions) *queue {
			return newQueue(subscriberID, qopts, tb.limits, tb.metrics, prevDone, tb.deliver)
		}))

		assert.False(t, tb.subs.set(otherID, []*model.EventSubscription{{ID: "s", Event: "*"}}, opts, func() bool { return false }, func(<-chan struct{}, queueOptions) *queue {
			require.FailNow(t, "no queue is started for an inactive plugin")
			return nil
		}))
	})

	t.Run("re-registering replaces the entry", func(t *testing.T) {
		tb := newTestBus(t, 0)
		require.NoError(t, tb.RegisterGroup(publisherID, model.EventGroup{Name: "items", Label: "Items"}))
		require.NoError(t, tb.RegisterGroup(publisherID, model.EventGroup{Name: "items", Label: "Things"}))

		first := itemEvent("item_created", "")
		require.NoError(t, tb.RegisterEvent(publisherID, first))
		second := itemEvent("item_created", "")
		second.Version = 2
		second.Label = "Item created v2"
		require.NoError(t, tb.RegisterEvent(publisherID, second))

		require.NoError(t, tb.RegisterAction(publisherID, createItemAction()))
		replaced := createItemAction()
		replaced.Label = "Create a new item"
		require.NoError(t, tb.RegisterAction(publisherID, replaced))

		catalog, err := tb.Catalog(publisherID)
		require.NoError(t, err)
		require.Len(t, catalog.Groups, 1)
		assert.Equal(t, "Things", catalog.Groups[0].Label)
		require.Len(t, catalog.Events, 1)
		assert.Equal(t, 2, catalog.Events[0].Version)
		assert.Equal(t, "Item created v2", catalog.Events[0].Label)
		require.Len(t, catalog.Actions, 1)
		assert.Equal(t, "Create a new item", catalog.Actions[0].Label)
	})

	t.Run("a group must be registered first by the same publisher", func(t *testing.T) {
		tb := newTestBus(t, 0)
		require.ErrorIs(t, tb.RegisterEvent(publisherID, itemEvent("item_created", "items")), model.ErrEventGroupNotRegistered)

		require.NoError(t, tb.RegisterGroup(publisher2ID, model.EventGroup{Name: "items", Label: "Items"}))
		require.ErrorIs(t, tb.RegisterEvent(publisherID, itemEvent("item_created", "items")), model.ErrEventGroupNotRegistered)

		action := createItemAction()
		action.Group = "items"
		require.ErrorIs(t, tb.RegisterAction(publisherID, action), model.ErrEventGroupNotRegistered)

		require.NoError(t, tb.RegisterGroup(publisherID, model.EventGroup{Name: "items", Label: "Items"}))
		require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("item_created", "items")))
		require.NoError(t, tb.RegisterAction(publisherID, action))
	})

	t.Run("invalid descriptors are rejected", func(t *testing.T) {
		tb := newTestBus(t, 0)
		require.ErrorIs(t, tb.RegisterGroup(publisherID, model.EventGroup{Name: "Bad"}), model.ErrEventDescriptorInvalid)
		require.ErrorIs(t, tb.RegisterEvent(publisherID, model.EventDescriptor{Name: "x", Label: "x"}), model.ErrEventDescriptorInvalid)
		require.ErrorIs(t, tb.RegisterAction(publisherID, model.ActionDescriptor{Type: "x"}), model.ErrEventDescriptorInvalid)
	})

	t.Run("a plugin may register a limited number of events and actions", func(t *testing.T) {
		tb := newTestBus(t, 0)
		for i := range model.MaxEventsPerPlugin {
			require.NoError(t, tb.RegisterEvent(publisherID, itemEvent(fmt.Sprintf("event_%d", i), "")))
		}
		for i := range model.MaxActionsPerPlugin {
			action := createItemAction()
			action.Type = fmt.Sprintf("action_%d", i)
			require.NoError(t, tb.RegisterAction(publisherID, action))
		}

		err := tb.RegisterEvent(publisherID, itemEvent("one_too_many", ""))
		require.ErrorIs(t, err, model.ErrEventRegistrationLimit)
		require.ErrorContains(t, err, "128 events")
		action := createItemAction()
		action.Type = "one_too_many"
		err = tb.RegisterAction(publisherID, action)
		require.ErrorIs(t, err, model.ErrEventRegistrationLimit)
		require.ErrorContains(t, err, "128 actions")

		require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("event_0", "")), "re-registering an existing event is allowed at the limit")
		action.Type = "action_0"
		require.NoError(t, tb.RegisterAction(publisherID, action), "re-registering an existing action is allowed at the limit")
		require.NoError(t, tb.RegisterEvent(publisher2ID, itemEvent("event_0", "")), "the limit is per plugin")
	})

	t.Run("registering an action requires OnActionCall", func(t *testing.T) {
		tb := newTestBus(t, 0)
		tb.hooks.setMissingHook(publisherID, plugin.OnActionCallID)
		require.ErrorIs(t, tb.RegisterAction(publisherID, createItemAction()), model.ErrActionHookMissing)
	})

	t.Run("the registry keeps its own copy of the descriptor", func(t *testing.T) {
		tb := newTestBus(t, 0)
		event := itemEvent("item_created", "")
		require.NoError(t, tb.RegisterEvent(publisherID, event))
		event.Fields[0].Key = "changed"

		catalog, err := tb.Catalog(subscriberID)
		require.NoError(t, err)
		assert.Equal(t, "item_id", catalog.Events[0].Fields[0].Key)

		catalog.Events[0].Fields[0].Key = "changed_again"
		again, err := tb.Catalog(subscriberID)
		require.NoError(t, err)
		assert.Equal(t, "item_id", again.Events[0].Fields[0].Key)
	})
}

func TestCatalog(t *testing.T) {
	register := func(t *testing.T, tb *testBus, reverse bool) {
		steps := []func(){
			func() { require.NoError(t, tb.RegisterGroup(publisher2ID, model.EventGroup{Name: "b", Label: "B"})) },
			func() { require.NoError(t, tb.RegisterGroup(publisherID, model.EventGroup{Name: "z", Label: "Z"})) },
			func() { require.NoError(t, tb.RegisterGroup(publisherID, model.EventGroup{Name: "a", Label: "A"})) },
			func() { require.NoError(t, tb.RegisterEvent(publisher2ID, itemEvent("one", ""))) },
			func() { require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("beta", "z"))) },
			func() { require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("alpha", "z"))) },
			func() { require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("gamma", "a"))) },
			func() { require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("ungrouped", ""))) },
			func() {
				a := createItemAction()
				a.Type = "zz"
				require.NoError(t, tb.RegisterAction(publisherID, a))
			},
			func() {
				a := createItemAction()
				a.Type = "aa"
				a.Group = "z"
				require.NoError(t, tb.RegisterAction(publisherID, a))
			},
			func() { require.NoError(t, tb.RegisterAction(publisher2ID, createItemAction())) },
		}
		if reverse {
			// Groups must still come before the entries that name them.
			rest := slices.Clone(steps[3:])
			slices.Reverse(rest)
			steps = append(slices.Clone(steps[:3]), rest...)
		}
		for _, step := range steps {
			step()
		}
	}

	tb := newTestBus(t, 0)
	register(t, tb, false)
	catalog, err := tb.Catalog(subscriberID)
	require.NoError(t, err)

	groupKeys := []string{}
	for _, g := range catalog.Groups {
		groupKeys = append(groupKeys, g.PublisherID+"/"+g.Name)
	}
	assert.Equal(t, []string{publisherID + "/a", publisherID + "/z"}, groupKeys, "publisher2's group b holds nothing")

	eventKeys := []string{}
	for _, s := range catalog.Events {
		eventKeys = append(eventKeys, s.PublisherID+"/"+s.Group+"/"+s.Name)
	}
	assert.Equal(t, []string{
		publisherID + "//ungrouped",
		publisherID + "/a/gamma",
		publisherID + "/z/alpha",
		publisherID + "/z/beta",
		publisher2ID + "//one",
	}, eventKeys)

	actionKeys := []string{}
	for _, a := range catalog.Actions {
		actionKeys = append(actionKeys, a.PublisherID+"/"+a.Group+"/"+a.Type)
	}
	assert.Equal(t, []string{publisherID + "//zz", publisherID + "/z/aa", publisher2ID + "//create_item"}, actionKeys)

	t.Run("hash is a stable SHA-256", func(t *testing.T) {
		assert.Len(t, catalog.Hash, 64)
		again, err := tb.Catalog(subscriberID)
		require.NoError(t, err)
		assert.Equal(t, catalog.Hash, again.Hash)
	})

	t.Run("hash does not depend on registration order", func(t *testing.T) {
		other := newTestBus(t, 0)
		register(t, other, true)
		otherCatalog, err := other.Catalog(subscriberID)
		require.NoError(t, err)
		assert.Equal(t, catalog.Hash, otherCatalog.Hash)
	})

	t.Run("hash changes when an entry changes in place", func(t *testing.T) {
		relabeled := newTestBus(t, 0)
		register(t, relabeled, false)
		event, ok := relabeled.registry.event(publisherID, "alpha")
		require.True(t, ok)
		event.Label = "Renamed"
		require.NoError(t, relabeled.RegisterEvent(publisherID, event))

		changed, err := relabeled.Catalog(subscriberID)
		require.NoError(t, err)
		require.Len(t, changed.Events, len(catalog.Events))
		assert.NotEqual(t, catalog.Hash, changed.Hash)
	})

	t.Run("hash changes with the contents", func(t *testing.T) {
		require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("delta", "")))
		changed, err := tb.Catalog(subscriberID)
		require.NoError(t, err)
		assert.NotEqual(t, catalog.Hash, changed.Hash)
	})

	t.Run("other plugins see only groups holding something visible to them", func(t *testing.T) {
		tb := newTestBus(t, 0)
		for _, name := range []string{"open", "secret", "calls", "empty"} {
			require.NoError(t, tb.RegisterGroup(publisherID, model.EventGroup{Name: name, Label: name}))
		}
		require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("open_event", "open")))
		secret := itemEvent("secret_event", "secret")
		secret.Visibility = model.EventVisibilityAllowlist
		secret.AllowedSubscribers = []string{subscriberID}
		require.NoError(t, tb.RegisterEvent(publisherID, secret))
		action := createItemAction()
		action.Group = "calls"
		action.AllowedCallers = []string{subscriberID}
		require.NoError(t, tb.RegisterAction(publisherID, action))

		groupNames := func(callerID string) []string {
			catalog, err := tb.Catalog(callerID)
			require.NoError(t, err)
			var names []string
			for _, g := range catalog.Groups {
				names = append(names, g.Name)
			}
			return names
		}
		assert.Equal(t, []string{"calls", "empty", "open", "secret"}, groupNames(publisherID))
		assert.Equal(t, []string{"calls", "open", "secret"}, groupNames(subscriberID))
		assert.Equal(t, []string{"open"}, groupNames(otherID))
	})

	t.Run("callers see only events visible to them and actions they may call", func(t *testing.T) {
		tb := newTestBus(t, 0)
		hidden := itemEvent("hidden", "")
		hidden.Visibility = model.EventVisibilityAllowlist
		hidden.AllowedSubscribers = []string{subscriberID}
		require.NoError(t, tb.RegisterEvent(publisherID, hidden))
		require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("open", "")))
		restricted := createItemAction()
		restricted.AllowedCallers = []string{subscriberID}
		require.NoError(t, tb.RegisterAction(publisherID, restricted))

		names := func(c *model.EventCatalog) (events, actions []string) {
			for _, e := range c.Events {
				events = append(events, e.Name)
			}
			for _, a := range c.Actions {
				actions = append(actions, a.Type)
			}
			return events, actions
		}

		for callerID, want := range map[string][2][]string{
			subscriberID: {{"hidden", "open"}, {"create_item"}},
			publisherID:  {{"hidden", "open"}, {"create_item"}},
			otherID:      {{"open"}, nil},
		} {
			catalog, err := tb.Catalog(callerID)
			require.NoError(t, err)
			events, actions := names(catalog)
			assert.Equal(t, want[0], events, callerID)
			assert.Equal(t, want[1], actions, callerID)
		}

		forSubscriber, err := tb.Catalog(subscriberID)
		require.NoError(t, err)
		forOther, err := tb.Catalog(otherID)
		require.NoError(t, err)
		assert.NotEqual(t, forSubscriber.Hash, forOther.Hash)
	})

	t.Run("empty catalog has empty lists", func(t *testing.T) {
		empty, err := newTestBus(t, 0).Catalog(subscriberID)
		require.NoError(t, err)
		assert.NotNil(t, empty.Groups)
		assert.NotNil(t, empty.Events)
		assert.NotNil(t, empty.Actions)
		assert.Len(t, empty.Hash, 64)
	})
}
