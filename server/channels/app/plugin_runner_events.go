// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"net"
	"time"

	"google.golang.org/grpc/peer"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	runnerEventLimit = 10 * time.Second
	// runnerEventConnectLimit is how long an event waits for this server to connect to the plugin.
	runnerEventConnectLimit = 30 * time.Second
)

// runnerEventAPI sends the cluster events of a plugin in a pod to its other pods. The Mattermost
// cluster is not used: each server would call one pod, so some pods would get an event several times
// and others never.
type runnerEventAPI struct {
	*runnerCommandAPI
	senderIP string
}

func callerIP(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok || p.Addr == nil {
		return ""
	}
	host, _, _ := net.SplitHostPort(p.Addr.String())
	return host
}

// PublishPluginClusterEvent ignores TargetId, because it names a server and not a pod.
func (api *runnerEventAPI) PublishPluginClusterEvent(ev model.PluginClusterEvent, _ model.PluginClusterEventSendOptions) error {
	rt := api.app.ch.GetPluginRuntime()
	if rt == nil {
		return errPluginsOff
	}
	ev.SourceId = ""
	if cluster := api.app.Cluster(); cluster != nil {
		ev.SourceId = cluster.GetClusterId()
	}
	go rt.v2.sendEventToOtherPods(api.id, api.senderIP, ev) // the shutdown of the server does not wait for it
	return nil
}

func (r *V2PluginRuntime) sendEventToOtherPods(pluginID, senderIP string, ev model.PluginClusterEvent) {
	warn := func(err error) {
		r.log().Warn("A plugin event did not reach every pod of the plugin", mlog.String("plugin_id", pluginID), mlog.String("event_id", ev.Id), mlog.Err(err))
	}
	mp, err := r.activePlugin(pluginID)
	for giveUp := time.Now().Add(runnerEventConnectLimit); err != nil; mp, err = r.activePlugin(pluginID) {
		if time.Now().After(giveUp) {
			warn(err)
			return
		}
		time.Sleep(time.Second)
	}
	if mp.bridgeClient == nil || !mp.implemented["OnPluginClusterEvent"] {
		return
	}
	call := func(ctx context.Context, method string, payload []byte) ([]byte, error) {
		ctx, cancel := context.WithTimeout(ctx, runnerEventLimit)
		defer cancel()
		return nil, mp.bridgeClient.CallOthers(ctx, senderIP, method, payload)
	}
	_, hooks, closer := plugin.NewRPCClientHooks(call, r.serverLogger(), []string{"OnPluginClusterEvent"})
	defer closer.Close()
	if err = hooks.OnPluginClusterEventWithRPCErr(&plugin.Context{}, ev); err != nil {
		warn(err)
	}
}
