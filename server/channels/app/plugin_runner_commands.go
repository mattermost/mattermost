// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/gob"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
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
		switch method {
		case transport.MethodRunnerMayActivate, transport.MethodRunnerActivated, transport.MethodRunnerFailed:
			return a.ch.answerRunner(api.id, method, payload)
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
	command, err := normalizePluginCommand(api.id, PluginCommandOwnerV1, command)
	if err != nil {
		return err
	}
	if err = api.app.ch.checkPluginCommandConflict(api.id, PluginCommandOwnerV1, command); err != nil {
		return err
	}
	raw, err := encodeRunnerCommand(command)
	if err != nil {
		return err
	}
	runners := api.app.ch.GetPluginRuntime().V2().runners
	kv, err := runners.kv()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	if err = kv.Set(ctx, runnerCommands, runnerCommandKey(api.id, command.TeamId, command.Trigger), raw, 0); err != nil {
		return err
	}
	runners.changed(api.id)
	return nil
}

func (api *runnerCommandAPI) UnregisterCommand(teamID, trigger string) error {
	runners := api.app.ch.GetPluginRuntime().V2().runners
	kv, err := runners.kv()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	if err = kv.Delete(ctx, runnerCommands, runnerCommandKey(api.id, teamID, strings.ToLower(trigger))); err != nil {
		return err
	}
	runners.changed(api.id)
	return nil
}

// loadRunnerCommands replaces the commands of a plugin on this server with the stored ones.
func (m *PluginRuntimeManager) loadRunnerCommands(pluginID string) {
	p := m.v2.runners.plugin(pluginID)
	p.commandsMu.Lock()
	defer p.commandsMu.Unlock()
	commands, err := m.storedRunnerCommands(pluginID)
	if err != nil {
		m.v2.log().Error("Could not load the commands of a plugin", mlog.String("plugin_id", pluginID), mlog.Err(err))
		return
	}
	m.ch.setPluginCommands(pluginID, commands)
}

func (m *PluginRuntimeManager) storedRunnerCommands(pluginID string) ([]*PluginCommand, error) {
	kv, err := m.v2.runners.kv()
	if err != nil {
		return nil, err
	}
	keys, err := listAllKeys(kv, runnerCommands, pluginID+"/")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	var commands []*PluginCommand
	for _, key := range keys {
		raw, found, err := kv.Get(ctx, runnerCommands, key)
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
		commands = append(commands, &PluginCommand{Command: command, PluginId: pluginID, Owner: PluginCommandOwnerV1})
	}
	return commands, nil
}

func (m *PluginRuntimeManager) deleteRunnerCommands(pluginID string) error {
	kv, err := m.v2.runners.kv()
	if err != nil {
		return err
	}
	keys, err := listAllKeys(kv, runnerCommands, pluginID+"/")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	for _, key := range keys {
		if err = kv.Delete(ctx, runnerCommands, key); err != nil {
			return err
		}
	}
	return nil
}
