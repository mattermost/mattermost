// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

// recapDoJSON is recapDo plus decoding of a successful response body into T.
func recapDoJSON[T any](t *testing.T, th *TestHelper, method, path string) (int, T) {
	t.Helper()
	status, data, _ := recapDo(t, th, method, path, "")
	var out T
	if status == http.StatusOK {
		require.NoError(t, json.Unmarshal([]byte(data), &out))
	}
	return status, out
}

// recapDo issues one recap API request and returns the status, the raw body
// (empty for error responses, which the client consumes) and the error id.
func recapDo(t *testing.T, th *TestHelper, method, path, body string) (int, string, string) {
	t.Helper()
	ctx := context.Background()
	var resp *http.Response
	var err error
	switch method {
	case http.MethodGet:
		resp, err = th.Client.DoAPIGet(ctx, path, "")
	case http.MethodPost:
		resp, err = th.Client.DoAPIPost(ctx, path, body)
	case http.MethodDelete:
		resp, err = th.Client.DoAPIDelete(ctx, path)
	default:
		require.Failf(t, "unsupported method", "%s", method)
	}
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		errID := ""
		if appErr, ok := errors.AsType[*model.AppError](err); ok {
			errID = appErr.Id
		}
		return resp.StatusCode, "", errID
	}
	data, rerr := io.ReadAll(resp.Body)
	require.NoError(t, rerr)
	return resp.StatusCode, string(data), ""
}

func TestRecapEndpointsRejectWhenFeatureFlagOff(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recapDoStatus := func(method, path string) int {
		status, _, _ := recapDo(t, th, method, path, "{}")
		return status
	}
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = false
		cfg.AIRecapSettings.Enable = model.NewPointer(true)
	})

	assert.Equal(t, http.StatusNotImplemented, recapDoStatus(http.MethodGet, "/recaps/limit_status"))
	assert.Equal(t, http.StatusNotImplemented, recapDoStatus(http.MethodGet, "/recaps"))
	assert.Equal(t, http.StatusNotImplemented, recapDoStatus(http.MethodPost, "/recaps"))
	assert.Equal(t, http.StatusNotImplemented, recapDoStatus(http.MethodGet, "/recaps/"+model.NewId()))
}

func TestRecapEndpointsRejectWhenSettingDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recapDoStatus := func(method, path string) int {
		status, _, _ := recapDo(t, th, method, path, "{}")
		return status
	}
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})

	assert.Equal(t, http.StatusNotImplemented, recapDoStatus(http.MethodGet, "/recaps/limit_status"))
	assert.Equal(t, http.StatusNotImplemented, recapDoStatus(http.MethodGet, "/recaps"))
	assert.Equal(t, http.StatusNotImplemented, recapDoStatus(http.MethodPost, "/recaps/mark_viewed"))
}

func TestRecapEndpointsRejectWhenBothGatesOff(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recapDoStatus := func(method, path string) int {
		status, _, _ := recapDo(t, th, method, path, "{}")
		return status
	}
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = false
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})

	assert.Equal(t, http.StatusNotImplemented, recapDoStatus(http.MethodGet, "/recaps/limit_status"))
}

func TestRecapEndpointsAllowedWhenBothGatesOn(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recapDoStatus := func(method, path string) int {
		status, _, _ := recapDo(t, th, method, path, "{}")
		return status
	}
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(true)
	})

	resp, err := th.Client.DoAPIGet(context.Background(), "/recaps/limit_status", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// A missing recap passes the gate and reaches the handler (not 501).
	status := recapDoStatus(http.MethodGet, "/recaps/"+model.NewId())
	assert.Equal(t, http.StatusNotFound, status)

	// Toggling the gate off flips the same endpoint to 501.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	assert.Equal(t, http.StatusNotImplemented, recapDoStatus(http.MethodGet, "/recaps/limit_status"))
}

// recapSetup starts a server with recaps enabled, the daily limit and cooldown
// out of the way, and the job workers and scheduler off so that the fake agent
// ids used by these tests never reach a background worker. The flags go in via
// config rather than the environment so tests can run in parallel.
func recapSetup(t *testing.T) *TestHelper {
	t.Helper()
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(true)
		cfg.AIRecapSettings.DefaultLimits.CooldownMinutes = model.NewPointer(0)
		cfg.AIRecapSettings.DefaultLimits.MaxRecapsPerDay = model.NewPointer(100)
		cfg.JobSettings.RunJobs = model.NewPointer(false)
		cfg.JobSettings.RunScheduler = model.NewPointer(false)
	}).InitBasic(t)
	return th
}

func TestRecapCreateRejectsBadBodies(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	ch := `["` + th.BasicChannel.Id + `"]`

	status, _, _ := recapDo(t, th, http.MethodPost, "/recaps", "not json")
	assert.Equal(t, http.StatusBadRequest, status)

	status, _, _ = recapDo(t, th, http.MethodPost, "/recaps", `{"title":"t","agent_id":"a"}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, _, _ = recapDo(t, th, http.MethodPost, "/recaps", `{"title":"t","agent_id":"a","channel_ids":[]}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, _, _ = recapDo(t, th, http.MethodPost, "/recaps", `{"agent_id":"a","channel_ids":`+ch+`}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, _, _ = recapDo(t, th, http.MethodPost, "/recaps", `{"title":"t","channel_ids":`+ch+`}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, remaining := recapDoJSON[[]model.Recap](t, th, http.MethodGet, "/recaps")
	require.Equal(t, http.StatusOK, status)
	assert.Empty(t, remaining)
}

func TestRecapCreateSucceedsAndPersists(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	body := `{"title":"My recap","agent_id":"agent1","channel_ids":["` + th.BasicChannel.Id + `"]}`

	status, data, _ := recapDo(t, th, http.MethodPost, "/recaps", body)
	require.Equal(t, http.StatusCreated, status)

	var recap model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &recap))
	assert.NotEmpty(t, recap.Id)
	assert.Equal(t, "My recap", recap.Title)
	assert.Equal(t, th.BasicUser.Id, recap.UserId)
	assert.Equal(t, "agent1", recap.BotID)
	assert.Equal(t, model.RecapStatusPending, recap.Status)

	status, listed := recapDoJSON[[]model.Recap](t, th, http.MethodGet, "/recaps")
	require.Equal(t, http.StatusOK, status)
	require.Len(t, listed, 1)
	assert.Equal(t, recap.Id, listed[0].Id)
	assert.Equal(t, "My recap", listed[0].Title)
	assert.Equal(t, th.BasicUser.Id, listed[0].UserId)
}

func TestRecapCreateRejectsChannelsUserCannotRead(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)

	// Private channel the basic user is not a member of.
	priv := th.CreatePrivateChannel(t)
	appErr := th.App.RemoveUserFromChannel(th.Context, th.BasicUser.Id, th.SystemAdminUser.Id, priv)
	require.Nil(t, appErr)

	status, _, errID := recapDo(t, th, http.MethodPost, "/recaps", `{"title":"t","agent_id":"a","channel_ids":["`+priv.Id+`"]}`)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "app.recap.permission_denied", errID)

	// One unreadable channel rejects the whole request, readable ones included.
	status, _, errID = recapDo(t, th, http.MethodPost, "/recaps",
		`{"title":"t","agent_id":"a","channel_ids":["`+th.BasicChannel.Id+`","`+priv.Id+`"]}`)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "app.recap.permission_denied", errID)

	status, remaining := recapDoJSON[[]model.Recap](t, th, http.MethodGet, "/recaps")
	require.Equal(t, http.StatusOK, status)
	assert.Empty(t, remaining)
}

func TestRecapCreateRejectsInvalidChannelIDs(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)

	for name, ids := range map[string]string{
		"unknown id":      `["` + model.NewId() + `"]`,
		"malformed id":    `["not-a-channel-id"]`,
		"empty id":        `[""]`,
		"valid + unknown": `["` + th.BasicChannel.Id + `","` + model.NewId() + `"]`,
	} {
		t.Run(name, func(t *testing.T) {
			status, _, errID := recapDo(t, th, http.MethodPost, "/recaps", `{"title":"t","agent_id":"a","channel_ids":`+ids+`}`)
			assert.Equal(t, http.StatusForbidden, status)
			assert.Equal(t, "app.recap.permission_denied", errID)
		})
	}

	status, remaining := recapDoJSON[[]model.Recap](t, th, http.MethodGet, "/recaps")
	require.Equal(t, http.StatusOK, status)
	assert.Empty(t, remaining)
}

func recapCreate(t *testing.T, th *TestHelper) model.Recap {
	t.Helper()
	status, data, _ := recapDo(t, th, http.MethodPost, "/recaps", `{"title":"Regen","agent_id":"agent1","channel_ids":["`+th.BasicChannel.Id+`"]}`)
	require.Equal(t, http.StatusCreated, status)
	var recap model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &recap))
	return recap
}

func TestRecapRegenerateResetsStateAndKeepsChannels(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)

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

	status, data, _ := recapDo(t, th, http.MethodPost, "/recaps/"+recap.Id+"/regenerate", "")
	require.Equal(t, http.StatusOK, status)

	var out model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &out))
	assert.Equal(t, recap.Id, out.Id)
	assert.Equal(t, th.BasicUser.Id, out.UserId)
	assert.Equal(t, model.RecapStatusPending, out.Status)
	assert.Zero(t, out.ReadAt)
	assert.Zero(t, out.ViewedAt)
	assert.Zero(t, out.TotalMessageCount)

	stored, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
	assert.Equal(t, model.RecapStatusPending, stored.Status)
	assert.Zero(t, stored.ReadAt)
	assert.Zero(t, stored.ViewedAt)
	assert.Equal(t, "agent1", stored.BotID)

	// Old channel summaries were deleted.
	chans, err := th.App.Srv().Store().Recap().GetRecapChannelsByRecapId(recap.Id)
	require.NoError(t, err)
	assert.Empty(t, chans)
}

func TestRecapRegenerateForbiddenForOtherUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)
	recap.Status = model.RecapStatusCompleted
	recap.ReadAt = 111
	_, err := th.App.Srv().Store().Recap().UpdateRecap(&recap)
	require.NoError(t, err)

	th.LoginBasic2(t)
	status, _, _ := recapDo(t, th, http.MethodPost, "/recaps/"+recap.Id+"/regenerate", "")
	assert.Equal(t, http.StatusForbidden, status)

	stored, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
	assert.Equal(t, model.RecapStatusCompleted, stored.Status)
	assert.EqualValues(t, 111, stored.ReadAt)
}

func TestRecapRegenerateMissingAndInvalidID(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)

	status, _, _ := recapDo(t, th, http.MethodPost, "/recaps/"+model.NewId()+"/regenerate", "")
	assert.Equal(t, http.StatusNotFound, status)

	status, _, _ = recapDo(t, th, http.MethodPost, "/recaps/"+"short"+"/regenerate", "")
	assert.Equal(t, http.StatusBadRequest, status)
}

func TestRecapRegenerateRejectedWhenDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})

	status, _, _ := recapDo(t, th, http.MethodPost, "/recaps/"+recap.Id+"/regenerate", "")
	assert.Equal(t, http.StatusNotImplemented, status)
}

func TestRecapRegeneratePropagatesDailyLimitError(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	// The daily count resets at the user's midnight. If that falls between creating the recap and
	// regenerating it, the count is zero and regeneration correctly succeeds, so skip that run.
	before, limitErr := th.App.GetRecapLimitStatus(th.Context, th.BasicUser.Id)
	require.Nil(t, limitErr)
	recap := recapCreate(t, th)
	recap.Status = model.RecapStatusCompleted
	recap.ReadAt = 111
	_, err := th.App.Srv().Store().Recap().UpdateRecap(&recap)
	require.NoError(t, err)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.MaxRecapsPerDay = model.NewPointer(1)
	})

	status, _, _ := recapDo(t, th, http.MethodPost, "/recaps/"+recap.Id+"/regenerate", "")
	if time.Now().UnixMilli() >= before.Daily.ResetAt {
		t.Skip("the user's day rolled over during the test")
	}
	assert.Equal(t, http.StatusBadRequest, status)

	stored, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
	assert.Equal(t, model.RecapStatusCompleted, stored.Status)
	assert.EqualValues(t, 111, stored.ReadAt)
}

func TestRecapMarkAsReadSetsReadAtAndPersists(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)
	require.Zero(t, recap.ReadAt)

	before := model.GetMillis()
	status, data, _ := recapDo(t, th, http.MethodPost, "/recaps/"+recap.Id+"/read", "")
	require.Equal(t, http.StatusOK, status)

	var out model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &out))
	assert.Equal(t, recap.Id, out.Id)
	assert.Equal(t, th.BasicUser.Id, out.UserId)
	assert.Equal(t, "Regen", out.Title)
	assert.GreaterOrEqual(t, out.ReadAt, before)

	stored, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, stored.ReadAt, before)
	assert.Equal(t, recap.Status, stored.Status)
}

func TestRecapMarkAsReadForbiddenForOtherUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)

	th.LoginBasic2(t)
	status, data, _ := recapDo(t, th, http.MethodPost, "/recaps/"+recap.Id+"/read", "")
	assert.Equal(t, http.StatusForbidden, status)
	assert.Empty(t, data)

	stored, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
	assert.Zero(t, stored.ReadAt)
}

func TestRecapMarkAsReadMissingAndInvalidID(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)

	status, _, _ := recapDo(t, th, http.MethodPost, "/recaps/"+model.NewId()+"/read", "")
	assert.Equal(t, http.StatusNotFound, status)

	status, _, _ = recapDo(t, th, http.MethodPost, "/recaps/"+"short"+"/read", "")
	assert.Equal(t, http.StatusBadRequest, status)
}

func TestRecapMarkAsReadRejectedWhenDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})

	status, _, _ := recapDo(t, th, http.MethodPost, "/recaps/"+recap.Id+"/read", "")
	assert.Equal(t, http.StatusNotImplemented, status)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(true)
	})
	stored, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
	assert.Zero(t, stored.ReadAt)
}

func TestRecapDeleteRemovesOnlyTargetRecap(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	keep := recapCreate(t, th)
	target := recapCreate(t, th)
	require.NoError(t, th.App.Srv().Store().Recap().SaveRecapChannel(&model.RecapChannel{
		Id: model.NewId(), RecapId: target.Id, ChannelId: th.BasicChannel.Id, ChannelName: "c", CreateAt: model.GetMillis(),
	}))

	status, data, _ := recapDo(t, th, http.MethodDelete, "/recaps/"+target.Id, "")
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, data, `"status":"OK"`)

	_, err := th.App.GetRecap(th.Context, target.Id)
	require.Error(t, err)
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, http.StatusNotFound, appErr.StatusCode)

	stored, err := th.App.GetRecap(th.Context, keep.Id)
	require.NoError(t, err)
	assert.Equal(t, keep.Id, stored.Id)

	status, listed := recapDoJSON[[]model.Recap](t, th, http.MethodGet, "/recaps")
	require.Equal(t, http.StatusOK, status)
	require.Len(t, listed, 1)
	assert.Equal(t, keep.Id, listed[0].Id)

	// Deleting again is not found.
	status, _, _ = recapDo(t, th, http.MethodDelete, "/recaps/"+target.Id, "")
	assert.Equal(t, http.StatusNotFound, status)
}

func TestRecapDeleteForbiddenForOtherUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)

	th.LoginBasic2(t)
	status, data, _ := recapDo(t, th, http.MethodDelete, "/recaps/"+recap.Id, "")
	assert.Equal(t, http.StatusForbidden, status)
	assert.Empty(t, data)

	stored, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
	assert.Equal(t, th.BasicUser.Id, stored.UserId)
}

func TestRecapDeleteMissingAndInvalidID(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)

	status, _, _ := recapDo(t, th, http.MethodDelete, "/recaps/"+model.NewId(), "")
	assert.Equal(t, http.StatusNotFound, status)

	status, _, _ = recapDo(t, th, http.MethodDelete, "/recaps/"+"short", "")
	assert.Equal(t, http.StatusBadRequest, status)

	_, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
}

func TestRecapDeleteRejectedWhenDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})

	status, _, _ := recapDo(t, th, http.MethodDelete, "/recaps/"+recap.Id, "")
	assert.Equal(t, http.StatusNotImplemented, status)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(true)
	})
	_, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
}

func recapSetStatus(t *testing.T, th *TestHelper, recap model.Recap, status string, viewedAt int64, deleteAt int64) {
	t.Helper()
	recap.Status = status
	recap.ViewedAt = viewedAt
	recap.DeleteAt = deleteAt
	_, err := th.App.Srv().Store().Recap().UpdateRecap(&recap)
	require.NoError(t, err)
}

func TestRecapMarkViewedMarksOnlyEligibleOwnRecaps(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	completed := recapCreate(t, th)
	failed := recapCreate(t, th)
	pending := recapCreate(t, th)
	already := recapCreate(t, th)
	deleted := recapCreate(t, th)
	recapSetStatus(t, th, completed, model.RecapStatusCompleted, 0, 0)
	recapSetStatus(t, th, failed, model.RecapStatusFailed, 0, 0)
	recapSetStatus(t, th, already, model.RecapStatusCompleted, 12345, 0)
	recapSetStatus(t, th, deleted, model.RecapStatusCompleted, 0, 0)
	require.NoError(t, th.App.Srv().Store().Recap().DeleteRecap(deleted.Id))

	// Another user's completed recap must not be touched.
	th.LoginBasic2(t)
	other := recapCreate(t, th)
	recapSetStatus(t, th, other, model.RecapStatusCompleted, 0, 0)
	th.LoginBasic(t)

	before := model.GetMillis()
	status, viewed := recapDoJSON[map[string][]string](t, th, http.MethodPost, "/recaps/mark_viewed")
	ids := viewed["recap_ids"]
	require.Equal(t, http.StatusOK, status)
	assert.ElementsMatch(t, []string{completed.Id, failed.Id}, ids)

	for _, id := range []string{completed.Id, failed.Id} {
		stored, err := th.App.GetRecap(th.Context, id)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, stored.ViewedAt, before)
	}
	p, err := th.App.GetRecap(th.Context, pending.Id)
	require.NoError(t, err)
	assert.Zero(t, p.ViewedAt)
	a, err := th.App.GetRecap(th.Context, already.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 12345, a.ViewedAt)

	o, err := th.App.Srv().Store().Recap().GetRecap(other.Id)
	require.NoError(t, err)
	assert.Zero(t, o.ViewedAt)
	assert.NotContains(t, ids, deleted.Id)

	// Second call has nothing left to mark.
	status, viewed = recapDoJSON[map[string][]string](t, th, http.MethodPost, "/recaps/mark_viewed")
	ids = viewed["recap_ids"]
	require.Equal(t, http.StatusOK, status)
	assert.Empty(t, ids)
}

func TestRecapMarkViewedNoRecapsReturnsOK(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	status, viewed := recapDoJSON[map[string][]string](t, th, http.MethodPost, "/recaps/mark_viewed")
	ids := viewed["recap_ids"]
	assert.Equal(t, http.StatusOK, status)
	assert.Empty(t, ids)
}

func TestRecapGetReturnsOwnRecapWithChannels(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)
	other := recapCreate(t, th)
	require.NoError(t, th.App.Srv().Store().Recap().SaveRecapChannel(&model.RecapChannel{
		Id: model.NewId(), RecapId: recap.Id, ChannelId: th.BasicChannel.Id, ChannelName: "chan-x", CreateAt: model.GetMillis(),
	}))

	status, data, _ := recapDo(t, th, http.MethodGet, "/recaps/"+recap.Id, "")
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

func TestRecapGetForbiddenForOtherUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)

	th.LoginBasic2(t)
	status, data, _ := recapDo(t, th, http.MethodGet, "/recaps/"+recap.Id, "")
	assert.Equal(t, http.StatusForbidden, status)
	assert.Empty(t, data)

	th.LoginBasic(t)
	status, _, _ = recapDo(t, th, http.MethodGet, "/recaps/"+recap.Id, "")
	assert.Equal(t, http.StatusOK, status)
}

func TestRecapGetMissingDeletedAndInvalidID(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)

	status, data, _ := recapDo(t, th, http.MethodGet, "/recaps/"+model.NewId(), "")
	assert.Equal(t, http.StatusNotFound, status)
	assert.Empty(t, data)

	status, _, _ = recapDo(t, th, http.MethodGet, "/recaps/"+"short", "")
	assert.Equal(t, http.StatusBadRequest, status)

	require.NoError(t, th.App.Srv().Store().Recap().DeleteRecap(recap.Id))
	status, _, _ = recapDo(t, th, http.MethodGet, "/recaps/"+recap.Id, "")
	assert.Equal(t, http.StatusNotFound, status)
}

func TestRecapGetRejectedWhenDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	status, data, _ := recapDo(t, th, http.MethodGet, "/recaps/"+recap.Id, "")
	assert.Equal(t, http.StatusNotImplemented, status)
	assert.Empty(t, data)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(true)
	})
	status, _, _ = recapDo(t, th, http.MethodGet, "/recaps/"+recap.Id, "")
	assert.Equal(t, http.StatusOK, status)
}

func TestRecapMarkViewedRejectedWhenDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)
	recapSetStatus(t, th, recap, model.RecapStatusCompleted, 0, 0)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})

	resp, err := th.Client.DoAPIPost(context.Background(), "/recaps/mark_viewed", "")
	if resp != nil {
		defer resp.Body.Close()
	}
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)

	stored, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)
	assert.Zero(t, stored.ViewedAt)
}

func TestRecapLimitStatusReportsLimitsAndDailyUsage(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.MaxRecapsPerDay = model.NewPointer(7)
	})

	before := model.GetMillis()
	status, out := recapDoJSON[model.RecapLimitStatus](t, th, http.MethodGet, "/recaps/limit_status")
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, 7, out.Daily.Limit)
	assert.Equal(t, 7, out.EffectiveLimits.MaxRecapsPerDay)
	assert.Equal(t, 0, out.Daily.Used)
	assert.False(t, out.Cooldown.IsActive)

	// ResetAt is the next local midnight of the user: after now, at most a day
	// (plus a DST hour) away, and exactly on a midnight boundary.
	loc := th.BasicUser.GetTimezoneLocation()
	reset := time.UnixMilli(out.Daily.ResetAt).In(loc)
	assert.Greater(t, out.Daily.ResetAt, before)
	assert.LessOrEqual(t, out.Daily.ResetAt, model.GetMillis()+25*time.Hour.Milliseconds())
	assert.Zero(t, reset.Hour()+reset.Minute()+reset.Second())

	first := recapCreate(t, th)
	second := recapCreate(t, th)
	skipped := recapCreate(t, th)
	recapSetStatus(t, th, skipped, model.RecapStatusSkipped, 0, 0)

	// Another user's recap must not count toward this user's usage.
	th.LoginBasic2(t)
	recapCreate(t, th)
	th.LoginBasic(t)

	status, out = recapDoJSON[model.RecapLimitStatus](t, th, http.MethodGet, "/recaps/limit_status")
	require.Equal(t, http.StatusOK, status)
	// Expected usage is derived from the day window the response reports, so a
	// test run that crosses midnight still counts the right recaps.
	dayStart := time.UnixMilli(out.Daily.ResetAt).In(loc).AddDate(0, 0, -1).UnixMilli()
	expectedUsed := 0
	for _, r := range []model.Recap{first, second} {
		if r.CreateAt >= dayStart {
			expectedUsed++
		}
	}
	assert.Equal(t, expectedUsed, out.Daily.Used)
	assert.Equal(t, 7, out.Daily.Limit)
	assert.False(t, out.Cooldown.IsActive)
	assert.Zero(t, out.Cooldown.AvailableAt)
	assert.Zero(t, out.Cooldown.RetryAfterSeconds)
}

func TestRecapLimitStatusCooldownActiveAfterCompletedManualRecap(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	recap := recapCreate(t, th)

	// Pending recaps do not trigger cooldown even when cooldown is configured.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.CooldownMinutes = model.NewPointer(30)
	})
	status, out := recapDoJSON[model.RecapLimitStatus](t, th, http.MethodGet, "/recaps/limit_status")
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, 30, out.EffectiveLimits.CooldownMinutes)
	assert.False(t, out.Cooldown.IsActive)

	recapSetStatus(t, th, recap, model.RecapStatusCompleted, 0, 0)
	stored, err := th.App.GetRecap(th.Context, recap.Id)
	require.NoError(t, err)

	beforeCall := model.GetMillis()
	status, out = recapDoJSON[model.RecapLimitStatus](t, th, http.MethodGet, "/recaps/limit_status")
	afterCall := model.GetMillis()
	require.Equal(t, http.StatusOK, status)
	assert.True(t, out.Cooldown.IsActive)
	assert.Equal(t, stored.CreateAt+30*60*1000, out.Cooldown.AvailableAt)
	// The server computed the remainder at some instant between the two readings.
	assert.GreaterOrEqual(t, out.Cooldown.RetryAfterSeconds, int((out.Cooldown.AvailableAt-afterCall)/1000))
	assert.LessOrEqual(t, out.Cooldown.RetryAfterSeconds, int((out.Cooldown.AvailableAt-beforeCall)/1000))
	// The recap counts toward usage unless the user's local day rolled over mid-test.
	dayStart := time.UnixMilli(out.Daily.ResetAt).In(th.BasicUser.GetTimezoneLocation()).AddDate(0, 0, -1).UnixMilli()
	if stored.CreateAt >= dayStart {
		assert.Equal(t, 1, out.Daily.Used)
	} else {
		assert.Equal(t, 0, out.Daily.Used)
	}

	// Cooldown disabled -> inactive even with a completed recap.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.CooldownMinutes = model.NewPointer(0)
	})
	status, out = recapDoJSON[model.RecapLimitStatus](t, th, http.MethodGet, "/recaps/limit_status")
	require.Equal(t, http.StatusOK, status)
	assert.False(t, out.Cooldown.IsActive)
	assert.Zero(t, out.Cooldown.AvailableAt)

	// Cooldown already elapsed -> inactive.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.CooldownMinutes = model.NewPointer(1)
	})
	// CreateAt is not updatable, so retire the recent recap and insert an old completed one.
	recapSetStatus(t, th, *stored, model.RecapStatusFailed, 0, 0)
	old := *stored
	old.Id = model.NewId()
	old.Status = model.RecapStatusCompleted
	old.CreateAt = model.GetMillis() - 5*60*1000
	_, err = th.App.Srv().Store().Recap().SaveRecap(&old)
	require.NoError(t, err)
	status, out = recapDoJSON[model.RecapLimitStatus](t, th, http.MethodGet, "/recaps/limit_status")
	require.Equal(t, http.StatusOK, status)
	assert.False(t, out.Cooldown.IsActive)
	assert.Zero(t, out.Cooldown.RetryAfterSeconds)

	// Another user's completed recap does not put this user in cooldown.
	th.LoginBasic2(t)
	status, out = recapDoJSON[model.RecapLimitStatus](t, th, http.MethodGet, "/recaps/limit_status")
	require.Equal(t, http.StatusOK, status)
	assert.False(t, out.Cooldown.IsActive)
	assert.Equal(t, 0, out.Daily.Used)
}

func TestRecapLimitStatusRejectedWhenDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	status, out := recapDoJSON[model.RecapLimitStatus](t, th, http.MethodGet, "/recaps/limit_status")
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

func TestRecapLimitStatusWriteFailureIsLoggedNotReturned(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)

	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id}),
		Logger:     th.TestLogger,
	}
	w := &failingRecapWriter{header: http.Header{}}
	getRecapLimitStatus(c, w, nil)

	assert.Nil(t, c.Err)
	assert.Equal(t, 1, w.writes)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error writing response")
}

func TestRecapLimitStatusSuccessWritesJSONWithoutWarning(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.MaxRecapsPerDay = model.NewPointer(9)
	})

	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id}),
		Logger:     th.TestLogger,
	}
	rec := httptest.NewRecorder()
	getRecapLimitStatus(c, rec, nil)

	require.Nil(t, c.Err)
	var out model.RecapLimitStatus
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.Equal(t, 9, out.Daily.Limit)
	assert.Equal(t, 0, out.Daily.Used)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Error writing response")
}

func TestRecapLimitStatusDisabledErrorComesFromHandlerGate(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})

	c := &Context{
		App:        th.App,
		AppContext: th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id}),
		Logger:     th.TestLogger,
	}
	rec := httptest.NewRecorder()
	getRecapLimitStatus(c, rec, nil)

	require.NotNil(t, c.Err)
	assert.Equal(t, http.StatusNotImplemented, c.Err.StatusCode)
	assert.Equal(t, "requireRecapsEnabled", c.Err.Where)
	assert.Equal(t, "api.recap.disabled.app_error", c.Err.Id)
	assert.Zero(t, rec.Body.Len())
}

func TestRecapLimitStatusRequiresSession(t *testing.T) {
	mainHelper.Parallel(t)
	th := recapSetup(t)
	_, err := th.Client.Logout(context.Background())
	require.NoError(t, err)
	status, _ := recapDoJSON[model.RecapLimitStatus](t, th, http.MethodGet, "/recaps/limit_status")
	assert.Equal(t, http.StatusUnauthorized, status)
}
