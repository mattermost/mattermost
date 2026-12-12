// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// scheduledRecapSeedSeq makes the CreateAt of every seeded recap unique, so
// the store's "ORDER BY CreateAt DESC" (which has no tie-breaker) is stable.
var scheduledRecapSeedSeq atomic.Int64

// setupScheduledRecapTH builds a server with the AI recaps feature flag and
// setting enabled. The flag is set through the startup config rather than the
// environment (UpdateConfig cannot change feature flags on a running server),
// so the test can run in parallel with other tests.
func setupScheduledRecapTH(t *testing.T) *TestHelper {
	t.Helper()
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = true
		cfg.AIRecapSettings.Enable = model.NewPointer(true)
	}).InitBasic(t)
	return th
}

// disableScheduledRecaps turns the feature off for the rest of the (sub)test.
func disableScheduledRecaps(t *testing.T, th *TestHelper) {
	t.Helper()
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.Enable = model.NewPointer(false)
	})
	t.Cleanup(func() {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AIRecapSettings.Enable = model.NewPointer(true)
		})
	})
}

// seedScheduledRecap stores a recap for userID. Without createAt it gets a
// unique one, so the store's ordering stays stable.
func seedScheduledRecap(t *testing.T, th *TestHelper, userID string, createAt ...int64) *model.ScheduledRecap {
	t.Helper()
	at := model.GetMillis() + scheduledRecapSeedSeq.Add(1)
	if len(createAt) > 0 {
		at = createAt[0]
	}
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
		CreateAt:    at,
		UpdateAt:    at,
		NextRunAt:   at + 3600000,
		RunCount:    3,
		LastRunAt:   at - 1000,
	}
	saved, err := th.App.Srv().Store().ScheduledRecap().Save(sr)
	require.NoError(t, err)
	return saved
}

// requireScheduledRecapError asserts a failed API call returned the given HTTP
// status and error id.
func requireScheduledRecapError(t *testing.T, resp *http.Response, err error, status int, errID string) {
	t.Helper()
	require.Error(t, err)
	defer resp.Body.Close()
	assert.Equal(t, status, resp.StatusCode)
	CheckErrorID(t, err, errID)
}

// scheduledRecapBody builds a valid create/update payload; mutate may change it.
func scheduledRecapBody(th *TestHelper, mutate func(m map[string]any)) string {
	m := map[string]any{
		"title":        "Payload Recap",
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

func TestScheduledRecapOwnership(t *testing.T) {
	th := setupScheduledRecapTH(t)
	ctx := context.Background()

	t.Run("owner can get", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)

		resp, err := th.Client.DoAPIGet(ctx, "/scheduled_recaps/"+sr.Id, "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var got model.ScheduledRecap
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, sr.Id, got.Id)
		assert.Equal(t, th.BasicUser.Id, got.UserId)
		assert.Equal(t, "Seeded Recap", got.Title)
	})

	t.Run("unknown id is not found", func(t *testing.T) {
		resp, err := th.Client.DoAPIGet(ctx, "/scheduled_recaps/"+model.NewId(), "")
		requireScheduledRecapError(t, resp, err, http.StatusNotFound, "app.scheduled_recap.get.app_error")
	})

	// forbidden runs every operation as client against a recap owned by owner
	// and checks the recap is untouched afterwards.
	forbidden := func(t *testing.T, client *model.Client4, ownerID string) {
		sr := seedScheduledRecap(t, th, ownerID)
		base := "/scheduled_recaps/" + sr.Id
		update := scheduledRecapBody(th, func(m map[string]any) { m["title"] = "Hijacked" })

		ops := []struct {
			name string
			do   func() (*http.Response, error)
		}{
			{"get", func() (*http.Response, error) { return client.DoAPIGet(ctx, base, "") }},
			{"update", func() (*http.Response, error) { return client.DoAPIPut(ctx, base, update) }},
			{"delete", func() (*http.Response, error) { return client.DoAPIDelete(ctx, base) }},
			{"pause", func() (*http.Response, error) { return client.DoAPIPost(ctx, base+"/pause", "") }},
			{"resume", func() (*http.Response, error) { return client.DoAPIPost(ctx, base+"/resume", "") }},
		}
		for _, op := range ops {
			t.Run(op.name, func(t *testing.T) {
				resp, err := op.do()
				requireScheduledRecapError(t, resp, err, http.StatusForbidden, "api.scheduled_recap.permission_denied")
			})
		}

		after, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "Seeded Recap", after.Title)
		assert.True(t, after.Enabled)
		assert.Equal(t, int64(0), after.DeleteAt)
		assert.Equal(t, ownerID, after.UserId)
	}

	t.Run("other user is forbidden", func(t *testing.T) {
		forbidden(t, th.Client, th.SystemAdminUser.Id)
	})

	// The handlers compare the recap owner with the session user only; there
	// is no system admin override, so an admin gets the same 403.
	t.Run("system admin is forbidden on another user's recap", func(t *testing.T) {
		forbidden(t, th.SystemAdminClient, th.BasicUser.Id)
	})
}

func TestCreateScheduledRecap(t *testing.T) {
	th := setupScheduledRecapTH(t)
	listScheduledRecaps := func(t *testing.T, query string) []*model.ScheduledRecap {
		t.Helper()
		resp, err := th.Client.DoAPIGet(context.Background(), "/scheduled_recaps"+query, "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var got []*model.ScheduledRecap
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		return got
	}
	ctx := context.Background()

	t.Run("success ignores client supplied owner and enabled", func(t *testing.T) {
		body := scheduledRecapBody(th, func(m map[string]any) {
			m["enabled"] = false
			m["user_id"] = th.SystemAdminUser.Id
		})
		before := model.GetMillis()
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", body)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusCreated, resp.StatusCode)

		var got model.ScheduledRecap
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.NotEmpty(t, got.Id)
		assert.Equal(t, "Payload Recap", got.Title)
		assert.Equal(t, "test-agent", got.AgentId)
		assert.Equal(t, th.BasicUser.Id, got.UserId)
		assert.True(t, got.Enabled)
		assert.Greater(t, got.NextRunAt, before)

		stored, appErr := th.App.GetScheduledRecap(th.Context, got.Id)
		require.Nil(t, appErr)
		assert.Equal(t, th.BasicUser.Id, stored.UserId)
		assert.True(t, stored.Enabled)
		assert.Equal(t, "Payload Recap", stored.Title)
	})

	t.Run("malformed body", func(t *testing.T) {
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", `{not json`)
		requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "api.context.invalid_body_param.app_error")
	})

	t.Run("missing required fields", func(t *testing.T) {
		require.NoError(t, th.App.Srv().Store().ScheduledRecap().PermanentDeleteByUser(th.BasicUser.Id))
		for _, field := range []string{"title", "days_of_week", "time_of_day", "timezone", "time_period", "channel_mode", "agent_id"} {
			t.Run(field, func(t *testing.T) {
				body := scheduledRecapBody(th, func(m map[string]any) { delete(m, field) })
				resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", body)
				requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "api.context.invalid_body_param.app_error")
				assert.Contains(t, err.Error(), field)
			})
		}
		list, err := th.App.Srv().Store().ScheduledRecap().GetForUser(th.BasicUser.Id, 0, 100)
		require.NoError(t, err)
		assert.Empty(t, list)
	})

	t.Run("empty title", func(t *testing.T) {
		body := scheduledRecapBody(th, func(m map[string]any) { m["title"] = "" })
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", body)
		requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "api.context.invalid_body_param.app_error")
		assert.Contains(t, err.Error(), "title")
	})

	t.Run("invalid time of day", func(t *testing.T) {
		require.NoError(t, th.App.Srv().Store().ScheduledRecap().PermanentDeleteByUser(th.BasicUser.Id))
		body := scheduledRecapBody(th, func(m map[string]any) { m["time_of_day"] = "99:99" })
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", body)
		requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "model.scheduled_recap.is_valid.time_of_day.app_error")
		assert.Empty(t, listScheduledRecaps(t, ""))
	})

	t.Run("channels the user cannot read are rejected", func(t *testing.T) {
		require.NoError(t, th.App.Srv().Store().ScheduledRecap().PermanentDeleteByUser(th.BasicUser.Id))
		private := th.CreateChannelWithClient(t, th.SystemAdminClient, model.ChannelTypePrivate)

		body := scheduledRecapBody(th, func(m map[string]any) {
			m["channel_ids"] = []string{th.BasicChannel.Id, private.Id}
		})
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", body)
		requireScheduledRecapError(t, resp, err, http.StatusForbidden, "app.recap.permission_denied")
		assert.Empty(t, listScheduledRecaps(t, ""))
	})

	t.Run("feature disabled", func(t *testing.T) {
		disableScheduledRecaps(t, th)
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps", scheduledRecapBody(th, nil))
		requireScheduledRecapError(t, resp, err, http.StatusNotImplemented, "api.recap.disabled.app_error")
	})
}

func TestGetScheduledRecaps(t *testing.T) {
	th := setupScheduledRecapTH(t)
	listScheduledRecaps := func(t *testing.T, query string) []*model.ScheduledRecap {
		t.Helper()
		resp, err := th.Client.DoAPIGet(context.Background(), "/scheduled_recaps"+query, "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var got []*model.ScheduledRecap
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		return got
	}
	ctx := context.Background()

	t.Run("lists only own non-deleted recaps", func(t *testing.T) {
		for _, id := range []string{th.BasicUser.Id, th.SystemAdminUser.Id} {
			require.NoError(t, th.App.Srv().Store().ScheduledRecap().PermanentDeleteByUser(id))
		}
		mine1 := seedScheduledRecap(t, th, th.BasicUser.Id)
		mine2 := seedScheduledRecap(t, th, th.BasicUser.Id)
		deleted := seedScheduledRecap(t, th, th.BasicUser.Id)
		seedScheduledRecap(t, th, th.SystemAdminUser.Id)
		require.NoError(t, th.App.Srv().Store().ScheduledRecap().Delete(deleted.Id))

		got := listScheduledRecaps(t, "")
		require.Len(t, got, 2)
		assert.ElementsMatch(t, []string{mine1.Id, mine2.Id}, []string{got[0].Id, got[1].Id})
		for _, r := range got {
			assert.Equal(t, th.BasicUser.Id, r.UserId)
			assert.Equal(t, "Seeded Recap", r.Title)
		}
	})

	t.Run("empty result is an empty array", func(t *testing.T) {
		for _, id := range []string{th.BasicUser.Id, th.SystemAdminUser.Id} {
			require.NoError(t, th.App.Srv().Store().ScheduledRecap().PermanentDeleteByUser(id))
		}
		seedScheduledRecap(t, th, th.SystemAdminUser.Id)

		resp, err := th.Client.DoAPIGet(ctx, "/scheduled_recaps", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var raw json.RawMessage
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&raw))
		assert.JSONEq(t, "[]", string(raw))
	})

	// The store orders by CreateAt DESC with no tie-breaker, so the rows are
	// seeded with distinct CreateAt values to keep OFFSET paging deterministic.
	t.Run("pagination", func(t *testing.T) {
		require.NoError(t, th.App.Srv().Store().ScheduledRecap().PermanentDeleteByUser(th.BasicUser.Id))
		base := model.GetMillis()
		oldest := seedScheduledRecap(t, th, th.BasicUser.Id, base+1)
		middle := seedScheduledRecap(t, th, th.BasicUser.Id, base+2)
		newest := seedScheduledRecap(t, th, th.BasicUser.Id, base+3)

		ids := func(rs []*model.ScheduledRecap) []string {
			out := make([]string, 0, len(rs))
			for _, r := range rs {
				out = append(out, r.Id)
			}
			return out
		}
		assert.Equal(t, []string{newest.Id, middle.Id}, ids(listScheduledRecaps(t, "?page=0&per_page=2")))
		assert.Equal(t, []string{oldest.Id}, ids(listScheduledRecaps(t, "?page=1&per_page=2")))
		assert.Empty(t, listScheduledRecaps(t, "?page=2&per_page=2"))
	})

	t.Run("feature disabled", func(t *testing.T) {
		seedScheduledRecap(t, th, th.BasicUser.Id)
		disableScheduledRecaps(t, th)
		resp, err := th.Client.DoAPIGet(ctx, "/scheduled_recaps", "")
		requireScheduledRecapError(t, resp, err, http.StatusNotImplemented, "api.recap.disabled.app_error")
	})

	t.Run("requires a session", func(t *testing.T) {
		resp, err := th.CreateClient().DoAPIGet(ctx, "/scheduled_recaps", "")
		requireScheduledRecapError(t, resp, err, http.StatusUnauthorized, "api.context.session_expired.app_error")
	})
}

func TestUpdateScheduledRecap(t *testing.T) {
	th := setupScheduledRecapTH(t)
	ctx := context.Background()

	t.Run("response, stored state and immutable fields", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)

		body := scheduledRecapBody(th, func(m map[string]any) {
			m["id"] = model.NewId() // must be overridden by the URL param
			m["user_id"] = th.SystemAdminUser.Id
			m["run_count"] = 99
			m["last_run_at"] = 5
			m["create_at"] = 7
			m["enabled"] = false
		})
		resp, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+sr.Id, body)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var got model.ScheduledRecap
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, sr.Id, got.Id)
		assert.Equal(t, "Payload Recap", got.Title)
		assert.Equal(t, "10:30", got.TimeOfDay)
		assert.Equal(t, th.BasicUser.Id, got.UserId)
		assert.EqualValues(t, 3, got.RunCount)
		assert.Equal(t, sr.LastRunAt, got.LastRunAt)
		assert.Equal(t, sr.CreateAt, got.CreateAt)
		assert.True(t, got.Enabled)

		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "Payload Recap", stored.Title)
		assert.Equal(t, "10:30", stored.TimeOfDay)
		assert.Equal(t, th.BasicUser.Id, stored.UserId)
		assert.EqualValues(t, 3, stored.RunCount)
		assert.Equal(t, sr.LastRunAt, stored.LastRunAt)
		assert.Equal(t, sr.CreateAt, stored.CreateAt)
		assert.True(t, stored.Enabled)
	})

	t.Run("keeps a paused recap paused", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)

		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/pause", "")
		require.NoError(t, err)
		resp.Body.Close()

		resp2, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+sr.Id, scheduledRecapBody(th, func(m map[string]any) { m["enabled"] = true }))
		require.NoError(t, err)
		defer resp2.Body.Close()
		require.Equal(t, http.StatusOK, resp2.StatusCode)

		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.False(t, stored.Enabled)
		assert.Equal(t, "Payload Recap", stored.Title)
	})

	t.Run("feature disabled", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		disableScheduledRecaps(t, th)
		resp, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+sr.Id, scheduledRecapBody(th, nil))
		requireScheduledRecapError(t, resp, err, http.StatusNotImplemented, "api.recap.disabled.app_error")
		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "Seeded Recap", stored.Title)
	})

	t.Run("invalid id", func(t *testing.T) {
		resp, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/bad", scheduledRecapBody(th, nil))
		requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "api.context.invalid_url_param.app_error")
	})

	t.Run("malformed body", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		resp, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+sr.Id, `{not json`)
		requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "api.context.invalid_body_param.app_error")
		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "Seeded Recap", stored.Title)
	})

	t.Run("not found", func(t *testing.T) {
		resp, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+model.NewId(), scheduledRecapBody(th, nil))
		requireScheduledRecapError(t, resp, err, http.StatusNotFound, "app.scheduled_recap.get.app_error")
	})

	t.Run("deleted recap is not found", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		require.NoError(t, th.App.Srv().Store().ScheduledRecap().Delete(sr.Id))
		resp, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+sr.Id, scheduledRecapBody(th, nil))
		requireScheduledRecapError(t, resp, err, http.StatusNotFound, "app.scheduled_recap.get.app_error")
	})

	t.Run("invalid time of day", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		resp, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+sr.Id, scheduledRecapBody(th, func(m map[string]any) { m["time_of_day"] = "99:99" }))
		requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "model.scheduled_recap.is_valid.time_of_day.app_error")

		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "Seeded Recap", stored.Title)
		assert.Equal(t, "09:00", stored.TimeOfDay)
	})

	t.Run("channels the user cannot read are rejected", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		private := th.CreateChannelWithClient(t, th.SystemAdminClient, model.ChannelTypePrivate)

		body := scheduledRecapBody(th, func(m map[string]any) { m["channel_ids"] = []string{private.Id} })
		resp, err := th.Client.DoAPIPut(ctx, "/scheduled_recaps/"+sr.Id, body)
		requireScheduledRecapError(t, resp, err, http.StatusForbidden, "app.recap.permission_denied")

		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "Seeded Recap", stored.Title)
		assert.Equal(t, []string{th.BasicChannel.Id}, []string(stored.ChannelIds))
	})
}

func TestPauseScheduledRecap(t *testing.T) {
	th := setupScheduledRecapTH(t)
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)

		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/pause", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var got model.ScheduledRecap
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, sr.Id, got.Id)
		assert.Equal(t, th.BasicUser.Id, got.UserId)
		assert.Equal(t, "Seeded Recap", got.Title)
		assert.False(t, got.Enabled)

		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.False(t, stored.Enabled)
		assert.Equal(t, int64(0), stored.DeleteAt)
		assert.Equal(t, "Seeded Recap", stored.Title)
		assert.EqualValues(t, 3, stored.RunCount)
	})

	t.Run("not found and deleted", func(t *testing.T) {
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+model.NewId()+"/pause", "")
		requireScheduledRecapError(t, resp, err, http.StatusNotFound, "app.scheduled_recap.get.app_error")

		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		require.NoError(t, th.App.Srv().Store().ScheduledRecap().Delete(sr.Id))
		resp2, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/pause", "")
		requireScheduledRecapError(t, resp2, err, http.StatusNotFound, "app.scheduled_recap.get.app_error")
	})

	t.Run("invalid id", func(t *testing.T) {
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/bad/pause", "")
		requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "api.context.invalid_url_param.app_error")
	})

	t.Run("feature disabled", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		disableScheduledRecaps(t, th)
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/pause", "")
		requireScheduledRecapError(t, resp, err, http.StatusNotImplemented, "api.recap.disabled.app_error")
		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.True(t, stored.Enabled)
	})

	t.Run("requires a session", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		resp, err := th.CreateClient().DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/pause", "")
		requireScheduledRecapError(t, resp, err, http.StatusUnauthorized, "api.context.session_expired.app_error")
		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.True(t, stored.Enabled)
	})
}

func TestResumeScheduledRecap(t *testing.T) {
	th := setupScheduledRecapTH(t)
	ctx := context.Background()

	// pausedRecap seeds a paused recap owned by BasicUser.
	pausedRecap := func(t *testing.T) *model.ScheduledRecap {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/pause", "")
		require.NoError(t, err)
		resp.Body.Close()
		return sr
	}

	t.Run("success recomputes next run", func(t *testing.T) {
		sr := pausedRecap(t)
		paused, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		require.False(t, paused.Enabled)
		// Force a stale NextRunAt so resume must recompute it.
		paused.NextRunAt = 1
		_, err := th.App.Srv().Store().ScheduledRecap().Update(paused)
		require.NoError(t, err)

		before := model.GetMillis()
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/resume", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var got model.ScheduledRecap
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, sr.Id, got.Id)
		assert.Equal(t, th.BasicUser.Id, got.UserId)
		assert.Equal(t, "Seeded Recap", got.Title)
		assert.True(t, got.Enabled)
		assert.Greater(t, got.NextRunAt, before)

		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.True(t, stored.Enabled)
		assert.Equal(t, got.NextRunAt, stored.NextRunAt)
		assert.Equal(t, int64(0), stored.DeleteAt)
		assert.Equal(t, "Seeded Recap", stored.Title)
		assert.EqualValues(t, 3, stored.RunCount)
	})

	t.Run("not found and deleted", func(t *testing.T) {
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+model.NewId()+"/resume", "")
		requireScheduledRecapError(t, resp, err, http.StatusNotFound, "app.scheduled_recap.get.app_error")

		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		require.NoError(t, th.App.Srv().Store().ScheduledRecap().Delete(sr.Id))
		resp2, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/resume", "")
		requireScheduledRecapError(t, resp2, err, http.StatusNotFound, "app.scheduled_recap.get.app_error")
	})

	t.Run("invalid id", func(t *testing.T) {
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/bad/resume", "")
		requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "api.context.invalid_url_param.app_error")
	})

	t.Run("feature disabled", func(t *testing.T) {
		sr := pausedRecap(t)
		disableScheduledRecaps(t, th)
		resp, err := th.Client.DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/resume", "")
		requireScheduledRecapError(t, resp, err, http.StatusNotImplemented, "api.recap.disabled.app_error")
		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.False(t, stored.Enabled)
	})

	t.Run("requires a session", func(t *testing.T) {
		sr := pausedRecap(t)
		resp, err := th.CreateClient().DoAPIPost(ctx, "/scheduled_recaps/"+sr.Id+"/resume", "")
		requireScheduledRecapError(t, resp, err, http.StatusUnauthorized, "api.context.session_expired.app_error")
		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.False(t, stored.Enabled)
	})
}

func TestDeleteScheduledRecap(t *testing.T) {
	th := setupScheduledRecapTH(t)
	listScheduledRecaps := func(t *testing.T, query string) []*model.ScheduledRecap {
		t.Helper()
		resp, err := th.Client.DoAPIGet(context.Background(), "/scheduled_recaps"+query, "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var got []*model.ScheduledRecap
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		return got
	}
	ctx := context.Background()

	t.Run("soft deletes only the target", func(t *testing.T) {
		require.NoError(t, th.App.Srv().Store().ScheduledRecap().PermanentDeleteByUser(th.BasicUser.Id))
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		other := seedScheduledRecap(t, th, th.BasicUser.Id)

		resp, err := th.Client.DoAPIDelete(ctx, "/scheduled_recaps/"+sr.Id)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var status map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&status))
		assert.Equal(t, model.StatusOk, status["status"])

		_, err = th.App.Srv().Store().ScheduledRecap().Get(sr.Id)
		require.Error(t, err)

		kept, appErr := th.App.GetScheduledRecap(th.Context, other.Id)
		require.Nil(t, appErr)
		assert.Equal(t, int64(0), kept.DeleteAt)
		assert.True(t, kept.Enabled)

		got := listScheduledRecaps(t, "")
		require.Len(t, got, 1)
		assert.Equal(t, other.Id, got[0].Id)
	})

	t.Run("not found and already deleted", func(t *testing.T) {
		resp, err := th.Client.DoAPIDelete(ctx, "/scheduled_recaps/"+model.NewId())
		requireScheduledRecapError(t, resp, err, http.StatusNotFound, "app.scheduled_recap.get.app_error")

		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		resp2, err := th.Client.DoAPIDelete(ctx, "/scheduled_recaps/"+sr.Id)
		require.NoError(t, err)
		defer resp2.Body.Close()
		require.Equal(t, http.StatusOK, resp2.StatusCode)

		resp3, err := th.Client.DoAPIDelete(ctx, "/scheduled_recaps/"+sr.Id)
		requireScheduledRecapError(t, resp3, err, http.StatusNotFound, "app.scheduled_recap.get.app_error")
	})

	t.Run("invalid id", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		resp, err := th.Client.DoAPIDelete(ctx, "/scheduled_recaps/bad")
		requireScheduledRecapError(t, resp, err, http.StatusBadRequest, "api.context.invalid_url_param.app_error")
		_, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
	})

	t.Run("feature disabled", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		disableScheduledRecaps(t, th)
		resp, err := th.Client.DoAPIDelete(ctx, "/scheduled_recaps/"+sr.Id)
		requireScheduledRecapError(t, resp, err, http.StatusNotImplemented, "api.recap.disabled.app_error")
		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.Equal(t, int64(0), stored.DeleteAt)
	})

	t.Run("requires a session", func(t *testing.T) {
		sr := seedScheduledRecap(t, th, th.BasicUser.Id)
		resp, err := th.CreateClient().DoAPIDelete(ctx, "/scheduled_recaps/"+sr.Id)
		requireScheduledRecapError(t, resp, err, http.StatusUnauthorized, "api.context.session_expired.app_error")
		stored, appErr := th.App.GetScheduledRecap(th.Context, sr.Id)
		require.Nil(t, appErr)
		assert.Equal(t, int64(0), stored.DeleteAt)
	})
}
