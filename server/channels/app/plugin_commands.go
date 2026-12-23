// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// PluginCommandOwner identifies which PluginRuntime adapter registered a slash command
// so dispatch routes to the owning adapter instead of assuming Mode 1 (go-plugin).
type PluginCommandOwner string

const (
	PluginCommandOwnerV1 PluginCommandOwner = "v1"
	PluginCommandOwnerV2 PluginCommandOwner = "v2"
)

type PluginCommand struct {
	Command  *model.Command
	PluginId string
	Owner    PluginCommandOwner
}

func (a *App) RegisterPluginCommand(pluginID string, command *model.Command) error {
	return a.RegisterPluginCommandWithOwner(pluginID, PluginCommandOwnerV1, command)
}

// RegisterPluginCommandWithOwner refuses a trigger that is already taken when a v2 plugin is
// involved. Between v1 plugins it is allowed, and a v1 plugin may override a built-in command.
func (a *App) RegisterPluginCommandWithOwner(pluginID string, owner PluginCommandOwner, command *model.Command) error {
	if owner == "" {
		owner = PluginCommandOwnerV1
	}
	command, err := normalizePluginCommand(pluginID, owner, command)
	if err != nil {
		return err
	}

	a.ch.pluginCommandsLock.Lock()
	defer a.ch.pluginCommandsLock.Unlock()
	if err := a.ch.checkPluginCommandConflictLocked(pluginID, owner, command); err != nil {
		return err
	}
	for _, pc := range a.ch.pluginCommands {
		if pc.PluginId == pluginID && pc.Command.Trigger == command.Trigger && pc.Command.TeamId == command.TeamId {
			pc.Command = command
			pc.Owner = owner
			return nil
		}
	}
	a.ch.pluginCommands = append(a.ch.pluginCommands, &PluginCommand{
		Command:  command,
		PluginId: pluginID,
		Owner:    owner,
	})
	return nil
}

func normalizePluginCommand(pluginID string, owner PluginCommandOwner, command *model.Command) (*model.Command, error) {
	if command.Trigger == "" {
		return nil, errors.New("invalid command")
	}
	if command.AutocompleteData != nil {
		if err := command.AutocompleteData.IsValid(); err != nil {
			return nil, errors.Wrap(err, "invalid autocomplete data in command")
		}
	}

	if command.AutocompleteData == nil {
		command.AutocompleteData = model.NewAutocompleteData(command.Trigger, command.AutoCompleteHint, command.AutoCompleteDesc)
	} else {
		baseURL, err := url.Parse("/plugins/" + pluginID)
		if err != nil {
			return nil, errors.Wrapf(err, "Can't parse url %s", "/plugins/"+pluginID)
		}
		err = command.AutocompleteData.UpdateRelativeURLsForPluginCommands(baseURL)
		if err != nil {
			return nil, errors.Wrap(err, "Can't update relative urls for plugin commands")
		}
	}

	trigger := strings.ToLower(command.Trigger)
	if owner == PluginCommandOwnerV2 {
		for _, builtIn := range commandProviders {
			if strings.ToLower(builtIn.GetTrigger()) == trigger {
				return nil, fmt.Errorf("command trigger %q collides with a built-in command", trigger)
			}
		}
	}

	return &model.Command{
		Trigger:              trigger,
		TeamId:               command.TeamId,
		AutoComplete:         command.AutoComplete,
		AutoCompleteDesc:     command.AutoCompleteDesc,
		AutoCompleteHint:     command.AutoCompleteHint,
		DisplayName:          command.DisplayName,
		AutocompleteData:     command.AutocompleteData,
		AutocompleteIconData: command.AutocompleteIconData,
	}, nil
}

func (ch *Channels) checkPluginCommandConflict(pluginID string, owner PluginCommandOwner, command *model.Command) error {
	ch.pluginCommandsLock.RLock()
	defer ch.pluginCommandsLock.RUnlock()
	return ch.checkPluginCommandConflictLocked(pluginID, owner, command)
}

func (ch *Channels) checkPluginCommandConflictLocked(pluginID string, owner PluginCommandOwner, command *model.Command) error {
	for _, pc := range ch.pluginCommands {
		involvesV2 := owner == PluginCommandOwnerV2 || pc.Owner == PluginCommandOwnerV2
		if involvesV2 && pc.Command.Trigger == command.Trigger && pc.PluginId != pluginID &&
			(pc.Command.TeamId == "" || command.TeamId == "" || pc.Command.TeamId == command.TeamId) {
			return fmt.Errorf("command trigger %q is already registered by plugin %q", command.Trigger, pc.PluginId)
		}
	}
	return nil
}

func (a *App) UnregisterPluginCommand(pluginID, teamID, trigger string) {
	trigger = strings.ToLower(trigger)

	a.ch.pluginCommandsLock.Lock()
	defer a.ch.pluginCommandsLock.Unlock()

	var remaining []*PluginCommand
	for _, pc := range a.ch.pluginCommands {
		if pc.PluginId != pluginID || pc.Command.TeamId != teamID || pc.Command.Trigger != trigger {
			remaining = append(remaining, pc)
		}
	}
	a.ch.pluginCommands = remaining
}

func (ch *Channels) unregisterPluginCommands(pluginID string) {
	ch.setPluginCommands(pluginID, nil)
}

// setPluginCommands replaces all commands of a plugin.
func (ch *Channels) setPluginCommands(pluginID string, commands []*PluginCommand) {
	ch.pluginCommandsLock.Lock()
	defer ch.pluginCommandsLock.Unlock()

	var remaining []*PluginCommand
	for _, pc := range ch.pluginCommands {
		if pc.PluginId != pluginID {
			remaining = append(remaining, pc)
		}
	}
	ch.pluginCommands = append(remaining, commands...)
}

// CommandsForTeam returns all the plugin commands for the given team.
func (a *App) CommandsForTeam(teamID string) []*model.Command {
	var commands []*model.Command

	a.ch.pluginCommandsLock.RLock()
	defer a.ch.pluginCommandsLock.RUnlock()
	for _, pc := range a.ch.pluginCommands {
		if pc.Command.TeamId == "" || pc.Command.TeamId == teamID {
			commands = append(commands, pc.Command)
		}
	}

	return commands
}

// tryExecutePluginCommand attempts to run a command provided by a plugin based on the given arguments. If no such
// command can be found, returns nil for all arguments.
func (a *App) tryExecutePluginCommand(rctx request.CTX, args *model.CommandArgs) (*model.Command, *model.CommandResponse, *model.AppError) {
	firstWord, _, _ := strings.Cut(args.Command, " ")
	trigger := firstWord[1:]
	trigger = strings.ToLower(trigger)

	var matched *PluginCommand
	a.ch.pluginCommandsLock.RLock()
	for _, pc := range a.ch.pluginCommands {
		if (pc.Command.TeamId == "" || pc.Command.TeamId == args.TeamId) && pc.Command.Trigger == trigger {
			matched = pc
			break
		}
	}
	a.ch.pluginCommandsLock.RUnlock()
	if matched == nil {
		return nil, nil, nil
	}

	rctx = rctx.WithLogFields(mlog.String("plugin_id", matched.PluginId))

	pluginsEnvironment := a.GetPluginsEnvironment()
	rt := a.ch.GetPluginRuntime()
	if pluginsEnvironment == nil && (rt == nil || !rt.IsActive(matched.PluginId)) {
		return nil, nil, nil
	}

	for username, userID := range a.MentionsToTeamMembers(rctx, args.Command, args.TeamId) {
		args.AddUserMention(username, userID)
	}

	for channelName, channelID := range a.MentionsToPublicChannels(rctx, args.Command, args.TeamId) {
		args.AddChannelMention(channelName, channelID)
	}

	if rt != nil && (matched.Owner == PluginCommandOwnerV2 || rt.V2().IsActive(matched.PluginId)) {
		if err := rt.PerformHealthCheck(matched.PluginId, matched.Owner); err != nil {
			return matched.Command, nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command_error.error.app_error", map[string]any{"Command": trigger}, "err= Plugin has recently crashed: "+matched.PluginId, http.StatusInternalServerError).Wrap(err)
		}
		response, err := rt.ExecuteCommand(rctx.Context(), matched.Owner, matched.PluginId, pluginContext(rctx), args)
		appErr := model.AsAppError(err)
		if err := rt.PerformHealthCheck(matched.PluginId, matched.Owner); err != nil {
			errMessage := fmt.Sprintf("err= Plugin %s crashed due to /%s command", matched.PluginId, trigger)
			return matched.Command, nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command_crash.error.app_error", map[string]any{"Command": trigger, "PluginId": matched.PluginId}, errMessage, http.StatusInternalServerError)
		}
		if appErr != nil && (appErr.StatusCode < 100 || appErr.StatusCode > 999) {
			rctx.Logger().Warn("Invalid status code returned from plugin. Converting to internal server error.", mlog.String("plugin_id", matched.PluginId), mlog.Int("status_code", appErr.StatusCode))
			appErr.StatusCode = http.StatusInternalServerError
		}
		return matched.Command, response, appErr
	}

	// Checking if plugin is working or not
	if err := pluginsEnvironment.PerformHealthCheck(matched.PluginId); err != nil {
		return matched.Command, nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command_error.error.app_error", map[string]any{"Command": trigger}, "err= Plugin has recently crashed: "+matched.PluginId, http.StatusInternalServerError).Wrap(err)
	}

	pluginHooks, err := pluginsEnvironment.HooksForPlugin(matched.PluginId)
	if err != nil {
		return matched.Command, nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command.error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	response, appErr := pluginHooks.ExecuteCommand(pluginContext(rctx), args)

	// Checking if plugin crashed after running the command
	if err := pluginsEnvironment.PerformHealthCheck(matched.PluginId); err != nil {
		errMessage := fmt.Sprintf("err= Plugin %s crashed due to /%s command", matched.PluginId, trigger)
		return matched.Command, nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command_crash.error.app_error", map[string]any{"Command": trigger, "PluginId": matched.PluginId}, errMessage, http.StatusInternalServerError)
	}
	// This is a response from the plugin, which may set an incorrect status code;
	// e.g setting a status code of 0 will crash the server. So we always bucket everything under 500.
	if appErr != nil && (appErr.StatusCode < 100 || appErr.StatusCode > 999) {
		rctx.Logger().Warn("Invalid status code returned from plugin. Converting to internal server error.", mlog.String("plugin_id", matched.PluginId), mlog.Int("status_code", appErr.StatusCode))
		appErr.StatusCode = http.StatusInternalServerError
	}

	return matched.Command, response, appErr
}
