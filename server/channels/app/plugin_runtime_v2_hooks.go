// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	saml2 "github.com/mattermost/gosaml2"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/events"
)

// HookDispatchKind classifies how a plugin.Hooks method is dispatched in Modes 2, 3, and 4.
type HookDispatchKind string

const (
	HookDispatchTypedRPC     HookDispatchKind = "typed_rpc"
	HookDispatchStreamingRPC HookDispatchKind = "streaming_rpc"
	HookDispatchEventBus     HookDispatchKind = "event_dispatcher"
	HookDispatchRawHook      HookDispatchKind = "raw_hook_rpc"
	HookDispatchMode2Bridge  HookDispatchKind = "mode2_bridge"
	HookDispatchLifecycle    HookDispatchKind = "lifecycle"
	HookDispatchUnsupported  HookDispatchKind = "unsupported"
)

// HookParityEntry describes the dispatch path for a single plugin.Hooks method across Modes 2-4.
type HookParityEntry struct {
	HookName string
	Mode2    HookDispatchKind
	Mode3    HookDispatchKind
	Mode4    HookDispatchKind
}

// HookDispatchMatrix lists every plugin.Hooks method and every hook that exists only in v2. The
// runtime refuses to start a plugin that declares a hook its mode does not support.
func HookDispatchMatrix() []HookParityEntry {
	return []HookParityEntry{
		{HookName: "OnActivate", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchLifecycle, Mode4: HookDispatchLifecycle},
		{HookName: "Implemented", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnDeactivate", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnConfigurationChange", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "ServeHTTP", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchStreamingRPC, Mode4: HookDispatchStreamingRPC},
		{HookName: "ExecuteCommand", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "UserHasBeenCreated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "UserWillLogIn", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "UserHasLoggedIn", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "MessageWillBePosted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "MessageWillBeUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "MessageHasBeenPosted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "MessageHasBeenUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "MessagesWillBeConsumed", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "MessagesWillBeConsumedWithContext", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "MessageHasBeenDeleted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "ChannelHasBeenCreated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "ChannelWillBeArchived", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "ChannelMemberWillBeAdded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "UserHasJoinedChannel", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "UserHasLeftChannel", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "TeamMemberWillBeAdded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "UserHasJoinedTeam", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "UserHasLeftTeam", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "FileWillBeUploaded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchStreamingRPC, Mode4: HookDispatchStreamingRPC},
		{HookName: "FileWillBeDownloaded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "ReactionHasBeenAdded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "ReactionHasBeenRemoved", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "OnPluginClusterEvent", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "OnWebSocketConnect", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "OnWebSocketDisconnect", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "WebSocketMessageHasBeenPosted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "RunDataRetention", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "OnInstall", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnSendDailyTelemetry", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "OnCloudLimitsUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "OnLicenseChanged", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "ConfigurationWillBeSaved", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "EmailNotificationWillBeSent", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "NotificationWillBePushed", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "UserHasBeenDeactivated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "ServeMetrics", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "OnSharedChannelsSyncMsg", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "OnSharedChannelsPing", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "PreferencesHaveChanged", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "OnSharedChannelsAttachmentSyncMsg", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "OnSharedChannelsProfileImageSyncMsg", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "GenerateSupportData", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnSAMLLogin", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "ChannelWillBeUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "ChannelWillBeRestored", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "ScheduledPostWillBeCreated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "DraftWillBeUpserted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "PropertyValuesHaveBeenUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "EntityLookup", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnEvent", Mode2: HookDispatchUnsupported, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},
		{HookName: "OnActionCall", Mode2: HookDispatchUnsupported, Mode3: HookDispatchUnsupported, Mode4: HookDispatchUnsupported},

		// v2 only.
		{HookName: sdk.HookValidateMessage, Mode2: HookDispatchUnsupported, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: sdk.HookDeliverEvent, Mode2: HookDispatchUnsupported, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: sdk.HookReceiveReplicaEvent, Mode2: HookDispatchUnsupported, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
	}
}

var hookDispatchByName = func() map[string]HookParityEntry {
	byName := make(map[string]HookParityEntry)
	for _, entry := range HookDispatchMatrix() {
		byName[entry.HookName] = entry
	}
	return byName
}()

func hookSupported(hookName string, mode PluginMode) bool {
	entry, ok := hookDispatchByName[hookName]
	if !ok {
		return false
	}
	kind := entry.Mode4
	switch mode {
	case PluginMode2RemoteRunner:
		kind = entry.Mode2
	case PluginMode3LocalUDS:
		kind = entry.Mode3
	}
	return kind != HookDispatchUnsupported
}

// checkDeclaredHooks returns an error if a v2 manifest declares hooks that Core would never call.
func checkDeclaredHooks(manifest *model.Manifest, mode PluginMode) error {
	if mode == PluginMode2RemoteRunner {
		return nil
	}
	var unsupported []string
	for _, hook := range manifest.Hooks {
		if !hookSupported(hook, mode) {
			unsupported = append(unsupported, hook)
		}
	}
	if len(unsupported) > 0 {
		return fmt.Errorf("the plugin declares hooks that Plugin v2 does not support: %s", strings.Join(unsupported, ", "))
	}
	return nil
}

// mode2ImplementedHooks returns the hooks of a v1 plugin that Core calls in Mode 2.
func (r *V2PluginRuntime) mode2ImplementedHooks(pluginID string, hooks []string) []string {
	return slices.DeleteFunc(slices.Clone(hooks), func(hook string) bool {
		if hookSupported(hook, PluginMode2RemoteRunner) {
			return false
		}
		r.log().Warn("A remote v1 plugin implements a hook that Mattermost will not call",
			mlog.String("plugin_id", pluginID), mlog.String("hook", hook))
		return true
	})
}

// EventDispatcher returns (and lazily initializes) the runtime's bounded in-memory
// best-effort events.Dispatcher, delivering events to active v2 plugins via DeliverEvent.
func (r *V2PluginRuntime) EventDispatcher() *events.Dispatcher {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.eventDisp == nil {
		r.eventDisp = events.NewDispatcher(events.Config{
			Deliver: r.deliverEventToPlugin,
		})
	}
	return r.eventDisp
}

func (r *V2PluginRuntime) deliverEventToPlugin(ctx context.Context, pluginID string, ev events.Event) error {
	mp, err := r.activePlugin(pluginID)
	if err != nil {
		return err
	}
	// The scope may have been taken away while the event was queued.
	if !r.mayCall(mp, ev.EventType) {
		return nil
	}
	return r.withV2Client(ctx, mp, ev.EventType, func(cli *sdk.UDSClient) error {
		resp, callErr := cli.DeliverEvent(ctx, &sdk.DeliverEventRequest{
			EventID:     ev.ID,
			EventType:   ev.EventType,
			OrderingKey: ev.OrderingKey,
			PayloadJSON: ev.PayloadJSON,
			CreatedAtMS: ev.CreatedAt.UnixMilli(),
		})
		if callErr != nil {
			return callErr
		}
		if resp != nil && !resp.Ack {
			return errors.New("pluginv2: event nacked: " + resp.ErrorMessage)
		}
		return nil
	})
}

// deliverReplicaEvent passes an event that a plugin broadcast to its replicas. In Mode 3 that is the
// process on this node; every node calls its own. In Mode 4 it is every replica. The sender gets the
// event too.
func (r *V2PluginRuntime) deliverReplicaEvent(pluginID string, event *sdk.ReplicaEvent) {
	mp, err := r.activePlugin(pluginID)
	if err != nil || !r.mayCall(mp, sdk.HookReceiveReplicaEvent) {
		return
	}
	var clients []*sdk.UDSClient
	switch {
	case mp.mode == PluginMode3LocalUDS && mp.pluginClient != nil:
		clients = append(clients, mp.pluginClient)
	case mp.mode == PluginMode4RemoteV2 && mp.mode4Pool != nil:
		for _, endpoint := range mp.mode4Pool.resolver.Endpoints() {
			clients = append(clients, mp.mode4Pool.get(endpoint))
		}
	}
	timeout := r.effectiveTimeout(mp, hookPolicyFor(sdk.HookReceiveReplicaEvent).Timeout)
	for _, cli := range clients {
		// The sender may hold a lock that its own handler needs, so its broadcast must not wait.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			start := time.Now()
			err := cli.ReceiveReplicaEvent(ctx, event)
			r.observeHook(ctx, pluginID, sdk.HookReceiveReplicaEvent, start, err)
			if err != nil {
				r.log().Warn("A replica of a plugin did not receive an event",
					mlog.String("plugin_id", pluginID), mlog.String("topic", event.Topic), mlog.Err(err))
			}
		}()
	}
}

// hooksWithOwnDispatch are called by the runtime itself, so the general fan-out must skip them.
var hooksWithOwnDispatch = map[string]bool{
	sdk.HookMessageWillBePosted:   true,
	sdk.HookMessageWillBeUpdated:  true,
	sdk.HookMessageHasBeenPosted:  true,
	sdk.HookOnConfigurationChange: true,
	hookOnSAMLLogin:               true,
	hookConfigurationWillBeSaved:  true,
}

// DispatchHookToActive calls fn for every active v2 plugin that implements hookName, in plugin ID
// order, until fn returns false.
func (r *V2PluginRuntime) DispatchHookToActive(hookName string, excludePluginIDs []string, fn func(hooks plugin.Hooks, manifest *model.Manifest) bool) {
	for _, mp := range r.activeImplementing(hookName) {
		if slices.Contains(excludePluginIDs, mp.pluginID) {
			continue
		}
		if !fn(mp.hooks, mp.manifest) {
			return
		}
	}
}

func (r *V2PluginRuntime) activeImplementing(hookName string) []*managedV2Plugin {
	active := r.snapshotActiveSorted()
	return slices.DeleteFunc(active, func(mp *managedV2Plugin) bool { return !r.mayCall(mp, hookName) })
}

// enqueueEvent delivers an async hook through the event dispatcher.
func (h *v2PluginHooks) enqueueEvent(eventType, orderingKey string, payload any) {
	if !h.rt.mayCall(h.mp, eventType) {
		return
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.rt.EventDispatcher().Enqueue(events.Event{
		ID:          model.NewId(),
		EventType:   eventType,
		OrderingKey: orderingKey,
		PayloadJSON: raw,
		CreatedAt:   time.Now().UTC(),
	}, []string{h.mp.pluginID})
}

// userForV2Plugin returns a copy of user without the password hash and MFA secrets.
func userForV2Plugin(user *model.User) *model.User {
	if user == nil {
		return nil
	}
	clean := user.DeepCopy()
	clean.Sanitize(nil)
	return clean
}

// userID names the actor of an event that the plugin may receive without users:read.
func userID(user *model.User) string {
	if user == nil {
		return ""
	}
	return user.Id
}

// logHookFailed records a hook that failed and did not stop the operation.
func (r *V2PluginRuntime) logHookFailed(pluginID, hookName string, err error) {
	r.log().Warn("Plugin v2 hook failed; continuing without it",
		mlog.String("plugin_id", pluginID), mlog.String("hook", hookName), mlog.Err(err))
}

func (h *v2PluginHooks) invokeRawHook(hookName string, reqPayload any, respOut any) error {
	rawReq, err := json.Marshal(reqPayload)
	if err != nil {
		return err
	}
	ctx, cancel := h.hookContext(hookName)
	defer cancel()
	rawResp, err := callV2(ctx, h.rt, h.mp, hookName, func(cli *sdk.UDSClient) ([]byte, error) {
		return cli.Call(ctx, hookName, rawReq)
	})
	if err != nil {
		return err
	}
	if len(rawResp) > 0 {
		return json.Unmarshal(rawResp, respOut)
	}
	return nil
}

func (h *v2PluginHooks) MessageHasBeenUpdated(c *plugin.Context, newPost, oldPost *model.Post) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.MessageHasBeenUpdated(c, newPost, oldPost)
		return
	}
	if !h.rt.mayCall(h.mp, sdk.HookMessageHasBeenUpdated) {
		return
	}
	ctx, cancel := h.hookContext(sdk.HookMessageHasBeenUpdated)
	defer cancel()
	wireReq := buildMessageHookRequest(newPost, oldPost, c, h.rt.mintActorTokenForPost(h.mp.pluginID, newPost, c))
	_ = h.rt.withV2Client(ctx, h.mp, sdk.HookMessageHasBeenUpdated, func(cli *sdk.UDSClient) error {
		return cli.MessageHasBeenUpdated(ctx, &wireReq)
	})
}

func (h *v2PluginHooks) ChannelWillBeArchived(c *plugin.Context, channel *model.Channel) string {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.ChannelWillBeArchived(c, channel)
	}
	return h.vetoChannelChange(sdk.HookChannelWillBeArchived, c, channel, (*sdk.UDSClient).ChannelWillBeArchived)
}

func (h *v2PluginHooks) ChannelWillBeRestored(c *plugin.Context, channel *model.Channel) string {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.ChannelWillBeRestored(c, channel)
	}
	return h.vetoChannelChange(sdk.HookChannelWillBeRestored, c, channel, (*sdk.UDSClient).ChannelWillBeRestored)
}

type channelHookCall func(*sdk.UDSClient, context.Context, *sdk.ChannelHookRequest) (*sdk.ChannelHookResponse, error)

// vetoChannelChange returns the plugin's rejection reason, or "" to allow the change.
func (h *v2PluginHooks) vetoChannelChange(hookName string, c *plugin.Context, channel *model.Channel, call channelHookCall) string {
	reason, err := h.rt.askChannelHook(h.mp, hookName, c, channel, call)
	if err != nil {
		h.rt.logHookFailed(h.mp.pluginID, hookName, err)
	}
	return reason
}

func (r *V2PluginRuntime) askChannelHook(mp *managedV2Plugin, hookName string, c *plugin.Context, channel *model.Channel, call channelHookCall) (string, error) {
	if !mp.implemented[hookName] || channel == nil {
		return "", nil
	}
	if err := r.checkHookScope(mp, hookName); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.effectiveTimeout(mp, hookPolicyFor(hookName).Timeout))
	defer cancel()
	resp, err := callV2(ctx, r, mp, hookName, func(cli *sdk.UDSClient) (*sdk.ChannelHookResponse, error) {
		return call(cli, ctx, &sdk.ChannelHookRequest{
			ChannelID:  channel.Id,
			TeamID:     channel.TeamId,
			ActorToken: r.mintActorToken(mp.pluginID, "", "", requestIDFromPluginCtx(c)),
		})
	})
	if err != nil {
		return "", err
	}
	return resp.RejectReason, nil
}

func (h *v2HooksWithRPCErr) ChannelWillBeRestoredWithRPCErr(c *plugin.Context, channel *model.Channel) (string, error) {
	return h.rt.askChannelHook(h.mp, sdk.HookChannelWillBeRestored, c, channel, (*sdk.UDSClient).ChannelWillBeRestored)
}

func (h *v2PluginHooks) PropertyValuesHaveBeenUpdated(c *plugin.Context, userID, groupID, targetType, targetID string, values, previousValues []*model.PropertyValue) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.PropertyValuesHaveBeenUpdated(c, userID, groupID, targetType, targetID, values, previousValues)
		return
	}
	if !h.rt.mayCall(h.mp, sdk.HookPropertyValuesHaveBeenUpdated) {
		return
	}
	ctx, cancel := h.hookContext(sdk.HookPropertyValuesHaveBeenUpdated)
	defer cancel()
	valJSON, _ := json.Marshal(values)
	fieldIDs := make([]string, 0, len(values))
	for _, v := range values {
		if v != nil && v.FieldID != "" {
			fieldIDs = append(fieldIDs, v.FieldID)
		}
	}
	_ = h.rt.withV2Client(ctx, h.mp, sdk.HookPropertyValuesHaveBeenUpdated, func(cli *sdk.UDSClient) error {
		return cli.PropertyValuesHaveBeenUpdated(ctx, &sdk.PropertyValuesUpdatedRequest{
			GroupID:    groupID,
			TargetType: targetType,
			TargetID:   targetID,
			FieldIDs:   fieldIDs,
			ValuesJSON: valJSON,
		})
	})
}

func (h *v2PluginHooks) GenerateSupportData(c *plugin.Context) ([]*model.FileData, error) {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.GenerateSupportData(c)
	}
	if !h.rt.mayCall(h.mp, sdk.HookGenerateSupportData) {
		return nil, nil
	}
	ctx, cancel := h.hookContext(sdk.HookGenerateSupportData)
	defer cancel()
	resp, err := callV2(ctx, h.rt, h.mp, sdk.HookGenerateSupportData, func(cli *sdk.UDSClient) (*sdk.SupportDataResponse, error) {
		return cli.GenerateSupportData(ctx)
	})
	if err != nil || resp == nil {
		return nil, err
	}
	if resp.Filename == "" && len(resp.Content) == 0 {
		return nil, nil
	}
	return []*model.FileData{{Filename: resp.Filename, Body: resp.Content}}, nil
}

func (h *v2PluginHooks) OnInstall(c *plugin.Context, event model.OnInstallEvent) error {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.OnInstall(c, event)
	}
	if !h.rt.mayCall(h.mp, sdk.HookOnInstall) {
		return nil
	}
	ctx, cancel := h.hookContext(sdk.HookOnInstall)
	defer cancel()
	return h.rt.withV2Client(ctx, h.mp, sdk.HookOnInstall, func(cli *sdk.UDSClient) error {
		return cli.OnInstall(ctx, &sdk.LifecycleRequest{
			PluginID: h.mp.pluginID,
			Version:  h.mp.manifest.Version,
			UserID:   event.UserId,
		})
	})
}

func (h *v2PluginHooks) EntityLookup(c *plugin.Context, req *model.EntityLookupRequest) (*model.EntityCard, error) {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.EntityLookup(c, req)
	}
	if !h.rt.mayCall(h.mp, sdk.HookEntityLookup) || req == nil {
		return nil, nil
	}
	ctx, cancel := h.hookContext(sdk.HookEntityLookup)
	defer cancel()
	resp, err := callV2(ctx, h.rt, h.mp, sdk.HookEntityLookup, func(cli *sdk.UDSClient) (*sdk.EntityLookupResponse, error) {
		return cli.EntityLookup(ctx, &sdk.EntityLookupRequest{
			EntityRef:  req.Value,
			Provider:   req.Provider,
			Type:       req.Type,
			UserID:     req.UserID,
			PostID:     req.PostID,
			CreateAtMS: req.CreateAt,
			ActorToken: h.rt.mintActorToken(h.mp.pluginID, req.UserID, "", requestIDFromPluginCtx(c)),
		})
	})
	if err != nil || resp == nil || !resp.Found {
		return nil, err
	}
	return &model.EntityCard{
		TypeID:  req.Type,
		Value:   req.Value,
		Title:   resp.Title,
		Summary: resp.Subtitle,
		URL:     resp.URL,
	}, nil
}

func (h *v2PluginHooks) FileWillBeUploaded(c *plugin.Context, info *model.FileInfo, file io.Reader, output io.Writer) (*model.FileInfo, string) {
	if !h.rt.mayCall(h.mp, sdk.HookFileWillBeUploaded) || info == nil || file == nil {
		return info, ""
	}
	if h.mp.mode == PluginMode2RemoteRunner {
		return h.fileWillBeUploadedMode2(c, info, file, output)
	}
	ctx, cancel := h.hookContext(sdk.HookFileWillBeUploaded)
	defer cancel()

	// A retry on another replica needs the whole file again.
	seeker, canRewind := file.(io.Seeker)
	var start int64
	if canRewind {
		var err error
		start, err = seeker.Seek(0, io.SeekCurrent)
		canRewind = err == nil
	}
	input := &readTracker{r: file}

	var replacement bytes.Buffer
	var rejectReason string
	err := h.rt.withV2Client(ctx, h.mp, sdk.HookFileWillBeUploaded, func(cli *sdk.UDSClient) error {
		if input.used {
			if !canRewind {
				return errUploadNotRepeatable
			}
			if _, err := seeker.Seek(start, io.SeekStart); err != nil {
				return err
			}
		}
		replacement.Reset()
		var callErr error
		rejectReason, callErr = streamUpload(ctx, cli, info, input, &replacement, h.rt.maxUploadSize())
		return callErr
	})
	if err != nil {
		h.rt.logHookFailed(h.mp.pluginID, sdk.HookFileWillBeUploaded, err)
		return info, ""
	}
	if rejectReason != "" {
		return nil, rejectReason
	}
	if output != nil {
		if _, err := replacement.WriteTo(output); err != nil {
			h.rt.logHookFailed(h.mp.pluginID, sdk.HookFileWillBeUploaded, err)
		}
	}
	return info, ""
}

// fileWillBeUploadedMode2 lets the plugin read the file and write its replacement at the same time.
func (h *v2PluginHooks) fileWillBeUploadedMode2(c *plugin.Context, info *model.FileInfo, file io.Reader, output io.Writer) (*model.FileInfo, string) {
	start := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// A large file may take long, so the limit starts again with every part of it.
	limit := h.rt.effectiveTimeout(h.mp, mode2HookTimeout(sdk.HookFileWillBeUploaded))
	timer := time.AfterFunc(limit, cancel)
	defer timer.Stop()

	replacement := &limitedBuffer{max: h.rt.maxUploadSize()}
	changed, rejectReason, err := plugin.CallFileWillBeUploaded(func(arguments []byte, file io.Reader, output io.Writer) ([]byte, error) {
		return h.mp.bridgeClient.FileWillBeUploaded(ctx, arguments, file, output, func() { timer.Reset(limit) })
	}, c, info, file, replacement)
	h.rt.observeHook(ctx, h.mp.pluginID, sdk.HookFileWillBeUploaded, start, err)
	if err != nil {
		h.rt.logHookFailed(h.mp.pluginID, sdk.HookFileWillBeUploaded, err)
		return info, ""
	}
	if rejectReason == "" && output != nil {
		if _, err = replacement.WriteTo(output); err != nil {
			h.rt.logHookFailed(h.mp.pluginID, sdk.HookFileWillBeUploaded, err)
		}
	}
	return changed, rejectReason
}

func (h *v2PluginHooks) ServeMetrics(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
	if h.mp.mode != PluginMode2RemoteRunner || !h.mp.implemented["ServeMetrics"] {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.rt.effectiveTimeout(h.mp, mode2HookTimeout("ServeMetrics")))
	defer cancel()
	if err := h.mp.bridgeClient.ServeMetrics(ctx, w, r.WithContext(ctx)); err != nil {
		h.rt.logHookFailed(h.mp.pluginID, "ServeMetrics", err)
		http.Error(w, "the metrics of the plugin are not available", http.StatusBadGateway)
	}
}

type limitedBuffer struct {
	bytes.Buffer
	max int64
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if int64(b.Len()+len(p)) > b.max {
		return 0, errReplacementTooLarge
	}
	return b.Buffer.Write(p)
}

var (
	errUploadNotRepeatable = errors.New("the connection to the plugin broke and the upload cannot be sent again")
	errReplacementTooLarge = errors.New("the replacement file is larger than the maximum file size")
)

type readTracker struct {
	r    io.Reader
	used bool
}

func (t *readTracker) Read(p []byte) (int, error) {
	t.used = true
	return t.r.Read(p)
}

func (r *V2PluginRuntime) maxUploadSize() int64 {
	if r.ch != nil && r.ch.cfgSvc != nil {
		if limit := r.ch.cfgSvc.Config().FileSettings.MaxFileSize; limit != nil {
			return *limit
		}
	}
	return 100 * 1024 * 1024
}

// streamUpload sends file to the plugin and collects its replacement, which is complete only if the
// error is nil.
func streamUpload(ctx context.Context, cli *sdk.UDSClient, info *model.FileInfo, file io.Reader, replacement *bytes.Buffer, maxSize int64) (rejectReason string, err error) {
	// Canceling the stream makes the plugin see an error, not the end of the file.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := cli.HooksClient().FileWillBeUploaded(ctx)
	if err != nil {
		return "", err
	}

	send := func(data []byte, eof bool) error {
		return stream.Send(&pb.FileUploadChunk{FileId: info.Id, ChannelId: info.ChannelId, Data: data, Eof: eof})
	}
	buf := make([]byte, 64*1024)
	for {
		n, readErr := file.Read(buf)
		if readErr != nil && readErr != io.EOF {
			return "", readErr
		}
		eof := readErr == io.EOF
		sendErr := send(slices.Clone(buf[:n]), eof)
		// io.EOF means the plugin answered early or the stream broke; Recv says which.
		if eof || sendErr == io.EOF {
			break
		}
		if sendErr != nil {
			return "", sendErr
		}
	}
	if err := stream.CloseSend(); err != nil {
		return "", err
	}

	for {
		msg, err := stream.Recv()
		if err == io.EOF {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if reason := msg.GetRejectReason(); reason != "" {
			return reason, nil
		}
		if int64(replacement.Len()+len(msg.GetData())) > maxSize {
			return "", errReplacementTooLarge
		}
		replacement.Write(msg.GetData())
	}
}

// Shared channels move their cursor when a sync call returns no error, so a call that did not reach
// the plugin must return one.

func (h *v2PluginHooks) OnSharedChannelsSyncMsg(msg *model.SyncMsg, rc *model.RemoteCluster) (model.SyncResponse, error) {
	if h.mp.mode2HooksErr == nil {
		return h.Hooks.OnSharedChannelsSyncMsg(msg, rc)
	}
	resp, err, rpcErr := h.mp.mode2HooksErr.OnSharedChannelsSyncMsgWithRPCErr(msg, rc)
	return resp, cmp.Or(rpcErr, err)
}

func (h *v2PluginHooks) OnSharedChannelsAttachmentSyncMsg(fi *model.FileInfo, post *model.Post, rc *model.RemoteCluster) error {
	if h.mp.mode2HooksErr == nil {
		return h.Hooks.OnSharedChannelsAttachmentSyncMsg(fi, post, rc)
	}
	err, rpcErr := h.mp.mode2HooksErr.OnSharedChannelsAttachmentSyncMsgWithRPCErr(fi, post, rc)
	return cmp.Or(rpcErr, err)
}

func (h *v2PluginHooks) OnSharedChannelsProfileImageSyncMsg(user *model.User, rc *model.RemoteCluster) error {
	if h.mp.mode2HooksErr == nil {
		return h.Hooks.OnSharedChannelsProfileImageSyncMsg(user, rc)
	}
	err, rpcErr := h.mp.mode2HooksErr.OnSharedChannelsProfileImageSyncMsgWithRPCErr(user, rc)
	return cmp.Or(rpcErr, err)
}

func (h *v2PluginHooks) UserHasBeenCreated(c *plugin.Context, user *model.User) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.UserHasBeenCreated(c, user)
		return
	}
	key := ""
	if user != nil {
		key = user.Id
	}
	h.enqueueEvent("UserHasBeenCreated", key, userForV2Plugin(user))
}

func (h *v2PluginHooks) UserHasLoggedIn(c *plugin.Context, user *model.User) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.UserHasLoggedIn(c, user)
		return
	}
	key := ""
	if user != nil {
		key = user.Id
	}
	h.enqueueEvent("UserHasLoggedIn", key, userForV2Plugin(user))
}

func (h *v2PluginHooks) UserHasBeenDeactivated(c *plugin.Context, user *model.User) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.UserHasBeenDeactivated(c, user)
		return
	}
	key := ""
	if user != nil {
		key = user.Id
	}
	h.enqueueEvent("UserHasBeenDeactivated", key, userForV2Plugin(user))
}

func (h *v2PluginHooks) MessageHasBeenDeleted(c *plugin.Context, post *model.Post) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.MessageHasBeenDeleted(c, post)
		return
	}
	key := ""
	if post != nil {
		key = post.ChannelId
	}
	h.enqueueEvent("MessageHasBeenDeleted", key, post)
}

func (h *v2PluginHooks) ChannelHasBeenCreated(c *plugin.Context, channel *model.Channel) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.ChannelHasBeenCreated(c, channel)
		return
	}
	key := ""
	if channel != nil {
		key = channel.Id
	}
	h.enqueueEvent("ChannelHasBeenCreated", key, channel)
}

func (h *v2PluginHooks) UserHasJoinedChannel(c *plugin.Context, channelMember *model.ChannelMember, actor *model.User) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.UserHasJoinedChannel(c, channelMember, actor)
		return
	}
	key := ""
	if channelMember != nil {
		key = channelMember.ChannelId
	}
	h.enqueueEvent("UserHasJoinedChannel", key, map[string]any{"channel_member": channelMember, "actor_id": userID(actor)})
}

func (h *v2PluginHooks) UserHasLeftChannel(c *plugin.Context, channelMember *model.ChannelMember, actor *model.User) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.UserHasLeftChannel(c, channelMember, actor)
		return
	}
	key := ""
	if channelMember != nil {
		key = channelMember.ChannelId
	}
	h.enqueueEvent("UserHasLeftChannel", key, map[string]any{"channel_member": channelMember, "actor_id": userID(actor)})
}

func (h *v2PluginHooks) UserHasJoinedTeam(c *plugin.Context, teamMember *model.TeamMember, actor *model.User) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.UserHasJoinedTeam(c, teamMember, actor)
		return
	}
	key := ""
	if teamMember != nil {
		key = teamMember.TeamId
	}
	h.enqueueEvent("UserHasJoinedTeam", key, map[string]any{"team_member": teamMember, "actor_id": userID(actor)})
}

func (h *v2PluginHooks) UserHasLeftTeam(c *plugin.Context, teamMember *model.TeamMember, actor *model.User) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.UserHasLeftTeam(c, teamMember, actor)
		return
	}
	key := ""
	if teamMember != nil {
		key = teamMember.TeamId
	}
	h.enqueueEvent("UserHasLeftTeam", key, map[string]any{"team_member": teamMember, "actor_id": userID(actor)})
}

func (h *v2PluginHooks) ReactionHasBeenAdded(c *plugin.Context, reaction *model.Reaction) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.ReactionHasBeenAdded(c, reaction)
		return
	}
	key := ""
	if reaction != nil {
		key = reaction.PostId
	}
	h.enqueueEvent("ReactionHasBeenAdded", key, reaction)
}

func (h *v2PluginHooks) ReactionHasBeenRemoved(c *plugin.Context, reaction *model.Reaction) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.ReactionHasBeenRemoved(c, reaction)
		return
	}
	key := ""
	if reaction != nil {
		key = reaction.PostId
	}
	h.enqueueEvent("ReactionHasBeenRemoved", key, reaction)
}

func (h *v2PluginHooks) PreferencesHaveChanged(c *plugin.Context, preferences []model.Preference) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.PreferencesHaveChanged(c, preferences)
		return
	}
	h.enqueueEvent("PreferencesHaveChanged", h.mp.pluginID, preferences)
}

func (h *v2PluginHooks) UserWillLogIn(c *plugin.Context, user *model.User) string {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.UserWillLogIn(c, user)
	}
	if !h.rt.mayCall(h.mp, "UserWillLogIn") {
		return ""
	}
	var out struct {
		RejectReason string `json:"reject_reason"`
	}
	if err := h.invokeRawHook("UserWillLogIn", userForV2Plugin(user), &out); err != nil {
		h.rt.logHookFailed(h.mp.pluginID, "UserWillLogIn", err)
		return ""
	}
	return out.RejectReason
}

// OnSAMLLogin and ConfigurationWillBeSaved return a *hookCallError if the plugin did not answer.
func (h *v2PluginHooks) OnSAMLLogin(c *plugin.Context, user *model.User, assertion *saml2.AssertionInfo) error {
	if h.mp.mode2HooksErr != nil {
		rejected, err := h.mp.mode2HooksErr.OnSAMLLoginWithRPCErr(c, user, assertion)
		if err != nil {
			return &hookCallError{err: err}
		}
		return rejected
	}
	var out struct {
		Error string `json:"error"`
	}
	if err := h.invokeRequiredHook(hookOnSAMLLogin, map[string]any{"user": userForV2Plugin(user)}, &out); err != nil {
		return err
	}
	if out.Error != "" {
		return errors.New(out.Error)
	}
	return nil
}

// ConfigurationWillBeSaved does not show a v2 plugin how to connect to the database, which it also
// cannot change.
func (h *v2PluginHooks) ConfigurationWillBeSaved(newCfg *model.Config) (*model.Config, error) {
	if h.mp.mode == PluginMode2RemoteRunner {
		cfg, err := h.configurationWillBeSaved(newCfg)
		if err == nil && cfg != nil {
			keepUnsentSettings(cfg, newCfg)
		}
		return cfg, err
	}
	shown := newCfg.Clone()
	shown.SqlSettings.DataSource = model.NewPointer("")
	shown.SqlSettings.DataSourceReplicas = []string{}
	shown.SqlSettings.DataSourceSearchReplicas = []string{}
	shown.SqlSettings.ReplicaLagSettings = []*model.ReplicaLagSettings{}

	cfg, err := h.configurationWillBeSaved(shown)
	if err != nil || cfg == nil {
		return cfg, err
	}
	cfg.SqlSettings.DataSource = newCfg.SqlSettings.DataSource
	cfg.SqlSettings.DataSourceReplicas = newCfg.SqlSettings.DataSourceReplicas
	cfg.SqlSettings.DataSourceSearchReplicas = newCfg.SqlSettings.DataSourceSearchReplicas
	cfg.SqlSettings.ReplicaLagSettings = newCfg.SqlSettings.ReplicaLagSettings
	return cfg, nil
}

func (h *v2PluginHooks) configurationWillBeSaved(newCfg *model.Config) (*model.Config, error) {
	if h.mp.mode2HooksErr != nil {
		cfg, rejected, err := h.mp.mode2HooksErr.ConfigurationWillBeSavedWithRPCErr(newCfg)
		if err != nil {
			return nil, &hookCallError{err: err}
		}
		return cfg, rejected
	}
	var out struct {
		Config *model.Config `json:"config"`
		Error  string        `json:"error"`
	}
	if err := h.invokeRequiredHook(hookConfigurationWillBeSaved, newCfg, &out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, errors.New(out.Error)
	}
	if out.Config != nil {
		return out.Config, nil
	}
	return newCfg, nil
}

func (h *v2PluginHooks) invokeRequiredHook(hookName string, reqPayload any, respOut any) error {
	if !h.mp.implemented[hookName] {
		return nil
	}
	err := h.rt.checkHookScope(h.mp, hookName)
	if err == nil {
		err = h.invokeRawHook(hookName, reqPayload, respOut)
	}
	if err != nil {
		return &hookCallError{err: err}
	}
	return nil
}

func requestIDFromPluginCtx(c *plugin.Context) string {
	if c == nil {
		return ""
	}
	return c.RequestId
}
