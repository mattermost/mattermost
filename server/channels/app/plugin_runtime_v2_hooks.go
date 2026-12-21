// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	saml2 "github.com/mattermost/gosaml2"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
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
)

// HookParityEntry describes the dispatch path for a single plugin.Hooks method across Modes 2-4.
type HookParityEntry struct {
	HookName string
	Mode2    HookDispatchKind
	Mode3    HookDispatchKind
	Mode4    HookDispatchKind
	RiskTier contract.RiskTier // empty means Standard unless manifest elevates
}

// HookDispatchMatrix returns the complete parity matrix covering every method on plugin.Hooks.
func HookDispatchMatrix() []HookParityEntry {
	return []HookParityEntry{
		{HookName: "OnActivate", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchLifecycle, Mode4: HookDispatchLifecycle},
		{HookName: "Implemented", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnDeactivate", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnConfigurationChange", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "ServeHTTP", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchStreamingRPC, Mode4: HookDispatchStreamingRPC},
		{HookName: "ExecuteCommand", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "UserHasBeenCreated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "UserWillLogIn", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook, RiskTier: contract.TierCritical},
		{HookName: "UserHasLoggedIn", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "MessageWillBePosted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "MessageWillBeUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "MessageHasBeenPosted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "MessageHasBeenUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "MessagesWillBeConsumed", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "MessagesWillBeConsumedWithContext", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "MessageHasBeenDeleted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "ChannelHasBeenCreated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "ChannelWillBeArchived", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "ChannelMemberWillBeAdded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "UserHasJoinedChannel", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "UserHasLeftChannel", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "TeamMemberWillBeAdded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "UserHasJoinedTeam", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "UserHasLeftTeam", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "FileWillBeUploaded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchStreamingRPC, Mode4: HookDispatchStreamingRPC},
		{HookName: "FileWillBeDownloaded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "ReactionHasBeenAdded", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "ReactionHasBeenRemoved", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "OnPluginClusterEvent", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "OnWebSocketConnect", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "OnWebSocketDisconnect", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "WebSocketMessageHasBeenPosted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "RunDataRetention", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "OnInstall", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnSendDailyTelemetry", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "OnCloudLimitsUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "OnLicenseChanged", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "ConfigurationWillBeSaved", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook, RiskTier: contract.TierCritical},
		{HookName: "EmailNotificationWillBeSent", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "NotificationWillBePushed", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "UserHasBeenDeactivated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "ServeMetrics", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchStreamingRPC, Mode4: HookDispatchStreamingRPC},
		{HookName: "OnSharedChannelsSyncMsg", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "OnSharedChannelsPing", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "PreferencesHaveChanged", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchEventBus, Mode4: HookDispatchEventBus},
		{HookName: "OnSharedChannelsAttachmentSyncMsg", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "OnSharedChannelsProfileImageSyncMsg", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "GenerateSupportData", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnSAMLLogin", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook, RiskTier: contract.TierCritical},
		{HookName: "ChannelWillBeUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "ChannelWillBeRestored", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "ScheduledPostWillBeCreated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "DraftWillBeUpserted", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
		{HookName: "PropertyValuesHaveBeenUpdated", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "EntityLookup", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnEvent", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchTypedRPC, Mode4: HookDispatchTypedRPC},
		{HookName: "OnActionCall", Mode2: HookDispatchMode2Bridge, Mode3: HookDispatchRawHook, Mode4: HookDispatchRawHook},
	}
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
	return r.withV2Client(ctx, mp, func(cli *sdk.UDSClient) error {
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

// DispatchHookToActive fans out a hook callback to every active v2 plugin (Modes 2, 3, and 4)
// in deterministic plugin ID order, stopping early if fn returns false.
func (r *V2PluginRuntime) DispatchHookToActive(hookName string, fn func(hooks plugin.Hooks, manifest *model.Manifest) bool) {
	for _, mp := range r.snapshotActiveSorted() {
		if hookName != "" && !mp.implemented[hookName] && mp.mode != PluginMode2RemoteRunner {
			continue
		}
		if !fn(mp.hooks, mp.manifest) {
			return
		}
	}
}

// enqueueEvent delivers an async hook through the event dispatcher if the plugin
// implements it or the generic DeliverEvent hook.
func (h *v2PluginHooks) enqueueEvent(eventType, orderingKey string, payload any) {
	if !h.mp.implemented[eventType] && !h.mp.implemented[sdk.HookDeliverEvent] {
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

func (h *v2PluginHooks) invokeRawHook(hookName string, reqPayload any, respOut any) error {
	rawReq, err := json.Marshal(reqPayload)
	if err != nil {
		return err
	}
	ctx, cancel := h.hookContext(hookName)
	defer cancel()
	rawResp, err := callV2(ctx, h.rt, h.mp, func(cli *sdk.UDSClient) ([]byte, error) {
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
	if !h.mp.implemented[sdk.HookMessageHasBeenUpdated] {
		return
	}
	ctx, cancel := h.hookContext(sdk.HookMessageHasBeenUpdated)
	defer cancel()
	wireReq := buildMessageHookRequest(newPost, oldPost, c, h.rt.mintActorTokenForPost(h.mp.pluginID, newPost, c))
	_ = h.rt.withV2Client(ctx, h.mp, func(cli *sdk.UDSClient) error {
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

// vetoChannelChange returns the plugin's rejection reason, or "" to allow the change.
func (h *v2PluginHooks) vetoChannelChange(hookName string, c *plugin.Context, channel *model.Channel,
	call func(*sdk.UDSClient, context.Context, *sdk.ChannelHookRequest) (*sdk.ChannelHookResponse, error),
) string {
	if !h.mp.implemented[hookName] || channel == nil {
		return ""
	}
	ctx, cancel := h.hookContext(hookName)
	defer cancel()
	resp, err := callV2(ctx, h.rt, h.mp, func(cli *sdk.UDSClient) (*sdk.ChannelHookResponse, error) {
		return call(cli, ctx, &sdk.ChannelHookRequest{
			ChannelID:  channel.Id,
			TeamID:     channel.TeamId,
			ActorToken: h.rt.mintActorToken(h.mp.pluginID, "", "", requestIDFromPluginCtx(c)),
		})
	})
	if err != nil || resp == nil {
		return ""
	}
	return resp.RejectReason
}

func (h *v2PluginHooks) PropertyValuesHaveBeenUpdated(c *plugin.Context, userID, groupID, targetType, targetID string, values, previousValues []*model.PropertyValue) {
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.PropertyValuesHaveBeenUpdated(c, userID, groupID, targetType, targetID, values, previousValues)
		return
	}
	if !h.mp.implemented[sdk.HookPropertyValuesHaveBeenUpdated] {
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
	_ = h.rt.withV2Client(ctx, h.mp, func(cli *sdk.UDSClient) error {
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
	if !h.mp.implemented[sdk.HookGenerateSupportData] {
		return nil, nil
	}
	ctx, cancel := h.hookContext(sdk.HookGenerateSupportData)
	defer cancel()
	resp, err := callV2(ctx, h.rt, h.mp, func(cli *sdk.UDSClient) (*sdk.SupportDataResponse, error) {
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
	if !h.mp.implemented[sdk.HookOnInstall] {
		return nil
	}
	ctx, cancel := h.hookContext(sdk.HookOnInstall)
	defer cancel()
	return h.rt.withV2Client(ctx, h.mp, func(cli *sdk.UDSClient) error {
		return cli.OnInstall(ctx, &sdk.LifecycleRequest{
			PluginID: h.mp.pluginID,
			Version:  h.mp.manifest.Version,
		})
	})
}

func (h *v2PluginHooks) EntityLookup(c *plugin.Context, req *model.EntityLookupRequest) (*model.EntityCard, error) {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.EntityLookup(c, req)
	}
	if !h.mp.implemented[sdk.HookEntityLookup] || req == nil {
		return nil, nil
	}
	ctx, cancel := h.hookContext(sdk.HookEntityLookup)
	defer cancel()
	resp, err := callV2(ctx, h.rt, h.mp, func(cli *sdk.UDSClient) (*sdk.EntityLookupResponse, error) {
		return cli.EntityLookup(ctx, &sdk.EntityLookupRequest{
			EntityRef:  req.Value,
			UserID:     req.UserID,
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
	}, nil
}

func (h *v2PluginHooks) FileWillBeUploaded(c *plugin.Context, info *model.FileInfo, file io.Reader, output io.Writer) (*model.FileInfo, string) {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.FileWillBeUploaded(c, info, file, output)
	}
	if !h.mp.implemented[sdk.HookFileWillBeUploaded] || info == nil {
		return info, ""
	}
	ctx, cancel := h.hookContext(sdk.HookFileWillBeUploaded)
	defer cancel()
	var rejectReason string
	err := h.rt.withV2Client(ctx, h.mp, func(cli *sdk.UDSClient) error {
		stream, streamErr := cli.HooksClient().FileWillBeUploaded(ctx)
		if streamErr != nil {
			return streamErr
		}
		sentAny := false
		if file != nil {
			buf := make([]byte, 64*1024)
			for {
				n, rerr := file.Read(buf)
				if n > 0 {
					sentAny = true
					chunk := make([]byte, n)
					copy(chunk, buf[:n])
					if sendErr := stream.Send(&pb.FileUploadChunk{
						FileId:    info.Id,
						ChannelId: info.ChannelId,
						Data:      chunk,
						Eof:       rerr == io.EOF,
					}); sendErr != nil {
						return sendErr
					}
				}
				if rerr == io.EOF {
					break
				}
				if rerr != nil {
					return rerr
				}
			}
		}
		// An empty upload still sends one chunk so the plugin sees the file.
		if !sentAny {
			if sendErr := stream.Send(&pb.FileUploadChunk{
				FileId:    info.Id,
				ChannelId: info.ChannelId,
				Eof:       true,
			}); sendErr != nil {
				return sendErr
			}
		}
		if sendErr := stream.CloseSend(); sendErr != nil {
			return sendErr
		}
		for {
			msg, rerr := stream.Recv()
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return rerr
			}
			if msg.GetRejectReason() != "" {
				rejectReason = msg.GetRejectReason()
				return nil
			}
			if len(msg.GetData()) > 0 && output != nil {
				if _, werr := output.Write(msg.GetData()); werr != nil {
					return werr
				}
			}
			if msg.GetEof() {
				break
			}
		}
		return nil
	})
	if err != nil || rejectReason == "" {
		return info, ""
	}
	return nil, rejectReason
}

func (h *v2PluginHooks) OnEvent(c *plugin.Context, delivery *model.EventDelivery) error {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.OnEvent(c, delivery)
	}
	if !h.mp.implemented["OnEvent"] && !h.mp.implemented[sdk.HookDeliverEvent] {
		return nil
	}
	if delivery == nil {
		return nil
	}
	ctx, cancel := h.hookContext(sdk.HookDeliverEvent)
	defer cancel()
	payload, _ := json.Marshal(delivery.Payload)
	return h.rt.withV2Client(ctx, h.mp, func(cli *sdk.UDSClient) error {
		resp, err := cli.DeliverEvent(ctx, &sdk.DeliverEventRequest{
			EventID:     delivery.ID,
			EventType:   delivery.Event,
			OrderingKey: delivery.EnvelopeID,
			PayloadJSON: payload,
		})
		if err != nil {
			return err
		}
		if resp != nil && !resp.Ack {
			return errors.New(resp.ErrorMessage)
		}
		return nil
	})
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
	h.enqueueEvent("UserHasBeenCreated", key, user)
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
	h.enqueueEvent("UserHasLoggedIn", key, user)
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
	h.enqueueEvent("UserHasBeenDeactivated", key, user)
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
	h.enqueueEvent("UserHasJoinedChannel", key, map[string]any{"channel_member": channelMember, "actor": actor})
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
	h.enqueueEvent("UserHasLeftChannel", key, map[string]any{"channel_member": channelMember, "actor": actor})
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
	h.enqueueEvent("UserHasJoinedTeam", key, map[string]any{"team_member": teamMember, "actor": actor})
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
	h.enqueueEvent("UserHasLeftTeam", key, map[string]any{"team_member": teamMember, "actor": actor})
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
	if !h.mp.implemented["UserWillLogIn"] {
		return ""
	}
	var out struct {
		RejectReason string `json:"reject_reason"`
	}
	if err := h.invokeRawHook("UserWillLogIn", user, &out); err != nil {
		return ""
	}
	return out.RejectReason
}

func (h *v2PluginHooks) OnSAMLLogin(c *plugin.Context, user *model.User, assertion *saml2.AssertionInfo) error {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.OnSAMLLogin(c, user, assertion)
	}
	if !h.mp.implemented["OnSAMLLogin"] {
		return nil
	}
	var out struct {
		Error string `json:"error"`
	}
	if err := h.invokeRawHook("OnSAMLLogin", map[string]any{"user": user}, &out); err != nil {
		return err
	}
	if out.Error != "" {
		return errors.New(out.Error)
	}
	return nil
}

func (h *v2PluginHooks) ConfigurationWillBeSaved(newCfg *model.Config) (*model.Config, error) {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.ConfigurationWillBeSaved(newCfg)
	}
	if !h.mp.implemented["ConfigurationWillBeSaved"] {
		return newCfg, nil
	}
	var out struct {
		Config *model.Config `json:"config"`
		Error  string        `json:"error"`
	}
	if err := h.invokeRawHook("ConfigurationWillBeSaved", newCfg, &out); err != nil {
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

func requestIDFromPluginCtx(c *plugin.Context) string {
	if c == nil {
		return ""
	}
	return c.RequestId
}
