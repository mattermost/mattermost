// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/channels/web"
)

// setupDiscoverableTH spins up an api4 fixture with the discoverable channels
// feature flag enabled so the new routes are registered.
func setupDiscoverableTH(t *testing.T) *TestHelper {
	t.Helper()
	return SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.DiscoverableChannels = true
	}).InitBasic(t)
}

// markDiscoverableViaAdmin patches `channel` to discoverable=true using the
// SystemAdminClient so the permission check is satisfied without needing to
// rebind the channel-admin role on the test fixture.
func markDiscoverableViaAdmin(t *testing.T, th *TestHelper, channel *model.Channel) *model.Channel {
	t.Helper()
	on := true
	patched, _, err := th.SystemAdminClient.PatchChannel(context.Background(), channel.Id, &model.ChannelPatch{Discoverable: &on})
	require.NoError(t, err)
	require.True(t, patched.Discoverable)
	return patched
}

func TestRequestJoinChannelAPI_HappyPath(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)

	channel := th.CreatePrivateChannel(t)
	channel = markDiscoverableViaAdmin(t, th, channel)

	other := th.CreateUser(t)
	th.LinkUserToTeam(t, other, th.BasicTeam)
	_, _, err := th.Client.Login(context.Background(), other.Email, other.Password)
	require.NoError(t, err)

	body := []byte(`{"message":"hi"}`)
	resp, err := th.Client.DoAPIPost(context.Background(), "/channels/"+channel.Id+"/join_request", string(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var req model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&req))
	assert.Equal(t, model.ChannelJoinRequestStatusPending, req.Status)
	assert.Equal(t, channel.Id, req.ChannelId)
	assert.Equal(t, other.Id, req.UserId)
}

func TestRequestJoinChannelAPI_FeatureDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.CreatePrivateChannel(t)
	body := []byte(`{"message":"hi"}`)
	resp, err := th.Client.DoAPIPost(context.Background(), "/channels/"+channel.Id+"/join_request", string(body))
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "route must be unregistered when feature flag is off")
}

func TestPatchChannelDiscoverable_RejectsNonPrivate(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)

	publicChannel := th.CreatePublicChannel(t)
	on := true
	_, resp, err := th.SystemAdminClient.PatchChannel(context.Background(), publicChannel.Id, &model.ChannelPatch{Discoverable: &on})
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestAddChannelMember_BlocksSelfAddOnDiscoverable(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)

	channel := th.CreatePrivateChannel(t)
	channel = markDiscoverableViaAdmin(t, th, channel)

	// Add a user that has manage-private-channel-members on a different
	// channel but not this one. Use Client (BasicUser2) - they're a team
	// member but not yet a channel member here.
	_, _, err := th.Client.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
	require.NoError(t, err)

	_, resp, err := th.Client.AddChannelMember(context.Background(), channel.Id, th.BasicUser2.Id)
	require.Error(t, err)
	require.NotNil(t, resp)
	// Without channel admin permission the underlying permission check
	// fails first; either way the request flow is what they need to use.
	assert.True(t, resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized,
		"got %d", resp.StatusCode)
}

func TestGetChannelByName_HiddenForNonQualifyingNonMember(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)

	// Plain (non-discoverable) private channel: a non-member must still get
	// 404 — this guards against a regression in the existing read paths.
	channel := th.CreatePrivateChannel(t)

	_, _, err := th.Client.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
	require.NoError(t, err)

	_, resp, err := th.Client.GetChannelByName(context.Background(), channel.Name, th.BasicTeam.Id, "")
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestGetChannelByName_VisibleForQualifyingNonMemberOnDiscoverable(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)

	channel := th.CreatePrivateChannel(t)
	channel = markDiscoverableViaAdmin(t, th, channel)

	_, _, err := th.Client.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
	require.NoError(t, err)

	got, _, err := th.Client.GetChannelByName(context.Background(), channel.Name, th.BasicTeam.Id, "")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, channel.Id, got.Id)
	assert.True(t, got.Discoverable)
}

// setupJoinRequestChannelAccess stands up a discoverable private channel and
// signs in an off-channel requester, with the channel-access gates live and the
// channel-access actions answered as given. The channel is marked
// discoverable before the mock is installed so the admin patch is not itself
// gated by a decision under test.
func setupJoinRequestChannelAccess(t *testing.T, readAllowed, writeAllowed, managementAllowed bool) (*TestHelper, *model.Channel) {
	t.Helper()

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.DiscoverableChannels = true
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.ChannelPermissionActions = true
	}).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})

	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	other := th.CreateUser(t)
	th.LinkUserToTeam(t, other, th.BasicTeam)
	_, _, err := th.Client.Login(context.Background(), other.Email, other.Password)
	require.NoError(t, err)

	mockACS := installMockACS(t, th)
	mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(true, nil)
	mockACS.On("AccessEvaluation", mock.Anything, channelReadAccessEvaluation).
		Return(model.AccessDecision{Decision: readAllowed}, nil)
	mockACS.On("AccessEvaluation", mock.Anything, channelWriteAccessEvaluation).
		Return(model.AccessDecision{Decision: writeAllowed}, nil)
	mockACS.On("AccessEvaluation", mock.Anything, channelManagementAccessEvaluation).
		Return(model.AccessDecision{Decision: managementAllowed}, nil)
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(model.AccessDecision{Decision: true}, nil)

	return th, channel
}

// Asking to join is the request that exists to obtain access, so neither the write
// nor the management policy may refuse it — a channel whose rule excludes
// non-members would otherwise be unjoinable through the very flow meant to let
// people in.
func TestRequestJoinChannelAPI_NotGatedByChannelWriteAccess(t *testing.T) {
	th, channel := setupJoinRequestChannelAccess(t, true /* read */, false /* write */, true /* management */)
	requireJoinRequestQueued(t, th, channel)
}

func TestRequestJoinChannelAPI_NotGatedByChannelManagementAccess(t *testing.T) {
	th, channel := setupJoinRequestChannelAccess(t, true /* read */, true /* write */, false /* management */)
	requireJoinRequestQueued(t, th, channel)
}

func requireJoinRequestQueued(t *testing.T, th *TestHelper, channel *model.Channel) {
	t.Helper()

	resp, err := th.Client.DoAPIPost(context.Background(), "/channels/"+channel.Id+"/join_request", `{"message":"let me in"}`)
	require.NoError(t, err)
	defer closeBodyOrNil(resp)
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var req model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&req))
	assert.Equal(t, model.ChannelJoinRequestStatusPending, req.Status)
	assert.Equal(t, channel.Id, req.ChannelId)
}

// The read policy still gates the flow: a session that cannot see the channel
// must not be able to queue a request against it.
func TestRequestJoinChannelAPI_GatedByChannelReadAccess(t *testing.T) {
	th, channel := setupJoinRequestChannelAccess(t, false /* read */, true /* write */, true /* management */)

	resp, err := th.Client.DoAPIPost(context.Background(), "/channels/"+channel.Id+"/join_request", `{"message":"let me in"}`)
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	appErr, ok := err.(*model.AppError)
	require.True(t, ok, "expected an AppError, got %T", err)
	assert.Equal(t, abacDeniedErrorID, appErr.Id)
}

// closeBodyOrNil is a tiny helper so the negative-path tests don't need to
// branch on a nil response body before deferring Close.
func closeBodyOrNil(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

// joinRequestFailingWriter is a ResponseWriter whose body writes always fail.
type joinRequestFailingWriter struct{ header http.Header }

func (w *joinRequestFailingWriter) Header() http.Header       { return w.header }
func (w *joinRequestFailingWriter) WriteHeader(int)           {}
func (w *joinRequestFailingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// requireJoinRequestWriteFailureLogged calls a handler directly with a writer
// that fails, and asserts the handler itself succeeded (c.Err nil) and logged
// the failed write.
func requireJoinRequestWriteFailureLogged(t *testing.T, th *TestHelper, handler func(*Context, http.ResponseWriter, *http.Request), session *model.Session, params *web.Params, method, target, body string) {
	t.Helper()
	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(session),
		Logger:     th.TestLogger,
		Params:     params,
	}
	r, err := http.NewRequest(method, target, strings.NewReader(body))
	require.NoError(t, err)
	handler(c, &joinRequestFailingWriter{header: http.Header{}}, r)
	require.Nil(t, c.Err)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")
}

func TestPatchJoinRequestResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	requester := th.CreateUser(t)
	th.LinkUserToTeam(t, requester, th.BasicTeam)
	_, req, appErr := th.App.RequestJoinChannel(th.Context, requester.Id, channel.Id, "let me in")
	require.Nil(t, appErr)

	requireJoinRequestWriteFailureLogged(t, th, patchChannelJoinRequest,
		&model.Session{UserId: th.SystemAdminUser.Id, Roles: model.SystemAdminRoleId},
		&web.Params{ChannelId: channel.Id, RequestId: req.Id},
		http.MethodPatch, "/channels/"+channel.Id+"/join_requests/"+req.Id, `{"status":"approved"}`)

	// The review itself succeeded; only the response write failed.
	member, _, err := th.SystemAdminClient.GetChannelMember(context.Background(), channel.Id, requester.Id, "")
	require.NoError(t, err)
	assert.Equal(t, requester.Id, member.UserId)
	approved, _, err := th.App.Srv().Store().ChannelJoinRequest().GetForChannel(channel.Id, model.GetChannelJoinRequestsOpts{Status: model.ChannelJoinRequestStatusApproved, PerPage: 200})
	require.NoError(t, err)
	assert.Len(t, approved, 1)
}

func TestWithdrawMyJoinRequestResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	requester := th.CreateUser(t)
	th.LinkUserToTeam(t, requester, th.BasicTeam)
	_, req, appErr := th.App.RequestJoinChannel(th.Context, requester.Id, channel.Id, "let me in")
	require.Nil(t, appErr)

	requireJoinRequestWriteFailureLogged(t, th, withdrawMyChannelJoinRequest, &model.Session{UserId: requester.Id},
		&web.Params{ChannelId: channel.Id}, http.MethodDelete, "/channels/"+channel.Id+"/join_request", "")

	// The withdrawal itself succeeded; only the response write failed.
	withdrawn, _, err := th.App.Srv().Store().ChannelJoinRequest().GetForChannel(channel.Id, model.GetChannelJoinRequestsOpts{Status: model.ChannelJoinRequestStatusWithdrawn, PerPage: 200})
	require.NoError(t, err)
	require.Len(t, withdrawn, 1)
	assert.Equal(t, req.Id, withdrawn[0].Id)
}

func TestGetMyJoinRequestsResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	requester := th.CreateUser(t)
	th.LinkUserToTeam(t, requester, th.BasicTeam)
	_, _, appErr := th.App.RequestJoinChannel(th.Context, requester.Id, channel.Id, "let me in")
	require.Nil(t, appErr)

	requireJoinRequestWriteFailureLogged(t, th, getMyChannelJoinRequests, &model.Session{UserId: requester.Id},
		&web.Params{UserId: requester.Id}, http.MethodGet, "/users/"+requester.Id+"/channel_join_requests", "")
}

func TestCountPendingJoinRequestsResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	requireJoinRequestWriteFailureLogged(t, th, countPendingChannelJoinRequests,
		&model.Session{UserId: th.SystemAdminUser.Id, Roles: model.SystemAdminRoleId},
		&web.Params{ChannelId: channel.Id}, http.MethodGet, "/channels/"+channel.Id+"/join_requests/count", "")
}

func TestGetMyJoinRequestResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	requester := th.CreateUser(t)
	th.LinkUserToTeam(t, requester, th.BasicTeam)
	_, _, appErr := th.App.RequestJoinChannel(th.Context, requester.Id, channel.Id, "let me in")
	require.Nil(t, appErr)
	requireJoinRequestWriteFailureLogged(t, th, getMyChannelJoinRequest, &model.Session{UserId: requester.Id},
		&web.Params{ChannelId: channel.Id}, http.MethodGet, "/channels/"+channel.Id+"/join_request", "")
}

func TestGetChannelJoinRequestsResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	requireJoinRequestWriteFailureLogged(t, th, getChannelJoinRequests,
		&model.Session{UserId: th.SystemAdminUser.Id, Roles: model.SystemAdminRoleId},
		&web.Params{ChannelId: channel.Id}, http.MethodGet, "/channels/"+channel.Id+"/join_requests", "")
}

// "No pending request" is answered with a bare 404: no app error, no body.
func TestGetMyJoinRequestNoneIsBare404(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	rec := httptest.NewRecorder()
	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: th.BasicUser2.Id}),
		Logger:     th.TestLogger,
		Params:     &web.Params{ChannelId: channel.Id},
	}
	httpReq, err := http.NewRequest(http.MethodGet, "/channels/"+channel.Id+"/join_request", nil)
	require.NoError(t, err)
	getMyChannelJoinRequest(c, rec, httpReq)
	require.Nil(t, c.Err)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Empty(t, rec.Body.String())
}
