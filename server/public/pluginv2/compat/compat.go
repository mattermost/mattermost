// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package compat provides v1 plugin.API-style convenience wrappers over *pluginv2.GatewayClient
// so native v2 plugin ports can share one tested adapter instead of maintaining private shims.
package compat

import (
	"context"
	"encoding/json"
	"time"

	pluginv2 "github.com/mattermost/mattermost/server/public/pluginv2"
)

const DefaultTimeout = 10 * time.Second

// API wraps a *pluginv2.GatewayClient with v1-ergonomic synchronous methods
// bounded by a default context timeout.
type API struct {
	gw      *pluginv2.GatewayClient
	timeout time.Duration
}

// New returns a compat API adapter backed by gw.
func New(gw *pluginv2.GatewayClient) *API {
	return &API{gw: gw, timeout: DefaultTimeout}
}

// WithTimeout overrides the per-call timeout.
func (a *API) WithTimeout(d time.Duration) *API {
	if d > 0 {
		a.timeout = d
	}
	return a
}

// Gateway returns the underlying *pluginv2.GatewayClient.
func (a *API) Gateway() *pluginv2.GatewayClient {
	return a.gw
}

func (a *API) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), a.timeout)
}

func (a *API) GetConfig() (*pluginv2.SiteConfig, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetConfig(ctx)
}

func (a *API) GetDiagnosticId() (string, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetDiagnosticId(ctx)
}

func (a *API) GetServerVersion() (string, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetServerVersion(ctx)
}

func (a *API) GetPluginStatus(pluginID string) (*pluginv2.PluginStatus, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetPluginStatus(ctx, pluginID)
}

func (a *API) DisableSelf(pluginID string) error {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.DisablePlugin(ctx, pluginID)
}

func (a *API) HasPermissionTo(userID, permissionID string) (bool, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.HasPermissionTo(ctx, userID, permissionID)
}

func (a *API) GetChannel(channelID string) (*pluginv2.Channel, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetChannel(ctx, "", channelID)
}

func (a *API) GetChannelStats(channelID string) (*pluginv2.ChannelStats, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetChannelStats(ctx, channelID)
}

func (a *API) GetChannelByNameForTeamName(teamName, channelName string, includeDeleted bool) (*pluginv2.Channel, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetChannelByNameForTeamName(ctx, teamName, channelName, includeDeleted)
}

func (a *API) GetChannelMembers(channelID string, page, perPage int) ([]*pluginv2.ChannelMember, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetChannelMembers(ctx, channelID, int32(page), int32(perPage))
}

func (a *API) GetUsers(opts *pluginv2.GetUsersOptions) ([]*pluginv2.User, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetUsers(ctx, opts)
}

func (a *API) GetUsersInChannel(channelID, sortBy string, page, perPage int) ([]*pluginv2.User, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetUsersInChannel(ctx, &pluginv2.GetUsersInChannelOptions{
		ChannelID: channelID,
		SortBy:    sortBy,
		Page:      int32(page),
		PerPage:   int32(perPage),
	})
}

func (a *API) GetUser(userID string) (*pluginv2.User, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.GetUser(ctx, "", userID)
}

func (a *API) CreatePost(req *pluginv2.CreatePostRequest) (*pluginv2.Post, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.CreatePost(ctx, "", req)
}

func (a *API) DeleteEphemeralPost(userID, postID string) error {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.DeleteEphemeralPost(ctx, userID, postID)
}

func (a *API) KVGet(key string) ([]byte, error) {
	ctx, cancel := a.ctx()
	defer cancel()
	val, found, err := a.gw.KVGet(ctx, key)
	if err != nil || !found {
		return nil, err
	}
	return val, nil
}

func (a *API) KVSet(key string, value []byte) error {
	ctx, cancel := a.ctx()
	defer cancel()
	return a.gw.KVSet(ctx, key, value, 0)
}

func (a *API) KVGetJSON(key string, dst any) (bool, error) {
	raw, err := a.KVGet(key)
	if err != nil || len(raw) == 0 {
		return false, err
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return false, err
	}
	return true, nil
}

func (a *API) KVSetJSON(key string, src any) error {
	raw, err := json.Marshal(src)
	if err != nil {
		return err
	}
	return a.KVSet(key, raw)
}
