// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// newTestEnvironment registers count running plugins whose supervisors implement
// MessageHasBeenPostedID, without starting any plugin processes.
func newTestEnvironment(count int) *Environment {
	env := &Environment{}
	for i := range count {
		id := fmt.Sprintf("plugin%d", i)
		sup := &supervisor{pluginID: id}
		sup.implemented[MessageHasBeenPostedID] = true
		rp := newRegisteredPlugin(&model.BundleInfo{Manifest: &model.Manifest{Id: id}})
		rp.State = model.PluginStateRunning
		rp.supervisor = sup
		env.registeredPlugins.Store(id, rp)
	}

	return env
}

func TestRunMultiPluginHookDispatch(t *testing.T) {
	env := newTestEnvironment(4)
	env.setPluginState("plugin1", model.PluginStateNotRunning)
	env.setPluginSupervisor("plugin2", nil)

	var ids []string
	record := func(_ Hooks, m *model.Manifest) bool {
		ids = append(ids, m.Id)
		return true
	}

	t.Run("RunMultiPluginHook visits running implementers only", func(t *testing.T) {
		ids = nil
		env.RunMultiPluginHook(record, MessageHasBeenPostedID)
		assert.ElementsMatch(t, []string{"plugin0", "plugin3"}, ids)

		ids = nil
		env.RunMultiPluginHook(record, OnActivateID)
		assert.Empty(t, ids)
	})

	t.Run("RunMultiPluginHookExcluding skips excluded plugins", func(t *testing.T) {
		ids = nil
		env.RunMultiPluginHookExcluding([]string{"plugin0"}, record, MessageHasBeenPostedID)
		assert.Equal(t, []string{"plugin3"}, ids)
	})

	t.Run("RunMultiPluginHook stops when the runner returns false", func(t *testing.T) {
		calls := 0
		env.RunMultiPluginHook(func(Hooks, *model.Manifest) bool {
			calls++
			return false
		}, MessageHasBeenPostedID)
		assert.Equal(t, 1, calls)
	})

	t.Run("RunMultiPluginHookWithRPCErr stops on the first error", func(t *testing.T) {
		calls := 0
		err := env.RunMultiPluginHookWithRPCErr(func(HooksWithRPCErr, *model.Manifest) (bool, error) {
			calls++
			return true, fmt.Errorf("boom")
		}, MessageHasBeenPostedID)
		require.EqualError(t, err, "boom")
		assert.Equal(t, 1, calls)
	})

	t.Run("HasPluginImplementing and Active", func(t *testing.T) {
		assert.True(t, env.HasPluginImplementing(MessageHasBeenPostedID))
		assert.False(t, env.HasPluginImplementing(OnActivateID))

		var active []string
		for _, info := range env.Active() {
			active = append(active, info.Manifest.Id)
		}
		// plugin2 is running but has no supervisor yet; Active reports state only.
		assert.ElementsMatch(t, []string{"plugin0", "plugin2", "plugin3"}, active)
	})
}

func TestUpdateRegisteredPluginConcurrent(t *testing.T) {
	env := newTestEnvironment(1)
	env.setPluginState("plugin0", 0)

	const goroutines, updates = 8, 500
	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			for range updates {
				env.updateRegisteredPlugin("plugin0", func(p *registeredPlugin) { p.State++ })
			}
		})
	}
	wg.Wait()

	assert.Equal(t, goroutines*updates, env.GetPluginState("plugin0"), "no update may be lost")
}

func TestUpdateRegisteredPluginAfterRemove(t *testing.T) {
	env := newTestEnvironment(1)
	env.RemovePlugin("plugin0")
	env.SetPluginError("plugin0", "late error")

	_, ok := env.registeredPlugins.Load("plugin0")
	assert.False(t, ok, "an update must not re-register a removed plugin")
}
