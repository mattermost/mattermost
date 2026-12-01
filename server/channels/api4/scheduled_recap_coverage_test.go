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
