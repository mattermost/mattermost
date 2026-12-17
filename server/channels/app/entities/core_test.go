// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package entities

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCoreTimeIsDetectedAndDescribed(t *testing.T) {
	found, _ := Detect("shipped at 2024-06-01T15:04:05Z today")
	require.NotEmpty(t, found)
	var timeHit bool
	for _, entity := range found {
		for _, typeID := range entity.TypeIDs {
			if typeID == CoreTimeTypeID {
				timeHit = true
				card, err := CoreLookup(context.Background(), typeID, entity.Value, 0)
				require.NoError(t, err)
				require.NotNil(t, card)
				require.Equal(t, "Timestamp", card.Title)
				require.NotZero(t, card.Instant)
				require.NotEmpty(t, card.Blocks)
			}
		}
	}
	require.True(t, timeHit)
}

func TestCoreTimeRejectsDateOnly(t *testing.T) {
	found, _ := Detect("see ticket 2024-06-01 in the queue")
	for _, entity := range found {
		for _, typeID := range entity.TypeIDs {
			require.NotEqual(t, CoreTimeTypeID, typeID)
		}
	}
}

func TestCoreTimeClockZoneFormats(t *testing.T) {
	cases := []struct {
		message string
		value   string
		hourUTC int
	}{
		{message: "meet at 16:30 CET please", value: "16:30 CET", hourUTC: 15},
		{message: "meet at 16.30 CET please", value: "16.30 CET", hourUTC: 15},
		{message: "meet at 4:30pm CET please", value: "4:30pm CET", hourUTC: 15},
		{message: "meet at 4.30pm CET please", value: "4.30pm CET", hourUTC: 15},
		{message: "meet at 4.30 p.m. CET please", value: "4.30 p.m. CET", hourUTC: 15},
		{message: "meet at 4pm CET please", value: "4pm CET", hourUTC: 15},
		{message: "call at 9:05 AM EST", value: "9:05 AM EST", hourUTC: 14},
		{message: "sync 14:00 UTC with the team", value: "14:00 UTC", hourUTC: 14},
	}
	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			found, _ := Detect(tc.message)
			var hit string
			for _, entity := range found {
				for _, typeID := range entity.TypeIDs {
					if typeID == CoreTimeTypeID {
						hit = entity.Value
					}
				}
			}
			require.Equal(t, tc.value, hit)
			card, err := CoreLookup(context.Background(), CoreTimeTypeID, hit, 0)
			require.NoError(t, err)
			instant := time.UnixMilli(card.Instant).UTC()
			require.Equal(t, tc.hourUTC, instant.Hour())
		})
	}
}

func TestCoreTimeRejectsBareClock(t *testing.T) {
	found, _ := Detect("see you at 16:30 in the lobby")
	for _, entity := range found {
		for _, typeID := range entity.TypeIDs {
			require.NotEqual(t, CoreTimeTypeID, typeID)
		}
	}
}

func TestCoreTimeClockZoneUsesThePostDate(t *testing.T) {
	posted := time.Date(2020, time.March, 15, 12, 0, 0, 0, time.UTC)
	card, err := CoreLookup(context.Background(), CoreTimeTypeID, "16:30 CET", posted.UnixMilli())
	require.NoError(t, err)
	instant := time.UnixMilli(card.Instant).UTC()
	require.Equal(t, time.Date(2020, time.March, 15, 15, 30, 0, 0, time.UTC), instant)

	// 23:30 UTC is already the next calendar day in CET, so the clock keeps that day.
	late := time.Date(2020, time.March, 15, 23, 30, 0, 0, time.UTC)
	card, err = CoreLookup(context.Background(), CoreTimeTypeID, "16:30 CET", late.UnixMilli())
	require.NoError(t, err)
	instant = time.UnixMilli(card.Instant).UTC()
	require.Equal(t, time.Date(2020, time.March, 16, 15, 30, 0, 0, time.UTC), instant)

	rfc, err := CoreLookup(context.Background(), CoreTimeTypeID, "2024-06-01T15:04:05Z", posted.UnixMilli())
	require.NoError(t, err)
	require.Equal(t, time.Date(2024, time.June, 1, 15, 4, 5, 0, time.UTC), time.UnixMilli(rfc.Instant).UTC())
}

func TestCoreTimeDSTObservingZones(t *testing.T) {
	winter := time.Date(2025, time.January, 15, 12, 0, 0, 0, time.UTC)
	summer := time.Date(2025, time.July, 15, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name    string
		message string
		value   string
		posted  time.Time
		wantUTC time.Time
	}{
		{
			name:    "ET in winter resolves as EST (UTC-5)",
			message: "let's sync at 9:00 am ET",
			value:   "9:00 am ET",
			posted:  winter,
			wantUTC: time.Date(2025, time.January, 15, 14, 0, 0, 0, time.UTC),
		},
		{
			name:    "ET in summer resolves as EDT (UTC-4)",
			message: "let's sync at 9:00 am ET",
			value:   "9:00 am ET",
			posted:  summer,
			wantUTC: time.Date(2025, time.July, 15, 13, 0, 0, 0, time.UTC),
		},
		{
			name:    "lowercase est still works",
			message: "standup 9:00am est",
			value:   "9:00am est",
			posted:  winter,
			wantUTC: time.Date(2025, time.January, 15, 14, 0, 0, 0, time.UTC),
		},
		{
			name:    "PT in winter resolves as PST (UTC-8)",
			message: "demo at 10:30 AM PT",
			value:   "10:30 AM PT",
			posted:  winter,
			wantUTC: time.Date(2025, time.January, 15, 18, 30, 0, 0, time.UTC),
		},
		{
			name:    "PT in summer resolves as PDT (UTC-7)",
			message: "demo at 10:30 AM PT",
			value:   "10:30 AM PT",
			posted:  summer,
			wantUTC: time.Date(2025, time.July, 15, 17, 30, 0, 0, time.UTC),
		},
		{
			name:    "CT in winter resolves as CST (UTC-6)",
			message: "retro 2pm CT",
			value:   "2pm CT",
			posted:  winter,
			wantUTC: time.Date(2025, time.January, 15, 20, 0, 0, 0, time.UTC),
		},
		{
			name:    "MT in summer resolves as MDT (UTC-6)",
			message: "retro 2pm MT",
			value:   "2pm MT",
			posted:  summer,
			wantUTC: time.Date(2025, time.July, 15, 20, 0, 0, 0, time.UTC),
		},
		{
			name:    "UTC numeric offset",
			message: "deploy at 16:30 UTC+2",
			value:   "16:30 UTC+2",
			posted:  winter,
			wantUTC: time.Date(2025, time.January, 15, 14, 30, 0, 0, time.UTC),
		},
		{
			name:    "GMT half-hour numeric offset",
			message: "call 8:00 pm GMT+5:30",
			value:   "8:00 pm GMT+5:30",
			posted:  winter,
			wantUTC: time.Date(2025, time.January, 15, 14, 30, 0, 0, time.UTC),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			found, _ := Detect(tc.message)
			var hits []string
			for _, entity := range found {
				for _, typeID := range entity.TypeIDs {
					if typeID == CoreTimeTypeID {
						hits = append(hits, entity.Value)
					}
				}
			}
			require.Equal(t, []string{tc.value}, hits)

			card, err := CoreLookup(context.Background(), CoreTimeTypeID, tc.value, tc.posted.UnixMilli())
			require.NoError(t, err)
			require.Equal(t, tc.wantUTC, time.UnixMilli(card.Instant).UTC())
			require.Zero(t, card.InstantEnd)
		})
	}
}

func TestCoreTimeRanges(t *testing.T) {
	winter := time.Date(2025, time.January, 15, 12, 0, 0, 0, time.UTC)
	summer := time.Date(2025, time.July, 15, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name      string
		message   string
		value     string
		posted    time.Time
		wantStart time.Time
		wantEnd   time.Time
	}{
		{
			name:      "spaced meridiem IST range",
			message:   "let's meet 8:00-8:30 pm IST",
			value:     "8:00-8:30 pm IST",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 14, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 15, 0, 0, 0, time.UTC),
		},
		{
			name:      "weekday prefix with compact meridiem IST range",
			message:   "Thursday 8:00-8:30pm IST",
			value:     "8:00-8:30pm IST",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 14, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 15, 0, 0, 0, time.UTC),
		},
		{
			name:      "en-dash separator with spaces",
			message:   "office hours 8:00 – 8:30 pm IST",
			value:     "8:00 – 8:30 pm IST",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 14, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 15, 0, 0, 0, time.UTC),
		},
		{
			name:      "to separator",
			message:   "session 8:00 to 8:30 pm IST",
			value:     "8:00 to 8:30 pm IST",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 14, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 15, 0, 0, 0, time.UTC),
		},
		{
			name:      "hour-only start with trailing pm and ET in summer",
			message:   "sync 8-9pm ET",
			value:     "8-9pm ET",
			posted:    summer,
			wantStart: time.Date(2025, time.July, 16, 0, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.July, 16, 1, 0, 0, 0, time.UTC),
		},
		{
			name:      "noon crossover infers AM for start",
			message:   "lunch 11:30-12:30 pm ET",
			value:     "11:30-12:30 pm ET",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 16, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 17, 30, 0, 0, time.UTC),
		},
		{
			name:      "noon to afternoon stays PM",
			message:   "block 12:00-1:00 pm ET",
			value:     "12:00-1:00 pm ET",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 17, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 18, 0, 0, 0, time.UTC),
		},
		{
			name:      "meridiem on start inherited by end",
			message:   "call 8:00 pm - 8:30 IST",
			value:     "8:00 pm - 8:30 IST",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 14, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 15, 0, 0, 0, time.UTC),
		},
		{
			name:      "meridiem on start crossing noon infers PM for end",
			message:   "lunch 11:30 am - 12:30 ET",
			value:     "11:30 am - 12:30 ET",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 16, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 17, 30, 0, 0, time.UTC),
		},
		{
			name:      "24-hour range",
			message:   "maintenance 14:00-15:30 CET",
			value:     "14:00-15:30 CET",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 13, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 14, 30, 0, 0, time.UTC),
		},
		{
			name:      "repeated zone on both endpoints",
			message:   "window 9:00 am ET - 10:30 am ET",
			value:     "9:00 am ET - 10:30 am ET",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 14, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 15, 15, 30, 0, 0, time.UTC),
		},
		{
			name:      "midnight crossover rolls end to next day",
			message:   "deploy 23:00-01:00 UTC",
			value:     "23:00-01:00 UTC",
			posted:    winter,
			wantStart: time.Date(2025, time.January, 15, 23, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.January, 16, 1, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			found, _ := Detect(tc.message)
			var hits []string
			for _, entity := range found {
				for _, typeID := range entity.TypeIDs {
					if typeID == CoreTimeTypeID {
						hits = append(hits, entity.Value)
					}
				}
			}
			require.Equal(t, []string{tc.value}, hits)

			card, err := CoreLookup(context.Background(), CoreTimeTypeID, tc.value, tc.posted.UnixMilli())
			require.NoError(t, err)
			require.Equal(t, tc.wantStart, time.UnixMilli(card.Instant).UTC())
			require.Equal(t, tc.wantEnd, time.UnixMilli(card.InstantEnd).UTC())
			require.Contains(t, string(card.Blocks), FormatCoreTimeUTC(card.Instant, card.InstantEnd))
		})
	}
}

func TestCoreTimeRejectsAmbiguousAndZoneFreeInputs(t *testing.T) {
	cases := []string{
		"see you at 9:30 am tomorrow",
		"meet 8:00-8:30 pm later",
		"items 1-2 ET are ready",
		"section 1-2 Z applies",
		"meet at 4pm at the office",
		"entre 10:00 et 11:00",
		"12:30 eat lunch",
		"5pm cat feeding",
		"10:00 wit the team",
		"standup 9:00am et",
	}
	for _, msg := range cases {
		t.Run(msg, func(t *testing.T) {
			found, _ := Detect(msg)
			for _, entity := range found {
				for _, typeID := range entity.TypeIDs {
					require.NotEqual(t, CoreTimeTypeID, typeID, "unexpected match %q in %q", entity.Value, msg)
				}
			}
		})
	}

	posted := time.Date(2025, time.January, 15, 12, 0, 0, 0, time.UTC).UnixMilli()
	for _, value := range []string{"8:00-8:00 pm IST", "11 am CT - 12 ET", "11 CT - 12 am ET"} {
		_, err := CoreLookup(context.Background(), CoreTimeTypeID, value, posted)
		require.Error(t, err, value)
	}
}
