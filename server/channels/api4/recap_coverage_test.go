// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

func setRecapGates(th *TestHelper, flag, setting bool) {
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = flag
		cfg.AIRecapSettings.Enable = model.NewPointer(setting)
	})
}

func doRecapStatus(t *testing.T, th *TestHelper, method, path string) int {
	t.Helper()
	var resp *http.Response
	var err error
	switch method {
	case http.MethodGet:
		resp, err = th.Client.DoAPIGet(context.Background(), path, "")
	default:
		resp, err = th.Client.DoAPIPost(context.Background(), path, "{}")
	}
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode
	}
	return resp.StatusCode
}

func TestHC_RecapEndpointsRejectWhenFeatureFlagOff(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "false")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, false, true)

	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/limit_status"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodPost, "/recaps"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/"+model.NewId()))
}

func TestHC_RecapEndpointsRejectWhenSettingDisabled(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "true")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, true, false)

	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/limit_status"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodPost, "/recaps/mark_viewed"))
}

func TestHC_RecapEndpointsRejectWhenBothGatesOff(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "false")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, false, false)

	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/limit_status"))
}

func TestHC_RecapEndpointsAllowedWhenBothGatesOn(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "true")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, true, true)

	resp, err := th.Client.DoAPIGet(context.Background(), "/recaps/limit_status", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// A missing recap passes the gate and reaches the handler (not 501).
	status := doRecapStatus(t, th, http.MethodGet, "/recaps/"+model.NewId())
	assert.Equal(t, http.StatusNotFound, status)

	// Toggling the gate off flips the same endpoint to 501.
	setRecapGates(th, true, false)
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/limit_status"))
}

func doRecapCreate(t *testing.T, th *TestHelper, body string) (int, string) {
	t.Helper()
	resp, err := th.Client.DoAPIPost(context.Background(), "/recaps", body)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode, ""
	}
	data, rerr := io.ReadAll(resp.Body)
	require.NoError(t, rerr)
	return resp.StatusCode, string(data)
}

func setupRecapCreate(t *testing.T) *TestHelper {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "true")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, true, true)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.CooldownMinutes = model.NewPointer(0)
		cfg.AIRecapSettings.DefaultLimits.MaxRecapsPerDay = model.NewPointer(100)
	})
	return th
}

func listRecapsForClient(t *testing.T, th *TestHelper) []model.Recap {
	t.Helper()
	resp, err := th.Client.DoAPIGet(context.Background(), "/recaps", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	var recaps []model.Recap
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&recaps))
	return recaps
}

func TestHC_RecapCreateRejectsBadBodies(t *testing.T) {
	th := setupRecapCreate(t)
	ch := `["` + th.BasicChannel.Id + `"]`

	status, _ := doRecapCreate(t, th, "not json")
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = doRecapCreate(t, th, `{"title":"t","agent_id":"a"}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = doRecapCreate(t, th, `{"title":"t","agent_id":"a","channel_ids":[]}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = doRecapCreate(t, th, `{"agent_id":"a","channel_ids":`+ch+`}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = doRecapCreate(t, th, `{"title":"t","channel_ids":`+ch+`}`)
	assert.Equal(t, http.StatusBadRequest, status)

	assert.Empty(t, listRecapsForClient(t, th))
}

func TestHC_RecapCreateSucceedsAndPersists(t *testing.T) {
	th := setupRecapCreate(t)
	body := `{"title":"My recap","agent_id":"agent1","channel_ids":["` + th.BasicChannel.Id + `"]}`

	status, data := doRecapCreate(t, th, body)
	require.Equal(t, http.StatusCreated, status)

	var recap model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &recap))
	assert.NotEmpty(t, recap.Id)
	assert.Equal(t, "My recap", recap.Title)
	assert.Equal(t, th.BasicUser.Id, recap.UserId)
	assert.Equal(t, "agent1", recap.BotID)
	assert.Equal(t, model.RecapStatusPending, recap.Status)

	listed := listRecapsForClient(t, th)
	require.Len(t, listed, 1)
	assert.Equal(t, recap.Id, listed[0].Id)
	assert.Equal(t, "My recap", listed[0].Title)
	assert.Equal(t, th.BasicUser.Id, listed[0].UserId)
}

func TestHC_RecapCreatePropagatesAppErrors(t *testing.T) {
	th := setupRecapCreate(t)

	// Private channel the basic user is not a member of.
	priv := th.CreatePrivateChannel(t)
	_ = th.App.RemoveUserFromChannel(th.Context, th.BasicUser.Id, th.SystemAdminUser.Id, priv)
	status, _ := doRecapCreate(t, th, `{"title":"t","agent_id":"a","channel_ids":["`+priv.Id+`"]}`)
	assert.GreaterOrEqual(t, status, 400)
	assert.NotEqual(t, http.StatusBadRequest, status)

	assert.Empty(t, listRecapsForClient(t, th))
}

func createRecapViaAPI(t *testing.T, th *TestHelper) model.Recap {
	t.Helper()
	status, data := doRecapCreate(t, th, `{"title":"Regen","agent_id":"agent1","channel_ids":["`+th.BasicChannel.Id+`"]}`)
	require.Equal(t, http.StatusCreated, status)
	var recap model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &recap))
	return recap
}

func doRecapRegenerate(t *testing.T, th *TestHelper, id string) (int, string) {
	t.Helper()
	resp, err := th.Client.DoAPIPost(context.Background(), "/recaps/"+id+"/regenerate", "")
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode, ""
	}
	data, rerr := io.ReadAll(resp.Body)
	require.NoError(t, rerr)
	return resp.StatusCode, string(data)
}

func TestHC_RecapRegenerateResetsStateAndKeepsChannels(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)

	// Simulate a finished, read, viewed recap.
	recap.Status = model.RecapStatusCompleted
	recap.ReadAt = 111
	recap.ViewedAt = 222
	recap.TotalMessageCount = 9
	_, err := th.App.Srv().Store().Recap().UpdateRecap(&recap)
	require.NoError(t, err)
	require.NoError(t, th.App.Srv().Store().Recap().SaveRecapChannel(&model.RecapChannel{
		Id: model.NewId(), RecapId: recap.Id, ChannelId: th.BasicChannel.Id, ChannelName: "c", CreateAt: model.GetMillis(),
	}))

	status, data := doRecapRegenerate(t, th, recap.Id)
	require.Equal(t, http.StatusOK, status)

	var out model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &out))
	assert.Equal(t, recap.Id, out.Id)
	assert.Equal(t, th.BasicUser.Id, out.UserId)
	assert.Equal(t, model.RecapStatusPending, out.Status)
	assert.Zero(t, out.ReadAt)
	assert.Zero(t, out.ViewedAt)
	assert.Zero(t, out.TotalMessageCount)

	stored, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.RecapStatusPending, stored.Status)
	assert.Zero(t, stored.ReadAt)
	assert.Zero(t, stored.ViewedAt)
	assert.Equal(t, "agent1", stored.BotID)

	// Old channel summaries were deleted.
	chans, err := th.App.Srv().Store().Recap().GetRecapChannelsByRecapId(recap.Id)
	require.NoError(t, err)
	assert.Empty(t, chans)
}

func TestHC_RecapRegenerateForbiddenForOtherUser(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)
	recap.Status = model.RecapStatusCompleted
	recap.ReadAt = 111
	_, err := th.App.Srv().Store().Recap().UpdateRecap(&recap)
	require.NoError(t, err)

	th.LoginBasic2(t)
	status, _ := doRecapRegenerate(t, th, recap.Id)
	assert.Equal(t, http.StatusForbidden, status)

	stored, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.RecapStatusCompleted, stored.Status)
	assert.EqualValues(t, 111, stored.ReadAt)
}

func TestHC_RecapRegenerateMissingAndInvalidID(t *testing.T) {
	th := setupRecapCreate(t)

	status, _ := doRecapRegenerate(t, th, model.NewId())
	assert.Equal(t, http.StatusNotFound, status)

	status, _ = doRecapRegenerate(t, th, "short")
	assert.Equal(t, http.StatusBadRequest, status)
}

func TestHC_RecapRegenerateRejectedWhenDisabled(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)
	setRecapGates(th, true, false)

	status, _ := doRecapRegenerate(t, th, recap.Id)
	assert.Equal(t, http.StatusNotImplemented, status)
}

func TestHC_RecapRegeneratePropagatesDailyLimitError(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)
	recap.Status = model.RecapStatusCompleted
	recap.ReadAt = 111
	_, err := th.App.Srv().Store().Recap().UpdateRecap(&recap)
	require.NoError(t, err)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.MaxRecapsPerDay = model.NewPointer(1)
	})

	status, _ := doRecapRegenerate(t, th, recap.Id)
	assert.Equal(t, http.StatusBadRequest, status)

	stored, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.RecapStatusCompleted, stored.Status)
	assert.EqualValues(t, 111, stored.ReadAt)
}

func doRecapMarkRead(t *testing.T, th *TestHelper, id string) (int, string) {
	t.Helper()
	resp, err := th.Client.DoAPIPost(context.Background(), "/recaps/"+id+"/read", "")
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode, ""
	}
	data, rerr := io.ReadAll(resp.Body)
	require.NoError(t, rerr)
	return resp.StatusCode, string(data)
}

func TestHC_RecapMarkAsReadSetsReadAtAndPersists(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)
	require.Zero(t, recap.ReadAt)

	before := model.GetMillis()
	status, data := doRecapMarkRead(t, th, recap.Id)
	require.Equal(t, http.StatusOK, status)

	var out model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &out))
	assert.Equal(t, recap.Id, out.Id)
	assert.Equal(t, th.BasicUser.Id, out.UserId)
	assert.Equal(t, "Regen", out.Title)
	assert.GreaterOrEqual(t, out.ReadAt, before)

	stored, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
	assert.GreaterOrEqual(t, stored.ReadAt, before)
	assert.Equal(t, recap.Status, stored.Status)
}

func TestHC_RecapMarkAsReadForbiddenForOtherUser(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)

	th.LoginBasic2(t)
	status, data := doRecapMarkRead(t, th, recap.Id)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Empty(t, data)

	stored, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
	assert.Zero(t, stored.ReadAt)
}

func TestHC_RecapMarkAsReadMissingAndInvalidID(t *testing.T) {
	th := setupRecapCreate(t)

	status, _ := doRecapMarkRead(t, th, model.NewId())
	assert.Equal(t, http.StatusNotFound, status)

	status, _ = doRecapMarkRead(t, th, "short")
	assert.Equal(t, http.StatusBadRequest, status)
}

func TestHC_RecapMarkAsReadRejectedWhenDisabled(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)
	setRecapGates(th, true, false)

	status, _ := doRecapMarkRead(t, th, recap.Id)
	assert.Equal(t, http.StatusNotImplemented, status)

	setRecapGates(th, true, true)
	stored, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
	assert.Zero(t, stored.ReadAt)
}

func doRecapDelete(t *testing.T, th *TestHelper, id string) (int, string) {
	t.Helper()
	resp, err := th.Client.DoAPIDelete(context.Background(), "/recaps/"+id)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode, ""
	}
	data, rerr := io.ReadAll(resp.Body)
	require.NoError(t, rerr)
	return resp.StatusCode, string(data)
}

func TestHC_RecapDeleteRemovesOnlyTargetRecap(t *testing.T) {
	th := setupRecapCreate(t)
	keep := createRecapViaAPI(t, th)
	target := createRecapViaAPI(t, th)
	require.NoError(t, th.App.Srv().Store().Recap().SaveRecapChannel(&model.RecapChannel{
		Id: model.NewId(), RecapId: target.Id, ChannelId: th.BasicChannel.Id, ChannelName: "c", CreateAt: model.GetMillis(),
	}))

	status, data := doRecapDelete(t, th, target.Id)
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, data, `"status":"OK"`)

	_, appErr := th.App.GetRecap(th.Context, target.Id)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusNotFound, appErr.StatusCode)

	stored, appErr := th.App.GetRecap(th.Context, keep.Id)
	require.Nil(t, appErr)
	assert.Equal(t, keep.Id, stored.Id)

	listed := listRecapsForClient(t, th)
	require.Len(t, listed, 1)
	assert.Equal(t, keep.Id, listed[0].Id)

	// Deleting again is not found.
	status, _ = doRecapDelete(t, th, target.Id)
	assert.Equal(t, http.StatusNotFound, status)
}

func TestHC_RecapDeleteForbiddenForOtherUser(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)

	th.LoginBasic2(t)
	status, data := doRecapDelete(t, th, recap.Id)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Empty(t, data)

	stored, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
	assert.Equal(t, th.BasicUser.Id, stored.UserId)
}

func TestHC_RecapDeleteMissingAndInvalidID(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)

	status, _ := doRecapDelete(t, th, model.NewId())
	assert.Equal(t, http.StatusNotFound, status)

	status, _ = doRecapDelete(t, th, "short")
	assert.Equal(t, http.StatusBadRequest, status)

	_, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
}

func TestHC_RecapDeleteRejectedWhenDisabled(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)
	setRecapGates(th, true, false)

	status, _ := doRecapDelete(t, th, recap.Id)
	assert.Equal(t, http.StatusNotImplemented, status)

	setRecapGates(th, true, true)
	_, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
}

func doRecapMarkViewed(t *testing.T, th *TestHelper) (int, []string, string) {
	t.Helper()
	resp, err := th.Client.DoAPIPost(context.Background(), "/recaps/mark_viewed", "")
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode, nil, ""
	}
	data, rerr := io.ReadAll(resp.Body)
	require.NoError(t, rerr)
	var out struct {
		RecapIds []string `json:"recap_ids"`
	}
	require.NoError(t, json.Unmarshal(data, &out))
	return resp.StatusCode, out.RecapIds, string(data)
}

func setRecapStatus(t *testing.T, th *TestHelper, recap model.Recap, status string, viewedAt int64, deleteAt int64) {
	t.Helper()
	recap.Status = status
	recap.ViewedAt = viewedAt
	recap.DeleteAt = deleteAt
	_, err := th.App.Srv().Store().Recap().UpdateRecap(&recap)
	require.NoError(t, err)
}

func TestHC_RecapMarkViewedMarksOnlyEligibleOwnRecaps(t *testing.T) {
	th := setupRecapCreate(t)
	completed := createRecapViaAPI(t, th)
	failed := createRecapViaAPI(t, th)
	pending := createRecapViaAPI(t, th)
	already := createRecapViaAPI(t, th)
	deleted := createRecapViaAPI(t, th)
	setRecapStatus(t, th, completed, model.RecapStatusCompleted, 0, 0)
	setRecapStatus(t, th, failed, model.RecapStatusFailed, 0, 0)
	setRecapStatus(t, th, already, model.RecapStatusCompleted, 12345, 0)
	setRecapStatus(t, th, deleted, model.RecapStatusCompleted, 0, 0)
	require.NoError(t, th.App.Srv().Store().Recap().DeleteRecap(deleted.Id))

	// Another user's completed recap must not be touched.
	th.LoginBasic2(t)
	other := createRecapViaAPI(t, th)
	setRecapStatus(t, th, other, model.RecapStatusCompleted, 0, 0)
	th.LoginBasic(t)

	before := model.GetMillis()
	status, ids, raw := doRecapMarkViewed(t, th)
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, raw, `"recap_ids"`)
	assert.ElementsMatch(t, []string{completed.Id, failed.Id}, ids)

	for _, id := range []string{completed.Id, failed.Id} {
		stored, appErr := th.App.GetRecap(th.Context, id)
		require.Nil(t, appErr)
		assert.GreaterOrEqual(t, stored.ViewedAt, before)
	}
	p, appErr := th.App.GetRecap(th.Context, pending.Id)
	require.Nil(t, appErr)
	assert.Zero(t, p.ViewedAt)
	a, appErr := th.App.GetRecap(th.Context, already.Id)
	require.Nil(t, appErr)
	assert.EqualValues(t, 12345, a.ViewedAt)

	o, err := th.App.Srv().Store().Recap().GetRecap(other.Id)
	require.NoError(t, err)
	assert.Zero(t, o.ViewedAt)
	assert.NotContains(t, ids, deleted.Id)

	// Second call has nothing left to mark.
	status, ids, _ = doRecapMarkViewed(t, th)
	require.Equal(t, http.StatusOK, status)
	assert.Empty(t, ids)
}

func TestHC_RecapMarkViewedNoRecapsReturnsOK(t *testing.T) {
	th := setupRecapCreate(t)
	status, ids, raw := doRecapMarkViewed(t, th)
	assert.Equal(t, http.StatusOK, status)
	assert.Empty(t, ids)
	assert.Contains(t, raw, `"recap_ids"`)
}

func doRecapGet(t *testing.T, th *TestHelper, id string) (int, string) {
	t.Helper()
	resp, err := th.Client.DoAPIGet(context.Background(), "/recaps/"+id, "")
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode, ""
	}
	data, rerr := io.ReadAll(resp.Body)
	require.NoError(t, rerr)
	return resp.StatusCode, string(data)
}

func TestHC_RecapGetReturnsOwnRecapWithChannels(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)
	other := createRecapViaAPI(t, th)
	require.NoError(t, th.App.Srv().Store().Recap().SaveRecapChannel(&model.RecapChannel{
		Id: model.NewId(), RecapId: recap.Id, ChannelId: th.BasicChannel.Id, ChannelName: "chan-x", CreateAt: model.GetMillis(),
	}))

	status, data := doRecapGet(t, th, recap.Id)
	require.Equal(t, http.StatusOK, status)

	var out model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &out))
	assert.Equal(t, recap.Id, out.Id)
	assert.NotEqual(t, other.Id, out.Id)
	assert.Equal(t, th.BasicUser.Id, out.UserId)
	assert.Equal(t, "Regen", out.Title)
	assert.Equal(t, "agent1", out.BotID)
	assert.Equal(t, model.RecapStatusPending, out.Status)
	require.Len(t, out.Channels, 1)
	assert.Equal(t, th.BasicChannel.Id, out.Channels[0].ChannelId)
	assert.Equal(t, "chan-x", out.Channels[0].ChannelName)
}

func TestHC_RecapGetForbiddenForOtherUser(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)

	th.LoginBasic2(t)
	status, data := doRecapGet(t, th, recap.Id)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Empty(t, data)

	th.LoginBasic(t)
	status, _ = doRecapGet(t, th, recap.Id)
	assert.Equal(t, http.StatusOK, status)
}

func TestHC_RecapGetMissingDeletedAndInvalidID(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)

	status, data := doRecapGet(t, th, model.NewId())
	assert.Equal(t, http.StatusNotFound, status)
	assert.Empty(t, data)

	status, _ = doRecapGet(t, th, "short")
	assert.Equal(t, http.StatusBadRequest, status)

	require.NoError(t, th.App.Srv().Store().Recap().DeleteRecap(recap.Id))
	status, _ = doRecapGet(t, th, recap.Id)
	assert.Equal(t, http.StatusNotFound, status)
}

func TestHC_RecapGetRejectedWhenDisabled(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)

	setRecapGates(th, true, false)
	status, data := doRecapGet(t, th, recap.Id)
	assert.Equal(t, http.StatusNotImplemented, status)
	assert.Empty(t, data)

	setRecapGates(th, true, true)
	status, _ = doRecapGet(t, th, recap.Id)
	assert.Equal(t, http.StatusOK, status)
}

func TestHC_RecapMarkViewedRejectedWhenDisabled(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)
	setRecapStatus(t, th, recap, model.RecapStatusCompleted, 0, 0)
	setRecapGates(th, true, false)

	resp, err := th.Client.DoAPIPost(context.Background(), "/recaps/mark_viewed", "")
	if resp != nil {
		defer resp.Body.Close()
	}
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)

	stored, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)
	assert.Zero(t, stored.ViewedAt)
}

func doRecapLimitStatus(t *testing.T, th *TestHelper) (int, model.RecapLimitStatus) {
	t.Helper()
	resp, err := th.Client.DoAPIGet(context.Background(), "/recaps/limit_status", "")
	if resp != nil {
		defer resp.Body.Close()
	}
	var out model.RecapLimitStatus
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode, out
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	return resp.StatusCode, out
}

func TestHC_RecapLimitStatusReportsLimitsAndDailyUsage(t *testing.T) {
	th := setupRecapCreate(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.MaxRecapsPerDay = model.NewPointer(7)
	})

	status, out := doRecapLimitStatus(t, th)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, 7, out.Daily.Limit)
	assert.Equal(t, 7, out.EffectiveLimits.MaxRecapsPerDay)
	assert.Equal(t, 0, out.Daily.Used)
	assert.False(t, out.Cooldown.IsActive)
	assert.Greater(t, out.Daily.ResetAt, model.GetMillis())

	createRecapViaAPI(t, th)
	createRecapViaAPI(t, th)
	skipped := createRecapViaAPI(t, th)
	setRecapStatus(t, th, skipped, model.RecapStatusSkipped, 0, 0)

	// Another user's recap must not count toward this user's usage.
	th.LoginBasic2(t)
	createRecapViaAPI(t, th)
	th.LoginBasic(t)

	status, out = doRecapLimitStatus(t, th)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, 2, out.Daily.Used)
	assert.Equal(t, 7, out.Daily.Limit)
	assert.False(t, out.Cooldown.IsActive)
	assert.Zero(t, out.Cooldown.AvailableAt)
	assert.Zero(t, out.Cooldown.RetryAfterSeconds)
}

func TestHC_RecapLimitStatusCooldownActiveAfterCompletedManualRecap(t *testing.T) {
	th := setupRecapCreate(t)
	recap := createRecapViaAPI(t, th)

	// Pending recaps do not trigger cooldown even when cooldown is configured.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.CooldownMinutes = model.NewPointer(30)
	})
	status, out := doRecapLimitStatus(t, th)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, 30, out.EffectiveLimits.CooldownMinutes)
	assert.False(t, out.Cooldown.IsActive)

	setRecapStatus(t, th, recap, model.RecapStatusCompleted, 0, 0)
	stored, appErr := th.App.GetRecap(th.Context, recap.Id)
	require.Nil(t, appErr)

	status, out = doRecapLimitStatus(t, th)
	require.Equal(t, http.StatusOK, status)
	assert.True(t, out.Cooldown.IsActive)
	assert.Equal(t, stored.CreateAt+30*60*1000, out.Cooldown.AvailableAt)
	assert.Greater(t, out.Cooldown.RetryAfterSeconds, 30*60-120)
	assert.LessOrEqual(t, out.Cooldown.RetryAfterSeconds, 30*60)
	assert.Equal(t, 1, out.Daily.Used)

	// Cooldown disabled -> inactive even with a completed recap.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.CooldownMinutes = model.NewPointer(0)
	})
	_, out = doRecapLimitStatus(t, th)
	assert.False(t, out.Cooldown.IsActive)
	assert.Zero(t, out.Cooldown.AvailableAt)

	// Cooldown already elapsed -> inactive.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.CooldownMinutes = model.NewPointer(1)
	})
	// CreateAt is not updatable, so retire the recent recap and insert an old completed one.
	setRecapStatus(t, th, *stored, model.RecapStatusFailed, 0, 0)
	old := *stored
	old.Id = model.NewId()
	old.Status = model.RecapStatusCompleted
	old.CreateAt = model.GetMillis() - 5*60*1000
	_, err := th.App.Srv().Store().Recap().SaveRecap(&old)
	require.NoError(t, err)
	_, out = doRecapLimitStatus(t, th)
	assert.False(t, out.Cooldown.IsActive)
	assert.Zero(t, out.Cooldown.RetryAfterSeconds)

	// Another user's completed recap does not put this user in cooldown.
	th.LoginBasic2(t)
	_, out = doRecapLimitStatus(t, th)
	assert.False(t, out.Cooldown.IsActive)
	assert.Equal(t, 0, out.Daily.Used)
}

func TestHC_RecapLimitStatusRejectedWhenDisabled(t *testing.T) {
	th := setupRecapCreate(t)
	setRecapGates(th, true, false)
	status, out := doRecapLimitStatus(t, th)
	assert.Equal(t, http.StatusNotImplemented, status)
	assert.Zero(t, out.Daily.Limit)
}

type failingRecapWriter struct {
	header http.Header
	writes int
}

func (f *failingRecapWriter) Header() http.Header { return f.header }
func (f *failingRecapWriter) WriteHeader(int)     {}
func (f *failingRecapWriter) Write([]byte) (int, error) {
	f.writes++
	return 0, io.ErrClosedPipe
}

// newRecapWarnCapture returns a logger writing warn-level entries to a file, and a reader for that file.
func newRecapWarnCapture(t *testing.T) (*mlog.Logger, func() string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "recap-warn.log")
	logger, err := mlog.NewLogger()
	require.NoError(t, err)
	require.NoError(t, logger.ConfigureTargets(mlog.LoggerConfiguration{
		"recapwarn": mlog.TargetCfg{
			Type:    "file",
			Format:  "json",
			Levels:  []mlog.Level{mlog.LvlWarn},
			Options: json.RawMessage(fmt.Sprintf(`{"filename":%q}`, path)),
		},
	}, nil))
	return logger, func() string {
		require.NoError(t, logger.Flush())
		data, rerr := os.ReadFile(path)
		if os.IsNotExist(rerr) {
			return ""
		}
		require.NoError(t, rerr)
		return string(data)
	}
}

func newRecapLimitContext(th *TestHelper, logger *mlog.Logger) *Context {
	return &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id}),
		Logger:     logger,
	}
}

func TestHC_RecapLimitStatusWriteFailureIsLoggedNotReturned(t *testing.T) {
	th := setupRecapCreate(t)
	logger, readLog := newRecapWarnCapture(t)

	c := newRecapLimitContext(th, logger)
	w := &failingRecapWriter{header: http.Header{}}
	getRecapLimitStatus(c, w, nil)

	assert.Nil(t, c.Err)
	assert.Equal(t, 1, w.writes)
	assert.Contains(t, readLog(), "Error writing response")
}

func TestHC_RecapLimitStatusSuccessWritesJSONWithoutWarning(t *testing.T) {
	th := setupRecapCreate(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.MaxRecapsPerDay = model.NewPointer(9)
	})
	logger, readLog := newRecapWarnCapture(t)

	c := newRecapLimitContext(th, logger)
	rec := httptest.NewRecorder()
	getRecapLimitStatus(c, rec, nil)

	require.Nil(t, c.Err)
	var out model.RecapLimitStatus
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.Equal(t, 9, out.Daily.Limit)
	assert.Equal(t, 0, out.Daily.Used)
	assert.NotContains(t, readLog(), "Error writing response")
}

func TestHC_RecapLimitStatusDisabledErrorComesFromHandlerGate(t *testing.T) {
	th := setupRecapCreate(t)
	setRecapGates(th, true, false)
	logger, _ := newRecapWarnCapture(t)

	c := newRecapLimitContext(th, logger)
	rec := httptest.NewRecorder()
	getRecapLimitStatus(c, rec, nil)

	require.NotNil(t, c.Err)
	assert.Equal(t, http.StatusNotImplemented, c.Err.StatusCode)
	assert.Equal(t, "requireRecapsEnabled", c.Err.Where)
	assert.Equal(t, "api.recap.disabled.app_error", c.Err.Id)
	assert.Zero(t, rec.Body.Len())
}

func TestHC_RecapLimitStatusRequiresSession(t *testing.T) {
	th := setupRecapCreate(t)
	_, err := th.Client.Logout(context.Background())
	require.NoError(t, err)
	status, _ := doRecapLimitStatus(t, th)
	assert.Equal(t, http.StatusUnauthorized, status)
}
