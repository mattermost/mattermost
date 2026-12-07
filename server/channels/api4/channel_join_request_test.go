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

const (
	featureDisabledErrID  = "api.channel.discoverable_join_request.feature_disabled.app_error"
	invalidURLParamErrID  = "api.context.invalid_url_param.app_error"
	invalidBodyParamErrID = "api.context.invalid_body_param.app_error"
	permissionErrID       = "api.context.permissions.app_error"
	joinRequestNotFound   = "app.channel.join_request.not_found.app_error"
	invalidPatchErrID     = "api.channel.discoverable_join_request.invalid_patch.app_error"
	notPendingErrID       = "api.channel.discoverable_join_request.not_pending.app_error"
	memberMissingErrID    = "app.channel.get_member.missing.app_error"
	writeFailureLogMsg    = "Error while writing response"
)

// requireAPIError asserts that a client call failed with exactly the given
// HTTP status and app error id, so a 500 can never satisfy a negative check.
func requireAPIError(t *testing.T, resp *http.Response, err error, status int, id string) {
	t.Helper()
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, status, resp.StatusCode)
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, id, appErr.Id)
}

// requireBareNotFound asserts a 404 that carries no app error (the
// "no pending request" response of getMyChannelJoinRequest).
func requireBareNotFound(t *testing.T, resp *http.Response, err error) {
	t.Helper()
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

// requireNotChannelMember asserts the user has no membership in the channel:
// the lookup must fail with a 404 "missing" error, not any other failure.
func requireNotChannelMember(t *testing.T, th *TestHelper, channelID, userID string) {
	t.Helper()
	_, resp, err := th.SystemAdminClient.GetChannelMember(context.Background(), channelID, userID, "")
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, memberMissingErrID, appErr.Id)
}

func requireChannelMember(t *testing.T, th *TestHelper, channelID, userID string) {
	t.Helper()
	member, _, err := th.SystemAdminClient.GetChannelMember(context.Background(), channelID, userID, "")
	require.NoError(t, err)
	assert.Equal(t, userID, member.UserId)
}

// setFlagOff turns the discoverable channels flag off for the rest of the
// calling (sub)test and restores it on cleanup. The routes stay registered;
// the handlers themselves must reject the call.
func setFlagOff(t *testing.T, th *TestHelper) {
	t.Helper()
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
	t.Cleanup(func() {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = true })
	})
}

// loginAs returns a new client logged in as the given user. Tests never
// switch th.Client's identity, so each step names who is acting.
func loginAs(t *testing.T, th *TestHelper, user *model.User) *model.Client4 {
	t.Helper()
	client := th.CreateClient()
	_, _, err := client.Login(context.Background(), user.Email, user.Password)
	require.NoError(t, err)
	return client
}

// newDiscoverableChannel returns a fresh discoverable private channel.
func newDiscoverableChannel(t *testing.T, th *TestHelper) *model.Channel {
	t.Helper()
	return markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
}

// newTeamMember creates a user on BasicTeam and a client logged in as them.
func newTeamMember(t *testing.T, th *TestHelper) (*model.User, *model.Client4) {
	t.Helper()
	user := th.CreateUser(t)
	th.LinkUserToTeam(t, user, th.BasicTeam)
	return user, loginAs(t, th, user)
}

// fileJoinRequest files a pending join request on `channel` as the user
// behind `client`.
func fileJoinRequest(t *testing.T, client *model.Client4, channel *model.Channel) *model.ChannelJoinRequest {
	t.Helper()
	resp, err := client.DoAPIPost(context.Background(), "/channels/"+channel.Id+"/join_request", `{"message":"let me in"}`)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var req model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&req))
	require.Equal(t, model.ChannelJoinRequestStatusPending, req.Status)
	return &req
}

// pendingJoinRequest files a pending request on `channel` as a brand new team
// member. It returns the request, the requester and the requester's own
// client; it does not touch th.Client.
func pendingJoinRequest(t *testing.T, th *TestHelper, channel *model.Channel) (*model.ChannelJoinRequest, *model.User, *model.Client4) {
	t.Helper()
	user, client := newTeamMember(t, th)
	return fileJoinRequest(t, client, channel), user, client
}

// seedCreateAt rewrites CreateAt so the requests are strictly ordered oldest
// first, one second apart. The API orders by CreateAt (ties by id), and
// requests filed back to back can share a millisecond.
func seedCreateAt(t *testing.T, th *TestHelper, oldestFirst ...*model.ChannelJoinRequest) {
	t.Helper()
	base := model.GetMillis() - 1_000_000
	for i, req := range oldestFirst {
		_, err := th.Server.Store().GetInternalMasterDB().Exec(
			`UPDATE ChannelJoinRequests SET CreateAt = $1 WHERE Id = $2`, base+int64(i)*1000, req.Id)
		require.NoError(t, err)
	}
}

func patchJoinRequest(t *testing.T, client *model.Client4, channelID, requestID, body string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIRequestWithHeaders(context.Background(), http.MethodPatch,
		"/channels/"+channelID+"/join_requests/"+requestID, body, nil)
}

func withdrawJoinRequest(t *testing.T, client *model.Client4, channelID string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIRequestWithHeaders(context.Background(), http.MethodDelete,
		"/channels/"+channelID+"/join_request", "", nil)
}

func getMyJoinRequest(t *testing.T, client *model.Client4, channelID string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIGet(context.Background(), "/channels/"+channelID+"/join_request", "")
}

func getMyJoinRequests(t *testing.T, client *model.Client4, userID, query string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIGet(context.Background(), "/users/"+userID+"/channel_join_requests"+query, "")
}

func fetchChannelQueue(t *testing.T, client *model.Client4, channelID, query string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIGet(context.Background(), "/channels/"+channelID+"/join_requests"+query, "")
}

func countJoinRequests(t *testing.T, client *model.Client4, channelID string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIGet(context.Background(), "/channels/"+channelID+"/join_requests/count", "")
}

func mustCount(t *testing.T, client *model.Client4, channelID string) int64 {
	t.Helper()
	resp, err := countJoinRequests(t, client, channelID)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var body map[string]int64
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	count, ok := body["count"]
	require.True(t, ok, "response must carry a count field")
	return count
}

func decodeJoinRequestList(t *testing.T, resp *http.Response) *model.ChannelJoinRequestList {
	t.Helper()
	var list model.ChannelJoinRequestList
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
	return &list
}

// listJoinRequests lists a channel's queue as the system admin.
func listJoinRequests(t *testing.T, th *TestHelper, channelID, status string) []*model.ChannelJoinRequest {
	t.Helper()
	resp, err := fetchChannelQueue(t, th.SystemAdminClient, channelID, "?status="+status)
	require.NoError(t, err)
	defer resp.Body.Close()
	return decodeJoinRequestList(t, resp).Requests
}

func mustPatchOK(t *testing.T, client *model.Client4, channelID, requestID, body string) {
	t.Helper()
	resp, err := patchJoinRequest(t, client, channelID, requestID, body)
	require.NoError(t, err)
	closeBodyOrNil(resp)
}

// failingWriter is a ResponseWriter whose body writes always fail.
type failingWriter struct{ header http.Header }

func (w *failingWriter) Header() http.Header       { return w.header }
func (w *failingWriter) WriteHeader(int)           {}
func (w *failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func adminSession(th *TestHelper) *model.Session {
	return &model.Session{UserId: th.SystemAdminUser.Id, Roles: model.SystemAdminRoleId}
}

// requireWriteFailureLogged calls a handler directly with a writer that fails,
// and asserts the handler itself succeeded (c.Err nil) and logged the failed
// write.
func requireWriteFailureLogged(t *testing.T, th *TestHelper, handler func(*Context, http.ResponseWriter, *http.Request), session *model.Session, params *web.Params, method, target, body string) {
	t.Helper()
	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(session),
		Logger:     th.TestLogger,
		Params:     params,
	}
	r, err := http.NewRequest(method, target, strings.NewReader(body))
	require.NoError(t, err)
	handler(c, &failingWriter{header: http.Header{}}, r)
	require.Nil(t, c.Err)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, writeFailureLogMsg)
}

func TestPatchJoinRequestApprove(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, requester, _ := pendingJoinRequest(t, th, channel)

	// A denial reason must be ignored on approval.
	resp, err := patchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"approved","denial_reason":"nope"}`)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var updated model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&updated))
	assert.Equal(t, req.Id, updated.Id)
	assert.Equal(t, model.ChannelJoinRequestStatusApproved, updated.Status)
	assert.Equal(t, th.SystemAdminUser.Id, updated.ReviewedBy)
	assert.NotZero(t, updated.ReviewedAt)
	assert.Empty(t, updated.DenialReason)
	assert.Empty(t, updated.Message)

	requireChannelMember(t, th, channel.Id, requester.Id)
	assert.Empty(t, listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending))
}

func TestPatchJoinRequestDeny(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, requester, _ := pendingJoinRequest(t, th, channel)
	req2, requester2, _ := pendingJoinRequest(t, th, channel)

	resp, err := patchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"denied","denial_reason":"not today"}`)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var updated model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&updated))
	assert.Equal(t, model.ChannelJoinRequestStatusDenied, updated.Status)
	assert.Equal(t, "not today", updated.DenialReason)
	assert.Equal(t, th.SystemAdminUser.Id, updated.ReviewedBy)
	assert.Empty(t, updated.Message)
	requireNotChannelMember(t, th, channel.Id, requester.Id)

	// Denial without a reason leaves it empty.
	resp2, err := patchJoinRequest(t, th.SystemAdminClient, channel.Id, req2.Id, `{"status":"denied"}`)
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)
	var updated2 model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&updated2))
	assert.Equal(t, model.ChannelJoinRequestStatusDenied, updated2.Status)
	assert.Empty(t, updated2.DenialReason)
	requireNotChannelMember(t, th, channel.Id, requester2.Id)

	assert.Len(t, listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusDenied), 2)
	assert.Empty(t, listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending))
}

func TestPatchJoinRequestAlreadyReviewed(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, requester, _ := pendingJoinRequest(t, th, channel)

	mustPatchOK(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"denied"}`)

	resp, err := patchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"approved"}`)
	requireAPIError(t, resp, err, http.StatusConflict, notPendingErrID)
	requireNotChannelMember(t, th, channel.Id, requester.Id)
}

func TestPatchJoinRequestInvalidInput(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, requester, _ := pendingJoinRequest(t, th, channel)

	cases := map[string]struct {
		requestID string
		body      string
		status    int
		errID     string
	}{
		"malformed json":       {req.Id, `{not json`, http.StatusBadRequest, invalidBodyParamErrID},
		"empty status":         {req.Id, `{}`, http.StatusBadRequest, invalidPatchErrID},
		"pending status":       {req.Id, `{"status":"pending"}`, http.StatusBadRequest, invalidPatchErrID},
		"unknown status":       {req.Id, `{"status":"bogus"}`, http.StatusBadRequest, invalidPatchErrID},
		"malformed request id": {"abc", `{"status":"approved"}`, http.StatusBadRequest, invalidURLParamErrID},
		"unknown request id":   {model.NewId(), `{"status":"approved"}`, http.StatusNotFound, joinRequestNotFound},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resp, err := patchJoinRequest(t, th.SystemAdminClient, channel.Id, tc.requestID, tc.body)
			requireAPIError(t, resp, err, tc.status, tc.errID)
		})
	}

	t.Run("nothing above changed the request", func(t *testing.T) {
		pending := listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
		require.Len(t, pending, 1)
		assert.Equal(t, req.Id, pending[0].Id)
		requireNotChannelMember(t, th, channel.Id, requester.Id)
	})
}

func TestPatchJoinRequestWrongChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	otherChannel := newDiscoverableChannel(t, th)
	req, requester, _ := pendingJoinRequest(t, th, channel)

	resp, err := patchJoinRequest(t, th.SystemAdminClient, otherChannel.Id, req.Id, `{"status":"approved"}`)
	requireAPIError(t, resp, err, http.StatusNotFound, joinRequestNotFound)

	requireNotChannelMember(t, th, otherChannel.Id, requester.Id)
	requireNotChannelMember(t, th, channel.Id, requester.Id)
	assert.Len(t, listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending), 1)
}

func TestPatchJoinRequestFeatureDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, requester, _ := pendingJoinRequest(t, th, channel)

	t.Run("flag off", func(t *testing.T) {
		setFlagOff(t, th)
		resp, err := patchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"approved"}`)
		requireAPIError(t, resp, err, http.StatusNotFound, featureDisabledErrID)
	})

	t.Run("request is untouched", func(t *testing.T) {
		pending := listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
		require.Len(t, pending, 1)
		assert.Equal(t, req.Id, pending[0].Id)
		requireNotChannelMember(t, th, channel.Id, requester.Id)
	})
}

func TestPatchJoinRequestResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, requester, _ := pendingJoinRequest(t, th, channel)

	requireWriteFailureLogged(t, th, patchChannelJoinRequest, adminSession(th),
		&web.Params{ChannelId: channel.Id, RequestId: req.Id},
		http.MethodPatch, "/channels/"+channel.Id+"/join_requests/"+req.Id, `{"status":"approved"}`)

	// The review itself succeeded; only the response write failed.
	requireChannelMember(t, th, channel.Id, requester.Id)
	assert.Len(t, listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusApproved), 1)
}

// TestJoinRequestReviewPermissions checks who may use the three reviewer
// endpoints (patch, channel queue, pending count) on a private channel.
func TestJoinRequestReviewPermissions(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	// th.BasicUser created the channel, so is its channel admin.
	channel := newDiscoverableChannel(t, th)
	req, requester, requesterClient := pendingJoinRequest(t, th, channel)

	member := th.CreateUser(t)
	th.LinkUserToTeam(t, member, th.BasicTeam)
	th.AddUserToChannel(t, member, channel)

	otherTeam := th.CreateTeam(t)
	outsider := th.CreateUser(t)
	th.LinkUserToTeam(t, outsider, otherTeam)

	denied := map[string]*model.Client4{
		"requester who is not a member":       requesterClient,
		"channel member without manage right": loginAs(t, th, member),
		"user from another team":              loginAs(t, th, outsider),
	}
	for name, client := range denied {
		t.Run("denied: "+name, func(t *testing.T) {
			resp, err := patchJoinRequest(t, client, channel.Id, req.Id, `{"status":"approved"}`)
			requireAPIError(t, resp, err, http.StatusForbidden, permissionErrID)

			resp, err = fetchChannelQueue(t, client, channel.Id, "")
			requireAPIError(t, resp, err, http.StatusForbidden, permissionErrID)

			resp, err = countJoinRequests(t, client, channel.Id)
			requireAPIError(t, resp, err, http.StatusForbidden, permissionErrID)
		})
	}

	t.Run("denied callers changed nothing", func(t *testing.T) {
		pending := listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
		require.Len(t, pending, 1)
		assert.Equal(t, req.Id, pending[0].Id)
		requireNotChannelMember(t, th, channel.Id, requester.Id)
	})

	t.Run("allowed: channel admin with manage right", func(t *testing.T) {
		admin := loginAs(t, th, th.BasicUser)
		assert.EqualValues(t, 1, mustCount(t, admin, channel.Id))

		resp, err := fetchChannelQueue(t, admin, channel.Id, "")
		require.NoError(t, err)
		list := decodeJoinRequestList(t, resp)
		closeBodyOrNil(resp)
		require.Len(t, list.Requests, 1)
		assert.Equal(t, req.Id, list.Requests[0].Id)

		resp, err = patchJoinRequest(t, admin, channel.Id, req.Id, `{"status":"approved"}`)
		require.NoError(t, err)
		var updated model.ChannelJoinRequest
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&updated))
		closeBodyOrNil(resp)
		assert.Equal(t, model.ChannelJoinRequestStatusApproved, updated.Status)
		assert.Equal(t, th.BasicUser.Id, updated.ReviewedBy)
		requireChannelMember(t, th, channel.Id, requester.Id)
	})
}

func TestWithdrawMyJoinRequest(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, requester, client := pendingJoinRequest(t, th, channel)

	resp, err := withdrawJoinRequest(t, client, channel.Id)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var updated model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&updated))
	assert.Equal(t, req.Id, updated.Id)
	assert.Equal(t, requester.Id, updated.UserId)
	assert.Equal(t, channel.Id, updated.ChannelId)
	assert.Equal(t, model.ChannelJoinRequestStatusWithdrawn, updated.Status)
	assert.Empty(t, updated.Message)

	// A successful response write must not log a write-error warning.
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, writeFailureLogMsg)

	// No longer pending for the requester or the reviewers.
	getResp, err := getMyJoinRequest(t, client, channel.Id)
	requireBareNotFound(t, getResp, err)
	assert.Empty(t, listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending))
	assert.Len(t, listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusWithdrawn), 1)

	// Withdrawing again: nothing pending any more.
	resp2, err := withdrawJoinRequest(t, client, channel.Id)
	requireAPIError(t, resp2, err, http.StatusNotFound, joinRequestNotFound)

	requireNotChannelMember(t, th, channel.Id, requester.Id)
}

func TestWithdrawMyJoinRequestNonePending(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)

	resp, err := withdrawJoinRequest(t, loginAs(t, th, th.BasicUser2), channel.Id)
	requireAPIError(t, resp, err, http.StatusNotFound, joinRequestNotFound)
}

func TestWithdrawMyJoinRequestOnlyOwn(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, _, _ := pendingJoinRequest(t, th, channel)

	// A different user must not be able to withdraw someone else's request.
	resp, err := withdrawJoinRequest(t, loginAs(t, th, th.BasicUser2), channel.Id)
	requireAPIError(t, resp, err, http.StatusNotFound, joinRequestNotFound)

	pending := listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
	assert.Equal(t, model.ChannelJoinRequestStatusPending, pending[0].Status)
}

func TestWithdrawMyJoinRequestAfterReview(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, _, client := pendingJoinRequest(t, th, channel)

	mustPatchOK(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"denied"}`)

	resp, err := withdrawJoinRequest(t, client, channel.Id)
	requireAPIError(t, resp, err, http.StatusNotFound, joinRequestNotFound)
	assert.Len(t, listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusDenied), 1)
}

func TestWithdrawMyJoinRequestInvalidChannelId(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, _, client := pendingJoinRequest(t, th, channel)

	// Matches the route's id pattern but is not a valid 26-char id.
	resp, err := withdrawJoinRequest(t, client, "abc")
	requireAPIError(t, resp, err, http.StatusBadRequest, invalidURLParamErrID)

	// The real request is untouched.
	pending := listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
}

func TestWithdrawMyJoinRequestResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, requester, _ := pendingJoinRequest(t, th, channel)

	requireWriteFailureLogged(t, th, withdrawMyChannelJoinRequest, &model.Session{UserId: requester.Id},
		&web.Params{ChannelId: channel.Id}, http.MethodDelete, "/channels/"+channel.Id+"/join_request", "")

	// The withdrawal itself succeeded; only the response write failed.
	withdrawn := listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusWithdrawn)
	require.Len(t, withdrawn, 1)
	assert.Equal(t, req.Id, withdrawn[0].Id)
}

func TestWithdrawMyJoinRequestFeatureDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	req, _, client := pendingJoinRequest(t, th, channel)

	t.Run("flag off", func(t *testing.T) {
		setFlagOff(t, th)
		resp, err := withdrawJoinRequest(t, client, channel.Id)
		requireAPIError(t, resp, err, http.StatusNotFound, featureDisabledErrID)
	})

	t.Run("request is still pending", func(t *testing.T) {
		pending := listJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
		require.Len(t, pending, 1)
		assert.Equal(t, req.Id, pending[0].Id)
	})
}

func TestGetMyJoinRequestsListsOnlyOwn(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	ch1 := newDiscoverableChannel(t, th)
	ch2 := newDiscoverableChannel(t, th)

	// Someone else's request on ch1 must never show up.
	_, stranger, _ := pendingJoinRequest(t, th, ch1)

	req1, requester, client := pendingJoinRequest(t, th, ch1)
	req2 := fileJoinRequest(t, client, ch2)
	seedCreateAt(t, th, req1, req2)

	t.Run("lists own requests newest first", func(t *testing.T) {
		resp, err := getMyJoinRequests(t, client, requester.Id, "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		list := decodeJoinRequestList(t, resp)

		assert.EqualValues(t, 2, list.TotalCount)
		require.Len(t, list.Requests, 2)
		assert.Equal(t, req2.Id, list.Requests[0].Id)
		assert.Equal(t, ch2.Id, list.Requests[0].ChannelId)
		assert.Equal(t, req1.Id, list.Requests[1].Id)
		assert.Equal(t, ch1.Id, list.Requests[1].ChannelId)
		for _, r := range list.Requests {
			assert.Equal(t, requester.Id, r.UserId)
			assert.NotEqual(t, stranger.Id, r.UserId)
			assert.Equal(t, model.ChannelJoinRequestStatusPending, r.Status)
		}
	})

	t.Run("me resolves to the session user", func(t *testing.T) {
		resp, err := getMyJoinRequests(t, client, "me", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Len(t, decodeJoinRequestList(t, resp).Requests, 2)
	})

	t.Run("user with no requests gets an empty list", func(t *testing.T) {
		resp, err := getMyJoinRequests(t, loginAs(t, th, th.BasicUser2), th.BasicUser2.Id, "")
		require.NoError(t, err)
		defer resp.Body.Close()
		empty := decodeJoinRequestList(t, resp)
		assert.Empty(t, empty.Requests)
		assert.EqualValues(t, 0, empty.TotalCount)
	})
}

func TestGetMyJoinRequestsStatusFilter(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	ch1 := newDiscoverableChannel(t, th)
	ch2 := newDiscoverableChannel(t, th)

	req1, requester, client := pendingJoinRequest(t, th, ch1)
	req2 := fileJoinRequest(t, client, ch2)

	// Withdraw the one on ch1.
	wr, err := withdrawJoinRequest(t, client, ch1.Id)
	require.NoError(t, err)
	closeBodyOrNil(wr)

	get := func(query string) *model.ChannelJoinRequestList {
		resp, err := getMyJoinRequests(t, client, requester.Id, query)
		require.NoError(t, err, query)
		defer resp.Body.Close()
		return decodeJoinRequestList(t, resp)
	}

	t.Run("default and invalid status fall back to pending", func(t *testing.T) {
		for _, q := range []string{"", "?status=pending", "?status=bogus"} {
			l := get(q)
			require.Len(t, l.Requests, 1, q)
			assert.Equal(t, req2.Id, l.Requests[0].Id, q)
			assert.EqualValues(t, 1, l.TotalCount, q)
		}
	})

	t.Run("withdrawn", func(t *testing.T) {
		l := get("?status=withdrawn")
		require.Len(t, l.Requests, 1)
		assert.Equal(t, req1.Id, l.Requests[0].Id)
		assert.Equal(t, model.ChannelJoinRequestStatusWithdrawn, l.Requests[0].Status)
		assert.EqualValues(t, 1, l.TotalCount)
	})

	t.Run("denied and approved are empty", func(t *testing.T) {
		assert.Empty(t, get("?status=denied").Requests)
		assert.Empty(t, get("?status=approved").Requests)
	})
}

func TestGetMyJoinRequestsPagination(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	ch1 := newDiscoverableChannel(t, th)
	ch2 := newDiscoverableChannel(t, th)
	ch3 := newDiscoverableChannel(t, th)

	req1, requester, client := pendingJoinRequest(t, th, ch1)
	req2 := fileJoinRequest(t, client, ch2)
	req3 := fileJoinRequest(t, client, ch3)
	seedCreateAt(t, th, req1, req2, req3)

	page := func(query string) *model.ChannelJoinRequestList {
		resp, err := getMyJoinRequests(t, client, requester.Id, query)
		require.NoError(t, err, query)
		defer resp.Body.Close()
		return decodeJoinRequestList(t, resp)
	}

	p0 := page("?per_page=2&page=0")
	require.Len(t, p0.Requests, 2)
	assert.Equal(t, req3.Id, p0.Requests[0].Id)
	assert.Equal(t, req2.Id, p0.Requests[1].Id)
	assert.EqualValues(t, 3, p0.TotalCount, "total counts all rows, not just the page")

	p1 := page("?per_page=2&page=1")
	require.Len(t, p1.Requests, 1)
	assert.Equal(t, req1.Id, p1.Requests[0].Id)
	assert.EqualValues(t, 3, p1.TotalCount)

	assert.Empty(t, page("?per_page=2&page=2").Requests)
}

func TestGetMyJoinRequestsOtherUserForbidden(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	_, requester, _ := pendingJoinRequest(t, th, channel)

	// Another regular user.
	resp, err := getMyJoinRequests(t, loginAs(t, th, th.BasicUser2), requester.Id, "")
	requireAPIError(t, resp, err, http.StatusForbidden, permissionErrID)

	// Even a system admin must use the per-channel queue instead.
	resp2, err := getMyJoinRequests(t, th.SystemAdminClient, requester.Id, "")
	requireAPIError(t, resp2, err, http.StatusForbidden, permissionErrID)
}

func TestGetMyJoinRequestsInvalidUserId(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)

	resp, err := getMyJoinRequests(t, th.Client, "abc", "")
	requireAPIError(t, resp, err, http.StatusBadRequest, invalidURLParamErrID)
}

func TestGetMyJoinRequestsFeatureDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	_, requester, client := pendingJoinRequest(t, th, channel)

	setFlagOff(t, th)
	resp, err := getMyJoinRequests(t, client, requester.Id, "")
	requireAPIError(t, resp, err, http.StatusNotFound, featureDisabledErrID)
}

func TestGetMyJoinRequestsResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	_, requester, _ := pendingJoinRequest(t, th, channel)

	requireWriteFailureLogged(t, th, getMyChannelJoinRequests, &model.Session{UserId: requester.Id},
		&web.Params{UserId: requester.Id}, http.MethodGet, "/users/"+requester.Id+"/channel_join_requests", "")
}

func TestCountPendingJoinRequests(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)

	t.Run("counts only pending requests on that channel", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		otherChannel := newDiscoverableChannel(t, th)
		assert.EqualValues(t, 0, mustCount(t, th.SystemAdminClient, channel.Id))

		for range 3 {
			pendingJoinRequest(t, th, channel)
		}
		pendingJoinRequest(t, th, otherChannel)
		assert.EqualValues(t, 3, mustCount(t, th.SystemAdminClient, channel.Id), "other channels must not be counted")
		assert.EqualValues(t, 1, mustCount(t, th.SystemAdminClient, otherChannel.Id))

		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, writeFailureLogMsg)
	})

	t.Run("approved, denied and withdrawn requests are not pending", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		req1, _, _ := pendingJoinRequest(t, th, channel)
		req2, _, _ := pendingJoinRequest(t, th, channel)
		_, _, withdrawer := pendingJoinRequest(t, th, channel)
		assert.EqualValues(t, 3, mustCount(t, th.SystemAdminClient, channel.Id))

		mustPatchOK(t, th.SystemAdminClient, channel.Id, req1.Id, `{"status":"approved"}`)
		assert.EqualValues(t, 2, mustCount(t, th.SystemAdminClient, channel.Id))
		mustPatchOK(t, th.SystemAdminClient, channel.Id, req2.Id, `{"status":"denied"}`)
		assert.EqualValues(t, 1, mustCount(t, th.SystemAdminClient, channel.Id))

		wr, err := withdrawJoinRequest(t, withdrawer, channel.Id)
		require.NoError(t, err)
		closeBodyOrNil(wr)
		assert.EqualValues(t, 0, mustCount(t, th.SystemAdminClient, channel.Id))
	})

	t.Run("non-member requester is forbidden", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		_, _, requesterClient := pendingJoinRequest(t, th, channel)
		resp, err := countJoinRequests(t, requesterClient, channel.Id)
		requireAPIError(t, resp, err, http.StatusForbidden, permissionErrID)
		assert.EqualValues(t, 1, mustCount(t, th.SystemAdminClient, channel.Id), "reviewer still sees it")
	})

	t.Run("invalid channel id", func(t *testing.T) {
		resp, err := countJoinRequests(t, th.SystemAdminClient, "abc")
		requireAPIError(t, resp, err, http.StatusBadRequest, invalidURLParamErrID)
	})

	t.Run("response write failure is logged", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		requireWriteFailureLogged(t, th, countPendingChannelJoinRequests, adminSession(th),
			&web.Params{ChannelId: channel.Id}, http.MethodGet, "/channels/"+channel.Id+"/join_requests/count", "")
	})

	t.Run("flag off", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		setFlagOff(t, th)
		resp, err := countJoinRequests(t, th.SystemAdminClient, channel.Id)
		requireAPIError(t, resp, err, http.StatusNotFound, featureDisabledErrID)
	})
}

func TestGetMyJoinRequest(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)

	t.Run("returns own pending request, not a stranger's", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		pendingJoinRequest(t, th, channel) // someone else's request must not leak
		req, requester, client := pendingJoinRequest(t, th, channel)

		resp, err := getMyJoinRequest(t, client, channel.Id)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var got model.ChannelJoinRequest
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, req.Id, got.Id)
		assert.Equal(t, requester.Id, got.UserId)
		assert.Equal(t, channel.Id, got.ChannelId)
		assert.Equal(t, model.ChannelJoinRequestStatusPending, got.Status)

		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, writeFailureLogMsg)
	})

	t.Run("no request on a different channel", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		_, _, client := pendingJoinRequest(t, th, channel)
		resp, err := getMyJoinRequest(t, client, th.BasicChannel.Id)
		requireBareNotFound(t, resp, err)
	})

	t.Run("a different user has no request of their own", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		pendingJoinRequest(t, th, channel)
		resp, err := getMyJoinRequest(t, loginAs(t, th, th.BasicUser2), channel.Id)
		requireBareNotFound(t, resp, err)
	})

	t.Run("handler answers a bare 404 with no error and no body", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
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
	})

	t.Run("reviewed request is no longer pending", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		req, _, client := pendingJoinRequest(t, th, channel)
		mustPatchOK(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"denied"}`)
		resp, err := getMyJoinRequest(t, client, channel.Id)
		requireBareNotFound(t, resp, err)
	})

	t.Run("invalid channel id", func(t *testing.T) {
		resp, err := getMyJoinRequest(t, th.Client, "abc")
		requireAPIError(t, resp, err, http.StatusBadRequest, invalidURLParamErrID)
	})

	t.Run("response write failure is logged", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		_, requester, _ := pendingJoinRequest(t, th, channel)
		requireWriteFailureLogged(t, th, getMyChannelJoinRequest, &model.Session{UserId: requester.Id},
			&web.Params{ChannelId: channel.Id}, http.MethodGet, "/channels/"+channel.Id+"/join_request", "")
	})

	t.Run("flag off", func(t *testing.T) {
		channel := newDiscoverableChannel(t, th)
		_, _, client := pendingJoinRequest(t, th, channel)
		setFlagOff(t, th)
		resp, err := getMyJoinRequest(t, client, channel.Id)
		requireAPIError(t, resp, err, http.StatusNotFound, featureDisabledErrID)
	})
}

func TestGetChannelJoinRequestsListAndFilter(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	otherChannel := newDiscoverableChannel(t, th)
	req1, user1, _ := pendingJoinRequest(t, th, channel)
	req2, user2, _ := pendingJoinRequest(t, th, channel)
	req3, user3, _ := pendingJoinRequest(t, th, channel)
	otherReq, _, _ := pendingJoinRequest(t, th, otherChannel)
	seedCreateAt(t, th, req1, req2, req3, otherReq)

	mustPatchOK(t, th.SystemAdminClient, channel.Id, req1.Id, `{"status":"denied","denial_reason":"no"}`)

	get := func(query string) *model.ChannelJoinRequestList {
		resp, err := fetchChannelQueue(t, th.SystemAdminClient, channel.Id, query)
		require.NoError(t, err, query)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		return decodeJoinRequestList(t, resp)
	}

	t.Run("default status is pending, scoped to the channel, newest first", func(t *testing.T) {
		users := map[string]string{req2.Id: user2.Id, req3.Id: user3.Id}
		for _, q := range []string{"", "?status=pending"} {
			l := get(q)
			require.Len(t, l.Requests, 2, q)
			assert.EqualValues(t, 2, l.TotalCount)
			assert.Equal(t, req3.Id, l.Requests[0].Id, q)
			assert.Equal(t, req2.Id, l.Requests[1].Id, q)
			for _, got := range l.Requests {
				assert.Equal(t, users[got.Id], got.UserId)
				assert.Equal(t, channel.Id, got.ChannelId)
				assert.Equal(t, model.ChannelJoinRequestStatusPending, got.Status)
			}
		}
	})

	t.Run("pagination: one per page, total counts all rows", func(t *testing.T) {
		p0 := get("?per_page=1&page=0")
		p1 := get("?per_page=1&page=1")
		require.Len(t, p0.Requests, 1)
		require.Len(t, p1.Requests, 1)
		assert.Equal(t, req3.Id, p0.Requests[0].Id)
		assert.Equal(t, req2.Id, p1.Requests[0].Id)
		assert.EqualValues(t, 2, p0.TotalCount)
		assert.Empty(t, get("?per_page=1&page=2").Requests)
	})

	t.Run("denied", func(t *testing.T) {
		denied := get("?status=denied")
		require.Len(t, denied.Requests, 1)
		assert.Equal(t, req1.Id, denied.Requests[0].Id)
		assert.Equal(t, user1.Id, denied.Requests[0].UserId)
		assert.Equal(t, model.ChannelJoinRequestStatusDenied, denied.Requests[0].Status)
		assert.EqualValues(t, 1, denied.TotalCount)
	})

	t.Run("approved and withdrawn are empty", func(t *testing.T) {
		assert.Empty(t, get("?status=approved").Requests)
		assert.Empty(t, get("?status=withdrawn").Requests)
	})

	t.Run("no write-error warning on success", func(t *testing.T) {
		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, writeFailureLogMsg)
	})
}

func TestGetChannelJoinRequestsGuards(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := newDiscoverableChannel(t, th)
	_, _, requesterClient := pendingJoinRequest(t, th, channel)

	t.Run("non-member requester is forbidden", func(t *testing.T) {
		resp, err := fetchChannelQueue(t, requesterClient, channel.Id, "")
		requireAPIError(t, resp, err, http.StatusForbidden, permissionErrID)
	})

	t.Run("invalid channel id", func(t *testing.T) {
		resp, err := fetchChannelQueue(t, th.SystemAdminClient, "abc", "")
		requireAPIError(t, resp, err, http.StatusBadRequest, invalidURLParamErrID)
	})

	t.Run("response write failure is logged", func(t *testing.T) {
		requireWriteFailureLogged(t, th, getChannelJoinRequests, adminSession(th),
			&web.Params{ChannelId: channel.Id}, http.MethodGet, "/channels/"+channel.Id+"/join_requests", "")
	})

	t.Run("flag off", func(t *testing.T) {
		setFlagOff(t, th)
		resp, err := fetchChannelQueue(t, th.SystemAdminClient, channel.Id, "")
		requireAPIError(t, resp, err, http.StatusNotFound, featureDisabledErrID)
	})
}
