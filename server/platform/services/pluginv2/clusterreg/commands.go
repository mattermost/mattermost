// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package clusterreg

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	ErrBuiltinCommandCollision = errors.New("pluginv2/clusterreg: command trigger collides with built-in command")
	ErrCommandCollision        = errors.New("pluginv2/clusterreg: command trigger already registered by another plugin")
	ErrCommandNotOwned         = errors.New("pluginv2/clusterreg: cannot unregister command owned by another plugin")
)

// CommandSpec describes a cluster-wide plugin slash command registration.
type CommandSpec struct {
	PluginID     string
	TeamID       string // Empty for global commands.
	Trigger      string
	DisplayName  string
	Description  string
	AutoComplete bool
}

type cmdKey struct {
	teamID  string
	trigger string
}

// PluginCommandsRegistry maintains the cluster-wide single-target slash command routing
// table for Mode 2 plugins, enforcing collision and ownership checks and supporting
// force-disable cleanup (ClearForPlugin) even if plugin pods are CrashLoopBackOff.
type PluginCommandsRegistry struct {
	mu       sync.RWMutex
	builtins map[string]struct{}
	commands map[cmdKey]CommandSpec
}

func NewPluginCommandsRegistry(builtinTriggers []string) *PluginCommandsRegistry {
	builtins := make(map[string]struct{}, len(builtinTriggers))
	for _, t := range builtinTriggers {
		builtins[normalizeTrigger(t)] = struct{}{}
	}
	return &PluginCommandsRegistry{
		builtins: builtins,
		commands: make(map[cmdKey]CommandSpec),
	}
}

func normalizeTrigger(t string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(t), "/"))
}

// Register adds or updates a command for spec.PluginID. Rejects collisions with built-ins
// or commands owned by another plugin.
func (r *PluginCommandsRegistry) Register(spec CommandSpec) error {
	trig := normalizeTrigger(spec.Trigger)
	if spec.PluginID == "" || trig == "" {
		return errors.New("pluginv2/clusterreg: plugin_id and trigger are required")
	}
	spec.Trigger = trig

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, isBuiltin := r.builtins[trig]; isBuiltin {
		return fmt.Errorf("%w: /%s", ErrBuiltinCommandCollision, trig)
	}
	key := cmdKey{teamID: spec.TeamID, trigger: trig}
	if existing, exists := r.commands[key]; exists && existing.PluginID != spec.PluginID {
		return fmt.Errorf("%w: /%s owned by %s", ErrCommandCollision, trig, existing.PluginID)
	}
	r.commands[key] = spec
	return nil
}

// Unregister removes a command only if it is owned by pluginID.
func (r *PluginCommandsRegistry) Unregister(pluginID, teamID, trigger string) error {
	trig := normalizeTrigger(trigger)
	key := cmdKey{teamID: teamID, trigger: trig}

	r.mu.Lock()
	defer r.mu.Unlock()

	existing, exists := r.commands[key]
	if !exists {
		return nil
	}
	if existing.PluginID != pluginID {
		return fmt.Errorf("%w: /%s owned by %s", ErrCommandNotOwned, trig, existing.PluginID)
	}
	delete(r.commands, key)
	return nil
}

// ClearForPlugin removes all commands owned by pluginID (used on force-disable / uninstall
// even if plugin pods are CrashLoopBackOff and cannot call Unregister).
func (r *PluginCommandsRegistry) ClearForPlugin(pluginID string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	removed := 0
	for k, v := range r.commands {
		if v.PluginID == pluginID {
			delete(r.commands, k)
			removed++
		}
	}
	return removed
}

// Resolve returns the owning plugin and spec for a slash command invocation.
// Team-scoped commands take precedence over global commands.
func (r *PluginCommandsRegistry) Resolve(teamID, trigger string) (CommandSpec, bool) {
	trig := normalizeTrigger(trigger)
	r.mu.RLock()
	defer r.mu.RUnlock()

	if teamID != "" {
		if spec, ok := r.commands[cmdKey{teamID: teamID, trigger: trig}]; ok {
			return spec, true
		}
	}
	spec, ok := r.commands[cmdKey{teamID: "", trigger: trig}]
	return spec, ok
}
