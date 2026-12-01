// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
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

// closeBodyOrNil is a tiny helper so the negative-path tests don't need to
// branch on a nil response body before deferring Close.
func closeBodyOrNil(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

// hcPendingJoinRequest files a pending join request on `channel` as a fresh
// team member and returns the request plus the requester.
func hcPendingJoinRequest(t *testing.T, th *TestHelper, channel *model.Channel) (*model.ChannelJoinRequest, *model.User) {
	t.Helper()
	other := th.CreateUser(t)
	th.LinkUserToTeam(t, other, th.BasicTeam)
	_, _, err := th.Client.Login(context.Background(), other.Email, other.Password)
	require.NoError(t, err)
	resp, err := th.Client.DoAPIPost(context.Background(), "/channels/"+channel.Id+"/join_request", `{"message":"let me in"}`)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var req model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&req))
	require.Equal(t, model.ChannelJoinRequestStatusPending, req.Status)
	return &req, other
}

func hcPatchJoinRequest(t *testing.T, client *model.Client4, channelID, requestID, body string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIRequestWithHeaders(context.Background(), http.MethodPatch,
		"/channels/"+channelID+"/join_requests/"+requestID, body, nil)
}

func hcListJoinRequests(t *testing.T, th *TestHelper, channelID, status string) []*model.ChannelJoinRequest {
	t.Helper()
	resp, err := th.SystemAdminClient.DoAPIGet(context.Background(), "/channels/"+channelID+"/join_requests?status="+status, "")
	require.NoError(t, err)
	defer resp.Body.Close()
	var list model.ChannelJoinRequestList
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
	return list.Requests
}

func TestHC_PatchJoinRequestApprove(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester := hcPendingJoinRequest(t, th, channel)

	// A denial reason must be ignored on approval.
	resp, err := hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"approved","denial_reason":"nope"}`)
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

	member, _, err := th.SystemAdminClient.GetChannelMember(context.Background(), channel.Id, requester.Id, "")
	require.NoError(t, err)
	assert.Equal(t, requester.Id, member.UserId)

	assert.Empty(t, hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending))
}

func TestHC_PatchJoinRequestDeny(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester := hcPendingJoinRequest(t, th, channel)
	req2, requester2 := hcPendingJoinRequest(t, th, channel)

	resp, err := hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"denied","denial_reason":"not today"}`)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var updated model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&updated))
	assert.Equal(t, model.ChannelJoinRequestStatusDenied, updated.Status)
	assert.Equal(t, "not today", updated.DenialReason)
	assert.Equal(t, th.SystemAdminUser.Id, updated.ReviewedBy)
	assert.Empty(t, updated.Message)

	_, _, err = th.SystemAdminClient.GetChannelMember(context.Background(), channel.Id, requester.Id, "")
	require.Error(t, err, "denied requester must not become a member")

	// Denial without a reason leaves it empty.
	resp2, err := hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req2.Id, `{"status":"denied"}`)
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)
	var updated2 model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&updated2))
	assert.Equal(t, model.ChannelJoinRequestStatusDenied, updated2.Status)
	assert.Empty(t, updated2.DenialReason)
	_, _, err = th.SystemAdminClient.GetChannelMember(context.Background(), channel.Id, requester2.Id, "")
	require.Error(t, err)

	assert.Len(t, hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusDenied), 2)
	assert.Empty(t, hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending))
}

func TestHC_PatchJoinRequestAlreadyReviewed(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester := hcPendingJoinRequest(t, th, channel)

	resp, err := hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"denied"}`)
	require.NoError(t, err)
	closeBodyOrNil(resp)

	resp, err = hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"approved"}`)
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
	_, _, err = th.SystemAdminClient.GetChannelMember(context.Background(), channel.Id, requester.Id, "")
	require.Error(t, err, "second review must not add the member")
}

func TestHC_PatchJoinRequestInvalidInput(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester := hcPendingJoinRequest(t, th, channel)

	cases := map[string]struct {
		requestID string
		body      string
		status    int
	}{
		"malformed json":       {req.Id, `{not json`, http.StatusBadRequest},
		"empty status":         {req.Id, `{}`, http.StatusBadRequest},
		"pending status":       {req.Id, `{"status":"pending"}`, http.StatusBadRequest},
		"unknown status":       {req.Id, `{"status":"bogus"}`, http.StatusBadRequest},
		"malformed request id": {"abc", `{"status":"approved"}`, http.StatusBadRequest},
		"unknown request id":   {model.NewId(), `{"status":"approved"}`, http.StatusNotFound},
	}
	for name, tc := range cases {
		resp, err := hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, tc.requestID, tc.body)
		require.Error(t, err, name)
		require.NotNil(t, resp, name)
		assert.Equal(t, tc.status, resp.StatusCode, name)
		closeBodyOrNil(resp)
	}

	// Nothing above may have changed the request.
	pending := hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
	_, _, err := th.SystemAdminClient.GetChannelMember(context.Background(), channel.Id, requester.Id, "")
	require.Error(t, err)
}

func TestHC_PatchJoinRequestPermissionDenied(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester := hcPendingJoinRequest(t, th, channel)

	// th.Client is currently logged in as the requester, who is not a member.
	resp, err := hcPatchJoinRequest(t, th.Client, channel.Id, req.Id, `{"status":"approved"}`)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	closeBodyOrNil(resp)

	_, _, err = th.SystemAdminClient.GetChannelMember(context.Background(), channel.Id, requester.Id, "")
	require.Error(t, err, "requester must not be able to self-approve")
	pending := hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
}

func TestHC_PatchJoinRequestWrongChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	otherChannel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester := hcPendingJoinRequest(t, th, channel)

	resp, err := hcPatchJoinRequest(t, th.SystemAdminClient, otherChannel.Id, req.Id, `{"status":"approved"}`)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	closeBodyOrNil(resp)

	_, _, err = th.SystemAdminClient.GetChannelMember(context.Background(), otherChannel.Id, requester.Id, "")
	require.Error(t, err)
	assert.Len(t, hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending), 1)
}

func hcWithdrawJoinRequest(t *testing.T, client *model.Client4, channelID string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIRequestWithHeaders(context.Background(), http.MethodDelete,
		"/channels/"+channelID+"/join_request", "", nil)
}

func TestHC_WithdrawMyJoinRequest(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester := hcPendingJoinRequest(t, th, channel)

	resp, err := hcWithdrawJoinRequest(t, th.Client, channel.Id)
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
	getResp, err := th.Client.DoAPIGet(context.Background(), "/channels/"+channel.Id+"/join_request", "")
	defer closeBodyOrNil(getResp)
	require.Error(t, err)
	require.NotNil(t, getResp)
	assert.Equal(t, http.StatusNotFound, getResp.StatusCode)
	assert.Empty(t, hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending))
	assert.Len(t, hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusWithdrawn), 1)

	// Withdrawing again: nothing pending any more.
	resp2, err := hcWithdrawJoinRequest(t, th.Client, channel.Id)
	defer closeBodyOrNil(resp2)
	require.Error(t, err)
	require.NotNil(t, resp2)
	assert.Equal(t, http.StatusNotFound, resp2.StatusCode)

	_, _, err = th.SystemAdminClient.GetChannelMember(context.Background(), channel.Id, requester.Id, "")
	require.Error(t, err, "withdrawing must not add the member")
}

func TestHC_WithdrawMyJoinRequestNonePending(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	_, _, err := th.Client.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
	require.NoError(t, err)

	resp, err := hcWithdrawJoinRequest(t, th.Client, channel.Id)
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestHC_WithdrawMyJoinRequestOnlyOwn(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, _ := hcPendingJoinRequest(t, th, channel)

	// A different user must not be able to withdraw someone else's request.
	_, _, err := th.Client.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
	require.NoError(t, err)
	resp, err := hcWithdrawJoinRequest(t, th.Client, channel.Id)
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	pending := hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
	assert.Equal(t, model.ChannelJoinRequestStatusPending, pending[0].Status)
}

func TestHC_WithdrawMyJoinRequestAfterReview(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester := hcPendingJoinRequest(t, th, channel)

	r, err := hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"denied"}`)
	require.NoError(t, err)
	closeBodyOrNil(r)

	_, _, err = th.Client.Login(context.Background(), requester.Email, requester.Password)
	require.NoError(t, err)
	resp, err := hcWithdrawJoinRequest(t, th.Client, channel.Id)
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Len(t, hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusDenied), 1)
}

func TestHC_WithdrawMyJoinRequestInvalidChannelId(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, _ := hcPendingJoinRequest(t, th, channel)

	// Matches the route's id pattern but is not a valid 26-char id.
	resp, err := hcWithdrawJoinRequest(t, th.Client, "abc")
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	// The real request is untouched.
	pending := hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
}

func hcGetMyJoinRequests(t *testing.T, client *model.Client4, userID, query string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIGet(context.Background(), "/users/"+userID+"/channel_join_requests"+query, "")
}

func hcDecodeJoinRequestList(t *testing.T, resp *http.Response) *model.ChannelJoinRequestList {
	t.Helper()
	var list model.ChannelJoinRequestList
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
	return &list
}

// hcFileJoinRequestAs files a request on `channel` as the currently logged-in th.Client user.
func hcFileJoinRequestAs(t *testing.T, th *TestHelper, channel *model.Channel) *model.ChannelJoinRequest {
	t.Helper()
	resp, err := th.Client.DoAPIPost(context.Background(), "/channels/"+channel.Id+"/join_request", `{"message":"hi"}`)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var req model.ChannelJoinRequest
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&req))
	return &req
}

func TestHC_GetMyJoinRequestsListsOnlyOwn(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	ch1 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	ch2 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	// Someone else's request on ch1 must never show up.
	_, stranger := hcPendingJoinRequest(t, th, ch1)

	req1, requester := hcPendingJoinRequest(t, th, ch1)
	req2 := hcFileJoinRequestAs(t, th, ch2)

	resp, err := hcGetMyJoinRequests(t, th.Client, requester.Id, "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	list := hcDecodeJoinRequestList(t, resp)

	assert.EqualValues(t, 2, list.TotalCount)
	require.Len(t, list.Requests, 2)
	// Newest first.
	assert.Equal(t, req2.Id, list.Requests[0].Id)
	assert.Equal(t, ch2.Id, list.Requests[0].ChannelId)
	assert.Equal(t, req1.Id, list.Requests[1].Id)
	assert.Equal(t, ch1.Id, list.Requests[1].ChannelId)
	for _, r := range list.Requests {
		assert.Equal(t, requester.Id, r.UserId)
		assert.NotEqual(t, stranger.Id, r.UserId)
		assert.Equal(t, model.ChannelJoinRequestStatusPending, r.Status)
	}

	// "me" resolves to the session user.
	respMe, err := hcGetMyJoinRequests(t, th.Client, "me", "")
	require.NoError(t, err)
	defer respMe.Body.Close()
	assert.Len(t, hcDecodeJoinRequestList(t, respMe).Requests, 2)

	// A user with no requests gets an empty list, not an error.
	_, _, err = th.Client.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
	require.NoError(t, err)
	respEmpty, err := hcGetMyJoinRequests(t, th.Client, th.BasicUser2.Id, "")
	require.NoError(t, err)
	defer respEmpty.Body.Close()
	empty := hcDecodeJoinRequestList(t, respEmpty)
	assert.Empty(t, empty.Requests)
	assert.EqualValues(t, 0, empty.TotalCount)
}

func TestHC_GetMyJoinRequestsStatusFilter(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	ch1 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	ch2 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	req1, requester := hcPendingJoinRequest(t, th, ch1)
	req2 := hcFileJoinRequestAs(t, th, ch2)

	// Withdraw the one on ch1.
	wr, err := hcWithdrawJoinRequest(t, th.Client, ch1.Id)
	require.NoError(t, err)
	closeBodyOrNil(wr)

	get := func(query string) *model.ChannelJoinRequestList {
		resp, err := hcGetMyJoinRequests(t, th.Client, requester.Id, query)
		require.NoError(t, err, query)
		defer resp.Body.Close()
		return hcDecodeJoinRequestList(t, resp)
	}

	// Default and invalid status fall back to pending.
	for _, q := range []string{"", "?status=pending", "?status=bogus"} {
		l := get(q)
		require.Len(t, l.Requests, 1, q)
		assert.Equal(t, req2.Id, l.Requests[0].Id, q)
		assert.EqualValues(t, 1, l.TotalCount, q)
	}

	l := get("?status=withdrawn")
	require.Len(t, l.Requests, 1)
	assert.Equal(t, req1.Id, l.Requests[0].Id)
	assert.Equal(t, model.ChannelJoinRequestStatusWithdrawn, l.Requests[0].Status)
	assert.EqualValues(t, 1, l.TotalCount)

	assert.Empty(t, get("?status=denied").Requests)
	assert.Empty(t, get("?status=approved").Requests)
}

func TestHC_GetMyJoinRequestsPagination(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	ch1 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	ch2 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	ch3 := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	req1, requester := hcPendingJoinRequest(t, th, ch1)
	req2 := hcFileJoinRequestAs(t, th, ch2)
	req3 := hcFileJoinRequestAs(t, th, ch3)

	page := func(query string) *model.ChannelJoinRequestList {
		resp, err := hcGetMyJoinRequests(t, th.Client, requester.Id, query)
		require.NoError(t, err, query)
		defer resp.Body.Close()
		return hcDecodeJoinRequestList(t, resp)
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

func TestHC_GetMyJoinRequestsOtherUserForbidden(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	_, requester := hcPendingJoinRequest(t, th, channel)

	// Another regular user.
	_, _, err := th.Client.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
	require.NoError(t, err)
	resp, err := hcGetMyJoinRequests(t, th.Client, requester.Id, "")
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Even a system admin must use the per-channel queue instead.
	resp2, err := hcGetMyJoinRequests(t, th.SystemAdminClient, requester.Id, "")
	defer closeBodyOrNil(resp2)
	require.Error(t, err)
	require.NotNil(t, resp2)
	assert.Equal(t, http.StatusForbidden, resp2.StatusCode)
}

func TestHC_GetMyJoinRequestsInvalidUserId(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)

	resp, err := hcGetMyJoinRequests(t, th.Client, "abc", "")
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHC_GetMyJoinRequestsFeatureDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	_, requester := hcPendingJoinRequest(t, th, channel)

	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
	resp, err := hcGetMyJoinRequests(t, th.Client, requester.Id, "")
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "api.channel.discoverable_join_request.feature_disabled.app_error", appErr.Id)
}

func TestHC_GetMyJoinRequestsResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	_, requester := hcPendingJoinRequest(t, th, channel)

	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: requester.Id}),
		Logger:     th.TestLogger,
		Params:     &web.Params{UserId: requester.Id},
	}
	r, err := http.NewRequest(http.MethodGet, "/users/"+requester.Id+"/channel_join_requests", nil)
	require.NoError(t, err)

	getMyChannelJoinRequests(c, &hcFailingWriter{header: http.Header{}}, r)

	require.Nil(t, c.Err)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")
}

// hcFailingWriter is a ResponseWriter whose body writes always fail.
type hcFailingWriter struct{ header http.Header }

func (w *hcFailingWriter) Header() http.Header       { return w.header }
func (w *hcFailingWriter) WriteHeader(int)           {}
func (w *hcFailingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestHC_WithdrawMyJoinRequestResponseWriteFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, requester := hcPendingJoinRequest(t, th, channel)

	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: requester.Id}),
		Logger:     th.TestLogger,
		Params:     &web.Params{ChannelId: channel.Id},
	}
	r, err := http.NewRequest(http.MethodDelete, "/channels/"+channel.Id+"/join_request", nil)
	require.NoError(t, err)

	withdrawMyChannelJoinRequest(c, &hcFailingWriter{header: http.Header{}}, r)

	// The withdrawal itself succeeded; only the response write failed and was logged.
	require.Nil(t, c.Err)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")

	withdrawn := hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusWithdrawn)
	require.Len(t, withdrawn, 1)
	assert.Equal(t, req.Id, withdrawn[0].Id)
}

func TestHC_WithdrawMyJoinRequestFeatureDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req, _ := hcPendingJoinRequest(t, th, channel)

	setFlag := func(on bool) {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = on })
	}
	// Routes stay registered; the handler itself must reject the call.
	setFlag(false)
	resp, err := hcWithdrawJoinRequest(t, th.Client, channel.Id)
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "api.channel.discoverable_join_request.feature_disabled.app_error", appErr.Id)

	setFlag(true)
	pending := hcListJoinRequests(t, th, channel.Id, model.ChannelJoinRequestStatusPending)
	require.Len(t, pending, 1)
	assert.Equal(t, req.Id, pending[0].Id)
}

func hcCountJoinRequests(t *testing.T, client *model.Client4, channelID string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIGet(context.Background(), "/channels/"+channelID+"/join_requests/count", "")
}

func hcMustCount(t *testing.T, client *model.Client4, channelID string) int64 {
	t.Helper()
	resp, err := hcCountJoinRequests(t, client, channelID)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var body map[string]int64
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	count, ok := body["count"]
	require.True(t, ok, "response must carry a count field")
	return count
}

func TestHC_CountPendingJoinRequests(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	otherChannel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))

	assert.EqualValues(t, 0, hcMustCount(t, th.SystemAdminClient, channel.Id))

	req1, _ := hcPendingJoinRequest(t, th, channel)
	req2, _ := hcPendingJoinRequest(t, th, channel)
	_, requester3 := hcPendingJoinRequest(t, th, channel)
	hcPendingJoinRequest(t, th, otherChannel)
	assert.EqualValues(t, 3, hcMustCount(t, th.SystemAdminClient, channel.Id), "other channels must not be counted")
	assert.EqualValues(t, 1, hcMustCount(t, th.SystemAdminClient, otherChannel.Id))

	// Approved and denied requests are no longer pending.
	r, err := hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req1.Id, `{"status":"approved"}`)
	require.NoError(t, err)
	closeBodyOrNil(r)
	assert.EqualValues(t, 2, hcMustCount(t, th.SystemAdminClient, channel.Id))
	r, err = hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req2.Id, `{"status":"denied"}`)
	require.NoError(t, err)
	closeBodyOrNil(r)
	assert.EqualValues(t, 1, hcMustCount(t, th.SystemAdminClient, channel.Id))

	// Withdrawn requests are not pending either.
	_, _, err = th.Client.Login(context.Background(), requester3.Email, requester3.Password)
	require.NoError(t, err)
	wr, err := hcWithdrawJoinRequest(t, th.Client, channel.Id)
	require.NoError(t, err)
	closeBodyOrNil(wr)
	assert.EqualValues(t, 0, hcMustCount(t, th.SystemAdminClient, channel.Id))
	assert.EqualValues(t, 1, hcMustCount(t, th.SystemAdminClient, otherChannel.Id))

	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")

	// Permission: th.Client (a non-member requester) cannot see the count.
	hcPendingJoinRequest(t, th, channel)
	resp, err := hcCountJoinRequests(t, th.Client, channel.Id)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	closeBodyOrNil(resp)
	assert.EqualValues(t, 1, hcMustCount(t, th.SystemAdminClient, channel.Id), "reviewer still sees it")

	// Invalid channel id.
	resp, err = hcCountJoinRequests(t, th.SystemAdminClient, "abc")
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	closeBodyOrNil(resp)

	// Response write failure is logged; the handler itself succeeds.
	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: th.SystemAdminUser.Id, Roles: model.SystemAdminRoleId}),
		Logger:     th.TestLogger,
		Params:     &web.Params{ChannelId: channel.Id},
	}
	httpReq, err := http.NewRequest(http.MethodGet, "/channels/"+channel.Id+"/join_requests/count", nil)
	require.NoError(t, err)

	countPendingChannelJoinRequests(c, &hcFailingWriter{header: http.Header{}}, httpReq)

	require.Nil(t, c.Err)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")

	// Feature flag off (last: it changes shared config).
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
	resp, err = hcCountJoinRequests(t, th.SystemAdminClient, channel.Id)
	require.Error(t, err)
	require.NotNil(t, resp)
	defer closeBodyOrNil(resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "api.channel.discoverable_join_request.feature_disabled.app_error", appErr.Id)
}

func hcGetMyJoinRequest(t *testing.T, client *model.Client4, channelID string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIGet(context.Background(), "/channels/"+channelID+"/join_request", "")
}

func TestHC_GetMyJoinRequestReturnsOwnPending(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	otherChannel := th.BasicChannel
	// Someone else's pending request on the same channel must not leak.
	strangerReq, stranger := hcPendingJoinRequest(t, th, channel)
	req, requester := hcPendingJoinRequest(t, th, channel)

	resp, err := hcGetMyJoinRequest(t, th.Client, channel.Id)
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

	// No request on a different channel.
	resp2, err := hcGetMyJoinRequest(t, th.Client, otherChannel.Id)
	defer closeBodyOrNil(resp2)
	require.Error(t, err)
	require.NotNil(t, resp2)
	assert.Equal(t, http.StatusNotFound, resp2.StatusCode)

	hcGetMyJoinRequestNotFoundCases(t, th, channel, strangerReq, stranger)
	hcGetMyJoinRequestInvalidChannelId(t, th)
	hcGetMyJoinRequestWriteFailureAndFlag(t, th, channel, requester)
}

func hcGetMyJoinRequestNotFoundCases(t *testing.T, th *TestHelper, channel *model.Channel, req *model.ChannelJoinRequest, requester *model.User) {
	t.Helper()

	// A different user has no request of their own.
	_, _, err := th.Client.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
	require.NoError(t, err)
	resp, err := hcGetMyJoinRequest(t, th.Client, channel.Id)
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Call the handler directly: "no pending request" must be a bare 404 with
	// no error set and no body, not an app error or a JSON null.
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

	// Once reviewed, the request is no longer "my pending request".
	r, err := hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req.Id, `{"status":"denied"}`)
	require.NoError(t, err)
	closeBodyOrNil(r)
	_, _, err = th.Client.Login(context.Background(), requester.Email, requester.Password)
	require.NoError(t, err)
	resp2, err := hcGetMyJoinRequest(t, th.Client, channel.Id)
	defer closeBodyOrNil(resp2)
	require.Error(t, err)
	require.NotNil(t, resp2)
	assert.Equal(t, http.StatusNotFound, resp2.StatusCode)
}

func hcGetMyJoinRequestInvalidChannelId(t *testing.T, th *TestHelper) {
	t.Helper()
	resp, err := hcGetMyJoinRequest(t, th.Client, "abc")
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func hcGetMyJoinRequestWriteFailureAndFlag(t *testing.T, th *TestHelper, channel *model.Channel, requester *model.User) {
	t.Helper()

	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: requester.Id}),
		Logger:     th.TestLogger,
		Params:     &web.Params{ChannelId: channel.Id},
	}
	r, err := http.NewRequest(http.MethodGet, "/channels/"+channel.Id+"/join_request", nil)
	require.NoError(t, err)
	getMyChannelJoinRequest(c, &hcFailingWriter{header: http.Header{}}, r)
	require.Nil(t, c.Err)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")

	// Feature flag off (last: it changes shared config).
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
	resp, err := hcGetMyJoinRequest(t, th.Client, channel.Id)
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "api.channel.discoverable_join_request.feature_disabled.app_error", appErr.Id)
}

func hcGetChannelJoinRequests(t *testing.T, client *model.Client4, channelID, query string) (*http.Response, error) {
	t.Helper()
	return client.DoAPIGet(context.Background(), "/channels/"+channelID+"/join_requests"+query, "")
}

func TestHC_GetChannelJoinRequestsListAndFilter(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	req1, user1 := hcPendingJoinRequest(t, th, channel)
	req2, user2 := hcPendingJoinRequest(t, th, channel)
	req3, user3 := hcPendingJoinRequest(t, th, channel)

	r, err := hcPatchJoinRequest(t, th.SystemAdminClient, channel.Id, req1.Id, `{"status":"denied","denial_reason":"no"}`)
	require.NoError(t, err)
	closeBodyOrNil(r)

	get := func(query string) *model.ChannelJoinRequestList {
		resp, err := hcGetChannelJoinRequests(t, th.SystemAdminClient, channel.Id, query)
		require.NoError(t, err, query)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		return hcDecodeJoinRequestList(t, resp)
	}

	// Default status is pending, scoped to this channel only.
	pendingUsers := map[string]string{req2.Id: user2.Id, req3.Id: user3.Id}
	for _, q := range []string{"", "?status=pending"} {
		l := get(q)
		require.Len(t, l.Requests, 2, q)
		assert.EqualValues(t, 2, l.TotalCount)
		for _, got := range l.Requests {
			assert.Equal(t, pendingUsers[got.Id], got.UserId)
			assert.Equal(t, channel.Id, got.ChannelId)
			assert.Equal(t, model.ChannelJoinRequestStatusPending, got.Status)
		}
	}

	// Pagination: one per page, no overlap, total counts all rows.
	p0 := get("?per_page=1&page=0")
	p1 := get("?per_page=1&page=1")
	require.Len(t, p0.Requests, 1)
	require.Len(t, p1.Requests, 1)
	assert.NotEqual(t, p0.Requests[0].Id, p1.Requests[0].Id)
	assert.Contains(t, pendingUsers, p0.Requests[0].Id)
	assert.Contains(t, pendingUsers, p1.Requests[0].Id)
	assert.EqualValues(t, 2, p0.TotalCount)
	assert.Empty(t, get("?per_page=1&page=2").Requests)

	denied := get("?status=denied")
	require.Len(t, denied.Requests, 1)
	assert.Equal(t, req1.Id, denied.Requests[0].Id)
	assert.Equal(t, user1.Id, denied.Requests[0].UserId)
	assert.Equal(t, model.ChannelJoinRequestStatusDenied, denied.Requests[0].Status)
	assert.EqualValues(t, 1, denied.TotalCount)

	assert.Empty(t, get("?status=approved").Requests)
	assert.Empty(t, get("?status=withdrawn").Requests)

	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")
}

func TestHC_GetChannelJoinRequestsGuards(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupDiscoverableTH(t)
	channel := markDiscoverableViaAdmin(t, th, th.CreatePrivateChannel(t))
	// th.Client ends up logged in as the requester (a non-member).
	hcPendingJoinRequest(t, th, channel)

	resp, err := hcGetChannelJoinRequests(t, th.Client, channel.Id, "")
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	resp, err = hcGetChannelJoinRequests(t, th.SystemAdminClient, "abc", "")
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: th.SystemAdminUser.Id, Roles: model.SystemAdminRoleId}),
		Logger:     th.TestLogger,
		Params:     &web.Params{ChannelId: channel.Id},
	}
	r, err := http.NewRequest(http.MethodGet, "/channels/"+channel.Id+"/join_requests", nil)
	require.NoError(t, err)

	getChannelJoinRequests(c, &hcFailingWriter{header: http.Header{}}, r)

	require.Nil(t, c.Err)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error while writing response")

	// Feature flag off (last: it changes shared config).
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.DiscoverableChannels = false })
	resp, err = hcGetChannelJoinRequests(t, th.SystemAdminClient, channel.Id, "")
	defer closeBodyOrNil(resp)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "api.channel.discoverable_join_request.feature_disabled.app_error", appErr.Id)
}
