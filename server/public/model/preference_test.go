// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPreferenceIsValid(t *testing.T) {
	preference := Preference{
		UserId:   "1234garbage",
		Category: PreferenceCategoryDirectChannelShow,
		Name:     NewId(),
	}

	t.Run("should require a user ID", func(t *testing.T) {
		require.NotNil(t, preference.IsValid())

		preference.UserId = NewId()
		require.Nil(t, preference.IsValid())
	})

	t.Run("should require a valid category", func(t *testing.T) {
		preference.Category = strings.Repeat("01234567890", 20)
		require.NotNil(t, preference.IsValid())

		preference.Category = PreferenceCategoryDirectChannelShow
		require.Nil(t, preference.IsValid())
	})

	t.Run("should require a valid name", func(t *testing.T) {
		preference.Name = strings.Repeat("01234567890", 20)
		require.NotNil(t, preference.IsValid())

		preference.Name = NewId()
		require.Nil(t, preference.IsValid())
	})

	t.Run("should require a valid value", func(t *testing.T) {
		preference.Value = strings.Repeat("01234567890", 2001)
		require.NotNil(t, preference.IsValid())

		preference.Value = "1234garbage"
		require.Nil(t, preference.IsValid())
	})

	for _, category := range []string{PreferenceCategoryTheme, PreferenceCategoryLightTheme, PreferenceCategoryDarkTheme} {
		t.Run(category, func(t *testing.T) {
			pref := Preference{UserId: NewId(), Category: category, Value: `{"color":"#faf"}`}
			require.Nil(t, pref.IsValid())

			for _, invalid := range []string{`garbage`, `{"color":123}`, `[]`, `{} trailing`} {
				pref.Value = invalid
				require.NotNil(t, pref.IsValid(), invalid)

				// The store calls PreUpdate before IsValid; invalid JSON must not become a valid preference.
				pref.PreUpdate()
				require.NotNil(t, pref.IsValid(), invalid)
			}
		})
	}

	t.Run("null is only allowed for legacy global and team-specific themes", func(t *testing.T) {
		for _, name := range []string{"", NewId()} {
			pref := Preference{UserId: NewId(), Category: PreferenceCategoryTheme, Name: name, Value: `null`}
			pref.PreUpdate()
			require.Nil(t, pref.IsValid())
			require.Equal(t, "null", pref.Value)
		}
		for _, category := range []string{PreferenceCategoryLightTheme, PreferenceCategoryDarkTheme} {
			pref := Preference{UserId: NewId(), Category: category, Value: `null`}
			pref.PreUpdate()
			require.NotNil(t, pref.IsValid(), category)
		}
	})

	t.Run("MM-57913 should be able to store an array of 200 IDs for the team sidebar order preference", func(t *testing.T) {
		preference.Category = "teams_order"
		preference.Name = ""

		teamIds := make([]string, 200)
		for i := range teamIds {
			teamIds[i] = NewId()
		}
		teamIdsBytes, _ := json.Marshal(teamIds)
		preference.Value = string(teamIdsBytes)

		require.Nil(t, preference.IsValid())
	})

	t.Run("limit_visible_dms_gms has a valid value", func(t *testing.T) {
		preference.Category = PreferenceCategorySidebarSettings
		preference.Name = PreferenceLimitVisibleDmsGms
		preference.Value = "40"
		require.Nil(t, preference.IsValid())
	})

	t.Run("limit_visible_dms_gms has a value greater than PreferenceMaxLimitVisibleDmsGmsValue", func(t *testing.T) {
		preference.Category = PreferenceCategorySidebarSettings
		preference.Name = PreferenceLimitVisibleDmsGms
		preference.Value = "10000"
		require.NotNil(t, preference.IsValid())
	})

	t.Run("limit_visible_dms_gms has an invalid value", func(t *testing.T) {
		preference.Category = PreferenceCategorySidebarSettings
		preference.Name = PreferenceLimitVisibleDmsGms
		preference.Value = "one thousand"
		require.NotNil(t, preference.IsValid())
	})

	t.Run("limit_visible_dms_gms has a negative number", func(t *testing.T) {
		preference.Category = PreferenceCategorySidebarSettings
		preference.Name = PreferenceLimitVisibleDmsGms
		preference.Value = "-10"
		require.NotNil(t, preference.IsValid())
	})

	t.Run("datetime display format is invalid", func(t *testing.T) {
		preference.Category = PreferenceCategoryDisplaySettings
		preference.Name = PreferenceNameDateTimeDisplayFormat
		preference.Value = "invalid"
		require.NotNil(t, preference.IsValid())
	})

	t.Run("datetime display format is valid", func(t *testing.T) {
		preference.Category = PreferenceCategoryDisplaySettings
		preference.Name = PreferenceNameDateTimeDisplayFormat
		preference.Value = DateTimeDisplayFormatRelative
		require.Nil(t, preference.IsValid())
	})

	t.Run("show timestamp seconds is valid", func(t *testing.T) {
		preference.Category = PreferenceCategoryDisplaySettings
		preference.Name = PreferenceNameShowTimestampSeconds
		preference.Value = "true"
		require.Nil(t, preference.IsValid())
	})

	t.Run("show timestamp seconds is invalid", func(t *testing.T) {
		for _, value := range []string{"yes", "1", "TRUE"} {
			preference.Category = PreferenceCategoryDisplaySettings
			preference.Name = PreferenceNameShowTimestampSeconds
			preference.Value = value

			// The error must say what is wrong, not that the value is too long
			appErr := preference.IsValid()
			require.NotNil(t, appErr, value)
			require.Equal(t, "model.preference.is_valid.show_timestamp_seconds.app_error", appErr.Id, value)
		}
	})
}

func TestPreferencePreUpdate(t *testing.T) {
	for _, category := range []string{PreferenceCategoryTheme, PreferenceCategoryLightTheme, PreferenceCategoryDarkTheme} {
		t.Run(category, func(t *testing.T) {
			preference := Preference{
				UserId:   NewId(),
				Category: category,
				Value:    `{"color":"#ff0000","color2":"#FaF","codeTheme":"github","image":"theme.png","type":"custom","invalid":"invalid"}`,
			}

			preference.PreUpdate()

			require.Nil(t, preference.IsValid())
			require.JSONEq(t, `{"color":"#ff0000","color2":"#FaF","codeTheme":"github","image":"theme.png","type":"custom","invalid":"#ffffff"}`, preference.Value)
		})
	}
}
