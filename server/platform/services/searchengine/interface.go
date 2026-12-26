// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package searchengine

import (
	"context"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// SearchPageInfo says what lies past a page of post or file search results.
type SearchPageInfo struct {
	// HasNext reports whether a later page has more results.
	HasNext bool
	// Truncated reports whether more matches exist than paging can reach.
	Truncated bool
}

type SearchEngineInterface interface {
	// Start initializes the engine connection. Implementations must set the
	// initial health state (e.g. healthy) before returning, because the broker
	// may call IsHealthy() immediately after Start() returns.
	Start(ctx context.Context) *model.AppError
	// Stop tears down the engine connection. Implementations must clear the
	// health flag (i.e. set unhealthy) during Stop so that the broker does not
	// route queries to a stopped engine.
	Stop() *model.AppError
	HealthCheck(rctx request.CTX) *model.AppError
	GetFullVersion() string
	GetVersion() int
	GetPlugins() []string
	UpdateConfig(cfg *model.Config)
	GetName() string
	// IsEnabled returns a boolean indicating whether the engine is enabled in the settings
	IsEnabled() bool
	IsActive() bool
	// IsHealthy reports whether the engine is reachable. The initial value is
	// set by the engine itself during Start() and cleared during Stop(). After
	// startup, only the watcher drives transitions by calling SetHealthy(false)
	// on the first health-check failure and SetHealthy(true) on success,
	// allowing the broker to skip unhealthy engines immediately instead of
	// waiting for full stop/restart.
	IsHealthy() bool
	// SetHealthy is called by the watcher to update the engine's health status
	// based on health-check results. Implementations should not call this
	// themselves — Start() and Stop() set the initial/final state directly.
	SetHealthy(healthy bool)
	IsIndexingEnabled() bool
	IsSearchEnabled() bool
	IsAutocompletionEnabled() bool
	IsIndexingSync() bool
	IndexPost(post *model.Post, teamId string, channelType string) *model.AppError
	// SearchPosts returns at most perPage post ids for the given page, and
	// pageInfo says whether a later page has more and whether matches exist
	// that no page can reach.
	SearchPosts(channels model.ChannelList, searchParams []*model.SearchParams, page, perPage int) (postIds []string, matches model.PostSearchMatches, pageInfo SearchPageInfo, appErr *model.AppError)
	DeletePost(post *model.Post) *model.AppError
	DeleteChannelPosts(rctx request.CTX, channelID string) *model.AppError
	UpdatePostsChannelTypeByChannelId(rctx request.CTX, channelID string, channelType string) *model.AppError
	BackfillPostsChannelType(rctx request.CTX, channelIDs []string, channelType string) *model.AppError
	DeleteUserPosts(rctx request.CTX, userID string) *model.AppError
	// IndexChannel indexes a given channel. The userIDs are only populated
	// for private channels.
	IndexChannel(rctx request.CTX, channel *model.Channel, userIDs, teamMemberIDs []string) *model.AppError
	SyncBulkIndexChannels(rctx request.CTX, channels []*model.Channel, getUserIDsForChannel func(channel *model.Channel) ([]string, error), teamMemberIDs []string) *model.AppError
	SearchChannels(teamId, userID, term string, isGuest, includeDeleted bool) ([]string, *model.AppError)
	DeleteChannel(channel *model.Channel) *model.AppError
	IndexUser(rctx request.CTX, user *model.User, teamsIds, channelsIds []string) *model.AppError
	SearchUsersInChannel(teamId, channelId string, restrictedToChannels []string, term string, options *model.UserSearchOptions) ([]string, []string, *model.AppError)
	SearchUsersInTeam(teamId string, restrictedToChannels []string, term string, options *model.UserSearchOptions) ([]string, *model.AppError)
	DeleteUser(user *model.User) *model.AppError
	IndexFile(file *model.FileInfo, channelId string) *model.AppError
	// SearchFiles returns at most perPage file ids for the given page, and
	// pageInfo says whether a later page has more and whether matches exist
	// that no page can reach.
	SearchFiles(channels model.ChannelList, searchParams []*model.SearchParams, page, perPage int) (fileIds []string, pageInfo SearchPageInfo, appErr *model.AppError)
	DeleteFile(fileID string) *model.AppError
	DeletePostFiles(rctx request.CTX, postID string) *model.AppError
	DeleteUserFiles(rctx request.CTX, userID string) *model.AppError
	DeleteFilesBatch(rctx request.CTX, endTime, limit int64) *model.AppError
	TestConfig(rctx request.CTX, cfg *model.Config) *model.AppError
	PurgeIndexes(rctx request.CTX) *model.AppError
	PurgeIndexList(rctx request.CTX, indexes []string) *model.AppError
	RefreshIndexes(rctx request.CTX) *model.AppError
	DataRetentionDeleteIndexes(rctx request.CTX, cutoff time.Time) *model.AppError
}
