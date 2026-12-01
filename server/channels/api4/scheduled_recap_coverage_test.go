// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func setupHCRecapTH(t *testing.T) *TestHelper {
	t.Helper()
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "true")
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.Enable = model.NewPointer(true)
	})
	return th
}

func hcSeedScheduledRecap(t *testing.T, th *TestHelper, userID string) *model.ScheduledRecap {
	t.Helper()
	now := model.GetMillis()
	sr := &model.ScheduledRecap{
		Id:          model.NewId(),
		UserId:      userID,
		Title:       "Seeded Recap",
		DaysOfWeek:  model.EveryDay,
		TimeOfDay:   "09:00",
		TimePeriod:  model.TimePeriodLast24h,
		ChannelMode: model.ChannelModeSpecific,
		ChannelIds:  []string{th.BasicChannel.Id},
		AgentId:     "test-agent",
		Timezone:    "America/New_York",
		IsRecurring: true,
		Enabled:     true,
		CreateAt:    now,
		UpdateAt:    now,
		NextRunAt:   now + 3600000,
		RunCount:    3,
		LastRunAt:   now - 1000,
	}
	saved, err := th.App.Srv().Store().ScheduledRecap().Save(sr)
	require.NoError(t, err)
	return saved
}

func hcErrID(t *testing.T, err error) string {
	t.Helper()
	var appErr *model.AppError
	require.True(t, errors.As(err, &appErr), "expected AppError, got %v", err)
	return appErr.Id
}

func TestHC_ScheduledRecapOwnershipOwnerAllowed(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	ctx := context.Background()

	resp, err := th.Client.DoAPIGet(ctx, "/scheduled_recaps/"+sr.Id, "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var got model.ScheduledRecap
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Equal(t, sr.Id, got.Id)
	assert.Equal(t, th.BasicUser.Id, got.UserId)
	assert.Equal(t, "Seeded Recap", got.Title)
}

func TestHC_ScheduledRecapOwnershipNotFound(t *testing.T) {
	th := setupHCRecapTH(t)
	ctx := context.Background()

	resp, err := th.Client.DoAPIGet(ctx, "/scheduled_recaps/"+model.NewId(), "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "app.scheduled_recap.get.app_error", hcErrID(t, err))
}

func TestHC_ScheduledRecapOwnershipForeignRecapForbidden(t *testing.T) {
	th := setupHCRecapTH(t)
	ctx := context.Background()
	// Recap owned by the admin; BasicUser (th.Client) is not the owner.
	sr := hcSeedScheduledRecap(t, th, th.SystemAdminUser.Id)

	check := func(name, method, path, body string) {
		t.Run(name, func(t *testing.T) {
			var resp *http.Response
			var err error
			switch method {
			case http.MethodGet:
				resp, err = th.Client.DoAPIGet(ctx, path, "")
			case http.MethodPut:
				resp, err = th.Client.DoAPIPut(ctx, path, body)
			case http.MethodDelete:
				resp, err = th.Client.DoAPIDelete(ctx, path)
			case http.MethodPost:
				resp, err = th.Client.DoAPIPost(ctx, path, body)
			}
			require.Error(t, err)
			defer resp.Body.Close()
			assert.Equal(t, http.StatusForbidden, resp.StatusCode)
			assert.Equal(t, "api.scheduled_recap.permission_denied", hcErrID(t, err))
		})
	}

	base := "/scheduled_recaps/" + sr.Id
	check("get", http.MethodGet, base, "")
	check("update", http.MethodPut, base, `{"title":"Hijacked","days_of_week":127,"time_of_day":"09:00","timezone":"UTC","time_period":"last_24h","channel_mode":"specific","agent_id":"x"}`)
	check("delete", http.MethodDelete, base, "")
	check("pause", http.MethodPost, base+"/pause", "")
	check("resume", http.MethodPost, base+"/resume", "")

	// Nothing may have changed.
	after, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.Equal(t, "Seeded Recap", after.Title)
	assert.True(t, after.Enabled)
	assert.Equal(t, int64(0), after.DeleteAt)
}

func TestHC_ScheduledRecapOwnershipOwnerMutations(t *testing.T) {
	th := setupHCRecapTH(t)
	ctx := context.Background()
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	base := "/scheduled_recaps/" + sr.Id

	// Pause
	resp, err := th.Client.DoAPIPost(ctx, base+"/pause", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var paused model.ScheduledRecap
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&paused))
	assert.False(t, paused.Enabled)

	// Resume
	resp2, err := th.Client.DoAPIPost(ctx, base+"/resume", "")
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)
	var resumed model.ScheduledRecap
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&resumed))
	assert.True(t, resumed.Enabled)

	// Update: immutable fields are preserved even if the client tries to set them.
	body := `{"title":"Renamed","days_of_week":127,"time_of_day":"10:00","timezone":"America/New_York","time_period":"last_24h","channel_mode":"specific","channel_ids":["` + th.BasicChannel.Id + `"],"agent_id":"test-agent","is_recurring":true,"user_id":"` + th.SystemAdminUser.Id + `","run_count":99,"last_run_at":5,"create_at":7,"enabled":false}`
	resp3, err := th.Client.DoAPIPut(ctx, base, body)
	require.NoError(t, err)
	defer resp3.Body.Close()
	require.Equal(t, http.StatusOK, resp3.StatusCode)
	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.Equal(t, "Renamed", stored.Title)
	assert.Equal(t, th.BasicUser.Id, stored.UserId)
	assert.EqualValues(t, 3, stored.RunCount)
	assert.Equal(t, sr.LastRunAt, stored.LastRunAt)
	assert.Equal(t, sr.CreateAt, stored.CreateAt)
	assert.True(t, stored.Enabled)

	// Delete, then the recap is gone (404, not 403).
	resp4, err := th.Client.DoAPIDelete(ctx, base)
	require.NoError(t, err)
	defer resp4.Body.Close()
	require.Equal(t, http.StatusOK, resp4.StatusCode)

	resp5, err := th.Client.DoAPIGet(ctx, base, "")
	require.Error(t, err)
	defer resp5.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp5.StatusCode)
}

func TestHC_ScheduledRecapValidationAndDisabled(t *testing.T) {
	th := setupHCRecapTH(t)
	ctx := context.Background()

	resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", `{"title":""}`)
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	resp2, err := th.Client.DoAPIGet(ctx, "/scheduled_recaps/"+sr.Id, "")
	require.Error(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusNotImplemented, resp2.StatusCode)
}

func hcCreateBody(th *TestHelper, mutate func(m map[string]any)) string {
	m := map[string]any{
		"title":        "Created Recap",
		"days_of_week": 127,
		"time_of_day":  "09:00",
		"timezone":     "America/New_York",
		"time_period":  "last_24h",
		"channel_mode": "specific",
		"channel_ids":  []string{th.BasicChannel.Id},
		"agent_id":     "test-agent",
		"is_recurring": true,
	}
	if mutate != nil {
		mutate(m)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestHC_CreateScheduledRecapSuccess(t *testing.T) {
	th := setupHCRecapTH(t)
	ctx := context.Background()

	body := hcCreateBody(th, func(m map[string]any) {
		m["enabled"] = false
		m["user_id"] = th.SystemAdminUser.Id
	})
	resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", body)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var got model.ScheduledRecap
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.NotEmpty(t, got.Id)
	assert.Equal(t, "Created Recap", got.Title)
	assert.Equal(t, "test-agent", got.AgentId)
	assert.Equal(t, th.BasicUser.Id, got.UserId)
	assert.True(t, got.Enabled)
	assert.Greater(t, got.NextRunAt, model.GetMillis())

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(got.Id)
	require.NoError(t, err)
	assert.Equal(t, th.BasicUser.Id, stored.UserId)
	assert.True(t, stored.Enabled)
	assert.Equal(t, "Created Recap", stored.Title)
}

func TestHC_CreateScheduledRecapInvalidBody(t *testing.T) {
	th := setupHCRecapTH(t)
	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps", `{not json`)
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHC_CreateScheduledRecapMissingRequiredFields(t *testing.T) {
	th := setupHCRecapTH(t)
	ctx := context.Background()

	for _, field := range []string{"title", "days_of_week", "time_of_day", "timezone", "time_period", "channel_mode", "agent_id"} {
		t.Run(field, func(t *testing.T) {
			body := hcCreateBody(th, func(m map[string]any) { delete(m, field) })
			resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", body)
			require.Error(t, err)
			defer resp.Body.Close()
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
			assert.Contains(t, err.Error(), field)
		})
	}

	list, err := th.App.Srv().Store().ScheduledRecap().GetForUser(th.BasicUser.Id, 0, 100)
	require.NoError(t, err)
	assert.Empty(t, list)
}

func TestHC_CreateScheduledRecapDisabledFeature(t *testing.T) {
	th := setupHCRecapTH(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps", hcCreateBody(th, nil))
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)
}

func TestHC_CreateScheduledRecapAppErrorPropagates(t *testing.T) {
	th := setupHCRecapTH(t)
	body := hcCreateBody(th, func(m map[string]any) { m["time_of_day"] = "99:99" })
	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps", body)
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func hcListRecaps(t *testing.T, th *TestHelper, query string) []*model.ScheduledRecap {
	t.Helper()
	resp, err := th.Client.DoAPIGet(context.Background(), "/scheduled_recaps"+query, "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var got []*model.ScheduledRecap
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	return got
}

func TestHC_GetScheduledRecapsListsOnlyOwnNonDeleted(t *testing.T) {
	th := setupHCRecapTH(t)
	mine1 := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	mine2 := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	deleted := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	hcSeedScheduledRecap(t, th, th.SystemAdminUser.Id)
	require.NoError(t, th.App.Srv().Store().ScheduledRecap().Delete(deleted.Id))

	got := hcListRecaps(t, th, "")
	require.Len(t, got, 2)
	assert.ElementsMatch(t, []string{mine1.Id, mine2.Id}, []string{got[0].Id, got[1].Id})
	for _, r := range got {
		assert.Equal(t, th.BasicUser.Id, r.UserId)
		assert.Equal(t, "Seeded Recap", r.Title)
	}
}

func TestHC_GetScheduledRecapsEmptyReturnsEmptyArray(t *testing.T) {
	th := setupHCRecapTH(t)
	hcSeedScheduledRecap(t, th, th.SystemAdminUser.Id)

	resp, err := th.Client.DoAPIGet(context.Background(), "/scheduled_recaps", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var raw json.RawMessage
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&raw))
	assert.JSONEq(t, "[]", string(raw))
}

func TestHC_GetScheduledRecapsPagination(t *testing.T) {
	th := setupHCRecapTH(t)
	all := map[string]bool{}
	for range 3 {
		all[hcSeedScheduledRecap(t, th, th.BasicUser.Id).Id] = true
	}

	p0 := hcListRecaps(t, th, "?page=0&per_page=2")
	p1 := hcListRecaps(t, th, "?page=1&per_page=2")
	p2 := hcListRecaps(t, th, "?page=2&per_page=2")
	require.Len(t, p0, 2)
	require.Len(t, p1, 1)
	assert.Empty(t, p2)

	seen := map[string]bool{}
	for _, r := range append(p0, p1...) {
		assert.False(t, seen[r.Id], "duplicate across pages")
		seen[r.Id] = true
	}
	assert.Equal(t, all, seen)
}

func TestHC_GetScheduledRecapsDisabledFeature(t *testing.T) {
	th := setupHCRecapTH(t)
	hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	resp, err := th.Client.DoAPIGet(context.Background(), "/scheduled_recaps", "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)
}

func hcUpdateBody(th *TestHelper, mutate func(m map[string]any)) string {
	m := map[string]any{
		"title":        "Updated Recap",
		"days_of_week": 127,
		"time_of_day":  "10:30",
		"timezone":     "America/New_York",
		"time_period":  "last_24h",
		"channel_mode": "specific",
		"channel_ids":  []string{th.BasicChannel.Id},
		"agent_id":     "test-agent",
		"is_recurring": true,
	}
	if mutate != nil {
		mutate(m)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestHC_UpdateScheduledRecapResponseAndImmutableFields(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)

	body := hcUpdateBody(th, func(m map[string]any) {
		m["id"] = model.NewId() // must be overridden by URL param
		m["user_id"] = th.SystemAdminUser.Id
		m["run_count"] = 99
		m["last_run_at"] = 5
		m["create_at"] = 7
		m["enabled"] = false
	})
	resp, err := th.Client.DoAPIPut(context.Background(), "/scheduled_recaps/"+sr.Id, body)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var got model.ScheduledRecap
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Equal(t, sr.Id, got.Id)
	assert.Equal(t, "Updated Recap", got.Title)
	assert.Equal(t, "10:30", got.TimeOfDay)
	assert.Equal(t, th.BasicUser.Id, got.UserId)
	assert.EqualValues(t, 3, got.RunCount)
	assert.Equal(t, sr.LastRunAt, got.LastRunAt)
	assert.Equal(t, sr.CreateAt, got.CreateAt)
	assert.True(t, got.Enabled)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.Equal(t, "Updated Recap", stored.Title)
	assert.Equal(t, "10:30", stored.TimeOfDay)
	assert.Equal(t, th.BasicUser.Id, stored.UserId)
	assert.True(t, stored.Enabled)
}

func TestHC_UpdateScheduledRecapPreservesPausedState(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	ctx := context.Background()

	resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/pause", "")
	require.NoError(t, err)
	resp.Body.Close()

	resp2, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+sr.Id, hcUpdateBody(th, func(m map[string]any) { m["enabled"] = true }))
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.False(t, stored.Enabled)
	assert.Equal(t, "Updated Recap", stored.Title)
}

func TestHC_UpdateScheduledRecapDisabledFeature(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	resp, err := th.Client.DoAPIPut(context.Background(), "/scheduled_recaps/"+sr.Id, hcUpdateBody(th, nil))
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.Equal(t, "Seeded Recap", stored.Title)
}

func TestHC_UpdateScheduledRecapInvalidIdAndBody(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	ctx := context.Background()

	resp, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/bad", hcUpdateBody(th, nil))
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	resp2, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+sr.Id, `{not json`)
	require.Error(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp2.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.Equal(t, "Seeded Recap", stored.Title)
}

func TestHC_UpdateScheduledRecapNotFound(t *testing.T) {
	th := setupHCRecapTH(t)
	resp, err := th.Client.DoAPIPut(context.Background(), "/scheduled_recaps/"+model.NewId(), hcUpdateBody(th, nil))
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "app.scheduled_recap.get.app_error", hcErrID(t, err))
}

func TestHC_UpdateScheduledRecapAppErrorPropagates(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)

	resp, err := th.Client.DoAPIPut(context.Background(), "/scheduled_recaps/"+sr.Id, hcUpdateBody(th, func(m map[string]any) { m["time_of_day"] = "99:99" }))
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.Equal(t, "Seeded Recap", stored.Title)
	assert.Equal(t, "09:00", stored.TimeOfDay)
}

func TestHC_UpdateScheduledRecapDeletedIsNotFound(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	require.NoError(t, th.App.Srv().Store().ScheduledRecap().Delete(sr.Id))

	resp, err := th.Client.DoAPIPut(context.Background(), "/scheduled_recaps/"+sr.Id, hcUpdateBody(th, nil))
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestHC_PauseScheduledRecapSuccessResponseAndState(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)

	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/"+sr.Id+"/pause", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var got model.ScheduledRecap
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Equal(t, sr.Id, got.Id)
	assert.Equal(t, th.BasicUser.Id, got.UserId)
	assert.Equal(t, "Seeded Recap", got.Title)
	assert.False(t, got.Enabled)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.False(t, stored.Enabled)
	assert.Equal(t, int64(0), stored.DeleteAt)
	assert.Equal(t, "Seeded Recap", stored.Title)
	assert.EqualValues(t, 3, stored.RunCount)
}

func TestHC_PauseScheduledRecapForeignDoesNotPause(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.SystemAdminUser.Id)

	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/"+sr.Id+"/pause", "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, "api.scheduled_recap.permission_denied", hcErrID(t, err))

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.True(t, stored.Enabled)
}

func TestHC_PauseScheduledRecapNotFoundAndDeleted(t *testing.T) {
	th := setupHCRecapTH(t)
	ctx := context.Background()

	resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+model.NewId()+"/pause", "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "app.scheduled_recap.get.app_error", hcErrID(t, err))

	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	require.NoError(t, th.App.Srv().Store().ScheduledRecap().Delete(sr.Id))
	resp2, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/pause", "")
	require.Error(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp2.StatusCode)
}

func TestHC_PauseScheduledRecapInvalidId(t *testing.T) {
	th := setupHCRecapTH(t)
	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/bad/pause", "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHC_PauseScheduledRecapDisabledFeature(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/"+sr.Id+"/pause", "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.True(t, stored.Enabled)
}

func TestHC_PauseScheduledRecapRequiresSession(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	_, err := th.Client.Logout(context.Background())
	require.NoError(t, err)
	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/"+sr.Id+"/pause", "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.True(t, stored.Enabled)
}

func TestHC_ResumeScheduledRecapSuccessResponseAndState(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	ctx := context.Background()
	base := "/scheduled_recaps/" + sr.Id

	// Pause, then force a stale NextRunAt so resume must recompute it.
	resp, err := th.Client.DoAPIPost(ctx, base+"/pause", "")
	require.NoError(t, err)
	resp.Body.Close()
	paused, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	require.False(t, paused.Enabled)
	paused.NextRunAt = 1
	_, err = th.App.Srv().Store().ScheduledRecap().Update(paused)
	require.NoError(t, err)

	before := model.GetMillis()
	resp2, err := th.Client.DoAPIPost(ctx, base+"/resume", "")
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)

	var got model.ScheduledRecap
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&got))
	assert.Equal(t, sr.Id, got.Id)
	assert.Equal(t, th.BasicUser.Id, got.UserId)
	assert.Equal(t, "Seeded Recap", got.Title)
	assert.True(t, got.Enabled)
	assert.Greater(t, got.NextRunAt, before)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.True(t, stored.Enabled)
	assert.Equal(t, got.NextRunAt, stored.NextRunAt)
	assert.Equal(t, int64(0), stored.DeleteAt)
	assert.Equal(t, "Seeded Recap", stored.Title)
	assert.EqualValues(t, 3, stored.RunCount)
}

func TestHC_ResumeScheduledRecapForeignDoesNotResume(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.SystemAdminUser.Id)
	ctx := context.Background()
	base := "/scheduled_recaps/" + sr.Id

	// Admin pauses their own recap.
	resp, err := th.SystemAdminClient.DoAPIPost(ctx, base+"/pause", "")
	require.NoError(t, err)
	resp.Body.Close()

	resp2, err := th.Client.DoAPIPost(ctx, base+"/resume", "")
	require.Error(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp2.StatusCode)
	assert.Equal(t, "api.scheduled_recap.permission_denied", hcErrID(t, err))

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.False(t, stored.Enabled)
}

func TestHC_ResumeScheduledRecapNotFoundAndDeleted(t *testing.T) {
	th := setupHCRecapTH(t)
	ctx := context.Background()

	resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+model.NewId()+"/resume", "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "app.scheduled_recap.get.app_error", hcErrID(t, err))

	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	require.NoError(t, th.App.Srv().Store().ScheduledRecap().Delete(sr.Id))
	resp2, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/resume", "")
	require.Error(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp2.StatusCode)
}

func TestHC_ResumeScheduledRecapInvalidId(t *testing.T) {
	th := setupHCRecapTH(t)
	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/bad/resume", "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHC_ResumeScheduledRecapDisabledFeature(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/"+sr.Id+"/pause", "")
	require.NoError(t, err)
	resp.Body.Close()
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	resp2, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/"+sr.Id+"/resume", "")
	require.Error(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusNotImplemented, resp2.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.False(t, stored.Enabled)
}

func TestHC_ResumeScheduledRecapRequiresSession(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	resp, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/"+sr.Id+"/pause", "")
	require.NoError(t, err)
	resp.Body.Close()
	_, err = th.Client.Logout(context.Background())
	require.NoError(t, err)
	resp2, err := th.Client.DoAPIPost(context.Background(), "/scheduled_recaps/"+sr.Id+"/resume", "")
	require.Error(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp2.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.False(t, stored.Enabled)
}

func TestHC_DeleteScheduledRecapSuccessSoftDeletesOnlyTarget(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	other := hcSeedScheduledRecap(t, th, th.BasicUser.Id)

	resp, err := th.Client.DoAPIDelete(context.Background(), "/scheduled_recaps/"+sr.Id)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var status map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&status))
	assert.Equal(t, model.StatusOk, status["status"])

	_, err = th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.Error(t, err)

	kept, err := th.App.Srv().Store().ScheduledRecap().Get(other.Id)
	require.NoError(t, err)
	assert.Equal(t, int64(0), kept.DeleteAt)
	assert.True(t, kept.Enabled)

	got := hcListRecaps(t, th, "")
	require.Len(t, got, 1)
	assert.Equal(t, other.Id, got[0].Id)
}

func TestHC_DeleteScheduledRecapForeignForbiddenKeepsRecap(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.SystemAdminUser.Id)

	resp, err := th.Client.DoAPIDelete(context.Background(), "/scheduled_recaps/"+sr.Id)
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, "api.scheduled_recap.permission_denied", hcErrID(t, err))

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.Equal(t, int64(0), stored.DeleteAt)
	assert.Equal(t, th.SystemAdminUser.Id, stored.UserId)
}

func TestHC_DeleteScheduledRecapNotFoundAndAlreadyDeleted(t *testing.T) {
	th := setupHCRecapTH(t)
	ctx := context.Background()

	resp, err := th.Client.DoAPIDelete(ctx, "/scheduled_recaps/"+model.NewId())
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "app.scheduled_recap.get.app_error", hcErrID(t, err))

	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	resp2, err := th.Client.DoAPIDelete(ctx, "/scheduled_recaps/"+sr.Id)
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)

	resp3, err := th.Client.DoAPIDelete(ctx, "/scheduled_recaps/"+sr.Id)
	require.Error(t, err)
	defer resp3.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp3.StatusCode)
}

func TestHC_DeleteScheduledRecapInvalidId(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)

	resp, err := th.Client.DoAPIDelete(context.Background(), "/scheduled_recaps/bad")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	_, err = th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
}

func TestHC_DeleteScheduledRecapDisabledFeature(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})

	resp, err := th.Client.DoAPIDelete(context.Background(), "/scheduled_recaps/"+sr.Id)
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.Equal(t, int64(0), stored.DeleteAt)
}

func TestHC_DeleteScheduledRecapRequiresSession(t *testing.T) {
	th := setupHCRecapTH(t)
	sr := hcSeedScheduledRecap(t, th, th.BasicUser.Id)
	_, err := th.Client.Logout(context.Background())
	require.NoError(t, err)

	resp, err := th.Client.DoAPIDelete(context.Background(), "/scheduled_recaps/"+sr.Id)
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	stored, err := th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
	require.NoError(t, err)
	assert.Equal(t, int64(0), stored.DeleteAt)
}

func TestHC_GetScheduledRecapsRequiresSession(t *testing.T) {
	th := setupHCRecapTH(t)
	_, err := th.Client.Logout(context.Background())
	require.NoError(t, err)
	resp, err := th.Client.DoAPIGet(context.Background(), "/scheduled_recaps", "")
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}
