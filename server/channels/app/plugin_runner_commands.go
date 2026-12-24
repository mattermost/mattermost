// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/gob"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

// runnerCommandAPI keeps the commands of a plugin in a pod in the database. The plugin registers them
// once, on one server, and Mattermost can restart without the plugin.
type runnerCommandAPI struct {
	*runnerAPI
}

func (a *App) legacyDispatcher(api *runnerAPI) plugin.LegacyCallFunc {
	call := plugin.NewLegacyAPIDispatcher(&runnerCommandAPI{runnerAPI: api})
	return func(ctx context.Context, method string, payload []byte) ([]byte, error) {
		switch strings.TrimPrefix(method, "Plugin.") {
		case transport.MethodRunnerMayActivate, transport.MethodRunnerActivated, transport.MethodRunnerFailed,
			transport.MethodRunnerMayStay, transport.MethodRunnerStopping, transport.MethodRunnerStopped:
			return a.ch.answerRunner(api.id, method, payload)
		case "PublishPluginClusterEvent":
			events := &runnerEventAPI{runnerCommandAPI: &runnerCommandAPI{runnerAPI: api}, senderIP: callerIP(ctx)}
			return plugin.NewLegacyAPIDispatcher(events)(ctx, method, payload)
		}
		return call(ctx, method, payload)
	}
}

// Commands are stored as the plugin sends them. JSON cannot decode every autocomplete argument that it
// encodes, such as an empty list.
func encodeRunnerCommand(command *model.Command) ([]byte, error) {
	var buf bytes.Buffer
	err := gob.NewEncoder(&buf).Encode(command)
	return buf.Bytes(), err
}

func decodeRunnerCommand(raw []byte) (*model.Command, error) {
	command := &model.Command{}
	return command, gob.NewDecoder(bytes.NewReader(raw)).Decode(command)
}

// The team and a long trigger would not fit into a key, so it has their hash.
func runnerCommandKey(pluginID, teamID, trigger string) string {
	return pluginID + "/" + getKeyHash(teamID+"/"+trigger)
}

func (api *runnerCommandAPI) RegisterCommand(command *model.Command) error {
	return api.app.ch.storeRemoteCommand(runnerCommands, api.id, command)
}

func (api *runnerCommandAPI) UnregisterCommand(teamID, trigger string) error {
	return api.app.ch.removeRemoteCommand(runnerCommands, api.id, teamID, trigger)
}

func commandOwner(store string) PluginCommandOwner {
	if store == nativeCommands {
		return PluginCommandOwnerV2
	}
	return PluginCommandOwnerV1
}

// storeRemoteCommand registers a command on every server, now or when the server connects to the plugin.
func (ch *Channels) storeRemoteCommand(store, pluginID string, command *model.Command) error {
	owner := commandOwner(store)
	command, err := normalizePluginCommand(pluginID, owner, command)
	if err != nil {
		return err
	}
	if err = ch.checkPluginCommandConflict(pluginID, owner, command); err != nil {
		return err
	}
	raw, err := encodeRunnerCommand(command)
	if err != nil {
		return err
	}
	rt := ch.GetPluginRuntime()
	if rt == nil {
		return errPluginsOff
	}
	runners := rt.v2.runners
	kv, err := runners.kv()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	if store == nativeCommands {
		if err = rt.forgetCommandsOfOtherVersion(ctx, kv, pluginID); err != nil {
			return err
		}
	}
	if err = kv.Set(ctx, store, runnerCommandKey(pluginID, command.TeamId, command.Trigger), raw, 0); err != nil {
		return err
	}
	runners.changed(pluginID)
	return nil
}

func (ch *Channels) removeRemoteCommand(store, pluginID, teamID, trigger string) error {
	rt := ch.GetPluginRuntime()
	if rt == nil {
		return errPluginsOff
	}
	kv, err := rt.v2.runners.kv()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	if err = kv.Delete(ctx, store, runnerCommandKey(pluginID, teamID, strings.ToLower(trigger))); err != nil {
		return err
	}
	rt.v2.runners.changed(pluginID)
	return nil
}

// forgetCommandsOfOtherVersion makes sure that a command which a new version of a native plugin no
// longer registers goes away. Core does not see such a plugin start, and its commands have to stay when
// it is only not reachable.
func (m *PluginRuntimeManager) forgetCommandsOfOtherVersion(ctx context.Context, kv contract.DurableKVService, pluginID string) error {
	bundle := m.installedBundle(pluginID)
	if bundle == nil {
		return nil
	}
	version := []byte(bundle.Manifest.Version)
	stored, found, err := kv.Get(ctx, nativeCommandVersions, pluginID)
	if err != nil || (found && bytes.Equal(stored, version)) {
		return err
	}
	// Of several pods that start at the same time, only one may delete.
	swapped, err := kv.CompareAndSet(ctx, nativeCommandVersions, pluginID, found, stored, false, version, 0)
	if err != nil || !swapped {
		return err
	}
	return m.deleteCommands(nativeCommands, pluginID)
}

// forgetNativeCommands is for a plugin that is removed.
func (ch *Channels) forgetNativeCommands(pluginID string) {
	rt := ch.GetPluginRuntime()
	if rt == nil || !pluginV2Enabled(ch.cfgSvc.Config()) {
		return
	}
	err := rt.deleteCommands(nativeCommands, pluginID)
	if err != nil {
		ch.srv.Log().Error("Could not forget the commands of a removed plugin", mlog.String("plugin_id", pluginID), mlog.Err(err))
	}
}

// loadRunnerCommands replaces the commands of a remote plugin on this server with the stored ones.
func (m *PluginRuntimeManager) loadRunnerCommands(pluginID string) {
	p := m.v2.runners.plugin(pluginID)
	p.commandsMu.Lock()
	defer p.commandsMu.Unlock()
	mp, err := m.v2.activePlugin(pluginID)
	if err != nil {
		return
	}
	store := runnerCommands
	if mp.mode == PluginMode4RemoteV2 {
		store = nativeCommands
	}
	commands, err := m.storedCommands(store, pluginID)
	if err != nil {
		m.v2.log().Error("Could not load the commands of a plugin", mlog.String("plugin_id", pluginID), mlog.Err(err))
		return
	}
	if store == nativeCommands {
		// Another plugin may have taken the trigger while this one was not active.
		commands = slices.DeleteFunc(commands, func(pc *PluginCommand) bool {
			conflict := m.ch.checkPluginCommandConflict(pluginID, pc.Owner, pc.Command)
			if conflict != nil {
				m.v2.log().Error("A command of a plugin is not available", mlog.String("plugin_id", pluginID), mlog.Err(conflict))
			}
			return conflict != nil
		})
	}
	m.ch.setPluginCommands(pluginID, commands)
}

func (m *PluginRuntimeManager) storedCommands(store, pluginID string) ([]*PluginCommand, error) {
	kv, err := m.v2.runners.kv()
	if err != nil {
		return nil, err
	}
	keys, err := listAllKeys(kv, store, pluginID+"/")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	var commands []*PluginCommand
	for _, key := range keys {
		raw, found, err := kv.Get(ctx, store, key)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		command, err := decodeRunnerCommand(raw)
		if err != nil {
			return nil, err
		}
		commands = append(commands, &PluginCommand{Command: command, PluginId: pluginID, Owner: commandOwner(store)})
	}
	return commands, nil
}

func (m *PluginRuntimeManager) deleteCommands(store, pluginID string) error {
	kv, err := m.v2.runners.kv()
	if err != nil {
		return err
	}
	keys, err := listAllKeys(kv, store, pluginID+"/")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	for _, key := range keys {
		if err = kv.Delete(ctx, store, key); err != nil {
			return err
		}
	}
	return nil
}
