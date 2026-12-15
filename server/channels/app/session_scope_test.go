// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	einterfacesmocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

const scopeTestPluginID = "com.example.scoped"

type scopeFixture struct {
	bot          *model.User
	openTeam     *model.Team
	closedTeam   *model.Team
	triggering   *model.Channel // private, closed team, listed, bot not a member
	extra        *model.Channel // private, open team, listed, bot not a member
	publicOpen   *model.Channel // public, open team, bot not a member
	publicClosed *model.Channel // public, closed team
	memberPriv   *model.Channel // private, bot is a member, not listed
	botDM        *model.Channel // the bot's DM with a user
}

func setTeamOpen(t *testing.T, th *TestHelper, team *model.Team, open bool) *model.Team {
	t.Helper()
	team.AllowOpenInvite = open
	if !open {
		team.Type = model.TeamInvite
	}
	updated, err := th.App.Srv().Store().Team().Update(team)
	require.NoError(t, err)
	return updated
}

func newScopeFixture(t *testing.T, th *TestHelper) *scopeFixture {
	t.Helper()
	f := &scopeFixture{}

	bot := th.CreateBot(t)
	var appErr *model.AppError
	f.bot, appErr = th.App.GetUser(th.Context, bot.UserId)
	require.Nil(t, appErr)

	f.openTeam = setTeamOpen(t, th, th.CreateTeam(t), true)
	f.closedTeam = setTeamOpen(t, th, th.CreateTeam(t), false)

	f.triggering = th.CreatePrivateChannel(t, f.closedTeam)
	f.extra = th.CreatePrivateChannel(t, f.openTeam)
	f.publicOpen = th.CreateChannel(t, f.openTeam)
	f.publicClosed = th.CreateChannel(t, f.closedTeam)

	f.memberPriv = th.CreatePrivateChannel(t, f.openTeam)
	th.LinkUserToTeam(t, f.bot, f.openTeam)
	th.AddUserToChannel(t, f.bot, f.memberPriv)

	f.botDM, appErr = th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, f.bot.Id)
	require.Nil(t, appErr)

	return f
}

func (f *scopeFixture) scope() *model.SessionScope {
	return &model.SessionScope{
		Permissions: []string{model.PermissionReadChannel.Id, model.PermissionReadChannelContent.Id, model.PermissionViewTeam.Id},
		Resources: model.SessionScopeResources{
			ChannelIDs:             []string{f.triggering.Id, f.extra.Id},
			OpenTeamPublicChannels: true,
		},
		OnBehalfOfUserID: model.NewId(),
	}
}

func mintScoped(t *testing.T, th *TestHelper, userID string, scope *model.SessionScope) *model.Session {
	t.Helper()
	session, err := th.App.CreateScopedSession(th.Context, scopeTestPluginID, &model.CreateScopedSessionRequest{
		UserID:    userID,
		Scope:     scope,
		ExpiresAt: model.GetMillis() + 30*60*1000,
	})
	require.NoError(t, err)
	return session
}

// forgeScoped builds a scoped session without validation, as if the stored
// scope had been tampered with.
func forgeScoped(t *testing.T, userID string, scope *model.SessionScope) *model.Session {
	t.Helper()
	b, err := json.Marshal(scope)
	require.NoError(t, err)
	return &model.Session{Id: model.NewId(), UserId: userID, Props: model.StringMap{model.SessionPropScope: string(b)}}
}

func TestSessionScopeChannelReads(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	session := mintScoped(t, th, f.bot.Id, f.scope())
	rctx := th.Context.WithSession(session)

	inScope := []*model.Channel{f.triggering, f.extra, f.publicOpen}
	outOfScope := map[string]*model.Channel{
		"public channel on closed team":                         f.publicClosed,
		"unlisted private channel on the listed channel's team": th.CreatePrivateChannel(t, f.closedTeam),
		"private member channel":                                f.memberPriv,
		"bot DM":                                                f.botDM,
	}

	check := func(t *testing.T, channel *model.Channel, permission *model.Permission, want bool) {
		t.Helper()
		got, isMember := th.App.SessionHasPermissionToChannel(rctx, *session, channel.Id, permission)
		assert.Equal(t, want, got, "SessionHasPermissionToChannel")
		assert.False(t, isMember)

		if permission.Id == model.PermissionReadChannelContent.Id {
			got, _ = th.App.SessionHasPermissionToReadChannel(rctx, *session, channel)
			assert.Equal(t, want, got, "SessionHasPermissionToReadChannel")

			got, _ = th.App.HasPermissionToReadChannel(rctx, f.bot.Id, channel)
			assert.Equal(t, want, got, "HasPermissionToReadChannel with scoped request")

			post := &model.Post{ChannelId: channel.Id, UserId: th.BasicUser.Id, Message: "m"}
			_, err := th.App.Srv().Store().Post().Save(th.Context, post)
			require.NoError(t, err)
			got, _ = th.App.SessionHasPermissionToReadPost(rctx, *session, post.Id)
			assert.Equal(t, want, got, "SessionHasPermissionToReadPost")
			assert.Equal(t, want, th.App.SessionHasPermissionToChannelByPost(th.Context.WithSession(session), *session, post.Id, permission), "SessionHasPermissionToChannelByPost")
		}

		got, _ = th.App.HasPermissionToChannel(rctx, f.bot.Id, channel.Id, permission)
		assert.Equal(t, want, got, "HasPermissionToChannel with scoped request")
	}

	for _, permission := range []*model.Permission{model.PermissionReadChannel, model.PermissionReadChannelContent} {
		for _, channel := range inScope {
			t.Run(permission.Id+" in scope "+channel.Name, func(t *testing.T) {
				check(t, channel, permission, true)
			})
		}
		for name, channel := range outOfScope {
			t.Run(permission.Id+" "+name, func(t *testing.T) {
				check(t, channel, permission, false)
			})
		}
	}

	t.Run("permission outside the scope's subset is denied on in-scope channels", func(t *testing.T) {
		for _, channel := range inScope {
			check(t, channel, model.PermissionReadPublicChannel, false)
			check(t, channel, model.PermissionCreatePost, false)
			check(t, channel, model.PermissionManagePublicChannelProperties, false)
		}
	})

	t.Run("multi-channel check needs every channel in scope", func(t *testing.T) {
		assert.True(t, th.App.SessionHasPermissionToChannels(rctx, *session, []string{f.triggering.Id, f.publicOpen.Id}, model.PermissionReadChannel))
		assert.False(t, th.App.SessionHasPermissionToChannels(rctx, *session, []string{f.triggering.Id, f.botDM.Id}, model.PermissionReadChannel))
	})

	t.Run("user-based checks for other users are unaffected", func(t *testing.T) {
		ok, _ := th.App.HasPermissionToReadChannel(rctx, th.BasicUser.Id, f.botDM)
		assert.True(t, ok)
	})

	t.Run("the same bot unscoped keeps its normal access", func(t *testing.T) {
		unscoped := &model.Session{Id: model.NewId(), UserId: f.bot.Id, Roles: f.bot.Roles}
		ok, _ := th.App.SessionHasPermissionToChannel(th.Context, *unscoped, f.memberPriv.Id, model.PermissionReadChannel)
		assert.True(t, ok)
		ok, _ = th.App.SessionHasPermissionToChannel(th.Context, *unscoped, f.triggering.Id, model.PermissionReadChannel)
		assert.False(t, ok)
	})

	t.Run("listing a DM in a stored scope still denies it", func(t *testing.T) {
		scope := f.scope()
		scope.Resources.ChannelIDs = append(scope.Resources.ChannelIDs, f.botDM.Id)
		forged := forgeScoped(t, f.bot.Id, scope)
		ok, _ := th.App.SessionHasPermissionToChannel(th.Context.WithSession(forged), *forged, f.botDM.Id, model.PermissionReadChannelContent)
		assert.False(t, ok)
	})

	t.Run("policy-enforced channel is denied even when listed", func(t *testing.T) {
		policyChannel := *f.extra
		policyChannel.PolicyEnforced = true
		scoped, allowed := th.App.EvaluateSessionScope(rctx, session, model.PermissionReadChannelContent.Id, SessionScopeTarget{Channel: &policyChannel})
		assert.True(t, scoped)
		assert.False(t, allowed)
	})

	t.Run("archived channel is denied", func(t *testing.T) {
		archived := th.CreateChannel(t, f.openTeam)
		require.Nil(t, th.App.DeleteChannel(th.Context, archived, th.BasicUser.Id))
		ok, _ := th.App.SessionHasPermissionToChannel(rctx, *session, archived.Id, model.PermissionReadChannel)
		assert.False(t, ok)
	})

	t.Run("malformed scope denies everything", func(t *testing.T) {
		malformed := &model.Session{Id: model.NewId(), UserId: f.bot.Id, Props: model.StringMap{model.SessionPropScope: "{"}}
		ok, _ := th.App.SessionHasPermissionToChannel(th.Context, *malformed, f.triggering.Id, model.PermissionReadChannel)
		assert.False(t, ok)
		assert.False(t, th.App.SessionHasPermissionToTeam(*malformed, f.openTeam.Id, model.PermissionViewTeam))
	})
}

func TestSessionScopeComplianceDisablesOpenTeamGrant(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	session := mintScoped(t, th, f.bot.Id, f.scope())
	rctx := th.Context.WithSession(session)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = true })
	defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = false })

	ok, _ := th.App.SessionHasPermissionToChannel(rctx, *session, f.publicOpen.Id, model.PermissionReadChannel)
	assert.False(t, ok, "open-team public channel")
	ok, _ = th.App.SessionHasPermissionToChannel(rctx, *session, f.triggering.Id, model.PermissionReadChannel)
	assert.True(t, ok, "listed channel")
}

func TestSessionScopeOpenTeamGrantNeedsJoinPublicTeams(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	session := mintScoped(t, th, f.bot.Id, f.scope())
	rctx := th.Context.WithSession(session)
	otherOpen := setTeamOpen(t, th, th.CreateTeam(t), true)

	require.True(t, th.App.SessionHasPermissionToTeam(*session, otherOpen.Id, model.PermissionViewTeam))
	ok, _ := th.App.SessionHasPermissionToChannel(rctx, *session, f.publicOpen.Id, model.PermissionReadChannel)
	require.True(t, ok)

	th.RemovePermissionFromRole(t, model.PermissionJoinPublicTeams.Id, model.SystemUserRoleId)
	defer th.AddPermissionToRole(t, model.PermissionJoinPublicTeams.Id, model.SystemUserRoleId)

	ok, _ = th.App.SessionHasPermissionToChannel(rctx, *session, f.publicOpen.Id, model.PermissionReadChannel)
	assert.False(t, ok, "open-team public channel")
	assert.False(t, th.App.SessionHasPermissionToTeam(*session, otherOpen.Id, model.PermissionViewTeam), "open team without a listed channel")
	ok, _ = th.App.SessionHasPermissionToChannel(rctx, *session, f.triggering.Id, model.PermissionReadChannel)
	assert.True(t, ok, "listed channel")
	assert.True(t, th.App.SessionHasPermissionToTeam(*session, f.closedTeam.Id, model.PermissionViewTeam), "team holding a listed channel")
}

func TestSessionScopePublicChannelsOnListedTeams(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	scope := f.scope()
	scope.Permissions = append(scope.Permissions, model.PermissionListTeamChannels.Id)
	scope.Resources.OpenTeamPublicChannels = false
	scope.Resources.PublicChannelTeamIDs = []string{f.closedTeam.Id}
	session := mintScoped(t, th, f.bot.Id, scope)
	rctx := th.Context.WithSession(session)

	canRead := func(channel *model.Channel) bool {
		ok, _ := th.App.SessionHasPermissionToChannel(rctx, *session, channel.Id, model.PermissionReadChannelContent)
		return ok
	}
	otherClosed := setTeamOpen(t, th, th.CreateTeam(t), false)

	assert.True(t, canRead(f.publicClosed), "public channel on the listed invite-only team, bot not a member")
	assert.True(t, canRead(f.triggering), "listed channel")
	assert.False(t, canRead(th.CreatePrivateChannel(t, f.closedTeam)), "unlisted private channel on the listed team")
	assert.False(t, canRead(f.publicOpen), "public channel on an open team without the open-team grant")
	assert.False(t, canRead(th.CreateChannel(t, otherClosed)), "public channel on another invite-only team")
	assert.False(t, canRead(f.botDM))
	assert.True(t, th.App.SessionHasPermissionToTeam(*session, f.closedTeam.Id, model.PermissionViewTeam))
	assert.True(t, th.App.SessionHasPermissionToTeam(*session, f.closedTeam.Id, model.PermissionListTeamChannels))
	assert.False(t, th.App.SessionHasPermissionToTeam(*session, otherClosed.Id, model.PermissionViewTeam))
	assert.False(t, th.App.SessionHasPermissionToTeam(*session, f.closedTeam.Id, model.PermissionManageTeam))

	t.Run("not tied to join_public_teams", func(t *testing.T) {
		th.RemovePermissionFromRole(t, model.PermissionJoinPublicTeams.Id, model.SystemUserRoleId)
		defer th.AddPermissionToRole(t, model.PermissionJoinPublicTeams.Id, model.SystemUserRoleId)
		assert.True(t, canRead(f.publicClosed))
	})

	t.Run("compliance mode turns it off", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ComplianceSettings.Enable = false })
		assert.False(t, canRead(f.publicClosed))
		assert.True(t, canRead(f.triggering), "listed channel")
	})

	t.Run("policy-enforced channels and teams are excluded", func(t *testing.T) {
		policyChannel := th.CreateChannel(t, f.closedTeam)
		policyChannel.PolicyEnforced = true
		assert.False(t, th.App.ScopeAllowsChannel(rctx, scope, policyChannel))

		policyTeam := setTeamOpen(t, th, th.CreateTeam(t), false)
		policyPublic := th.CreateChannel(t, policyTeam)
		_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:      policyTeam.Id,
			Name:    "Scoped team policy",
			Type:    model.AccessControlPolicyTypeTeam,
			Active:  true,
			Version: model.AccessControlPolicyVersionV0_3,
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{model.AccessControlPolicyActionMembership},
				Expression: `user.attributes.program == "engineering"`,
			}},
		})
		require.NoError(t, err)
		policyScope := f.scope()
		policyScope.Resources.PublicChannelTeamIDs = []string{policyTeam.Id}
		policySession := mintScoped(t, th, f.bot.Id, policyScope)
		team, appErr := th.App.GetTeam(policyTeam.Id)
		require.Nil(t, appErr)
		require.True(t, team.PolicyEnforced)
		ok, _ := th.App.SessionHasPermissionToChannel(th.Context.WithSession(policySession), *policySession, policyPublic.Id, model.PermissionReadChannelContent)
		assert.False(t, ok)
		assert.False(t, th.App.SessionHasPermissionToTeam(*policySession, policyTeam.Id, model.PermissionViewTeam))

		listedScope := f.scope()
		listedScope.Resources.ChannelIDs = []string{policyPublic.Id}
		listedSession := mintScoped(t, th, f.bot.Id, listedScope)
		assert.False(t, th.App.SessionHasPermissionToTeam(*listedSession, policyTeam.Id, model.PermissionViewTeam), "listing a channel doesn't make a policy-enforced team visible")
		assert.False(t, th.App.SessionHasPermissionToTeam(*listedSession, policyTeam.Id, model.PermissionListTeamChannels))
	})

	t.Run("a deleted team grants nothing", func(t *testing.T) {
		team := setTeamOpen(t, th, th.CreateTeam(t), false)
		public := th.CreateChannel(t, team)
		teamScope := f.scope()
		teamScope.Resources.PublicChannelTeamIDs = []string{team.Id}
		teamSession := mintScoped(t, th, f.bot.Id, teamScope)
		require.Nil(t, th.App.SoftDeleteTeam(team.Id))
		ok, _ := th.App.SessionHasPermissionToChannel(th.Context.WithSession(teamSession), *teamSession, public.Id, model.PermissionReadChannelContent)
		assert.False(t, ok)
		assert.False(t, th.App.SessionHasPermissionToTeam(*teamSession, team.Id, model.PermissionViewTeam))
	})
}

func TestSessionScopeViewUsersRestrictions(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	session := mintScoped(t, th, f.bot.Id, f.scope())
	rctx := th.Context.WithSession(session)

	restrictions, appErr := th.App.GetViewUsersRestrictions(rctx, f.bot.Id)
	require.Nil(t, appErr)
	require.Nil(t, restrictions, "a bot that can see every user still can")

	th.RemovePermissionFromRole(t, model.PermissionViewMembers.Id, model.SystemUserRoleId)
	defer th.AddPermissionToRole(t, model.PermissionViewMembers.Id, model.SystemUserRoleId)
	th.AddPermissionToRole(t, model.PermissionViewMembers.Id, model.TeamUserRoleId)
	defer th.RemovePermissionFromRole(t, model.PermissionViewMembers.Id, model.TeamUserRoleId)

	unlistedClosed := setTeamOpen(t, th, th.CreateTeam(t), false)
	th.LinkUserToTeam(t, f.bot, unlistedClosed)
	restrictions, appErr = th.App.GetViewUsersRestrictions(rctx, f.bot.Id)
	require.Nil(t, appErr)
	require.NotNil(t, restrictions)
	assert.ElementsMatch(t, []string{f.openTeam.Id}, restrictions.Teams, "only teams the bot is on and the scope can view")
	assert.ElementsMatch(t, []string{f.triggering.Id, f.extra.Id}, restrictions.Channels, "listed channels, not the bot's DMs or other memberships")

	dmOnly := th.CreateUser(t)
	_, appErr = th.App.GetOrCreateDirectChannel(th.Context, dmOnly.Id, f.bot.Id)
	require.Nil(t, appErr)

	canSee, appErr := th.App.UserCanSeeOtherUser(rctx, f.bot.Id, dmOnly.Id)
	require.Nil(t, appErr)
	assert.False(t, canSee, "sharing a DM with the bot doesn't make a user visible")

	canSee, appErr = th.App.UserCanSeeOtherUser(th.Context, f.bot.Id, dmOnly.Id)
	require.Nil(t, appErr)
	assert.True(t, canSee, "outside a scoped request the bot's memberships still count")
}

func TestSessionScopeTeamAndSystemChecks(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	session := mintScoped(t, th, f.bot.Id, f.scope())

	assert.True(t, th.App.SessionHasPermissionToTeam(*session, f.openTeam.Id, model.PermissionViewTeam))
	assert.True(t, th.App.SessionHasPermissionToTeam(*session, f.closedTeam.Id, model.PermissionViewTeam), "invite-only team holding a listed channel")

	unlistedClosed := setTeamOpen(t, th, th.CreateTeam(t), false)
	th.CreateChannel(t, unlistedClosed)
	assert.False(t, th.App.SessionHasPermissionToTeam(*session, unlistedClosed.Id, model.PermissionViewTeam), "invite-only team without a listed channel")

	listedOnly := f.scope()
	listedOnly.Resources.OpenTeamPublicChannels = false
	listedOnlySession := mintScoped(t, th, f.bot.Id, listedOnly)
	otherOpen := setTeamOpen(t, th, th.CreateTeam(t), true)
	assert.False(t, th.App.SessionHasPermissionToTeam(*listedOnlySession, otherOpen.Id, model.PermissionViewTeam), "open team without the open-team grant")
	assert.True(t, th.App.SessionHasPermissionToTeam(*listedOnlySession, f.openTeam.Id, model.PermissionViewTeam), "open team holding a listed channel")

	t.Run("a listed channel that is archived no longer makes its team visible", func(t *testing.T) {
		team := setTeamOpen(t, th, th.CreateTeam(t), false)
		archived := th.CreatePrivateChannel(t, team)
		scope := f.scope()
		scope.Resources.ChannelIDs = []string{archived.Id}
		archivedSession := mintScoped(t, th, f.bot.Id, scope)
		require.True(t, th.App.SessionHasPermissionToTeam(*archivedSession, team.Id, model.PermissionViewTeam))
		require.Nil(t, th.App.DeleteChannel(th.Context, archived, th.BasicUser.Id))
		assert.False(t, th.App.SessionHasPermissionToTeam(*archivedSession, team.Id, model.PermissionViewTeam))
	})
	assert.False(t, th.App.SessionHasPermissionToTeam(*session, f.openTeam.Id, model.PermissionListTeamChannels), "permission not in this scope")
	assert.False(t, th.App.SessionHasPermissionToTeam(*session, f.openTeam.Id, model.PermissionReadPublicChannel), "channel permission at team level")
	assert.False(t, th.App.SessionHasPermissionToTeam(*session, f.openTeam.Id, model.PermissionManageTeam))
	assert.True(t, th.App.SessionHasPermissionToTeams(th.Context, *session, []string{f.openTeam.Id, f.closedTeam.Id}, model.PermissionViewTeam))
	assert.False(t, th.App.SessionHasPermissionToTeams(th.Context, *session, []string{f.openTeam.Id, unlistedClosed.Id}, model.PermissionViewTeam))

	for _, permission := range []*model.Permission{model.PermissionManageSystem, model.PermissionCreatePostPublic, model.PermissionViewMembers, model.PermissionReadChannelContent} {
		assert.False(t, th.App.SessionHasPermissionTo(*session, permission), permission.Id)
		assert.False(t, th.App.SessionHasPermissionToAndNotRestrictedAdmin(*session, permission), permission.Id)
	}
	assert.False(t, th.App.SessionHasPermissionToUser(th.Context, *session, f.bot.Id), "not even itself")
	assert.False(t, th.App.SessionHasPermissionToUserOrBot(th.Context, *session, f.bot.Id))
	assert.NotNil(t, th.App.SessionHasPermissionToManageBot(th.Context, *session, f.bot.Id))
	assert.False(t, th.App.SessionHasPermissionToGroup(*session, model.NewId(), model.PermissionReadChannel))
}

func TestSessionScopeAdminAndPostAllBot(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)

	_, appErr := th.App.UpdateUserRoles(th.Context, f.bot.Id, model.SystemUserRoleId+" "+model.SystemPostAllRoleId, false)
	require.Nil(t, appErr)
	session := mintScoped(t, th, f.bot.Id, f.scope())
	rctx := th.Context.WithSession(session)

	t.Run("system_post_all bot cannot post", func(t *testing.T) {
		assert.False(t, th.App.SessionHasPermissionTo(*session, model.PermissionCreatePost))
		for _, channel := range []*model.Channel{f.triggering, f.publicOpen, f.memberPriv} {
			ok, _ := th.App.SessionHasPermissionToChannel(rctx, *session, channel.Id, model.PermissionCreatePost)
			assert.False(t, ok)
		}
	})

	t.Run("system admin scoped session gets nothing from its roles", func(t *testing.T) {
		adminSession := mintScoped(t, th, th.SystemAdminUser.Id, f.scope())
		adminDM, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, th.SystemAdminUser.Id)
		require.Nil(t, appErr)

		assert.False(t, th.App.SessionHasPermissionTo(*adminSession, model.PermissionManageSystem))
		ok, _ := th.App.SessionHasPermissionToChannel(th.Context, *adminSession, adminDM.Id, model.PermissionReadChannel)
		assert.False(t, ok)
		ok, _ = th.App.SessionHasPermissionToChannel(th.Context, *adminSession, f.publicClosed.Id, model.PermissionReadChannel)
		assert.False(t, ok)
	})

	t.Run("scoped session is never unrestricted", func(t *testing.T) {
		local := session.DeepCopy()
		local.Local = true
		assert.False(t, local.IsUnrestricted())
		assert.False(t, th.App.SessionHasPermissionTo(*local, model.PermissionManageSystem))
		ok, _ := th.App.SessionHasPermissionToChannel(th.Context, *local, f.botDM.Id, model.PermissionReadChannel)
		assert.False(t, ok)
	})
}

func TestSessionScopeIsFinalThroughAccessEvaluation(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	session := mintScoped(t, th, f.bot.Id, f.scope())
	rctx := th.Context.WithSession(session)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	})

	mockACS := &einterfacesmocks.AccessControlServiceInterface{}
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))
	original := th.App.Srv().Channels().AccessControl
	th.App.Srv().Channels().AccessControl = mockACS
	t.Cleanup(func() { th.App.Srv().Channels().AccessControl = original })

	download := model.AccessControlPolicyActionDownloadFileAttachment
	assert.False(t, th.App.HasPermissionToChannelAction(rctx, f.bot.Id, f.bot.Roles, f.botDM.Id, download), "ABAC allow cannot override scope denial")
	assert.False(t, th.App.HasPermissionToChannelAction(rctx, f.bot.Id, f.bot.Roles, f.memberPriv.Id, download))
	assert.False(t, th.App.HasPermissionToChannelAction(rctx, f.bot.Id, f.bot.Roles, f.triggering.Id, model.AccessControlPolicyActionUploadFileAttachment), "writes are denied")
	assert.True(t, th.App.HasPermissionToChannelAction(rctx, f.bot.Id, f.bot.Roles, f.triggering.Id, download))

	mockDeny := &einterfacesmocks.AccessControlServiceInterface{}
	mockDeny.On("AccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))
	th.App.Srv().Channels().AccessControl = mockDeny
	assert.False(t, th.App.HasPermissionToChannelAction(rctx, f.bot.Id, f.bot.Roles, f.triggering.Id, download), "ABAC can still deny in-scope channels")

	th.App.Srv().Channels().AccessControl = nil
	assert.False(t, th.App.HasPermissionToChannelAction(rctx, f.bot.Id, f.bot.Roles, f.botDM.Id, download), "scope applies without ABAC")

	t.Run("system-wide channel_read_access ABAC policy still governs scoped reads", func(t *testing.T) {
		th2 := SetupConfig(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.ChannelPermissionActions = true
		}).InitBasic(t)
		th2.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		th2.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		})
		f2 := newScopeFixture(t, th2)
		s2 := mintScoped(t, th2, f2.bot.Id, f2.scope())
		rctx2 := th2.Context.WithSession(s2)

		orig2 := th2.App.Srv().Channels().AccessControl
		t.Cleanup(func() { th2.App.Srv().Channels().AccessControl = orig2 })

		mockDenyRead := &einterfacesmocks.AccessControlServiceInterface{}
		mockDenyRead.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).Return(true, (*model.AppError)(nil))
		mockDenyRead.On("AccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))
		th2.App.Srv().Channels().AccessControl = mockDenyRead

		ok, _ := th2.App.SessionHasPermissionToReadChannel(rctx2, *s2, f2.triggering)
		assert.False(t, ok, "system-wide channel_read_access denial blocks scoped reads")
		ok, _ = th2.App.SessionHasPermissionToChannel(rctx2, *s2, f2.triggering.Id, model.PermissionReadChannel)
		assert.False(t, ok)
		mockDenyRead.AssertExpectations(t)

		mockErrRead := &einterfacesmocks.AccessControlServiceInterface{}
		mockErrRead.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).Return(true, (*model.AppError)(nil))
		mockErrRead.On("AccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{}, model.NewAppError("test", "test", nil, "", http.StatusInternalServerError))
		th2.App.Srv().Channels().AccessControl = mockErrRead

		ok, _ = th2.App.SessionHasPermissionToReadChannel(rctx2, *s2, f2.triggering)
		assert.False(t, ok, "ABAC evaluation error fails closed for scoped reads")
		mockErrRead.AssertExpectations(t)

		mockAllowRead := &einterfacesmocks.AccessControlServiceInterface{}
		mockAllowRead.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).Return(true, (*model.AppError)(nil))
		mockAllowRead.On("AccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))
		th2.App.Srv().Channels().AccessControl = mockAllowRead

		ok, _ = th2.App.SessionHasPermissionToReadChannel(rctx2, *s2, f2.triggering)
		assert.True(t, ok, "in-scope channel allowed when system-wide policy allows")
		ok, _ = th2.App.SessionHasPermissionToReadChannel(rctx2, *s2, f2.botDM)
		assert.False(t, ok, "out-of-scope channel still denied even when system-wide policy allows")
		mockAllowRead.AssertExpectations(t)
	})

	t.Run("listed channel on a policy-enforced or deleted team is denied", func(t *testing.T) {
		th.App.Srv().Channels().AccessControl = nil
		policyTeam := th.CreateTeam(t)
		listedOnPolicyTeam := th.CreatePrivateChannel(t, policyTeam)
		_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:      policyTeam.Id,
			Name:    "Scoped listed team policy",
			Type:    model.AccessControlPolicyTypeTeam,
			Active:  true,
			Version: model.AccessControlPolicyVersionV0_3,
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{model.AccessControlPolicyActionMembership},
				Expression: `user.attributes.program == "engineering"`,
			}},
		})
		require.NoError(t, err)

		deletedTeam := th.CreateTeam(t)
		listedOnDeletedTeam := th.CreatePrivateChannel(t, deletedTeam)
		require.Nil(t, th.App.SoftDeleteTeam(deletedTeam.Id))

		s := mintScoped(t, th, f.bot.Id, &model.SessionScope{
			Permissions: model.ScopeReadPermissions,
			Resources: model.SessionScopeResources{
				ChannelIDs: []string{listedOnPolicyTeam.Id, listedOnDeletedTeam.Id},
			},
		})
		sctx := th.Context.WithSession(s)
		ok, _ := th.App.SessionHasPermissionToChannel(sctx, *s, listedOnPolicyTeam.Id, model.PermissionReadChannel)
		assert.False(t, ok, "listed channel on policy-enforced team must be denied")
		ok, _ = th.App.SessionHasPermissionToReadChannel(sctx, *s, listedOnPolicyTeam)
		assert.False(t, ok)
		ok, _ = th.App.SessionHasPermissionToChannel(sctx, *s, listedOnDeletedTeam.Id, model.PermissionReadChannel)
		assert.False(t, ok, "listed channel on deleted team must be denied")
		assert.Empty(t, th.App.scopeListedChannels(sctx, func() *model.SessionScope { sc, _ := s.Scope(); return sc }()))
	})

	t.Run("tampered stored scope with write permission is denied", func(t *testing.T) {
		th.App.Srv().Channels().AccessControl = nil
		forged := forgeScoped(t, f.bot.Id, &model.SessionScope{
			Permissions:       []string{model.PermissionCreatePost.Id},
			Resources:         model.SessionScopeResources{ChannelIDs: []string{f.triggering.Id}},
			CreatedByPluginID: scopeTestPluginID,
		})
		scoped, allowed := th.App.EvaluateSessionScope(th.Context, forged, model.PermissionCreatePost.Id, SessionScopeTarget{Channel: f.triggering})
		assert.True(t, scoped)
		assert.False(t, allowed)
	})
}

type writeScopeFixture struct {
	*scopeFixture
	writePublic    *model.Channel // public, open team, bot is a member, listed for writes
	writePrivate   *model.Channel // private, open team, bot is a member, listed for writes
	writeNonMember *model.Channel // private, open team, bot not a member, listed for writes
	readOnlyMember *model.Channel // private, open team, bot is a member, listed for reads only
}

func newWriteScopeFixture(t *testing.T, th *TestHelper) *writeScopeFixture {
	t.Helper()
	f := &writeScopeFixture{scopeFixture: newScopeFixture(t, th)}
	f.writePublic = th.CreateChannel(t, f.openTeam)
	f.writePrivate = th.CreatePrivateChannel(t, f.openTeam)
	f.writeNonMember = th.CreatePrivateChannel(t, f.openTeam)
	f.readOnlyMember = th.CreatePrivateChannel(t, f.openTeam)
	for _, channel := range []*model.Channel{f.writePublic, f.writePrivate, f.readOnlyMember} {
		th.AddUserToChannel(t, f.bot, channel)
	}
	return f
}

func (f *writeScopeFixture) writeScope() *model.SessionScope {
	return &model.SessionScope{
		Permissions:      []string{model.PermissionReadChannel.Id, model.PermissionReadChannelContent.Id, model.PermissionViewTeam.Id},
		WritePermissions: model.ScopeWritePermissions,
		Resources: model.SessionScopeResources{
			ChannelIDs:      []string{f.writePublic.Id, f.writePrivate.Id, f.writeNonMember.Id, f.readOnlyMember.Id},
			WriteChannelIDs: []string{f.writePublic.Id, f.writePrivate.Id, f.writeNonMember.Id},
		},
		OnBehalfOfUserID: model.NewId(),
	}
}

func bookmarkPermissionsFor(channel *model.Channel) []*model.Permission {
	if channel.Type == model.ChannelTypeOpen {
		return []*model.Permission{model.PermissionAddBookmarkPublicChannel, model.PermissionEditBookmarkPublicChannel, model.PermissionOrderBookmarkPublicChannel}
	}
	return []*model.Permission{model.PermissionAddBookmarkPrivateChannel, model.PermissionEditBookmarkPrivateChannel, model.PermissionOrderBookmarkPrivateChannel}
}

// checkScopedWrite asserts the decision of every permission check a write route
// can reach for a channel write permission.
func checkScopedWrite(t *testing.T, th *TestHelper, session *model.Session, channel *model.Channel, permission *model.Permission, want bool) {
	t.Helper()
	rctx := th.Context.WithSession(session)

	got, _ := th.App.SessionHasPermissionToChannel(rctx, *session, channel.Id, permission)
	assert.Equal(t, want, got, "SessionHasPermissionToChannel %s on %s", permission.Id, channel.Name)
	got, _ = th.App.SessionHasPermissionToChannelRBACOnly(rctx, *session, channel.Id, permission)
	assert.Equal(t, want, got, "SessionHasPermissionToChannelRBACOnly %s on %s", permission.Id, channel.Name)
	assert.Equal(t, want, th.App.SessionHasPermissionToChannels(rctx, *session, []string{channel.Id}, permission), "SessionHasPermissionToChannels %s on %s", permission.Id, channel.Name)
	got, _ = th.App.HasPermissionToChannel(rctx, session.UserId, channel.Id, permission)
	assert.Equal(t, want, got, "HasPermissionToChannel with scoped request %s on %s", permission.Id, channel.Name)

	if permission.Id == model.PermissionAddReaction.Id {
		post, err := th.App.Srv().Store().Post().Save(th.Context, &model.Post{ChannelId: channel.Id, UserId: th.BasicUser.Id, Message: "m"})
		require.NoError(t, err)
		assert.Equal(t, want, th.App.SessionHasPermissionToChannelByPost(rctx, *session, post.Id, permission), "SessionHasPermissionToChannelByPost on %s", channel.Name)
	}
}

func TestSessionScopeWriteGrant(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newWriteScopeFixture(t, th)
	session := mintScoped(t, th, f.bot.Id, f.writeScope())

	t.Run("granted writes on listed write channels the bot can write to", func(t *testing.T) {
		for _, channel := range []*model.Channel{f.writePublic, f.writePrivate} {
			checkScopedWrite(t, th, session, channel, model.PermissionAddReaction, true)
			for _, permission := range bookmarkPermissionsFor(channel) {
				checkScopedWrite(t, th, session, channel, permission, true)
			}
		}
	})

	t.Run("denied on channels not listed for writes", func(t *testing.T) {
		for name, channel := range map[string]*model.Channel{
			"listed for reads only": f.readOnlyMember,
			"member, unlisted":      f.memberPriv,
			"bot DM":                f.botDM,
			"public, open team":     f.publicOpen,
		} {
			t.Run(name, func(t *testing.T) {
				checkScopedWrite(t, th, session, channel, model.PermissionAddReaction, false)
				for _, permission := range bookmarkPermissionsFor(channel) {
					checkScopedWrite(t, th, session, channel, permission, false)
				}
			})
		}
	})

	t.Run("the grant never adds to the bot's own permissions", func(t *testing.T) {
		checkScopedWrite(t, th, session, f.writeNonMember, model.PermissionAddReaction, false)
		checkScopedWrite(t, th, session, f.writeNonMember, model.PermissionAddBookmarkPrivateChannel, false)

		th.RemovePermissionFromRole(t, model.PermissionAddReaction.Id, model.ChannelUserRoleId)
		defer th.AddPermissionToRole(t, model.PermissionAddReaction.Id, model.ChannelUserRoleId)
		checkScopedWrite(t, th, session, f.writePrivate, model.PermissionAddReaction, false)
	})

	t.Run("permissions outside the grant are denied on write channels", func(t *testing.T) {
		for _, permission := range []*model.Permission{
			model.PermissionCreatePost,
			model.PermissionCreatePostPublic,
			model.PermissionRemoveReaction,
			model.PermissionDeleteBookmarkPrivateChannel,
			model.PermissionUploadFile,
			model.PermissionManagePrivateChannelProperties,
			model.PermissionManagePrivateChannelMembers,
		} {
			checkScopedWrite(t, th, session, f.writePrivate, permission, false)
		}
	})

	t.Run("a write permission the scope doesn't grant is denied", func(t *testing.T) {
		scope := f.writeScope()
		scope.WritePermissions = []string{model.PermissionAddReaction.Id}
		reactionsOnly := mintScoped(t, th, f.bot.Id, scope)
		checkScopedWrite(t, th, reactionsOnly, f.writePrivate, model.PermissionAddReaction, true)
		checkScopedWrite(t, th, reactionsOnly, f.writePrivate, model.PermissionAddBookmarkPrivateChannel, false)
		checkScopedWrite(t, th, reactionsOnly, f.writePrivate, model.PermissionEditBookmarkPrivateChannel, false)
	})

	t.Run("a read-only scope denies every write", func(t *testing.T) {
		scope := f.writeScope()
		scope.WritePermissions = nil
		scope.Resources.WriteChannelIDs = nil
		readOnly := mintScoped(t, th, f.bot.Id, scope)
		for _, channel := range []*model.Channel{f.writePublic, f.writePrivate} {
			checkScopedWrite(t, th, readOnly, channel, model.PermissionAddReaction, false)
			for _, permission := range bookmarkPermissionsFor(channel) {
				checkScopedWrite(t, th, readOnly, channel, permission, false)
			}
		}
		ok, _ := th.App.SessionHasPermissionToChannel(th.Context.WithSession(readOnly), *readOnly, f.writePrivate.Id, model.PermissionReadChannelContent)
		assert.True(t, ok, "reads still work")
	})

	t.Run("writes are never granted system-wide or team-wide", func(t *testing.T) {
		for _, permissionID := range model.ScopeWritePermissions {
			permission := &model.Permission{Id: permissionID}
			assert.False(t, th.App.SessionHasPermissionTo(*session, permission), permissionID)
			assert.False(t, th.App.SessionHasPermissionToTeam(*session, f.openTeam.Id, permission), permissionID)
			scoped, allowed := th.App.EvaluateSessionScope(th.Context, session, permissionID, SessionScopeTarget{})
			assert.True(t, scoped)
			assert.False(t, allowed, permissionID)
		}
	})

	t.Run("an archived write channel is denied", func(t *testing.T) {
		archived := th.CreatePrivateChannel(t, f.openTeam)
		th.AddUserToChannel(t, f.bot, archived)
		scope := f.writeScope()
		scope.Resources.ChannelIDs = append(scope.Resources.ChannelIDs, archived.Id)
		scope.Resources.WriteChannelIDs = []string{archived.Id}
		archivedSession := mintScoped(t, th, f.bot.Id, scope)
		checkScopedWrite(t, th, archivedSession, archived, model.PermissionAddReaction, true)
		require.Nil(t, th.App.DeleteChannel(th.Context, archived, th.BasicUser.Id))
		checkScopedWrite(t, th, archivedSession, archived, model.PermissionAddReaction, false)
	})

	t.Run("tampered stored scopes fail closed", func(t *testing.T) {
		for name, tc := range map[string]struct {
			mutate func(*model.SessionScope)
			denied *model.Channel
		}{
			"write channel not listed for reads": {func(s *model.SessionScope) {
				s.Resources.ChannelIDs = []string{f.readOnlyMember.Id}
			}, f.writePrivate},
			"DM listed for reads and writes": {func(s *model.SessionScope) {
				s.Resources.ChannelIDs = append(s.Resources.ChannelIDs, f.botDM.Id)
				s.Resources.WriteChannelIDs = append(s.Resources.WriteChannelIDs, f.botDM.Id)
			}, f.botDM},
			"write permission in the read list": {func(s *model.SessionScope) {
				s.Permissions = append(s.Permissions, model.ScopeWritePermissions...)
				s.WritePermissions = nil
			}, f.writePrivate},
			"write permission outside the grantable set": {func(s *model.SessionScope) {
				s.WritePermissions = []string{model.PermissionCreatePost.Id}
				s.Permissions = append(s.Permissions, model.PermissionCreatePost.Id)
			}, f.writePrivate},
		} {
			t.Run(name, func(t *testing.T) {
				scope := f.writeScope()
				tc.mutate(scope)
				forged := forgeScoped(t, f.bot.Id, scope)
				forged.Roles = f.bot.Roles
				checkScopedWrite(t, th, forged, tc.denied, model.PermissionAddReaction, false)
				checkScopedWrite(t, th, forged, tc.denied, model.PermissionCreatePost, false)
			})
		}

		t.Run("a local flag doesn't make the bot's own check unrestricted", func(t *testing.T) {
			local := session.DeepCopy()
			local.Local = true
			checkScopedWrite(t, th, local, f.writeNonMember, model.PermissionAddReaction, false)
		})
	})

	t.Run("the same bot unscoped keeps its normal access", func(t *testing.T) {
		unscoped := &model.Session{Id: model.NewId(), UserId: f.bot.Id, Roles: f.bot.Roles}
		ok, _ := th.App.SessionHasPermissionToChannel(th.Context, *unscoped, f.readOnlyMember.Id, model.PermissionAddReaction)
		assert.True(t, ok)
		ok, _ = th.App.SessionHasPermissionToChannel(th.Context, *unscoped, f.memberPriv.Id, model.PermissionCreatePost)
		assert.True(t, ok)
	})
}

func TestCreateScopedSessionWithWriteGrant(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newWriteScopeFixture(t, th)
	expiresAt := model.GetMillis() + 30*60*1000

	t.Run("success", func(t *testing.T) {
		scope := f.writeScope()
		session, err := th.App.CreateScopedSession(th.Context, scopeTestPluginID, &model.CreateScopedSessionRequest{UserID: f.bot.Id, Scope: scope, ExpiresAt: expiresAt})
		require.NoError(t, err)
		stored, appErr := th.App.GetSession(session.Token)
		require.Nil(t, appErr)
		got, _ := stored.Scope()
		assert.Equal(t, scope.WritePermissions, got.WritePermissions)
		assert.Equal(t, scope.Resources.WriteChannelIDs, got.Resources.WriteChannelIDs)
	})

	for name, mutate := range map[string]func(*model.SessionScope){
		"create_post": func(s *model.SessionScope) {
			s.WritePermissions = append(s.WritePermissions, model.PermissionCreatePost.Id)
		},
		"write channel not listed for reads": func(s *model.SessionScope) {
			s.Resources.WriteChannelIDs = []string{f.memberPriv.Id}
		},
		"DM write channel": func(s *model.SessionScope) {
			s.Resources.ChannelIDs = append(s.Resources.ChannelIDs, f.botDM.Id)
			s.Resources.WriteChannelIDs = []string{f.botDM.Id}
		},
		"write channels without write permissions": func(s *model.SessionScope) { s.WritePermissions = nil },
		"write permissions without write channels": func(s *model.SessionScope) { s.Resources.WriteChannelIDs = nil },
	} {
		t.Run(name, func(t *testing.T) {
			scope := f.writeScope()
			mutate(scope)
			session, err := th.App.CreateScopedSession(th.Context, scopeTestPluginID, &model.CreateScopedSessionRequest{UserID: f.bot.Id, Scope: scope, ExpiresAt: expiresAt})
			require.Error(t, err)
			assert.Nil(t, session)
		})
	}
}

func TestCreateScopedSession(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	expiresAt := model.GetMillis() + 30*60*1000

	t.Run("success", func(t *testing.T) {
		scope := f.scope()
		scope.Resources.PublicChannelTeamIDs = []string{f.closedTeam.Id}
		scope.CreatedByPluginID = "forged"
		session, err := th.App.CreateScopedSession(th.Context, scopeTestPluginID, &model.CreateScopedSessionRequest{
			UserID:    f.bot.Id,
			Scope:     scope,
			ExpiresAt: expiresAt,
		})
		require.NoError(t, err)
		assert.NotEmpty(t, session.Token)
		assert.Equal(t, expiresAt, session.ExpiresAt)
		assert.False(t, session.Local)
		assert.True(t, session.IsBotUser())

		stored, appErr := th.App.GetSession(session.Token)
		require.Nil(t, appErr)
		got, scoped := stored.Scope()
		require.True(t, scoped)
		assert.Equal(t, scopeTestPluginID, got.CreatedByPluginID, "server sets the plugin ID")
		assert.Equal(t, scope.Resources, got.Resources)
		assert.Equal(t, scope.OnBehalfOfUserID, got.OnBehalfOfUserID)
		assert.Equal(t, "forged", scope.CreatedByPluginID, "caller's scope is not mutated")
	})

	for name, tc := range map[string]struct {
		pluginID  string
		userID    string
		scope     func() *model.SessionScope
		expiresAt int64
	}{
		"no plugin": {"", f.bot.Id, f.scope, expiresAt},
		"nil scope": {scopeTestPluginID, f.bot.Id, func() *model.SessionScope { return nil }, expiresAt},
		"write permission": {scopeTestPluginID, f.bot.Id, func() *model.SessionScope {
			s := f.scope()
			s.Permissions = append(s.Permissions, model.PermissionCreatePost.Id)
			return s
		}, expiresAt},
		"no permissions": {scopeTestPluginID, f.bot.Id, func() *model.SessionScope { s := f.scope(); s.Permissions = nil; return s }, expiresAt},
		"DM channel":     {scopeTestPluginID, f.bot.Id, func() *model.SessionScope { s := f.scope(); s.Resources.ChannelIDs = []string{f.botDM.Id}; return s }, expiresAt},
		"GM channel": {scopeTestPluginID, f.bot.Id, func() *model.SessionScope {
			s := f.scope()
			s.Resources.ChannelIDs = []string{th.CreateGroupChannel(t, th.BasicUser2, f.bot).Id}
			return s
		}, expiresAt},
		"missing channel": {scopeTestPluginID, f.bot.Id, func() *model.SessionScope { s := f.scope(); s.Resources.ChannelIDs = []string{model.NewId()}; return s }, expiresAt},
		"expired":         {scopeTestPluginID, f.bot.Id, f.scope, model.GetMillis() - 1},
		"beyond 24h":      {scopeTestPluginID, f.bot.Id, f.scope, model.GetMillis() + model.SessionScopeMaxLifetimeMillis + 60*1000},
		"missing user":    {scopeTestPluginID, model.NewId(), f.scope, expiresAt},
		"missing team": {scopeTestPluginID, f.bot.Id, func() *model.SessionScope {
			s := f.scope()
			s.Resources.PublicChannelTeamIDs = []string{f.closedTeam.Id, model.NewId()}
			return s
		}, expiresAt},
		"invalid team ID": {scopeTestPluginID, f.bot.Id, func() *model.SessionScope {
			s := f.scope()
			s.Resources.PublicChannelTeamIDs = []string{"x"}
			return s
		}, expiresAt},
		"invalid behalf of": {scopeTestPluginID, f.bot.Id, func() *model.SessionScope { s := f.scope(); s.OnBehalfOfUserID = "x"; return s }, expiresAt},
	} {
		t.Run(name, func(t *testing.T) {
			session, err := th.App.CreateScopedSession(th.Context, tc.pluginID, &model.CreateScopedSessionRequest{
				UserID:    tc.userID,
				Scope:     tc.scope(),
				ExpiresAt: tc.expiresAt,
			})
			require.Error(t, err)
			assert.Nil(t, session)
		})
	}

	t.Run("nil request fails closed without creating a session", func(t *testing.T) {
		session, err := th.App.CreateScopedSession(th.Context, scopeTestPluginID, nil)
		require.Error(t, err)
		assert.Nil(t, session)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("deactivated user", func(t *testing.T) {
		user := th.CreateUser(t)
		_, appErr := th.App.UpdateActive(th.Context, user, false)
		require.Nil(t, appErr)
		_, err := th.App.CreateScopedSession(th.Context, scopeTestPluginID, &model.CreateScopedSessionRequest{
			UserID:    user.Id,
			Scope:     f.scope(),
			ExpiresAt: expiresAt,
		})
		require.Error(t, err)
	})

	t.Run("CreateSession rejects a scope prop", func(t *testing.T) {
		session := &model.Session{UserId: f.bot.Id, Props: model.StringMap{model.SessionPropScope: `{"permissions":["read_channel"],"created_by_plugin_id":"x"}`}}
		_, appErr := th.App.CreateSession(th.Context, session)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.session.create.scope_prop.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("activity does not extend a scoped session", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.ExtendSessionLengthWithActivity = true })
		session := mintScoped(t, th, f.bot.Id, f.scope())
		assert.False(t, th.App.ExtendSessionExpiryIfNeeded(th.Context, session))
	})
}

func TestRevokeScopedSessionsForPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	expiresAt := model.GetMillis() + 30*60*1000

	mine, err := th.App.CreateScopedSession(th.Context, scopeTestPluginID, &model.CreateScopedSessionRequest{
		UserID:    f.bot.Id,
		Scope:     f.scope(),
		ExpiresAt: expiresAt,
	})
	require.NoError(t, err)
	theirs, err := th.App.CreateScopedSession(th.Context, "com.example.other", &model.CreateScopedSessionRequest{
		UserID:    f.bot.Id,
		Scope:     f.scope(),
		ExpiresAt: expiresAt,
	})
	require.NoError(t, err)
	unscoped, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: f.bot.Id})
	require.Nil(t, appErr)

	require.NoError(t, th.App.RevokeScopedSessionsForPlugin(th.Context, scopeTestPluginID))

	_, appErr = th.App.GetSession(mine.Token)
	assert.NotNil(t, appErr, "the plugin's scoped session is revoked")
	_, appErr = th.App.GetSession(theirs.Token)
	assert.Nil(t, appErr, "another plugin's scoped session survives")
	_, appErr = th.App.GetSession(unscoped.Token)
	assert.Nil(t, appErr, "unscoped sessions survive")

	t.Run("a failed revocation doesn't stop the rest", func(t *testing.T) {
		// An OAuth session without access data fails to revoke. It sorts first.
		broken := &model.Session{UserId: f.bot.Id, IsOAuth: true, ExpiresAt: expiresAt}
		broken.AddProp(model.SessionPropScope, mine.Props[model.SessionPropScope])
		_, err := th.App.Srv().Store().Session().Save(th.Context, broken)
		require.NoError(t, err)
		time.Sleep(2 * time.Millisecond)
		next := mintScoped(t, th, f.bot.Id, f.scope())

		revokeErr := th.App.RevokeScopedSessionsForPlugin(th.Context, scopeTestPluginID)
		var appErr *model.AppError
		require.ErrorAs(t, revokeErr, &appErr)
		assert.Equal(t, "app.session.revoke_scoped.app_error", appErr.Id)
		_, appErr = th.App.GetSession(next.Token)
		assert.NotNil(t, appErr, "the session after the failure is revoked")
	})

	t.Run("all scoped sessions", func(t *testing.T) {
		require.NoError(t, th.App.RevokeAllScopedSessions(th.Context))
		_, appErr := th.App.GetSession(theirs.Token)
		assert.NotNil(t, appErr)
		_, appErr = th.App.GetSession(unscoped.Token)
		assert.Nil(t, appErr, "unscoped sessions survive")
	})
}

func TestScopedSessionsRevokedWhenPluginsAreTurnedOff(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	session := mintScoped(t, th, f.bot.Id, f.scope())

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.Enable = false })

	require.Eventually(t, func() bool {
		_, appErr := th.App.GetSession(session.Token)
		return appErr != nil
	}, 10*time.Second, 100*time.Millisecond)

	t.Run("plugins disabled on startup with nil pluginsEnvironment still revokes persisted scoped sessions", func(t *testing.T) {
		persisted := mintScoped(t, th, f.bot.Id, f.scope())
		th.App.ch.SetPluginsEnvironment(nil)
		th.App.ch.syncPluginsActiveState()
		_, appErr := th.App.GetSession(persisted.Token)
		require.NotNil(t, appErr, "persisted scoped session must be revoked when plugins start disabled")
	})
}

func TestScopedSessionIsUnauthenticatedOnPluginRoutes(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	f := newScopeFixture(t, th)
	session := mintScoped(t, th, f.bot.Id, f.scope())

	for name, setAuth := range map[string]func(r *http.Request){
		"bearer header": func(r *http.Request) { r.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token) },
		"cookie":        func(r *http.Request) { r.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: session.Token}) },
		"query":         func(r *http.Request) { r.URL.RawQuery = "access_token=" + session.Token },
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
			req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
			setAuth(req)

			handlerCalled := false
			th.App.ch.servePluginRequest(httptest.NewRecorder(), req, func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
				handlerCalled = true
				assert.Empty(t, r.Header.Get("Mattermost-User-Id"))
				assert.Empty(t, ctx.SessionId)
				assert.Empty(t, r.Header.Get(model.HeaderAuth), "the token is not forwarded to the plugin")
				assert.Empty(t, r.URL.Query().Get("access_token"))
			})
			require.True(t, handlerCalled)
		})
	}
}

func TestSearchTeamsInSessionScopeListedChannelFailure(t *testing.T) {
	th := SetupWithStoreMock(t)

	mockStore := th.App.Srv().Store().(*storemocks.Store)
	channelStore := &storemocks.ChannelStore{}
	mockStore.On("Channel").Return(channelStore)
	teamStore := &storemocks.TeamStore{}
	mockStore.On("Team").Return(teamStore)
	teamStore.On("SearchAll", mock.Anything).Return([]*model.Team{{Id: model.NewId(), Name: "team"}}, nil)
	roleStore := &storemocks.RoleStore{}
	mockStore.On("Role").Return(roleStore)
	roleStore.On("GetByName", mock.Anything, model.SystemUserRoleId).Return(&model.Role{Permissions: []string{model.PermissionJoinPublicTeams.Id}}, nil)

	scope := &model.SessionScope{
		Permissions: model.ScopeReadPermissions,
		Resources:   model.SessionScopeResources{ChannelIDs: []string{model.NewId()}},
	}

	t.Run("a failed lookup of the listed channels is an error, not an empty result", func(t *testing.T) {
		channelStore.On("GetMany", mock.Anything, true).Return(nil, errors.New("db down")).Once()

		teams, err := th.App.SearchTeamsInSessionScope(th.Context, scope, &model.TeamSearch{Term: "team"})
		require.Error(t, err)
		assert.Nil(t, teams)
	})

	t.Run("a listed channel doesn't make a policy-enforced team found", func(t *testing.T) {
		policyTeam := &model.Team{Id: model.NewId(), Name: "policy", PolicyEnforced: true}
		openTeam := &model.Team{Id: model.NewId(), Name: "listed"}
		teamStore.ExpectedCalls = nil
		teamStore.On("SearchAll", mock.Anything).Return([]*model.Team{policyTeam, openTeam}, nil)
		teamStore.On("GetMany", []string{policyTeam.Id}).Return([]*model.Team{policyTeam}, nil).Once()
		channelStore.On("GetMany", mock.Anything, true).Return(model.ChannelList{
			{Id: scope.Resources.ChannelIDs[0], TeamId: policyTeam.Id, Type: model.ChannelTypePrivate},
		}, nil).Once()

		teams, err := th.App.SearchTeamsInSessionScope(th.Context, scope, &model.TeamSearch{})
		require.NoError(t, err)
		assert.Empty(t, teams)
	})

	t.Run("listed channels that no longer exist are not an error", func(t *testing.T) {
		teamStore.ExpectedCalls = nil
		teamStore.On("SearchAll", mock.Anything).Return([]*model.Team{{Id: model.NewId(), Name: "team"}}, nil)
		channelStore.On("GetMany", mock.Anything, true).Return(nil, store.NewErrNotFound("Channel", "x")).Once()

		teams, err := th.App.SearchTeamsInSessionScope(th.Context, scope, &model.TeamSearch{Term: "team"})
		require.NoError(t, err)
		assert.Empty(t, teams)
	})
}
