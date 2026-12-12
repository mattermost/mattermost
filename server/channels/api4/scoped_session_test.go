// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/web"
)

const scopedSessionErrorID = "api.context.scoped_session_out_of_scope.app_error"

// scopedSessionAllowedRoutes is every route a scoped session may reach. Adding a
// route here needs a reviewer to confirm its permission checks go through the
// session scope (see App.EvaluateSessionScope).
var scopedSessionAllowedRoutes = []string{
	"GET /api/v4/channels/{channel_id}",
	"GET /api/v4/channels/{channel_id}/posts",
	"GET /api/v4/channels/{channel_id}/pinned",
	"GET /api/v4/channels/{channel_id}/stats",
	"GET /api/v4/files/{file_id}",
	"HEAD /api/v4/files/{file_id}",
	"GET /api/v4/files/{file_id}/info",
	"GET /api/v4/posts/{post_id}",
	"GET /api/v4/posts/{post_id}/files/info",
	"GET /api/v4/posts/{post_id}/thread",
	"GET /api/v4/posts/{post_id}/reactions",
	"GET /api/v4/teams/{team_id}",
	"GET /api/v4/teams/{team_id}/channels/name/{channel_name}",
	"GET /api/v4/teams/name/{team_name}",
	"GET /api/v4/teams/name/{team_name}/channels/name/{channel_name}",
	"GET /api/v4/teams/{team_id}/channels",
	"POST /api/v4/teams/{team_id}/channels/search",
	"POST /api/v4/teams/{team_id}/files/search",
	"POST /api/v4/teams/{team_id}/posts/search",
	"POST /api/v4/posts/search",
	"POST /api/v4/channels/search",
	"POST /api/v4/teams/search",
	"GET /api/v4/users/{user_id}",
	"POST /api/v4/users/ids",
	"POST /api/v4/users/usernames",
	"GET /api/v4/users/username/{username}",
	"POST /api/v4/users/search",
	"GET /api/v4/channels/{channel_id}/bookmarks",
}

// scopedSessionWriteRoutes are the routes a scoped session may also reach when
// its scope grants writes. Adding a route here needs a reviewer to confirm every
// permission check it makes is for one of model.ScopeWritePermissions on the
// target channel.
var scopedSessionWriteRoutes = []string{
	"POST /api/v4/reactions",
	"POST /api/v4/channels/{channel_id}/bookmarks",
	"PATCH /api/v4/channels/{channel_id}/bookmarks/{bookmark_id}",
	"POST /api/v4/channels/{channel_id}/bookmarks/{bookmark_id}/sort_order",
}

type scopedAPIFixture struct {
	bot        *model.User
	openTeam   *model.Team
	closedTeam *model.Team
	triggering *model.Channel // private, closed team, listed, bot not a member
	publicOpen *model.Channel // public, open team, bot not a member
	memberPriv *model.Channel // private, open team, bot is a member, not listed
	botDM      *model.Channel
	dmPost     *model.Post
	session    *model.Session
	client     *model.Client4
}

func setupScopedAPIFixture(t *testing.T, th *TestHelper) *scopedAPIFixture {
	t.Helper()
	f := &scopedAPIFixture{}

	bot, appErr := th.App.CreateBot(th.Context, &model.Bot{Username: "scopedbot" + model.NewId()[:8], OwnerId: th.BasicUser.Id})
	require.Nil(t, appErr)
	f.bot, appErr = th.App.GetUser(th.Context, bot.UserId)
	require.Nil(t, appErr)

	f.openTeam = th.CreateTeam(t)
	f.openTeam.AllowOpenInvite = true
	_, err := th.App.Srv().Store().Team().Update(f.openTeam)
	require.NoError(t, err)

	f.closedTeam = th.CreateTeam(t)
	f.closedTeam.AllowOpenInvite = false
	f.closedTeam.Type = model.TeamInvite
	_, err = th.App.Srv().Store().Team().Update(f.closedTeam)
	require.NoError(t, err)

	th.LinkUserToTeam(t, th.BasicUser, f.openTeam)
	th.LinkUserToTeam(t, th.BasicUser, f.closedTeam)
	f.triggering = th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypePrivate, f.closedTeam.Id)
	f.publicOpen = th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.openTeam.Id)
	f.memberPriv = th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypePrivate, f.openTeam.Id)
	th.LinkUserToTeam(t, f.bot, f.openTeam)
	th.AddUserToChannel(t, f.bot, f.memberPriv)

	f.botDM, appErr = th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, f.bot.Id)
	require.Nil(t, appErr)
	f.dmPost, _, err = th.Client.CreatePost(context.Background(), &model.Post{ChannelId: f.botDM.Id, Message: "dmsecret" + model.NewId()})
	require.NoError(t, err)

	f.session, err = th.App.CreateScopedSession(th.Context, "com.example.scoped", &model.CreateScopedSessionRequest{
		UserID: f.bot.Id,
		Scope: &model.SessionScope{
			Permissions: model.ScopeReadPermissions,
			Resources: model.SessionScopeResources{
				ChannelIDs:             []string{f.triggering.Id},
				OpenTeamPublicChannels: true,
			},
			OnBehalfOfUserID: th.BasicUser.Id,
		},
		ExpiresAt: model.GetMillis() + 30*60*1000,
	})
	require.NoError(t, err)

	f.client = th.CreateClient()
	f.client.SetToken(f.session.Token)
	return f
}

func hasPermalinkEmbed(post *model.Post) bool {
	if post.Metadata == nil {
		return false
	}
	return slices.ContainsFunc(post.Metadata.Embeds, func(e *model.PostEmbed) bool { return e.Type == model.PostEmbedPermalink })
}

func requireScopeError(t *testing.T, resp *model.Response, err error) {
	t.Helper()
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)
	CheckErrorID(t, err, scopedSessionErrorID)
}

var routeVarRe = regexp.MustCompile(`\{([^{}:]+)(?::((?:[^{}]|\{[^{}]*\})*))?\}`)

func normalizeRouteTemplate(template string) string {
	return routeVarRe.ReplaceAllString(template, "{$1}")
}

// concretePath fills a route template with values its variable patterns accept.
func concretePath(template string) string {
	candidates := []string{model.NewId(), "abc", "1", "a.png", "x/y"}
	return routeVarRe.ReplaceAllStringFunc(template, func(v string) string {
		m := routeVarRe.FindStringSubmatch(v)
		if m[2] == "" {
			return candidates[0]
		}
		re := regexp.MustCompile("^(?:" + m[2] + ")$")
		for _, c := range candidates {
			if re.MatchString(c) {
				return c
			}
		}
		return candidates[0]
	})
}

func TestScopedSessionRouteAllowlist(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableDeveloper = true })
	f := setupScopedAPIFixture(t, th)

	t.Run("read-only scope", func(t *testing.T) {
		expected := slices.Clone(scopedSessionAllowedRoutes)
		slices.Sort(expected)
		assert.Equal(t, expected, scopedSessionReachableRoutes(t, th, f.session.Token), "routes reachable by a scoped session must match the allowlist exactly")
	})

	t.Run("scope with a write grant", func(t *testing.T) {
		writeSession, err := th.App.CreateScopedSession(th.Context, "com.example.scoped", &model.CreateScopedSessionRequest{UserID: f.bot.Id, Scope: &model.SessionScope{
			Permissions:      model.ScopeReadPermissions,
			WritePermissions: model.ScopeWritePermissions,
			Resources: model.SessionScopeResources{
				ChannelIDs:      []string{f.triggering.Id},
				WriteChannelIDs: []string{f.triggering.Id},
			},
		}, ExpiresAt: model.GetMillis() + 30*60*1000})
		require.NoError(t, err)

		expected := slices.Concat(scopedSessionAllowedRoutes, scopedSessionWriteRoutes)
		slices.Sort(expected)
		assert.Equal(t, expected, scopedSessionReachableRoutes(t, th, writeSession.Token), "routes reachable by a write-granted scoped session must match the allowlists exactly")
	})
}

// scopedSessionReachableRoutes returns every API route that doesn't deny the
// session for being scoped, sorted.
func scopedSessionReachableRoutes(t *testing.T, th *TestHelper, token string) []string {
	t.Helper()
	type routeCase struct {
		method   string
		template string
		path     string
		// probeMethod is the method sent. HEAD responses have no body to identify
		// the error by, so HEAD is probed with GET on routes that serve both.
		probeMethod string
	}
	var cases []routeCase
	seen := map[string]bool{}
	router := th.Server.RootRouter
	err := router.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		template, err := route.GetPathTemplate()
		if err != nil || !strings.HasPrefix(template, model.APIURLSuffix+"/") || route.GetHandler() == nil {
			return nil
		}
		if template == model.APIURLSuffix+"/{anything:.*}" {
			// The API's 404 handler, which reads no session.
			return nil
		}
		methods, err := route.GetMethods()
		if err != nil {
			methods = []string{http.MethodGet}
		}
		path := concretePath(template)
		for _, method := range methods {
			req := httptest.NewRequest(method, path, nil)
			var match mux.RouteMatch
			if !router.Match(req, &match) || match.Route != route {
				// Shadowed by an earlier route with the same shape; that route is tested instead.
				continue
			}
			key := method + " " + normalizeRouteTemplate(template)
			if seen[key] {
				continue
			}
			seen[key] = true
			probeMethod := method
			if method == http.MethodHead && slices.Contains(methods, http.MethodGet) {
				probeMethod = http.MethodGet
			}
			cases = append(cases, routeCase{method: method, template: normalizeRouteTemplate(template), path: path, probeMethod: probeMethod})
		}
		return nil
	})
	require.NoError(t, err)
	require.Greater(t, len(cases), 500, "route walk found too few API routes")

	for _, route := range slices.Concat(scopedSessionAllowedRoutes, scopedSessionWriteRoutes) {
		assert.True(t, seen[route], "allowlisted route %s is not registered", route)
	}

	httpClient := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	baseURL := fmt.Sprintf("http://localhost:%v", th.App.Srv().ListenAddr.Port)
	var reachable []string
	for _, c := range cases {
		req, err := http.NewRequest(c.probeMethod, baseURL+c.path, strings.NewReader("{}"))
		require.NoError(t, err)
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+token)
		resp, err := httpClient.Do(req)
		require.NoError(t, err, c.method+" "+c.template)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		var appErr model.AppError
		routeDenied := resp.StatusCode == http.StatusForbidden &&
			json.Unmarshal(body, &appErr) == nil &&
			appErr.Id == scopedSessionErrorID &&
			appErr.DetailedError == web.ScopedSessionRouteDeniedDetail
		if c.probeMethod == http.MethodHead {
			routeDenied = resp.StatusCode == http.StatusForbidden
		}
		if !routeDenied {
			reachable = append(reachable, c.method+" "+c.template)
		}
	}

	slices.Sort(reachable)
	return reachable
}

func TestScopedSessionRouteFlag(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)

	for _, allow := range []bool{false, true} {
		called := false
		handler := &web.Handler{
			Srv:                th.Server,
			HandleFunc:         func(*Context, http.ResponseWriter, *http.Request) { called = true },
			RequireSession:     true,
			AllowScopedSession: allow,
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v4/users/me", nil)
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+f.session.Token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, allow, called)
		if !allow {
			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.Contains(t, rec.Body.String(), scopedSessionErrorID)
		}
	}
}

func TestScopedSessionReads(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	t.Run("in-scope reads work without membership", func(t *testing.T) {
		me, _, err := f.client.GetMe(ctx, "")
		require.NoError(t, err)
		assert.Equal(t, f.bot.Id, me.Id)

		post, _, err := th.Client.CreatePost(ctx, &model.Post{ChannelId: f.triggering.Id, Message: "triggering"})
		require.NoError(t, err)

		_, _, err = f.client.GetChannel(ctx, f.triggering.Id)
		require.NoError(t, err)
		list, _, err := f.client.GetPostsForChannel(ctx, f.triggering.Id, 0, 10, "", false, false)
		require.NoError(t, err)
		assert.Contains(t, list.Posts, post.Id)
		_, _, err = f.client.GetPost(ctx, post.Id, "")
		require.NoError(t, err)
		_, _, err = f.client.GetPostThread(ctx, post.Id, "", false)
		require.NoError(t, err)

		_, _, err = f.client.GetChannel(ctx, f.publicOpen.Id)
		require.NoError(t, err, "public channel on an open team the bot has not joined")
		_, _, err = f.client.GetPostsForChannel(ctx, f.publicOpen.Id, 0, 10, "", false, false)
		require.NoError(t, err)

		_, _, err = f.client.GetTeam(ctx, f.openTeam.Id, "")
		require.NoError(t, err)
		_, _, err = f.client.GetUser(ctx, th.BasicUser.Id, "")
		require.NoError(t, err)
	})

	t.Run("an invite-only team is visible when it holds a listed channel", func(t *testing.T) {
		_, _, err := f.client.GetTeam(ctx, f.closedTeam.Id, "")
		require.NoError(t, err)

		otherPrivate := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypePrivate, f.closedTeam.Id)
		otherPublic := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.closedTeam.Id)
		for _, channel := range []*model.Channel{otherPrivate, otherPublic} {
			_, resp, err := f.client.GetChannel(ctx, channel.Id)
			requireScopeError(t, resp, err)
			_, resp, err = f.client.GetPostsForChannel(ctx, channel.Id, 0, 10, "", false, false)
			requireScopeError(t, resp, err)
		}
	})

	t.Run("out-of-scope reads get the scope error", func(t *testing.T) {
		unlistedClosed := th.CreateTeam(t)
		unlistedClosed.AllowOpenInvite = false
		unlistedClosed.Type = model.TeamInvite
		_, err := th.App.Srv().Store().Team().Update(unlistedClosed)
		require.NoError(t, err)
		_, resp, err := f.client.GetTeam(ctx, unlistedClosed.Id, "")
		requireScopeError(t, resp, err)
		_, resp, err = f.client.GetChannel(ctx, f.memberPriv.Id)
		requireScopeError(t, resp, err)
		_, resp, err = f.client.GetPostsForChannel(ctx, f.memberPriv.Id, 0, 10, "", false, false)
		requireScopeError(t, resp, err)
	})

	t.Run("files", func(t *testing.T) {
		inScope := &model.FileInfo{CreatorId: th.BasicUser.Id, ChannelId: f.triggering.Id, Path: "scoped/" + model.NewId() + "/in.txt", Name: "in.txt", Size: 8}
		_, appErr := th.App.WriteFile(strings.NewReader("in scope"), inScope.Path)
		require.Nil(t, appErr)
		inScope, err := th.App.Srv().Store().FileInfo().Save(th.Context, inScope)
		require.NoError(t, err)
		_, _, err = f.client.GetFileInfo(ctx, inScope.Id)
		require.NoError(t, err)
		_, _, err = f.client.GetFile(ctx, inScope.Id)
		require.NoError(t, err)

		botsOwn := &model.FileInfo{CreatorId: f.bot.Id, ChannelId: f.botDM.Id, Path: "x/y.txt", Name: "y.txt"}
		botsOwn, err = th.App.Srv().Store().FileInfo().Save(th.Context, botsOwn)
		require.NoError(t, err)
		_, resp, err := f.client.GetFileInfo(ctx, botsOwn.Id)
		requireScopeError(t, resp, err)
		_, resp, err = f.client.GetFile(ctx, botsOwn.Id)
		requireScopeError(t, resp, err)
	})

	t.Run("writes are denied", func(t *testing.T) {
		_, resp, err := f.client.CreatePost(ctx, &model.Post{ChannelId: f.triggering.Id, Message: "nope"})
		requireScopeError(t, resp, err)
		_, resp, err = f.client.AddChannelMember(ctx, f.publicOpen.Id, f.bot.Id)
		requireScopeError(t, resp, err)
		_, resp, err = f.client.CreateUserAccessToken(ctx, f.bot.Id, "x", 0)
		requireScopeError(t, resp, err)
	})
}

func TestScopedSessionLookupsByName(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	t.Run("channel by name", func(t *testing.T) {
		got, _, err := f.client.GetChannelByName(ctx, f.triggering.Name, f.closedTeam.Id, "")
		require.NoError(t, err)
		assert.Equal(t, f.triggering.Id, got.Id)
		got, _, err = f.client.GetChannelByNameForTeamName(ctx, f.publicOpen.Name, f.openTeam.Name, "")
		require.NoError(t, err)
		assert.Equal(t, f.publicOpen.Id, got.Id)

		publicClosed := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.closedTeam.Id)
		for _, lookup := range []struct{ name, teamID, teamName string }{
			{f.memberPriv.Name, f.openTeam.Id, f.openTeam.Name},
			{publicClosed.Name, f.closedTeam.Id, f.closedTeam.Name},
			{f.botDM.Name, f.openTeam.Id, f.openTeam.Name},
			{"missing-" + model.NewId(), f.openTeam.Id, f.openTeam.Name},
		} {
			_, resp, err := f.client.GetChannelByName(ctx, lookup.name, lookup.teamID, "")
			requireScopeError(t, resp, err)
			_, resp, err = f.client.GetChannelByNameForTeamName(ctx, lookup.name, lookup.teamName, "")
			requireScopeError(t, resp, err)
		}
	})

	t.Run("team by name", func(t *testing.T) {
		got, _, err := f.client.GetTeamByName(ctx, f.openTeam.Name, "")
		require.NoError(t, err)
		assert.Equal(t, f.openTeam.Id, got.Id)
		_, _, err = f.client.GetTeamByName(ctx, f.closedTeam.Name, "")
		require.NoError(t, err, "invite-only team holding a listed channel")

		unlistedClosed := th.CreateTeam(t)
		unlistedClosed.AllowOpenInvite = false
		unlistedClosed.Type = model.TeamInvite
		_, err = th.App.Srv().Store().Team().Update(unlistedClosed)
		require.NoError(t, err)
		_, resp, err := f.client.GetTeamByName(ctx, unlistedClosed.Name, "")
		requireScopeError(t, resp, err)

		restricted := th.CreateTeam(t)
		restricted.AllowOpenInvite = true
		restricted.AllowedDomains = "example.com"
		_, err = th.App.Srv().Store().Team().Update(restricted)
		require.NoError(t, err)
		_, _, err = th.Client.GetTeamByName(ctx, restricted.Name, "")
		require.NoError(t, err, "unscoped sessions see open-invite teams by name")
		_, resp, err = f.client.GetTeamByName(ctx, restricted.Name, "")
		requireScopeError(t, resp, err)
	})

	t.Run("users", func(t *testing.T) {
		users, _, err := f.client.SearchUsers(ctx, &model.UserSearch{Term: th.BasicUser.Username})
		require.NoError(t, err)
		require.NotEmpty(t, users)
		assert.Equal(t, th.BasicUser.Id, users[0].Id)

		for _, search := range []*model.UserSearch{
			{Term: th.BasicUser.Username, InChannelId: f.triggering.Id},
			{Term: th.BasicUser.Username, TeamId: f.closedTeam.Id, NotInChannelId: f.triggering.Id},
			{Term: th.BasicUser.Username, TeamId: f.closedTeam.Id},
			{Term: th.BasicUser.Username, NotInTeamId: f.closedTeam.Id},
			{Term: th.BasicUser.Username, InChannelId: f.botDM.Id},
			{Term: th.BasicUser.Username, InChannelId: f.memberPriv.Id},
			{Term: th.BasicUser.Username, InGroupId: model.NewId()},
			{Term: th.BasicUser.Username, NotInGroupId: model.NewId()},
		} {
			_, resp, err := f.client.SearchUsers(ctx, search)
			requireScopeError(t, resp, err)
		}
	})
}

func TestScopedSessionChannelMetadata(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	post, _, err := th.Client.CreatePost(ctx, &model.Post{ChannelId: f.triggering.Id, Message: "pinned"})
	require.NoError(t, err)
	_, err = th.Client.PinPost(ctx, post.Id)
	require.NoError(t, err)
	_, _, err = th.Client.SaveReaction(ctx, &model.Reaction{UserId: th.BasicUser.Id, PostId: post.Id, EmojiName: "smile"})
	require.NoError(t, err)
	_, err = th.Client.PinPost(ctx, f.dmPost.Id)
	require.NoError(t, err)
	_, _, err = th.Client.SaveReaction(ctx, &model.Reaction{UserId: th.BasicUser.Id, PostId: f.dmPost.Id, EmojiName: "smile"})
	require.NoError(t, err)

	stats, _, err := f.client.GetChannelStats(ctx, f.triggering.Id, "", false)
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.PinnedPostCount)
	pinned, _, err := f.client.GetPinnedPosts(ctx, f.triggering.Id, "")
	require.NoError(t, err)
	assert.Contains(t, pinned.Posts, post.Id)
	reactions, _, err := f.client.GetReactions(ctx, post.Id)
	require.NoError(t, err)
	assert.Len(t, reactions, 1)

	for _, channel := range []*model.Channel{f.botDM, f.memberPriv} {
		_, resp, statsErr := f.client.GetChannelStats(ctx, channel.Id, "", false)
		requireScopeError(t, resp, statsErr)
		_, resp, pinnedErr := f.client.GetPinnedPosts(ctx, channel.Id, "")
		requireScopeError(t, resp, pinnedErr)
	}
	_, resp, err := f.client.GetReactions(ctx, f.dmPost.Id)
	requireScopeError(t, resp, err)
}

// A fresh server's teams are invite-only, so the open-team grant alone leaves the
// triggering channel's team mostly out of scope; public_channel_team_ids covers it.
func TestScopedSessionPublicChannelsOnListedTeam(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	publicClosed := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.closedTeam.Id)
	privateClosed := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypePrivate, f.closedTeam.Id)
	otherClosed := th.CreateTeam(t)
	otherClosed.AllowOpenInvite = false
	otherClosed.Type = model.TeamInvite
	_, err := th.App.Srv().Store().Team().Update(otherClosed)
	require.NoError(t, err)
	th.LinkUserToTeam(t, th.BasicUser, otherClosed)
	otherPublic := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, otherClosed.Id)
	post, _, err := th.Client.CreatePost(ctx, &model.Post{ChannelId: publicClosed.Id, Message: "team grant"})
	require.NoError(t, err)

	_, resp, err := f.client.GetChannel(ctx, publicClosed.Id)
	requireScopeError(t, resp, err)

	session, err := th.App.CreateScopedSession(th.Context, "com.example.scoped", &model.CreateScopedSessionRequest{
		UserID: f.bot.Id,
		Scope: &model.SessionScope{
			Permissions: model.ScopeReadPermissions,
			Resources: model.SessionScopeResources{
				ChannelIDs:             []string{f.triggering.Id},
				OpenTeamPublicChannels: true,
				PublicChannelTeamIDs:   []string{f.closedTeam.Id},
			},
		},
		ExpiresAt: model.GetMillis() + 30*60*1000,
	})
	require.NoError(t, err)
	client := th.CreateClient()
	client.SetToken(session.Token)

	_, _, err = client.GetChannel(ctx, publicClosed.Id)
	require.NoError(t, err, "public channel on the triggering team, bot not on the team")
	list, _, err := client.GetPostsForChannel(ctx, publicClosed.Id, 0, 10, "", false, false)
	require.NoError(t, err)
	assert.Contains(t, list.Posts, post.Id)
	_, _, err = client.GetPostThread(ctx, post.Id, "", false)
	require.NoError(t, err)
	_, _, err = client.GetChannelByName(ctx, publicClosed.Name, f.closedTeam.Id, "")
	require.NoError(t, err)
	_, _, err = client.GetTeam(ctx, f.closedTeam.Id, "")
	require.NoError(t, err)
	_, _, err = client.GetPostsForChannel(ctx, f.publicOpen.Id, 0, 10, "", false, false)
	require.NoError(t, err, "the open-team grant still applies")

	for _, channel := range []*model.Channel{privateClosed, otherPublic, f.memberPriv, f.botDM} {
		_, resp, err = client.GetChannel(ctx, channel.Id)
		requireScopeError(t, resp, err)
		_, resp, err = client.GetPostsForChannel(ctx, channel.Id, 0, 10, "", false, false)
		requireScopeError(t, resp, err)
	}
	_, resp, err = client.GetTeam(ctx, otherClosed.Id, "")
	requireScopeError(t, resp, err)
	_, resp, err = client.CreatePost(ctx, &model.Post{ChannelId: publicClosed.Id, Message: "nope"})
	requireScopeError(t, resp, err)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = true })
	defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = false })
	_, resp, err = client.GetPostsForChannel(ctx, publicClosed.Id, 0, 10, "", false, false)
	requireScopeError(t, resp, err)
	_, _, err = client.GetPostsForChannel(ctx, f.triggering.Id, 0, 10, "", false, false)
	require.NoError(t, err, "listed channel in compliance mode")
}

func TestScopedSessionMissingObjectsLookOutOfScope(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	missing := model.NewId()
	_, resp, err := f.client.GetChannel(ctx, missing)
	requireScopeError(t, resp, err)
	_, resp, err = f.client.GetPost(ctx, missing, "")
	requireScopeError(t, resp, err)
	_, resp, err = f.client.GetPostsForChannel(ctx, missing, 0, 10, "", false, false)
	requireScopeError(t, resp, err)
	_, resp, err = f.client.GetFileInfo(ctx, missing)
	requireScopeError(t, resp, err)
	_, resp, err = f.client.GetTeam(ctx, missing, "")
	requireScopeError(t, resp, err)

	_, resp, err = th.Client.GetChannel(ctx, missing)
	require.Error(t, err)
	CheckNotFoundStatus(t, resp)
}

func TestScopedSessionContentReviewerParamIsNotAnOracle(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	dmFile, err := th.App.Srv().Store().FileInfo().Save(th.Context, &model.FileInfo{CreatorId: f.bot.Id, ChannelId: f.botDM.Id, Path: "x/dm.txt", Name: "dm.txt"})
	require.NoError(t, err)

	routes := []string{
		"/channels/" + f.botDM.Id,
		"/channels/" + model.NewId(),
		"/files/" + dmFile.Id,
		"/files/" + model.NewId(),
	}
	for _, route := range routes {
		r, err := f.client.DoAPIGet(ctx, route+"?as_content_reviewer=true&flagged_post_id="+f.dmPost.Id, "")
		requireScopeError(t, model.BuildResponse(r), err)
	}
}

func TestScopedSessionUserVisibility(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	dmOnly := th.CreateUser(t)
	_, appErr := th.App.GetOrCreateDirectChannel(th.Context, dmOnly.Id, f.bot.Id)
	require.Nil(t, appErr)
	_, _, err := f.client.GetUser(ctx, dmOnly.Id, "")
	require.NoError(t, err, "every user is visible while system_user has view_members")

	th.RemovePermissionFromRole(t, model.PermissionViewMembers.Id, model.SystemUserRoleId)
	defer th.AddPermissionToRole(t, model.PermissionViewMembers.Id, model.SystemUserRoleId)

	_, resp, err := f.client.GetUser(ctx, dmOnly.Id, "")
	requireScopeError(t, resp, err)
	users, _, err := f.client.GetUsersByIds(ctx, []string{dmOnly.Id})
	require.NoError(t, err)
	assert.Empty(t, users, "sharing a DM with the bot doesn't make a user visible")

	listedMember := th.CreateUser(t)
	th.LinkUserToTeam(t, listedMember, f.closedTeam)
	th.AddUserToChannel(t, listedMember, f.triggering)
	_, _, err = f.client.GetUser(ctx, listedMember.Id, "")
	require.NoError(t, err, "members of a listed channel are visible")

	t.Run("user search rejects channel and team membership filters for scoped sessions", func(t *testing.T) {
		users, _, err := f.client.SearchUsers(ctx, &model.UserSearch{Term: listedMember.Username})
		require.NoError(t, err)
		assert.NotEmpty(t, users, "plain term search remains allowed")

		for name, search := range map[string]*model.UserSearch{
			"in_channel_id":     {Term: listedMember.Username, InChannelId: f.triggering.Id},
			"not_in_channel_id": {Term: listedMember.Username, TeamId: f.closedTeam.Id, NotInChannelId: f.triggering.Id},
			"team_id":           {Term: listedMember.Username, TeamId: f.closedTeam.Id},
			"not_in_team_id":    {Term: listedMember.Username, NotInTeamId: f.closedTeam.Id},
		} {
			t.Run(name, func(t *testing.T) {
				_, resp, err := f.client.SearchUsers(ctx, search)
				requireScopeError(t, resp, err)
			})
		}
	})
}

func TestScopedSessionOpenTeamGrantNeedsJoinPublicTeams(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	_, _, err := f.client.GetPostsForChannel(ctx, f.publicOpen.Id, 0, 10, "", false, false)
	require.NoError(t, err)

	th.RemovePermissionFromRole(t, model.PermissionJoinPublicTeams.Id, model.SystemUserRoleId)
	defer th.AddPermissionToRole(t, model.PermissionJoinPublicTeams.Id, model.SystemUserRoleId)

	_, resp, err := f.client.GetPostsForChannel(ctx, f.publicOpen.Id, 0, 10, "", false, false)
	requireScopeError(t, resp, err)
	_, resp, err = f.client.GetChannel(ctx, f.publicOpen.Id)
	requireScopeError(t, resp, err)
	_, _, err = f.client.GetChannel(ctx, f.triggering.Id)
	require.NoError(t, err, "listed channels are unaffected")
}

func TestScopedSessionDMIsolation(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	_, resp, err := f.client.GetPostsForChannel(ctx, f.botDM.Id, 0, 10, "", false, false)
	requireScopeError(t, resp, err)
	_, resp, err = f.client.GetChannel(ctx, f.botDM.Id)
	requireScopeError(t, resp, err)
	_, resp, err = f.client.GetPost(ctx, f.dmPost.Id, "")
	requireScopeError(t, resp, err)
	_, resp, err = f.client.GetPostThread(ctx, f.dmPost.Id, "", false)
	requireScopeError(t, resp, err)
	_, resp, err = f.client.GetFileInfosForPost(ctx, f.dmPost.Id, "")
	requireScopeError(t, resp, err)
	_, resp, err = f.client.CreatePost(ctx, &model.Post{ChannelId: f.botDM.Id, Message: "nope"})
	requireScopeError(t, resp, err)
	for _, teamID := range []string{"", f.openTeam.Id} {
		var results *model.PostList
		if teamID == "" {
			results, _, err = f.client.SearchPostsWithParams(ctx, "", &model.SearchParameter{Terms: &f.dmPost.Message})
		} else {
			results, _, err = f.client.SearchPosts(ctx, teamID, f.dmPost.Message, false)
		}
		require.NoError(t, err)
		assert.Empty(t, results.Posts, "a DM-only term finds nothing")
	}

	t.Run("a permalink to the DM in an in-scope post does not expose it", func(t *testing.T) {
		siteURL := fmt.Sprintf("http://localhost:%v", th.App.Srv().ListenAddr.Port)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = siteURL
			*cfg.ServiceSettings.EnablePermalinkPreviews = true
		})
		permalink := fmt.Sprintf("%s/%s/pl/%s", siteURL, f.openTeam.Name, f.dmPost.Id)
		post, _, err := th.Client.CreatePost(ctx, &model.Post{ChannelId: f.triggering.Id, Message: permalink})
		require.NoError(t, err)

		asMember, _, err := th.Client.GetPost(ctx, post.Id, "")
		require.NoError(t, err)
		require.True(t, hasPermalinkEmbed(asMember), "a DM member sees the preview")

		got, _, err := f.client.GetPost(ctx, post.Id, "")
		require.NoError(t, err)
		assert.False(t, hasPermalinkEmbed(got), "DM permalink preview must be stripped for the scoped session")
	})
}

func TestScopedSessionWebSocket(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)

	wsURL := fmt.Sprintf("ws://localhost:%v%s/websocket", th.App.Srv().ListenAddr.Port, model.APIURLSuffix)
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, http.Header{model.HeaderAuth: []string{model.HeaderBearer + " " + f.session.Token}})
	require.Error(t, err, "websocket upgrade with a scoped session is rejected")
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp.Body.Close()

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.WriteJSON(map[string]any{
		"seq":    1,
		"action": model.WebsocketAuthenticationChallenge,
		"data":   map[string]any{"token": f.session.Token},
	}))
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			break
		}
		assert.NotContains(t, string(msg), `"status":"OK"`, "auth challenge with a scoped token must not succeed")
		assert.NotContains(t, string(msg), model.WebsocketEventHello)
	}
}

func TestScopedSessionAuditMeta(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)

	c := &Context{App: th.App, AppContext: th.Context.WithSession(f.session)}
	rec := c.MakeAuditRecord(model.AuditEventGetPost, model.AuditStatusSuccess)
	assert.Equal(t, th.BasicUser.Id, rec.Meta[model.AuditKeyOnBehalfOfUserID])
	assert.Equal(t, "com.example.scoped", rec.Meta[model.AuditKeyCreatedByPluginID])
	assert.Equal(t, f.bot.Id, rec.Actor.UserId)

	unscoped := &Context{App: th.App, AppContext: th.Context.WithSession(&model.Session{UserId: f.bot.Id})}
	rec = unscoped.MakeAuditRecord(model.AuditEventGetPost, model.AuditStatusSuccess)
	assert.NotContains(t, rec.Meta, model.AuditKeyOnBehalfOfUserID)
	assert.NotContains(t, rec.Meta, model.AuditKeyCreatedByPluginID)
}

func TestScopedSessionSearch(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	publicClosed := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.closedTeam.Id)
	privateClosed := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypePrivate, f.closedTeam.Id)
	unlistedClosed := th.CreateTeam(t)
	unlistedClosed.AllowOpenInvite = false
	unlistedClosed.Type = model.TeamInvite
	_, err := th.App.Srv().Store().Team().Update(unlistedClosed)
	require.NoError(t, err)
	term := "scopedapineedle" + model.NewId()[:6]
	posts := map[string]*model.Post{}
	for _, channel := range []*model.Channel{f.triggering, f.publicOpen, f.memberPriv, publicClosed, privateClosed, f.botDM} {
		post, _, err := th.Client.CreatePost(ctx, &model.Post{ChannelId: channel.Id, Message: term + " " + channel.Name})
		require.NoError(t, err)
		posts[channel.Id] = post
	}

	found := func(t *testing.T, list *model.PostList) []string {
		t.Helper()
		var ids []string
		for id := range list.Posts {
			ids = append(ids, id)
		}
		return ids
	}

	t.Run("all teams", func(t *testing.T) {
		results, _, err := f.client.SearchPostsWithParams(ctx, "", &model.SearchParameter{Terms: &term})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{posts[f.triggering.Id].Id, posts[f.publicOpen.Id].Id}, found(t, results))
	})

	t.Run("open team includes public channels the bot has not joined", func(t *testing.T) {
		results, _, err := f.client.SearchPosts(ctx, f.openTeam.Id, term, false)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{posts[f.publicOpen.Id].Id}, found(t, results))
	})

	t.Run("invite-only team holding a listed channel searches only that channel", func(t *testing.T) {
		results, _, err := f.client.SearchPosts(ctx, f.closedTeam.Id, term, false)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{posts[f.triggering.Id].Id}, found(t, results), "not the team's public channel")
	})

	t.Run("invite-only team without a listed channel cannot be searched", func(t *testing.T) {
		_, resp, err := f.client.SearchPosts(ctx, unlistedClosed.Id, term, false)
		requireScopeError(t, resp, err)
		_, resp, err = f.client.SearchFiles(ctx, unlistedClosed.Id, term, false)
		requireScopeError(t, resp, err)
	})

	t.Run("compliance mode drops the open-team grant", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = false })
		results, _, err := f.client.SearchPostsWithParams(ctx, "", &model.SearchParameter{Terms: &term})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{posts[f.triggering.Id].Id}, found(t, results))
	})

	t.Run("files", func(t *testing.T) {
		names := map[string]string{}
		for _, channel := range []*model.Channel{f.publicOpen, f.memberPriv, f.botDM, f.triggering, publicClosed, privateClosed} {
			info := &model.FileInfo{CreatorId: th.BasicUser.Id, PostId: posts[channel.Id].Id, ChannelId: channel.Id, Path: "scoped/" + model.NewId(), Name: term + "-report", Extension: "txt"}
			info, err := th.App.Srv().Store().FileInfo().Save(th.Context, info)
			require.NoError(t, err)
			names[channel.Id] = info.Id
		}
		results, _, err := f.client.SearchFiles(ctx, f.openTeam.Id, term, false)
		require.NoError(t, err)
		var got []string
		for id := range results.FileInfos {
			got = append(got, id)
		}
		assert.ElementsMatch(t, []string{names[f.publicOpen.Id]}, got)

		results, _, err = f.client.SearchFiles(ctx, f.closedTeam.Id, term, false)
		require.NoError(t, err)
		got = nil
		for id := range results.FileInfos {
			got = append(got, id)
		}
		assert.ElementsMatch(t, []string{names[f.triggering.Id]}, got, "invite-only team: only the listed channel's file")
	})

	t.Run("channel listing is limited to the scope", func(t *testing.T) {
		policyChannel := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.openTeam.Id)
		_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:      policyChannel.Id,
			Name:    "Scoped policy",
			Type:    model.AccessControlPolicyTypeChannel,
			Active:  true,
			Version: model.AccessControlPolicyVersionV0_2,
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{model.AccessControlPolicyActionMembership},
				Expression: `user.attributes.program == "engineering"`,
			}},
		})
		require.NoError(t, err)
		th.App.Srv().Store().Channel().InvalidateChannel(policyChannel.Id)

		channels, _, err := f.client.GetPublicChannelsForTeam(ctx, f.openTeam.Id, 0, 100, "")
		require.NoError(t, err)
		var ids []string
		for _, channel := range channels {
			ids = append(ids, channel.Id)
		}
		assert.Contains(t, ids, f.publicOpen.Id)
		assert.NotContains(t, ids, f.memberPriv.Id)
		assert.NotContains(t, ids, policyChannel.Id)

		searched, _, err := f.client.SearchChannels(ctx, f.openTeam.Id, &model.ChannelSearch{Term: policyChannel.Name})
		require.NoError(t, err)
		assert.Empty(t, searched)

		closedChannels, _, err := f.client.GetPublicChannelsForTeam(ctx, f.closedTeam.Id, 0, 100, "")
		require.NoError(t, err)
		assert.Empty(t, closedChannels, "the invite-only team's public channels are not in scope")
		closedSearch, _, err := f.client.SearchChannels(ctx, f.closedTeam.Id, &model.ChannelSearch{Term: publicClosed.Name})
		require.NoError(t, err)
		assert.Empty(t, closedSearch)

		_, resp, err := f.client.GetPublicChannelsForTeam(ctx, unlistedClosed.Id, 0, 100, "")
		requireScopeError(t, resp, err)
		_, resp, err = f.client.SearchChannels(ctx, unlistedClosed.Id, &model.ChannelSearch{Term: "x"})
		requireScopeError(t, resp, err)
	})

	t.Run("channel search filters apply before the result limit", func(t *testing.T) {
		team := th.CreateTeam(t)
		team.AllowOpenInvite = true
		team.Type = model.TeamOpen
		_, err := th.App.Srv().Store().Team().Update(team)
		require.NoError(t, err)
		th.LinkUserToTeam(t, th.BasicUser, team)

		for i := range model.ChannelSearchDefaultLimit + 2 {
			_, _, createErr := th.Client.CreateChannel(ctx, &model.Channel{TeamId: team.Id, Type: model.ChannelTypeOpen, Name: model.NewId(), DisplayName: fmt.Sprintf("aaa public %03d", i)})
			require.NoError(t, createErr)
		}
		private, _, err := th.Client.CreateChannel(ctx, &model.Channel{TeamId: team.Id, Type: model.ChannelTypePrivate, Name: model.NewId(), DisplayName: "zzz private"})
		require.NoError(t, err)

		session, err := th.App.CreateScopedSession(th.Context, "com.example.scoped", &model.CreateScopedSessionRequest{
			UserID: f.bot.Id,
			Scope: &model.SessionScope{
				Permissions: model.ScopeReadPermissions,
				Resources:   model.SessionScopeResources{ChannelIDs: []string{private.Id}, OpenTeamPublicChannels: true},
			},
			ExpiresAt: model.GetMillis() + 30*60*1000,
		})
		require.NoError(t, err)
		client := th.CreateClient()
		client.SetToken(session.Token)

		found, _, err := client.SearchAllChannelsForUserWithOpts(ctx, &model.ChannelSearch{Private: true, TeamIds: []string{team.Id}})
		require.NoError(t, err)
		var foundIDs []string
		for _, channel := range found {
			foundIDs = append(foundIDs, channel.Id)
		}
		assert.Equal(t, []string{private.Id}, foundIDs)
	})

	t.Run("channel listing pages over the scope's channels", func(t *testing.T) {
		team := th.CreateTeam(t)
		team.AllowOpenInvite = false
		team.Type = model.TeamInvite
		_, err := th.App.Srv().Store().Team().Update(team)
		require.NoError(t, err)
		th.LinkUserToTeam(t, th.BasicUser, team)

		var listed []string
		for i := range 5 {
			channel := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, team.Id)
			if i%2 == 0 {
				listed = append(listed, channel.Id)
			}
		}
		session, err := th.App.CreateScopedSession(th.Context, "com.example.scoped", &model.CreateScopedSessionRequest{
			UserID: f.bot.Id,
			Scope: &model.SessionScope{
				Permissions: model.ScopeReadPermissions,
				Resources:   model.SessionScopeResources{ChannelIDs: listed},
			},
			ExpiresAt: model.GetMillis() + 30*60*1000,
		})
		require.NoError(t, err)
		client := th.CreateClient()
		client.SetToken(session.Token)

		var paged []string
		for page := range 4 {
			channels, _, pageErr := client.GetPublicChannelsForTeam(ctx, team.Id, page, 1, "")
			require.NoError(t, pageErr)
			if page < len(listed) {
				require.Len(t, channels, 1, "page %d", page)
				paged = append(paged, channels[0].Id)
			} else {
				require.Empty(t, channels)
			}
		}
		assert.ElementsMatch(t, listed, paged)

		for clientName, c := range map[string]*model.Client4{"scoped": client, "unscoped": th.Client} {
			for name, page := range map[string]int{"a page offset that overflows": 1 << 60, "the largest page": math.MaxInt} {
				empty, _, pageErr := c.GetPublicChannelsForTeam(ctx, team.Id, page, 100, "")
				require.NoError(t, pageErr, "%s: %s", clientName, name)
				assert.Empty(t, empty, "%s: %s", clientName, name)
			}
		}

		searched, _, err := client.SearchChannels(ctx, team.Id, &model.ChannelSearch{Term: ""})
		require.NoError(t, err)
		var ids []string
		for _, channel := range searched {
			ids = append(ids, channel.Id)
		}
		assert.ElementsMatch(t, listed, ids)
	})

	t.Run("in:@user does not create a DM", func(t *testing.T) {
		other := th.CreateUser(t)
		dmName := model.GetDMNameFromIds(f.bot.Id, other.Id)
		inFilter := term + " in:@" + other.Username

		results, _, err := f.client.SearchPostsWithParams(ctx, "", &model.SearchParameter{Terms: &inFilter})
		require.NoError(t, err)
		assert.Empty(t, results.Posts)
		_, _, err = f.client.SearchFiles(ctx, f.openTeam.Id, inFilter, false)
		require.NoError(t, err)

		_, err = th.App.Srv().Store().Channel().GetByName("", dmName, true)
		require.Error(t, err, "the DM must not exist")
	})

	t.Run("the open-team grant needs join_public_teams", func(t *testing.T) {
		th.RemovePermissionFromRole(t, model.PermissionJoinPublicTeams.Id, model.SystemUserRoleId)
		defer th.AddPermissionToRole(t, model.PermissionJoinPublicTeams.Id, model.SystemUserRoleId)
		results, _, err := f.client.SearchPostsWithParams(ctx, "", &model.SearchParameter{Terms: &term})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{posts[f.triggering.Id].Id}, found(t, results))
	})
}

func TestScopedSessionChannelAndTeamSearch(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedAPIFixture(t, th)
	ctx := context.Background()

	marker := "scopedsearch" + model.NewId()[:8]
	rename := func(channel *model.Channel) {
		channel.DisplayName = marker + " " + channel.Name
		_, err := th.App.Srv().Store().Channel().Update(th.Context, channel)
		require.NoError(t, err)
		th.App.Srv().Store().Channel().InvalidateChannel(channel.Id)
	}
	publicClosed := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.closedTeam.Id)
	privateClosed := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypePrivate, f.closedTeam.Id)
	for _, channel := range []*model.Channel{f.triggering, f.publicOpen, f.memberPriv, publicClosed, privateClosed} {
		rename(channel)
	}
	unlistedClosed := th.CreateTeam(t)
	unlistedClosed.AllowOpenInvite = false
	unlistedClosed.Type = model.TeamInvite
	_, err := th.App.Srv().Store().Team().Update(unlistedClosed)
	require.NoError(t, err)
	restricted := th.CreateTeam(t)
	restricted.AllowOpenInvite = true
	restricted.AllowedDomains = "example.com"
	_, err = th.App.Srv().Store().Team().Update(restricted)
	require.NoError(t, err)

	ids := func(channels model.ChannelListWithTeamData) []string {
		var out []string
		for _, channel := range channels {
			out = append(out, channel.Id)
		}
		return out
	}
	teamIDs := func(teams []*model.Team) []string {
		var out []string
		for _, team := range teams {
			out = append(out, team.Id)
		}
		return out
	}

	t.Run("channels across teams", func(t *testing.T) {
		found, _, err := f.client.SearchAllChannelsForUser(ctx, marker)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{f.triggering.Id, f.publicOpen.Id}, ids(found))
		for _, channel := range found {
			assert.NotEmpty(t, channel.TeamName)
		}

		found, _, err = f.client.SearchAllChannelsForUser(ctx, f.botDM.Name)
		require.NoError(t, err)
		assert.Empty(t, found, "DMs are never found")
	})

	t.Run("channels on one team", func(t *testing.T) {
		r, err := f.client.DoAPIPostJSON(ctx, "/channels/search?system_console=false", &model.ChannelSearch{Term: marker, TeamIds: []string{f.closedTeam.Id}})
		require.NoError(t, err)
		var channels model.ChannelList
		require.NoError(t, json.NewDecoder(r.Body).Decode(&channels))
		r.Body.Close()
		require.Len(t, channels, 1)
		assert.Equal(t, f.triggering.Id, channels[0].Id)

		_, resp, err := f.client.SearchAllChannelsForUserWithOpts(ctx, &model.ChannelSearch{Term: marker, TeamIds: []string{unlistedClosed.Id}})
		requireScopeError(t, resp, err)
	})

	t.Run("the System Console search is denied", func(t *testing.T) {
		r, err := f.client.DoAPIPostJSON(ctx, "/channels/search", &model.ChannelSearch{Term: marker})
		requireScopeError(t, model.BuildResponse(r), err)
		_, _, err = th.SystemAdminClient.SearchAllChannels(ctx, &model.ChannelSearch{Term: marker})
		require.NoError(t, err, "unscoped admins still use it")
	})

	t.Run("listed private channels require read_channel", func(t *testing.T) {
		session, err := th.App.CreateScopedSession(th.Context, "com.example.scoped", &model.CreateScopedSessionRequest{
			UserID: f.bot.Id,
			Scope: &model.SessionScope{
				Permissions: []string{model.PermissionListTeamChannels.Id},
				Resources: model.SessionScopeResources{
					ChannelIDs:             []string{f.triggering.Id},
					OpenTeamPublicChannels: true,
				},
			},
			ExpiresAt: model.GetMillis() + 30*60*1000,
		})
		require.NoError(t, err)
		listOnlyClient := th.CreateClient()
		listOnlyClient.SetToken(session.Token)

		found, _, err := listOnlyClient.SearchAllChannelsForUser(ctx, marker)
		require.NoError(t, err)
		assert.Equal(t, []string{f.publicOpen.Id}, ids(found), "listed private channel must not be returned without read_channel")

		r, err := listOnlyClient.DoAPIPostJSON(ctx, "/channels/search?system_console=false", &model.ChannelSearch{Term: marker, TeamIds: []string{f.closedTeam.Id}})
		require.NoError(t, err)
		var teamChannels model.ChannelList
		require.NoError(t, json.NewDecoder(r.Body).Decode(&teamChannels))
		r.Body.Close()
		assert.Empty(t, teamChannels, "single-team search must not return listed private channel without read_channel")

		r, err = listOnlyClient.DoAPIPostJSON(ctx, "/channels/search?system_console=false", &model.ChannelSearch{Term: marker, TeamIds: []string{f.closedTeam.Id}, Private: true})
		requireScopeError(t, model.BuildResponse(r), err)
	})

	t.Run("teams", func(t *testing.T) {
		for team, want := range map[*model.Team]bool{f.openTeam: true, f.closedTeam: true, unlistedClosed: false, restricted: false} {
			found, _, err := f.client.SearchTeams(ctx, &model.TeamSearch{Term: team.Name})
			require.NoError(t, err)
			if want {
				assert.Equal(t, []string{team.Id}, teamIDs(found), team.Name)
				assert.Empty(t, found[0].Email, "sanitized")
			} else {
				assert.Empty(t, found, team.Name)
			}
		}

		openOnly, _, err := f.client.SearchTeams(ctx, &model.TeamSearch{AllowOpenInvite: model.NewPointer(true)})
		require.NoError(t, err)
		assert.Contains(t, teamIDs(openOnly), f.openTeam.Id)
		assert.NotContains(t, teamIDs(openOnly), f.closedTeam.Id, "invite-only teams don't match the open invite filter")
		closedOnly, _, err := f.client.SearchTeams(ctx, &model.TeamSearch{AllowOpenInvite: model.NewPointer(false)})
		require.NoError(t, err)
		assert.Contains(t, teamIDs(closedOnly), f.closedTeam.Id)
		assert.NotContains(t, teamIDs(closedOnly), f.openTeam.Id)

		paged, total, _, err := f.client.SearchTeamsPaged(ctx, &model.TeamSearch{Term: f.openTeam.Name, Page: model.NewPointer(0), PerPage: model.NewPointer(10)})
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		assert.Equal(t, []string{f.openTeam.Id}, teamIDs(paged))

		for name, page := range map[string][2]int{
			"a page offset that overflows":   {1 << 32, 1 << 31},
			"a page size that overflows":     {1, math.MaxInt},
			"the largest page":               {math.MaxInt, 10},
			"the largest page and page size": {math.MaxInt, math.MaxInt},
		} {
			empty, total, _, pageErr := f.client.SearchTeamsPaged(ctx, &model.TeamSearch{Term: f.openTeam.Name, Page: model.NewPointer(page[0]), PerPage: model.NewPointer(page[1])})
			require.NoError(t, pageErr, name)
			assert.Equal(t, int64(1), total, name)
			assert.Empty(t, empty, name)
		}
	})

	t.Run("the triggering team's public channels with public_channel_team_ids", func(t *testing.T) {
		session, err := th.App.CreateScopedSession(th.Context, "com.example.scoped", &model.CreateScopedSessionRequest{
			UserID: f.bot.Id,
			Scope: &model.SessionScope{
				Permissions: model.ScopeReadPermissions,
				Resources: model.SessionScopeResources{
					ChannelIDs:           []string{f.triggering.Id},
					PublicChannelTeamIDs: []string{f.closedTeam.Id},
				},
			},
			ExpiresAt: model.GetMillis() + 30*60*1000,
		})
		require.NoError(t, err)
		client := th.CreateClient()
		client.SetToken(session.Token)

		found, _, err := client.SearchAllChannelsForUser(ctx, marker)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{f.triggering.Id, publicClosed.Id}, ids(found), "not the team's unlisted private channel, nor the open team without its grant")

		listed, _, err := client.GetPublicChannelsForTeam(ctx, f.closedTeam.Id, 0, 100, "")
		require.NoError(t, err)
		var listedIDs []string
		for _, channel := range listed {
			listedIDs = append(listedIDs, channel.Id)
		}
		assert.Contains(t, listedIDs, publicClosed.Id)
		assert.NotContains(t, listedIDs, privateClosed.Id)

		searched, _, err := client.SearchChannels(ctx, f.closedTeam.Id, &model.ChannelSearch{Term: publicClosed.Name})
		require.NoError(t, err)
		require.Len(t, searched, 1)

		term := "teamgrantneedle" + model.NewId()[:6]
		posts := map[string]string{}
		for _, channel := range []*model.Channel{publicClosed, privateClosed, f.publicOpen, f.botDM} {
			post, _, postErr := th.Client.CreatePost(ctx, &model.Post{ChannelId: channel.Id, Message: term})
			require.NoError(t, postErr)
			posts[channel.Id] = post.Id
		}
		for _, teamID := range []string{"", f.closedTeam.Id} {
			results, _, searchErr := client.SearchPostsWithParams(ctx, teamID, &model.SearchParameter{Terms: &term})
			require.NoError(t, searchErr)
			var got []string
			for id := range results.Posts {
				got = append(got, id)
			}
			assert.ElementsMatch(t, []string{posts[publicClosed.Id]}, got, "team %q", teamID)
		}

		foundTeams, _, err := client.SearchTeams(ctx, &model.TeamSearch{Term: f.closedTeam.Name})
		require.NoError(t, err)
		assert.Equal(t, []string{f.closedTeam.Id}, teamIDs(foundTeams))
		foundTeams, _, err = client.SearchTeams(ctx, &model.TeamSearch{Term: f.openTeam.Name})
		require.NoError(t, err)
		assert.Empty(t, foundTeams, "open team without the open-team grant or a listed channel")

		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = false })
		found, _, err = client.SearchAllChannelsForUser(ctx, marker)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{f.triggering.Id}, ids(found), "compliance mode drops the team grant")
		results, _, err := client.SearchPostsWithParams(ctx, "", &model.SearchParameter{Terms: &term})
		require.NoError(t, err)
		assert.Empty(t, results.Posts)
	})
}

type scopedWriteFixture struct {
	bot      *model.User
	team     *model.Team    // open to all users
	project  *model.Channel // private, bot is a member, listed for reads and writes
	board    *model.Channel // public, bot is a member, listed for reads and writes
	readOnly *model.Channel // private, bot is a member, listed for reads only
	outside  *model.Channel // public, bot is a member, unlisted
	public   *model.Channel // public, bot not a member, unlisted
	scope    func() *model.SessionScope
	client   *model.Client4
}

func setupScopedWriteFixture(t *testing.T, th *TestHelper) *scopedWriteFixture {
	t.Helper()
	th.App.Srv().SetLicense(model.NewTestLicense())
	f := &scopedWriteFixture{}

	bot, appErr := th.App.CreateBot(th.Context, &model.Bot{Username: "scopedwriter" + model.NewId()[:8], OwnerId: th.BasicUser.Id})
	require.Nil(t, appErr)
	f.bot, appErr = th.App.GetUser(th.Context, bot.UserId)
	require.Nil(t, appErr)

	f.team = th.CreateTeam(t)
	f.team.AllowOpenInvite = true
	_, err := th.App.Srv().Store().Team().Update(f.team)
	require.NoError(t, err)
	th.LinkUserToTeam(t, th.BasicUser, f.team)
	th.LinkUserToTeam(t, f.bot, f.team)

	f.project = th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypePrivate, f.team.Id)
	f.board = th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.team.Id)
	f.readOnly = th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypePrivate, f.team.Id)
	f.outside = th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.team.Id)
	f.public = th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, f.team.Id)
	for _, channel := range []*model.Channel{f.project, f.board, f.readOnly, f.outside} {
		th.AddUserToChannel(t, f.bot, channel)
	}

	f.scope = func() *model.SessionScope {
		return &model.SessionScope{
			Permissions:      model.ScopeReadPermissions,
			WritePermissions: model.ScopeWritePermissions,
			Resources: model.SessionScopeResources{
				ChannelIDs:      []string{f.project.Id, f.board.Id, f.readOnly.Id},
				WriteChannelIDs: []string{f.project.Id, f.board.Id},
			},
			OnBehalfOfUserID: th.BasicUser.Id,
		}
	}
	f.client = f.clientFor(t, th, f.scope())
	return f
}

func (f *scopedWriteFixture) clientFor(t *testing.T, th *TestHelper, scope *model.SessionScope) *model.Client4 {
	t.Helper()
	session, err := th.App.CreateScopedSession(th.Context, "com.example.scoped", &model.CreateScopedSessionRequest{UserID: f.bot.Id, Scope: scope, ExpiresAt: model.GetMillis() + 30*60*1000})
	require.NoError(t, err)
	client := th.CreateClient()
	client.SetToken(session.Token)
	return client
}

func requireScopedRouteDenied(t *testing.T, resp *model.Response, err error) {
	t.Helper()
	requireScopeError(t, resp, err)
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, web.ScopedSessionRouteDeniedDetail, appErr.DetailedError)
}

func linkBookmark(channelID string) *model.ChannelBookmark {
	return &model.ChannelBookmark{ChannelId: channelID, DisplayName: "link", LinkUrl: "https://example.com", Type: model.ChannelBookmarkLink}
}

func TestScopedSessionWrites(t *testing.T) {
	th := Setup(t).InitBasic(t)
	// Developer mode returns detailed errors, which tell a denied route apart.
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableDeveloper = true })
	f := setupScopedWriteFixture(t, th)
	ctx := context.Background()

	postIn := func(t *testing.T, channel *model.Channel) *model.Post {
		t.Helper()
		post, _, err := th.Client.CreatePost(ctx, &model.Post{ChannelId: channel.Id, Message: "m"})
		require.NoError(t, err)
		return post
	}
	userBookmarkIn := func(t *testing.T, channel *model.Channel) *model.ChannelBookmarkWithFileInfo {
		t.Helper()
		bookmark, _, err := th.Client.CreateChannelBookmark(ctx, linkBookmark(channel.Id))
		require.NoError(t, err)
		return bookmark
	}

	t.Run("reactions and bookmark writes on the write channels", func(t *testing.T) {
		for _, channel := range []*model.Channel{f.project, f.board} {
			reaction, _, err := f.client.SaveReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: postIn(t, channel).Id, EmojiName: "white_check_mark"})
			require.NoError(t, err)
			assert.Equal(t, f.bot.Id, reaction.UserId)

			bookmark, resp, err := f.client.CreateChannelBookmark(ctx, linkBookmark(channel.Id))
			require.NoError(t, err)
			CheckCreatedStatus(t, resp)
			assert.Equal(t, f.bot.Id, bookmark.OwnerId)

			updated, _, err := f.client.UpdateChannelBookmark(ctx, channel.Id, bookmark.Id, &model.ChannelBookmarkPatch{DisplayName: model.NewPointer("renamed")})
			require.NoError(t, err)
			assert.Equal(t, "renamed", updated.Updated.DisplayName)

			other := userBookmarkIn(t, channel)
			sorted, _, err := f.client.UpdateChannelBookmarkSortOrder(ctx, channel.Id, other.Id, 0)
			require.NoError(t, err)
			require.NotEmpty(t, sorted)
			assert.Equal(t, other.Id, sorted[0].Id)

			listed, _, err := f.client.ListChannelBookmarksForChannel(ctx, channel.Id, 0)
			require.NoError(t, err)
			assert.Len(t, listed, 2)
		}
	})

	t.Run("writes outside the write channels get the scope error", func(t *testing.T) {
		for name, channel := range map[string]*model.Channel{
			"listed for reads only":        f.readOnly,
			"member channel, unlisted":     f.outside,
			"public channel, not member":   f.public,
			"public channel on basic team": th.BasicChannel,
		} {
			t.Run(name, func(t *testing.T) {
				_, resp, err := f.client.SaveReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: postIn(t, channel).Id, EmojiName: "smile"})
				requireScopeError(t, resp, err)

				_, resp, err = f.client.CreateChannelBookmark(ctx, linkBookmark(channel.Id))
				requireScopeError(t, resp, err)

				existing := userBookmarkIn(t, channel)
				_, resp, err = f.client.UpdateChannelBookmark(ctx, channel.Id, existing.Id, &model.ChannelBookmarkPatch{DisplayName: model.NewPointer("hijacked")})
				requireScopeError(t, resp, err)
				_, resp, err = f.client.UpdateChannelBookmarkSortOrder(ctx, channel.Id, existing.Id, 0)
				requireScopeError(t, resp, err)

				bookmarks, _, err := th.Client.ListChannelBookmarksForChannel(ctx, channel.Id, 0)
				require.NoError(t, err)
				require.Len(t, bookmarks, 1, "nothing was written")
				assert.Equal(t, "link", bookmarks[0].DisplayName)
			})
		}

		t.Run("a missing post or channel looks the same", func(t *testing.T) {
			_, resp, err := f.client.SaveReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: model.NewId(), EmojiName: "smile"})
			requireScopeError(t, resp, err)
			_, resp, err = f.client.CreateChannelBookmark(ctx, linkBookmark(model.NewId()))
			requireScopeError(t, resp, err)
		})
	})

	t.Run("direct and group channels get the scope error", func(t *testing.T) {
		dm, _, err := th.Client.CreateDirectChannel(ctx, th.BasicUser.Id, f.bot.Id)
		require.NoError(t, err)
		gm, _, err := th.Client.CreateGroupChannel(ctx, []string{th.BasicUser.Id, th.BasicUser2.Id, f.bot.Id})
		require.NoError(t, err)

		for name, channel := range map[string]*model.Channel{"direct": dm, "group": gm} {
			t.Run(name, func(t *testing.T) {
				_, resp, err := f.client.SaveReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: postIn(t, channel).Id, EmojiName: "smile"})
				requireScopeError(t, resp, err)

				_, resp, err = f.client.CreateChannelBookmark(ctx, linkBookmark(channel.Id))
				requireScopeError(t, resp, err)

				existing := userBookmarkIn(t, channel)
				_, resp, err = f.client.UpdateChannelBookmark(ctx, channel.Id, existing.Id, &model.ChannelBookmarkPatch{DisplayName: model.NewPointer("hijacked")})
				requireScopeError(t, resp, err)
				_, resp, err = f.client.UpdateChannelBookmarkSortOrder(ctx, channel.Id, existing.Id, 0)
				requireScopeError(t, resp, err)

				bookmarks, _, err := th.Client.ListChannelBookmarksForChannel(ctx, channel.Id, 0)
				require.NoError(t, err)
				require.Len(t, bookmarks, 1, "nothing was written")
				assert.Equal(t, "link", bookmarks[0].DisplayName)
			})
		}
	})

	t.Run("a bookmark of another channel looks the same as a missing one", func(t *testing.T) {
		elsewhere := userBookmarkIn(t, f.outside)
		patch := &model.ChannelBookmarkPatch{DisplayName: model.NewPointer("probe")}

		missingID := model.NewId()
		appErrFor := func(bookmarkID string) *model.AppError {
			_, resp, err := f.client.UpdateChannelBookmark(ctx, f.project.Id, bookmarkID, patch)
			requireScopeError(t, resp, err)
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			return appErr
		}

		foreign, missing := appErrFor(elsewhere.Id), appErrFor(missingID)
		assert.Equal(t, missing.StatusCode, foreign.StatusCode)
		assert.Equal(t, missing.Message, foreign.Message)
		assert.Equal(t, strings.ReplaceAll(missing.DetailedError, missingID, "<id>"), strings.ReplaceAll(foreign.DetailedError, elsewhere.Id, "<id>"))
	})

	t.Run("an archived write channel gets the scope error", func(t *testing.T) {
		archived := th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypePrivate, f.team.Id)
		th.AddUserToChannel(t, f.bot, archived)
		scope := f.scope()
		scope.Resources.ChannelIDs = append(scope.Resources.ChannelIDs, archived.Id)
		scope.Resources.WriteChannelIDs = []string{archived.Id}
		client := f.clientFor(t, th, scope)
		post := postIn(t, archived)
		_, err := th.Client.DeleteChannel(ctx, archived.Id)
		require.NoError(t, err)

		_, resp, err := client.CreateChannelBookmark(ctx, linkBookmark(archived.Id))
		requireScopeError(t, resp, err)
		_, resp, err = client.SaveReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: post.Id, EmojiName: "smile"})
		requireScopeError(t, resp, err)
	})

	t.Run("routes the grant doesn't cover stay denied", func(t *testing.T) {
		post := postIn(t, f.project)
		_, _, err := f.client.SaveReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: post.Id, EmojiName: "smile"})
		require.NoError(t, err)
		resp, err := f.client.DeleteReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: post.Id, EmojiName: "smile"})
		requireScopedRouteDenied(t, resp, err)

		bookmark := userBookmarkIn(t, f.project)
		_, resp, err = f.client.DeleteChannelBookmark(ctx, f.project.Id, bookmark.Id)
		requireScopedRouteDenied(t, resp, err)

		_, resp, err = f.client.CreatePost(ctx, &model.Post{ChannelId: f.project.Id, Message: "nope"})
		requireScopedRouteDenied(t, resp, err)
		_, resp, err = f.client.PatchChannel(ctx, f.project.Id, &model.ChannelPatch{DisplayName: model.NewPointer("nope")})
		requireScopedRouteDenied(t, resp, err)
		_, resp, err = f.client.AddChannelMember(ctx, f.project.Id, th.BasicUser2.Id)
		requireScopedRouteDenied(t, resp, err)
	})

	t.Run("a reaction must be the session user's own", func(t *testing.T) {
		_, resp, err := f.client.SaveReaction(ctx, &model.Reaction{UserId: th.BasicUser.Id, PostId: postIn(t, f.project).Id, EmojiName: "smile"})
		requireScopeError(t, resp, err)
	})

	t.Run("an ungranted write permission is denied", func(t *testing.T) {
		scope := f.scope()
		scope.WritePermissions = []string{model.PermissionAddReaction.Id}
		reactionsOnly := f.clientFor(t, th, scope)

		_, _, err := reactionsOnly.SaveReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: postIn(t, f.project).Id, EmojiName: "smile"})
		require.NoError(t, err)
		_, resp, err := reactionsOnly.CreateChannelBookmark(ctx, linkBookmark(f.project.Id))
		requireScopeError(t, resp, err)
	})

	t.Run("the grant never adds to the bot's own permissions", func(t *testing.T) {
		th.RemovePermissionFromRole(t, model.PermissionAddBookmarkPrivateChannel.Id, model.ChannelUserRoleId)
		defer th.AddPermissionToRole(t, model.PermissionAddBookmarkPrivateChannel.Id, model.ChannelUserRoleId)
		_, resp, err := f.client.CreateChannelBookmark(ctx, linkBookmark(f.project.Id))
		requireScopeError(t, resp, err)
	})

	t.Run("a read-only scope can't reach write routes", func(t *testing.T) {
		scope := f.scope()
		scope.WritePermissions = nil
		scope.Resources.WriteChannelIDs = nil
		readOnly := f.clientFor(t, th, scope)

		_, resp, err := readOnly.SaveReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: postIn(t, f.project).Id, EmojiName: "smile"})
		requireScopedRouteDenied(t, resp, err)
		_, resp, err = readOnly.CreateChannelBookmark(ctx, linkBookmark(f.project.Id))
		requireScopedRouteDenied(t, resp, err)
		bookmark := userBookmarkIn(t, f.project)
		_, resp, err = readOnly.UpdateChannelBookmark(ctx, f.project.Id, bookmark.Id, &model.ChannelBookmarkPatch{DisplayName: model.NewPointer("x")})
		requireScopedRouteDenied(t, resp, err)
		_, resp, err = readOnly.UpdateChannelBookmarkSortOrder(ctx, f.project.Id, bookmark.Id, 0)
		requireScopedRouteDenied(t, resp, err)

		_, _, err = readOnly.ListChannelBookmarksForChannel(ctx, f.project.Id, 0)
		require.NoError(t, err, "bookmark reads are open to read-only scopes")
		_, resp, err = readOnly.ListChannelBookmarksForChannel(ctx, f.outside.Id, 0)
		requireScopeError(t, resp, err)
	})
}

func TestScopedSessionExactChannelList(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScopedWriteFixture(t, th)
	ctx := context.Background()

	term := "exactlistneedle" + model.NewId()[:6]
	posts := map[string]string{}
	for _, channel := range []*model.Channel{f.project, f.board, f.readOnly, f.outside, f.public} {
		post, _, err := th.Client.CreatePost(ctx, &model.Post{ChannelId: channel.Id, Message: term})
		require.NoError(t, err)
		posts[channel.Id] = post.Id
	}
	listed := []string{posts[f.project.Id], posts[f.board.Id], posts[f.readOnly.Id]}

	postIDs := func(list *model.PostList) []string {
		var ids []string
		for id := range list.Posts {
			ids = append(ids, id)
		}
		return ids
	}
	channelIDs := func(channels []*model.Channel) []string {
		var ids []string
		for _, channel := range channels {
			ids = append(ids, channel.Id)
		}
		return ids
	}

	t.Run("listed channels are readable", func(t *testing.T) {
		for _, channel := range []*model.Channel{f.project, f.board, f.readOnly} {
			_, _, err := f.client.GetChannel(ctx, channel.Id)
			require.NoError(t, err)
			_, _, err = f.client.GetPostsForChannel(ctx, channel.Id, 0, 10, "", false, false)
			require.NoError(t, err)
		}
		_, _, err := f.client.GetTeam(ctx, f.team.Id, "")
		require.NoError(t, err, "the team holding the listed channels")
	})

	t.Run("public and member channels on the same open team are not", func(t *testing.T) {
		for _, channel := range []*model.Channel{f.outside, f.public, th.BasicChannel} {
			_, resp, err := f.client.GetChannel(ctx, channel.Id)
			requireScopeError(t, resp, err)
			_, resp, err = f.client.GetPostsForChannel(ctx, channel.Id, 0, 10, "", false, false)
			requireScopeError(t, resp, err)
		}
		for _, channel := range []*model.Channel{f.outside, f.public} {
			_, resp, err := f.client.GetPost(ctx, posts[channel.Id], "")
			requireScopeError(t, resp, err)
		}
	})

	t.Run("team channel list holds only the listed public channel", func(t *testing.T) {
		channels, _, err := f.client.GetPublicChannelsForTeam(ctx, f.team.Id, 0, 100, "")
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{f.board.Id}, channelIDs(channels))
	})

	t.Run("search returns only the listed channels", func(t *testing.T) {
		results, _, err := f.client.SearchPosts(ctx, f.team.Id, term, false)
		require.NoError(t, err)
		assert.ElementsMatch(t, listed, postIDs(results))

		results, _, err = f.client.SearchPostsWithParams(ctx, "", &model.SearchParameter{Terms: &term})
		require.NoError(t, err)
		assert.ElementsMatch(t, listed, postIDs(results))
	})

	t.Run("the open-team grant is what widens it", func(t *testing.T) {
		scope := f.scope()
		scope.Resources.OpenTeamPublicChannels = true
		wide := f.clientFor(t, th, scope)

		_, _, err := wide.GetChannel(ctx, f.public.Id)
		require.NoError(t, err)
		results, _, err := wide.SearchPosts(ctx, f.team.Id, term, false)
		require.NoError(t, err)
		assert.ElementsMatch(t, append(slices.Clone(listed), posts[f.outside.Id], posts[f.public.Id]), postIDs(results))

		_, resp, err := wide.CreateChannelBookmark(ctx, linkBookmark(f.public.Id))
		requireScopeError(t, resp, err)
		_, resp, err = wide.SaveReaction(ctx, &model.Reaction{UserId: f.bot.Id, PostId: posts[f.outside.Id], EmojiName: "smile"})
		requireScopeError(t, resp, err)
	})
}
