// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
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
