// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"unicode/utf8"
)

const (
	// The primary key for the preference table is the combination of User.Id, Category, and Name.

	// PreferenceCategoryDirectChannelShow and PreferenceCategoryGroupChannelShow
	// are used to store the user's preferences for which channels to show in the sidebar.
	// The Name field is the channel ID.
	PreferenceCategoryDirectChannelShow = "direct_channel_show"
	PreferenceCategoryGroupChannelShow  = "group_channel_show"
	// PreferenceCategoryTutorialStep is used to store the user's progress in the tutorial.
	// The Name field is the user ID again (for whatever reason).
	PreferenceCategoryTutorialSteps = "tutorial_step"
	// PreferenceCategoryAdvancedSettings has settings for the user's advanced settings.
	// The Name field is the setting name. Possible values are:
	// - "formatting"
	// - "send_on_ctrl_enter"
	// - "join_leave"
	// - "unread_scroll_position"
	// - "sync_drafts"
	// - "attach_app_logs"
	PreferenceCategoryAdvancedSettings = "advanced_settings"
	// PreferenceCategoryFlaggedPost is used to store the user's saved posts.
	// The Name field is the post ID.
	PreferenceCategoryFlaggedPost = "flagged_post"
	// PreferenceCategoryFavoriteChannel is used to store the user's favorite channels to be
	// shown in the sidebar. The Name field is the channel ID.
	PreferenceCategoryFavoriteChannel = "favorite_channel"
	// PreferenceCategorySidebarSettings is used to store the user's sidebar settings.
	// The Name field is the setting name. (ie. PreferenceNameShowUnreadSection or PreferenceLimitVisibleDmsGms)
	PreferenceCategorySidebarSettings = "sidebar_settings"
	// PreferenceCategoryDisplaySettings is used to store the user's various display settings.
	// The possible Name fields are:
	// - PreferenceNameUseMilitaryTime
	// - PreferenceNameCollapseSetting
	// - PreferenceNameMessageDisplay
	// - PreferenceNameCollapseConsecutive
	// - PreferenceNameColorizeUsernames
	// - PreferenceNameChannelDisplayMode
	// - PreferenceNameNameFormat
	// - PreferenceNameWysiwygEditor
	// - PreferenceNameSyncThemeWithOS
	PreferenceCategoryDisplaySettings = "display_settings"
	// PreferenceCategorySystemNotice is used store system admin notices.
	// Possible Name values are not defined here. It can be anything with the notice name.
	PreferenceCategorySystemNotice = "system_notice"
	// Deprecated: PreferenceCategoryLast is not used anymore.
	PreferenceCategoryLast = "last"
	// PreferenceCategoryCustomStatus is used to store the user's custom status preferences.
	// Possible Name values are:
	// - PreferenceNameRecentCustomStatuses
	// - PreferenceNameCustomStatusTutorialState
	// - PreferenceCustomStatusModalViewed
	PreferenceCategoryCustomStatus = "custom_status"
	// PreferenceCategoryNotifications is used to store the user's notification settings.
	// Possible Name values are:
	// - PreferenceNameEmailInterval
	PreferenceCategoryNotifications = "notifications"

	// Deprecated: PreferenceRecommendedNextSteps is not used anymore.
	// Use PreferenceCategoryRecommendedNextSteps instead.
	// PreferenceRecommendedNextSteps is actually a Category. The only possible
	// Name vaule is PreferenceRecommendedNextStepsHide for now.
	PreferenceRecommendedNextSteps         = PreferenceCategoryRecommendedNextSteps
	PreferenceCategoryRecommendedNextSteps = "recommended_next_steps"

	// PreferenceCategoryTheme stores the global (empty name) or team-specific theme used when
	// the theme does not sync with the OS appearance.
	PreferenceCategoryTheme = "theme"
	// PreferenceCategoryLightTheme stores the global light theme (empty name) used when the
	// theme syncs with the OS appearance.
	PreferenceCategoryLightTheme = "light_theme"
	// PreferenceCategoryDarkTheme stores the global dark theme (empty name) used when the
	// theme syncs with the OS appearance.
	PreferenceCategoryDarkTheme = "dark_theme"

	PreferenceNameAttachAppLogs           = "attach_app_logs"
	PreferenceNameCollapsedThreadsEnabled = "collapsed_reply_threads"
	PreferenceNameChannelDisplayMode      = "channel_display_mode"
	PreferenceNameCollapseSetting         = "collapse_previews"
	PreferenceNameMessageDisplay          = "message_display"
	PreferenceNameCollapseConsecutive     = "collapse_consecutive_messages"
	PreferenceNameColorizeUsernames       = "colorize_usernames"
	PreferenceNameNameFormat              = "name_format"
	PreferenceNameUseMilitaryTime         = "use_military_time"
	PreferenceNameWysiwygEditor           = "wysiwyg_editor"
	PreferenceNameSyncThemeWithOS         = "sync_theme_with_os"

	PreferenceNameShowUnreadSection = "show_unread_section"
	PreferenceLimitVisibleDmsGms    = "limit_visible_dms_gms"

	PreferenceMaxLimitVisibleDmsGmsValue = 40
	MaxPreferenceValueLength             = 20000

	PreferenceCategoryAuthorizedOAuthApp = "oauth_app"
	// the name for oauth_app is the client_id and value is the current scope

	// Deprecated: PreferenceCategoryLastChannel is not used anymore.
	PreferenceNameLastChannel = "channel"
	// Deprecated: PreferenceCategoryLastTeam is not used anymore.
	PreferenceNameLastTeam = "team"

	PreferenceNameRecentCustomStatuses      = "recent_custom_statuses"
	PreferenceNameCustomStatusTutorialState = "custom_status_tutorial_state"
	PreferenceCustomStatusModalViewed       = "custom_status_modal_viewed"

	PreferenceNameEmailInterval = "email_interval"

	PreferenceEmailIntervalNoBatchingSeconds = "30"  // the "immediate" setting is actually 30s
	PreferenceEmailIntervalBatchingSeconds   = "900" // fifteen minutes is 900 seconds
	PreferenceEmailIntervalImmediately       = "immediately"
	PreferenceEmailIntervalFifteen           = "fifteen"
	PreferenceEmailIntervalFifteenAsSeconds  = "900"
	PreferenceEmailIntervalHour              = "hour"
	PreferenceEmailIntervalHourAsSeconds     = "3600"
	PreferenceCloudUserEphemeralInfo         = "cloud_user_ephemeral_info"

	PreferenceNameRecommendedNextStepsHide = "hide"
)

type Preference struct {
	UserId   string `json:"user_id"`
	Category string `json:"category"`
	Name     string `json:"name"`
	Value    string `json:"value"`
}

type Preferences []Preference

func (o *Preference) IsValid() *AppError {
	if !IsValidId(o.UserId) {
		return NewAppError("Preference.IsValid", "model.preference.is_valid.id.app_error", nil, "user_id="+o.UserId, http.StatusBadRequest)
	}

	if o.Category == "" || len(o.Category) > 32 {
		return NewAppError("Preference.IsValid", "model.preference.is_valid.category.app_error", nil, "category="+o.Category, http.StatusBadRequest)
	}

	if len(o.Name) > 32 {
		return NewAppError("Preference.IsValid", "model.preference.is_valid.name.app_error", nil, "name="+o.Name, http.StatusBadRequest)
	}

	if utf8.RuneCountInString(o.Value) > MaxPreferenceValueLength {
		return NewAppError("Preference.IsValid", "model.preference.is_valid.value.app_error", nil, "value="+o.Value, http.StatusBadRequest)
	}

	if o.isTheme() {
		if _, err := o.decodeTheme(); err != nil {
			return NewAppError("Preference.IsValid", "model.preference.is_valid.theme.app_error", nil, "value="+o.Value, http.StatusBadRequest).Wrap(err)
		}
	}

	if o.Category == PreferenceCategorySidebarSettings && o.Name == PreferenceLimitVisibleDmsGms {
		visibleDmsGmsValue, convErr := strconv.Atoi(o.Value)
		if convErr != nil || visibleDmsGmsValue < 1 || visibleDmsGmsValue > PreferenceMaxLimitVisibleDmsGmsValue {
			return NewAppError("Preference.IsValid", "model.preference.is_valid.limit_visible_dms_gms.app_error", nil, "value="+o.Value, http.StatusBadRequest)
		}
	}

	return nil
}

var preUpdateColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?$`)

func (o *Preference) isTheme() bool {
	return o.Category == PreferenceCategoryTheme || o.Category == PreferenceCategoryLightTheme || o.Category == PreferenceCategoryDarkTheme
}

func (o *Preference) decodeTheme() (map[string]string, error) {
	// Older servers stored JSON null for unset global and team-specific themes.
	// Existing bulk exports can contain these values in the original theme category.
	return decodeThemeJSON(o.Value, o.Category == PreferenceCategoryTheme)
}

func decodeThemeJSON(value string, allowNull bool) (map[string]string, error) {
	var props map[string]string
	if err := json.Unmarshal([]byte(value), &props); err != nil {
		return nil, err
	}
	if props == nil && !allowNull {
		return nil, errors.New("expected a theme object")
	}
	return props, nil
}

func isThemeColorProperty(name string) bool {
	return name != "image" && name != "type" && name != "codeTheme"
}

// DecodeCustomTheme decodes a custom theme in the format of a theme preference value. Unlike a
// preference, which PreUpdate repairs, every color must already be valid. Missing properties are
// allowed, because clients fill them in.
func DecodeCustomTheme(value string) (map[string]string, error) {
	if utf8.RuneCountInString(value) > MaxPreferenceValueLength {
		return nil, errors.New("theme value is too long")
	}
	props, err := decodeThemeJSON(value, false)
	if err != nil {
		return nil, err
	}
	for name, color := range props {
		if isThemeColorProperty(name) && !preUpdateColorPattern.MatchString(color) {
			return nil, errors.New("invalid color for theme property " + name)
		}
	}
	return props, nil
}

// ValidateThemePreferenceValue applies the checks IsValid makes on a theme
// preference's value in the given category. Bulk import uses it to reject a bad
// theme before it creates the user.
func ValidateThemePreferenceValue(category, value string) error {
	p := Preference{Category: category, Value: value}
	if !p.isTheme() {
		return errors.New("not a theme category: " + category)
	}
	if utf8.RuneCountInString(value) > MaxPreferenceValueLength {
		return errors.New("theme value is too long")
	}
	_, err := p.decodeTheme()
	return err
}

func (o *Preference) PreUpdate() {
	if o.isTheme() {
		props, err := o.decodeTheme()
		if err != nil {
			// Leave malformed values intact for IsValid to reject before saving.
			return
		}

		// blank out any invalid theme values
		for name, value := range props {
			if isThemeColorProperty(name) && !preUpdateColorPattern.MatchString(value) {
				props[name] = "#ffffff"
			}
		}

		if b, err := json.Marshal(props); err == nil {
			o.Value = string(b)
		}
	}
}
