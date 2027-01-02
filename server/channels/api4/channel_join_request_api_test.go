// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/api4"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

// setupDiscoverableTH spins up an api4 fixture with the discoverable channels
// feature flag enabled so the new routes are registered.
func setupDiscoverableTH(t *testing.T) *api4.TestHelper {
	t.Helper()
	return api4.SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.DiscoverableChannels = true
	}).InitBasic(t)
}

// markDiscoverableViaAdmin patches `channel` to discoverable=true using the
// SystemAdminClient so the permission check is satisfied without needing to
// rebind the channel-admin role on the test fixture.
func markDiscoverableViaAdmin(t *testing.T, th *api4.TestHelper, channel *model.Channel) *model.Channel {
	t.Helper()
	on := true
	patched, _, err := th.SystemAdminClient.PatchChannel(context.Background(), channel.Id, &model.ChannelPatch{Discoverable: &on})
	require.NoError(t, err)
	require.True(t, patched.Discoverable)
	return patched
}

// createPendingJoinRequest files a pending join request on channel as a brand
// new team member. It returns the request, the requester and the requester's
// own client; it does not touch th.Client.
func createPendingJoinRequest(t *testing.T, th *api4.TestHelper, channel *model.Channel) (*model.ChannelJoinRequest, *model.User, *model.Client4) {
	t.Helper()

	user := th.CreateUser(t)
	th.LinkUserToTeam(t, user, th.BasicTeam)
	client := th.CreateClient()
	_, _, err := client.Login(context.Background(), user.Email, user.Password)
	require.NoError(t, err)

	resp, err := client.DoAPIPost(context.Background(), "/channels/"+channel.Id+"/join_request", `{"message":"let me in"}`)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var req model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&req))
	require.Equal(t, model.ChannelJoinRequestStatusPending, req.Status)
	return &req, user, client
}

// listJoinRequestsByStatus reads a channel's requests with the given status
// straight from the store, so checks on side effects do not depend on the
// routes (or the feature flag) under test.
func listJoinRequestsByStatus(t *testing.T, th *api4.TestHelper, channelID, status string) []*model.ChannelJoinRequest {
	t.Helper()
	reqs, _, err := th.App.Srv().Store().ChannelJoinRequest().GetForChannel(channelID, model.GetChannelJoinRequestsOpts{Status: status, PerPage: 200})
	require.NoError(t, err)
	return reqs
}

func TestPatchJoinRequestApprove(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester, _ := createPendingJoinRequest(t, th, channel)

	// A denial reason must be ignored on approval.
	resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
		"/channels/"+channel.Id+"/join_requests/"+req.Id, `{"status":"approved","denial_reason":"nope"}`, nil)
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

	member, _, err := th.SystemAdminClient.GetChannelMember(ctx, channel.Id, requester.Id, "")
	require.NoError(t, err)
	assert.Equal(t, requester.Id, member.UserId)
	assert.Empty(t, listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending))
}

func TestPatchJoinRequestDeny(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	cases := []struct {
		name         string
		body         string
		denialReason string
	}{
		{"with a reason", `{"status":"denied","denial_reason":"not today"}`, "not today"},
		{"without a reason leaves it empty", `{"status":"denied"}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, requester, _ := createPendingJoinRequest(t, th, channel)

			resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
				"/channels/"+channel.Id+"/join_requests/"+req.Id, tc.body, nil)
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Equal(t, http.StatusOK, resp.StatusCode)
			var updated model.ChannelJoinRequest
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&updated))
			assert.Equal(t, model.ChannelJoinRequestStatusDenied, updated.Status)
			assert.Equal(t, tc.denialReason, updated.DenialReason)
			assert.Equal(t, th.SystemAdminUser.Id, updated.ReviewedBy)
			assert.Empty(t, updated.Message)

			_, memberResp, err := th.SystemAdminClient.GetChannelMember(ctx, channel.Id, requester.Id, "")
			api4.CheckErrorID(t, err, "app.channel.get_member.missing.app_error")
			api4.CheckNotFoundStatus(t, memberResp)
		})
	}

	assert.Len(t, listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusDenied), 2)
	assert.Empty(t, listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending))
}

func TestPatchJoinRequestAlreadyReviewed(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester, _ := createPendingJoinRequest(t, th, channel)
	url := "/channels/" + channel.Id + "/join_requests/" + req.Id

	resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch, url, `{"status":"denied"}`, nil)
	require.NoError(t, err)
	defer resp.Body.Close()

	resp, err = th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch, url, `{"status":"approved"}`, nil)
	api4.CheckErrorID(t, err, "api.channel.discoverable_join_request.not_pending.app_error")
	assert.Equal(t, http.StatusConflict, resp.StatusCode)

	_, memberResp, err := th.SystemAdminClient.GetChannelMember(ctx, channel.Id, requester.Id, "")
	api4.CheckErrorID(t, err, "app.channel.get_member.missing.app_error")
	api4.CheckNotFoundStatus(t, memberResp)
}

func TestPatchJoinRequestInvalidInput(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester, _ := createPendingJoinRequest(t, th, channel)

	cases := map[string]struct {
		requestID string
		body      string
		status    int
		errID     string
	}{
		"malformed json":       {req.Id, `{not json`, http.StatusBadRequest, "api.context.invalid_body_param.app_error"},
		"empty status":         {req.Id, `{}`, http.StatusBadRequest, "api.channel.discoverable_join_request.invalid_patch.app_error"},
		"pending status":       {req.Id, `{"status":"pending"}`, http.StatusBadRequest, "api.channel.discoverable_join_request.invalid_patch.app_error"},
		"unknown status":       {req.Id, `{"status":"bogus"}`, http.StatusBadRequest, "api.channel.discoverable_join_request.invalid_patch.app_error"},
		"malformed request id": {"abc", `{"status":"approved"}`, http.StatusBadRequest, "api.context.invalid_url_param.app_error"},
		"unknown request id":   {model.NewId(), `{"status":"approved"}`, http.StatusNotFound, "app.channel.join_request.not_found.app_error"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
				"/channels/"+channel.Id+"/join_requests/"+tc.requestID, tc.body, nil)
			api4.CheckErrorID(t, err, tc.errID)
			assert.Equal(t, tc.status, resp.StatusCode)
		})
	}

	t.Run("nothing above changed the request", func(t *testing.T) {
		pending := listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
		require.Len(t, pending, 1)
		assert.Equal(t, req.Id, pending[0].Id)
		_, memberResp, err := th.SystemAdminClient.GetChannelMember(ctx, channel.Id, requester.Id, "")
		api4.CheckErrorID(t, err, "app.channel.get_member.missing.app_error")
		api4.CheckNotFoundStatus(t, memberResp)
	})
}

func TestPatchJoinRequestWrongChannel(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	otherChannel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester, _ := createPendingJoinRequest(t, th, channel)

	resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
		"/channels/"+otherChannel.Id+"/join_requests/"+req.Id, `{"status":"approved"}`, nil)
	api4.CheckErrorID(t, err, "app.channel.join_request.not_found.app_error")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	for _, id := range []string{otherChannel.Id, channel.Id} {
		_, memberResp, err := th.SystemAdminClient.GetChannelMember(ctx, id, requester.Id, "")
		api4.CheckErrorID(t, err, "app.channel.get_member.missing.app_error")
		api4.CheckNotFoundStatus(t, memberResp)
	}
	assert.Len(t, listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending), 1)
}

func TestPatchJoinRequestFeatureDisabled(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester, _ := createPendingJoinRequest(t, th, channel)

	// The routes stay registered; the handler itself must reject the call.
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
	resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
		"/channels/"+channel.Id+"/join_requests/"+req.Id, `{"status":"approved"}`, nil)
	api4.CheckErrorID(t, err, "api.channel.discoverable_join_request.feature_disabled.app_error")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = true })

	// The request is untouched.
	pending := listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
	_, memberResp, err := th.SystemAdminClient.GetChannelMember(ctx, channel.Id, requester.Id, "")
	api4.CheckErrorID(t, err, "app.channel.get_member.missing.app_error")
	api4.CheckNotFoundStatus(t, memberResp)
}

// TestJoinRequestReviewPermissions checks who may use the three reviewer
// endpoints (patch, channel queue, pending count) on a private channel.
func TestJoinRequestReviewPermissions(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	// th.BasicUser created the channel, so is its channel admin.
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester, requesterClient := createPendingJoinRequest(t, th, channel)
	base := "/channels/" + channel.Id

	login := func(user *model.User) *model.Client4 {
		client := th.CreateClient()
		_, _, err := client.Login(ctx, user.Email, user.Password)
		require.NoError(t, err)
		return client
	}

	member := th.CreateUser(t)
	th.LinkUserToTeam(t, member, th.BasicTeam)
	th.AddUserToChannel(t, member, channel)

	otherTeam := th.CreateTeam(t)
	outsider := th.CreateUser(t)
	th.LinkUserToTeam(t, outsider, otherTeam)

	denied := map[string]*model.Client4{
		"requester who is not a member":       requesterClient,
		"channel member without manage right": login(member),
		"user from another team":              login(outsider),
	}
	for name, client := range denied {
		t.Run("denied: "+name, func(t *testing.T) {
			resp, err := client.DoAPIRequestWithHeaders(ctx, http.MethodPatch, base+"/join_requests/"+req.Id, `{"status":"approved"}`, nil)
			api4.CheckErrorID(t, err, "api.context.permissions.app_error")
			assert.Equal(t, http.StatusForbidden, resp.StatusCode)

			resp, err = client.DoAPIGet(ctx, base+"/join_requests", "")
			api4.CheckErrorID(t, err, "api.context.permissions.app_error")
			assert.Equal(t, http.StatusForbidden, resp.StatusCode)

			resp, err = client.DoAPIGet(ctx, base+"/join_requests/count", "")
			api4.CheckErrorID(t, err, "api.context.permissions.app_error")
			assert.Equal(t, http.StatusForbidden, resp.StatusCode)
		})
	}

	t.Run("denied callers changed nothing", func(t *testing.T) {
		pending := listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
		require.Len(t, pending, 1)
		assert.Equal(t, req.Id, pending[0].Id)
		_, memberResp, err := th.SystemAdminClient.GetChannelMember(ctx, channel.Id, requester.Id, "")
		api4.CheckErrorID(t, err, "app.channel.get_member.missing.app_error")
		api4.CheckNotFoundStatus(t, memberResp)
	})

	t.Run("allowed: channel admin with manage right", func(t *testing.T) {
		admin := login(th.BasicUser)

		resp, err := admin.DoAPIGet(ctx, base+"/join_requests/count", "")
		require.NoError(t, err)
		var count map[string]int64
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&count))
		defer resp.Body.Close()
		assert.EqualValues(t, 1, count["count"])

		resp, err = admin.DoAPIGet(ctx, base+"/join_requests", "")
		require.NoError(t, err)
		var list model.ChannelJoinRequestList
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
		defer resp.Body.Close()
		require.Len(t, list.Requests, 1)
		assert.Equal(t, req.Id, list.Requests[0].Id)

		resp, err = admin.DoAPIRequestWithHeaders(ctx, http.MethodPatch, base+"/join_requests/"+req.Id, `{"status":"approved"}`, nil)
		require.NoError(t, err)
		var updated model.ChannelJoinRequest
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&updated))
		defer resp.Body.Close()
		assert.Equal(t, model.ChannelJoinRequestStatusApproved, updated.Status)
		assert.Equal(t, th.BasicUser.Id, updated.ReviewedBy)
		got, _, err := th.SystemAdminClient.GetChannelMember(ctx, channel.Id, requester.Id, "")
		require.NoError(t, err)
		assert.Equal(t, requester.Id, got.UserId)
	})
}

func TestWithdrawMyJoinRequest(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester, client := createPendingJoinRequest(t, th, channel)
	url := "/channels/" + channel.Id + "/join_request"

	resp, err := client.DoAPIDelete(ctx, url)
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
	testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")

	// No longer pending for the requester or the reviewers.
	getResp, err := client.DoAPIGet(ctx, url, "")
	require.Error(t, err)
	assert.Equal(t, http.StatusNotFound, getResp.StatusCode)
	assert.Empty(t, listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending))
	assert.Len(t, listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusWithdrawn), 1)

	// Withdrawing again: nothing pending any more.
	resp2, err := client.DoAPIDelete(ctx, url)
	api4.CheckErrorID(t, err, "app.channel.join_request.not_found.app_error")
	assert.Equal(t, http.StatusNotFound, resp2.StatusCode)

	_, memberResp, err := th.SystemAdminClient.GetChannelMember(ctx, channel.Id, requester.Id, "")
	api4.CheckErrorID(t, err, "app.channel.get_member.missing.app_error")
	api4.CheckNotFoundStatus(t, memberResp)
}

func TestWithdrawMyJoinRequestNonePending(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	client := th.CreateClient()
	th.LoginBasic2WithClient(t, client)
	resp, err := client.DoAPIDelete(context.Background(), "/channels/"+channel.Id+"/join_request")
	api4.CheckErrorID(t, err, "app.channel.join_request.not_found.app_error")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestWithdrawMyJoinRequestOnlyOwn(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, _, _ := createPendingJoinRequest(t, th, channel)

	// A different user must not be able to withdraw someone else's request.
	client := th.CreateClient()
	th.LoginBasic2WithClient(t, client)
	resp, err := client.DoAPIDelete(context.Background(), "/channels/"+channel.Id+"/join_request")
	api4.CheckErrorID(t, err, "app.channel.join_request.not_found.app_error")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	pending := listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
}

func TestWithdrawMyJoinRequestAfterReview(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, _, client := createPendingJoinRequest(t, th, channel)

	resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
		"/channels/"+channel.Id+"/join_requests/"+req.Id, `{"status":"denied"}`, nil)
	require.NoError(t, err)
	defer resp.Body.Close()

	resp, err = client.DoAPIDelete(ctx, "/channels/"+channel.Id+"/join_request")
	api4.CheckErrorID(t, err, "app.channel.join_request.not_found.app_error")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Len(t, listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusDenied), 1)
}

func TestWithdrawMyJoinRequestInvalidChannelId(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, _, client := createPendingJoinRequest(t, th, channel)

	// Matches the route's id pattern but is not a valid 26-char id.
	resp, err := client.DoAPIDelete(context.Background(), "/channels/abc/join_request")
	api4.CheckErrorID(t, err, "api.context.invalid_url_param.app_error")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	// The real request is untouched.
	pending := listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
}

func TestWithdrawMyJoinRequestFeatureDisabled(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, _, client := createPendingJoinRequest(t, th, channel)

	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
	resp, err := client.DoAPIDelete(context.Background(), "/channels/"+channel.Id+"/join_request")
	api4.CheckErrorID(t, err, "api.channel.discoverable_join_request.feature_disabled.app_error")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = true })

	// The request is still pending.
	pending := listJoinRequestsByStatus(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
}

func TestGetMyJoinRequestsListsOnlyOwn(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	ch1 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	ch2 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	// Someone else's request on ch1 must never show up.
	_, stranger, _ := createPendingJoinRequest(t, th, ch1)

	req1, requester, client := createPendingJoinRequest(t, th, ch1)
	resp, err := client.DoAPIPost(ctx, "/channels/"+ch2.Id+"/join_request", `{"message":"let me in"}`)
	require.NoError(t, err)
	var req2 model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&req2))
	defer resp.Body.Close()

	// Order the requests strictly, one second apart: they are listed by
	// CreateAt and requests filed back to back can share a millisecond.
	base := model.GetMillis() - 1_000_000
	for i, id := range []string{req1.Id, req2.Id} {
		_, err = th.Server.Store().GetInternalMasterDB().Exec(`UPDATE ChannelJoinRequests SET CreateAt = $1 WHERE Id = $2`, base+int64(i)*1000, id)
		require.NoError(t, err)
	}

	t.Run("lists own requests newest first", func(t *testing.T) {
		resp, err := client.DoAPIGet(ctx, "/users/"+requester.Id+"/channel_join_requests", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var list model.ChannelJoinRequestList
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))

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
		resp, err := client.DoAPIGet(ctx, "/users/me/channel_join_requests", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		var list model.ChannelJoinRequestList
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
		assert.Len(t, list.Requests, 2)
	})

	t.Run("user with no requests gets an empty list", func(t *testing.T) {
		other := th.CreateClient()
		th.LoginBasic2WithClient(t, other)
		resp, err := other.DoAPIGet(ctx, "/users/"+th.BasicUser2.Id+"/channel_join_requests", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		var empty model.ChannelJoinRequestList
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&empty))
		assert.Empty(t, empty.Requests)
		assert.EqualValues(t, 0, empty.TotalCount)
	})
}

func TestGetMyJoinRequestsStatusFilter(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	ch1 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	ch2 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	req1, requester, client := createPendingJoinRequest(t, th, ch1)
	resp, err := client.DoAPIPost(ctx, "/channels/"+ch2.Id+"/join_request", `{"message":"let me in"}`)
	require.NoError(t, err)
	var req2 model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&req2))
	defer resp.Body.Close()

	// Withdraw the one on ch1.
	resp, err = client.DoAPIDelete(ctx, "/channels/"+ch1.Id+"/join_request")
	require.NoError(t, err)
	defer resp.Body.Close()

	get := func(query string) *model.ChannelJoinRequestList {
		resp, err := client.DoAPIGet(ctx, "/users/"+requester.Id+"/channel_join_requests"+query, "")
		require.NoError(t, err, query)
		defer resp.Body.Close()
		var list model.ChannelJoinRequestList
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
		return &list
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
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	ch1 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	ch2 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	ch3 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	req1, requester, client := createPendingJoinRequest(t, th, ch1)
	ids := []string{req1.Id}
	for _, ch := range []*model.Channel{ch2, ch3} {
		resp, err := client.DoAPIPost(ctx, "/channels/"+ch.Id+"/join_request", `{"message":"let me in"}`)
		require.NoError(t, err)
		var req model.ChannelJoinRequest
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&req))
		defer resp.Body.Close()
		ids = append(ids, req.Id)
	}
	req2, req3 := ids[1], ids[2]

	// Order the requests strictly, one second apart: they are listed by
	// CreateAt and requests filed back to back can share a millisecond.
	base := model.GetMillis() - 1_000_000
	for i, id := range ids {
		_, err := th.Server.Store().GetInternalMasterDB().Exec(`UPDATE ChannelJoinRequests SET CreateAt = $1 WHERE Id = $2`, base+int64(i)*1000, id)
		require.NoError(t, err)
	}

	page := func(query string) *model.ChannelJoinRequestList {
		resp, err := client.DoAPIGet(ctx, "/users/"+requester.Id+"/channel_join_requests"+query, "")
		require.NoError(t, err, query)
		defer resp.Body.Close()
		var list model.ChannelJoinRequestList
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
		return &list
	}

	p0 := page("?per_page=2&page=0")
	require.Len(t, p0.Requests, 2)
	assert.Equal(t, req3, p0.Requests[0].Id)
	assert.Equal(t, req2, p0.Requests[1].Id)
	assert.EqualValues(t, 3, p0.TotalCount, "total counts all rows, not just the page")

	p1 := page("?per_page=2&page=1")
	require.Len(t, p1.Requests, 1)
	assert.Equal(t, req1.Id, p1.Requests[0].Id)
	assert.EqualValues(t, 3, p1.TotalCount)

	assert.Empty(t, page("?per_page=2&page=2").Requests)
}

func TestGetMyJoinRequestsOtherUserForbidden(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	_, requester, _ := createPendingJoinRequest(t, th, channel)
	url := "/users/" + requester.Id + "/channel_join_requests"

	// Another regular user.
	other := th.CreateClient()
	th.LoginBasic2WithClient(t, other)
	resp, err := other.DoAPIGet(ctx, url, "")
	api4.CheckErrorID(t, err, "api.context.permissions.app_error")
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Even a system admin must use the per-channel queue instead.
	resp, err = th.SystemAdminClient.DoAPIGet(ctx, url, "")
	api4.CheckErrorID(t, err, "api.context.permissions.app_error")
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestGetMyJoinRequestsInvalidUserId(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)

	resp, err := th.Client.DoAPIGet(context.Background(), "/users/abc/channel_join_requests", "")
	api4.CheckErrorID(t, err, "api.context.invalid_url_param.app_error")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetMyJoinRequestsFeatureDisabled(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	_, requester, client := createPendingJoinRequest(t, th, channel)

	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
	resp, err := client.DoAPIGet(context.Background(), "/users/"+requester.Id+"/channel_join_requests", "")
	api4.CheckErrorID(t, err, "api.channel.discoverable_join_request.feature_disabled.app_error")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestCountPendingJoinRequests(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()

	count := func(t *testing.T, client *model.Client4, channelID string) int64 {
		t.Helper()
		resp, err := client.DoAPIGet(ctx, "/channels/"+channelID+"/join_requests/count", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var body map[string]int64
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		n, ok := body["count"]
		require.True(t, ok, "response must carry a count field")
		return n
	}

	t.Run("counts only pending requests on that channel", func(t *testing.T) {
		channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		otherChannel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		assert.EqualValues(t, 0, count(t, th.SystemAdminClient, channel.Id))

		for range 3 {
			createPendingJoinRequest(t, th, channel)
		}
		createPendingJoinRequest(t, th, otherChannel)
		assert.EqualValues(t, 3, count(t, th.SystemAdminClient, channel.Id), "other channels must not be counted")
		assert.EqualValues(t, 1, count(t, th.SystemAdminClient, otherChannel.Id))

		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")
	})

	t.Run("approved, denied and withdrawn requests are not pending", func(t *testing.T) {
		channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		req1, _, _ := createPendingJoinRequest(t, th, channel)
		req2, _, _ := createPendingJoinRequest(t, th, channel)
		_, _, withdrawer := createPendingJoinRequest(t, th, channel)
		assert.EqualValues(t, 3, count(t, th.SystemAdminClient, channel.Id))

		resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
			"/channels/"+channel.Id+"/join_requests/"+req1.Id, `{"status":"approved"}`, nil)
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.EqualValues(t, 2, count(t, th.SystemAdminClient, channel.Id))

		resp, err = th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
			"/channels/"+channel.Id+"/join_requests/"+req2.Id, `{"status":"denied"}`, nil)
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.EqualValues(t, 1, count(t, th.SystemAdminClient, channel.Id))

		resp, err = withdrawer.DoAPIDelete(ctx, "/channels/"+channel.Id+"/join_request")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.EqualValues(t, 0, count(t, th.SystemAdminClient, channel.Id))
	})

	t.Run("non-member requester is forbidden", func(t *testing.T) {
		channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		_, _, requesterClient := createPendingJoinRequest(t, th, channel)
		resp, err := requesterClient.DoAPIGet(ctx, "/channels/"+channel.Id+"/join_requests/count", "")
		api4.CheckErrorID(t, err, "api.context.permissions.app_error")
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
		assert.EqualValues(t, 1, count(t, th.SystemAdminClient, channel.Id), "reviewer still sees it")
	})

	t.Run("invalid channel id", func(t *testing.T) {
		resp, err := th.SystemAdminClient.DoAPIGet(ctx, "/channels/abc/join_requests/count", "")
		api4.CheckErrorID(t, err, "api.context.invalid_url_param.app_error")
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("flag off", func(t *testing.T) {
		channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
		resp, err := th.SystemAdminClient.DoAPIGet(ctx, "/channels/"+channel.Id+"/join_requests/count", "")
		api4.CheckErrorID(t, err, "api.channel.discoverable_join_request.feature_disabled.app_error")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestGetMyJoinRequest(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()

	t.Run("returns own pending request, not a stranger's", func(t *testing.T) {
		channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		createPendingJoinRequest(t, th, channel) // someone else's request must not leak
		req, requester, client := createPendingJoinRequest(t, th, channel)

		resp, err := client.DoAPIGet(ctx, "/channels/"+channel.Id+"/join_request", "")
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
		testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")
	})

	// "No pending request" is a bare 404 with no app error of its own.
	t.Run("no request on a different channel", func(t *testing.T) {
		channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		_, _, client := createPendingJoinRequest(t, th, channel)
		resp, err := client.DoAPIGet(ctx, "/channels/"+th.BasicChannel.Id+"/join_request", "")
		require.Error(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("a different user has no request of their own", func(t *testing.T) {
		channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		createPendingJoinRequest(t, th, channel)
		other := th.CreateClient()
		th.LoginBasic2WithClient(t, other)
		resp, err := other.DoAPIGet(ctx, "/channels/"+channel.Id+"/join_request", "")
		require.Error(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("reviewed request is no longer pending", func(t *testing.T) {
		channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		req, _, client := createPendingJoinRequest(t, th, channel)
		resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
			"/channels/"+channel.Id+"/join_requests/"+req.Id, `{"status":"denied"}`, nil)
		require.NoError(t, err)
		defer resp.Body.Close()
		resp, err = client.DoAPIGet(ctx, "/channels/"+channel.Id+"/join_request", "")
		require.Error(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("invalid channel id", func(t *testing.T) {
		resp, err := th.Client.DoAPIGet(ctx, "/channels/abc/join_request", "")
		api4.CheckErrorID(t, err, "api.context.invalid_url_param.app_error")
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("flag off", func(t *testing.T) {
		channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
		_, _, client := createPendingJoinRequest(t, th, channel)
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
		resp, err := client.DoAPIGet(ctx, "/channels/"+channel.Id+"/join_request", "")
		api4.CheckErrorID(t, err, "api.channel.discoverable_join_request.feature_disabled.app_error")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestGetChannelJoinRequestsListAndFilter(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	otherChannel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req1, user1, _ := createPendingJoinRequest(t, th, channel)
	req2, user2, _ := createPendingJoinRequest(t, th, channel)
	req3, user3, _ := createPendingJoinRequest(t, th, channel)
	otherReq, _, _ := createPendingJoinRequest(t, th, otherChannel)

	// Order the requests strictly, one second apart: they are listed by
	// CreateAt and requests filed back to back can share a millisecond.
	base := model.GetMillis() - 1_000_000
	for i, r := range []*model.ChannelJoinRequest{req1, req2, req3, otherReq} {
		_, err := th.Server.Store().GetInternalMasterDB().Exec(`UPDATE ChannelJoinRequests SET CreateAt = $1 WHERE Id = $2`, base+int64(i)*1000, r.Id)
		require.NoError(t, err)
	}

	resp, err := th.SystemAdminClient.DoAPIRequestWithHeaders(ctx, http.MethodPatch,
		"/channels/"+channel.Id+"/join_requests/"+req1.Id, `{"status":"denied","denial_reason":"no"}`, nil)
	require.NoError(t, err)
	defer resp.Body.Close()

	get := func(query string) *model.ChannelJoinRequestList {
		resp, err := th.SystemAdminClient.DoAPIGet(ctx, "/channels/"+channel.Id+"/join_requests"+query, "")
		require.NoError(t, err, query)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var list model.ChannelJoinRequestList
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
		return &list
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
		testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")
	})
}

func TestGetChannelJoinRequestsGuards(t *testing.T) {
	th := setupDiscoverableTH(t)
	th.Parallel(t)
	ctx := context.Background()
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	_, _, requesterClient := createPendingJoinRequest(t, th, channel)

	t.Run("non-member requester is forbidden", func(t *testing.T) {
		resp, err := requesterClient.DoAPIGet(ctx, "/channels/"+channel.Id+"/join_requests", "")
		api4.CheckErrorID(t, err, "api.context.permissions.app_error")
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	})

	t.Run("invalid channel id", func(t *testing.T) {
		resp, err := th.SystemAdminClient.DoAPIGet(ctx, "/channels/abc/join_requests", "")
		api4.CheckErrorID(t, err, "api.context.invalid_url_param.app_error")
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("flag off", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
		resp, err := th.SystemAdminClient.DoAPIGet(ctx, "/channels/"+channel.Id+"/join_requests", "")
		api4.CheckErrorID(t, err, "api.channel.discoverable_join_request.feature_disabled.app_error")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}
