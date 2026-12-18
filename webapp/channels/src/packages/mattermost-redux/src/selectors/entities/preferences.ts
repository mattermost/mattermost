// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads, TimestampFormat} from '@mattermost/types/config';
import type {ClientConfig} from '@mattermost/types/config';
import type {PreferencesType, PreferenceType} from '@mattermost/types/preferences';
import type {GlobalState} from '@mattermost/types/store';

import {General, Preferences} from 'mattermost-redux/constants';
import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {getConfig, getLicense, getSystemDarkMode} from 'mattermost-redux/selectors/entities/general';
import {createIdsSelector, createShallowSelector} from 'mattermost-redux/utils/helpers';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';
import {isDarkTheme, setThemeDefaults} from 'mattermost-redux/utils/theme_utils';

export function getMyPreferences(state: GlobalState): {[x: string]: PreferenceType} {
    return state.entities.preferences.myPreferences;
}

export function getUserPreferences(state: GlobalState, userID: string): PreferencesType {
    return state.entities.preferences.userPreferences[userID];
}

function getPreferenceObject(state: GlobalState, category: string, name: string): PreferenceType | undefined {
    return getMyPreferences(state)[getPreferenceKey(category, name)];
}

export function get(state: GlobalState, category: string, name: string, defaultValue = '', preferences?: PreferencesType): string {
    if (preferences) {
        return getFromPreferences(preferences, category, name, defaultValue);
    }

    const pref = getPreferenceObject(state, category, name);

    return pref ? pref.value : defaultValue;
}

export function getFromPreferences(preferences: PreferencesType, category: string, name: string, defaultValue: any = '') {
    const key = getPreferenceKey(category, name);

    if (!(key in preferences)) {
        return defaultValue;
    }

    return preferences[key].value;
}

export function getBool(state: GlobalState, category: string, name: string, defaultValue = false, userPreferences?: PreferencesType): boolean {
    const value = get(state, category, name, String(defaultValue), userPreferences);
    return value !== 'false';
}

export function getInt(state: GlobalState, category: string, name: string, defaultValue = 0, userPreferences?: PreferencesType): number {
    const value = get(state, category, name, String(defaultValue), userPreferences);
    return parseInt(value, 10);
}

export function makeGetCategory(selectorName: string, category: string): (state: GlobalState) => PreferenceType[] {
    return createIdsSelector(
        selectorName,
        getMyPreferences,
        (preferences) => {
            const prefix = category + '--';
            const prefsInCategory: PreferenceType[] = [];

            for (const key in preferences) {
                if (key.startsWith(prefix)) {
                    prefsInCategory.push(preferences[key]);
                }
            }

            return prefsInCategory;
        },
    );
}

export function makeGetUserCategory(selectorName: string, category: string): (state: GlobalState, userID: string) => PreferenceType[] {
    return createIdsSelector(
        selectorName,
        (state: GlobalState, userID: string) => getUserPreferences(state, userID),
        (preferences) => {
            const prefix = category + '--';
            const prefsInCategory: PreferenceType[] = [];

            for (const key in preferences) {
                if (key.startsWith(prefix)) {
                    prefsInCategory.push(preferences[key]);
                }
            }

            return prefsInCategory;
        },
    );
}

export const getDirectShowPreferences = makeGetCategory('getDirectShowPreferences', Preferences.CATEGORY_DIRECT_CHANNEL_SHOW);
export const getGroupShowPreferences = makeGetCategory('getGroupShowPreferences', Preferences.CATEGORY_GROUP_CHANNEL_SHOW);

export const getTeammateNameDisplaySetting: (state: GlobalState) => string = createSelector(
    'getTeammateNameDisplaySetting',
    getConfig,
    (state) => getPreferenceObject(state, Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.NAME_NAME_FORMAT),
    getLicense,
    (config, teammateNameDisplayPreference, license) => {
        const useAdminTeammateNameDisplaySetting = (license && license.LockTeammateNameDisplay === 'true') && config.LockTeammateNameDisplay === 'true';
        if (teammateNameDisplayPreference && !useAdminTeammateNameDisplaySetting) {
            return teammateNameDisplayPreference.value || '';
        } else if (config.TeammateNameDisplay) {
            return config.TeammateNameDisplay;
        }
        return General.TEAMMATE_NAME_DISPLAY.SHOW_USERNAME;
    },
);

function resolveTimestampFormatFromValue(value: string | undefined, configValue: string | undefined): TimestampFormat {
    if (value === TimestampFormat.STANDARD ||
        value === TimestampFormat.RELATIVE ||
        value === TimestampFormat.DATE_AND_TIME) {
        return value;
    }

    if (value === 'compact' || value === 'time_seconds') {
        return TimestampFormat.STANDARD;
    }

    if (value === 'iso_datetime') {
        return TimestampFormat.DATE_AND_TIME;
    }

    if (configValue === TimestampFormat.RELATIVE ||
        configValue === TimestampFormat.DATE_AND_TIME) {
        return configValue as TimestampFormat;
    }

    if (configValue === 'iso_datetime') {
        return TimestampFormat.DATE_AND_TIME;
    }

    return TimestampFormat.STANDARD;
}

export function getTimestampFormatFromPreferences(preferences: PreferencesType, config: Partial<ClientConfig> | undefined): TimestampFormat {
    const userPreference = preferences[getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.DATETIME_DISPLAY_FORMAT)];
    return resolveTimestampFormatFromValue(userPreference?.value, config?.DateTimeDisplayFormat as string | undefined);
}

export const getTimestampFormat: (state: GlobalState) => TimestampFormat = createSelector(
    'getTimestampFormat',
    getConfig,
    getMyPreferences,
    (config, preferences) => getTimestampFormatFromPreferences(preferences, config),
);

export function shouldShowThreadDateSeparators(state: GlobalState): boolean {
    return getTimestampFormat(state) === TimestampFormat.STANDARD;
}

/**
 * The stored show-seconds setting (user preference, legacy format value, or admin default),
 * ignoring whether the current format can display seconds.
 */
export function getShowTimestampSecondsSettingFromPreferences(preferences: PreferencesType, config: Partial<ClientConfig> | undefined): boolean {
    const userPreference = preferences[getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.SHOW_TIMESTAMP_SECONDS)];
    if (userPreference?.value === 'true') {
        return true;
    }
    if (userPreference?.value === 'false') {
        return false;
    }

    const legacyFormatPreference = preferences[getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.DATETIME_DISPLAY_FORMAT)];
    if (legacyFormatPreference?.value === 'time_seconds') {
        return true;
    }

    return config?.ShowTimestampSeconds === 'true';
}

export function getShowTimestampSecondsFromPreferences(preferences: PreferencesType, config: Partial<ClientConfig> | undefined): boolean {
    if (getTimestampFormatFromPreferences(preferences, config) === TimestampFormat.RELATIVE) {
        return false;
    }
    return getShowTimestampSecondsSettingFromPreferences(preferences, config);
}

export function getShowTimestampSeconds(state: GlobalState): boolean {
    return getShowTimestampSecondsFromPreferences(getMyPreferences(state), getConfig(state));
}

export function getUseMilitaryTime(state: GlobalState): boolean {
    return getBool(state, Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.USE_MILITARY_TIME, false);
}

export const getThemePreferences = makeGetCategory('getThemePreferences', Preferences.CATEGORY_THEME);

export type ThemeKey = 'denim' | 'sapphire' | 'quartz' | 'indigo' | 'onyx';

export type ThemeScheme = 'light' | 'dark';

export function getThemeScheme(theme: Theme): ThemeScheme {
    return isDarkTheme(theme) ? 'dark' : 'light';
}

export function filterThemeKeysForScheme(allowedKeys: ThemeKey[], scheme: ThemeScheme): ThemeKey[] {
    const keys = allowedKeys.filter((key) => getThemeScheme(Preferences.THEMES[key]) === scheme);

    // Only a misconfigured server allows presets of a single scheme. Offer those rather than nothing.
    return keys.length ? keys : allowedKeys;
}

export type LegacyThemeType = 'Mattermost' | 'Organization' | 'Mattermost Dark' | 'Windows Dark';

export type ThemeType = 'Denim' | 'Sapphire' | 'Quartz' | 'Indigo' | 'Onyx';

export type Theme = {
    [key: string]: string | undefined;
    type?: ThemeType | 'custom';
    sidebarBg: string;
    sidebarText: string;
    sidebarUnreadText: string;
    sidebarTextHoverBg: string;
    sidebarTextActiveBorder: string;
    sidebarTextActiveColor: string;
    sidebarHeaderBg: string;
    sidebarTeamBarBg: string;
    sidebarHeaderTextColor: string;
    onlineIndicator: string;
    awayIndicator: string;
    dndIndicator: string;
    mentionBg: string;
    mentionBj: string;
    mentionColor: string;
    centerChannelBg: string;
    centerChannelColor: string;
    newMessageSeparator: string;
    linkColor: string;
    buttonBg: string;
    buttonColor: string;
    errorTextColor: string;
    mentionHighlightBg: string;
    mentionHighlightLink: string;
    codeTheme: string;
};

function getDefaultThemeKey(state: GlobalState): ThemeKey {
    const key = getConfig(state).DefaultTheme;
    return key && Object.hasOwn(Preferences.THEMES, key) ? key as ThemeKey : 'denim';
}

const getDefaultTheme = (state: GlobalState): Theme => Preferences.THEMES[getDefaultThemeKey(state)];

// getDefaultSchemeThemeKey returns the configured default light or dark theme, or else the default theme if
// it has that scheme, or else Denim (light) or Onyx (dark).
function getDefaultSchemeThemeKey(configured: string | undefined, defaultKey: ThemeKey, scheme: ThemeScheme): ThemeKey {
    const key = configured?.trim().toLowerCase();
    if (key && Object.hasOwn(Preferences.THEMES, key) && getThemeScheme(Preferences.THEMES[key as ThemeKey]) === scheme) {
        return key as ThemeKey;
    }
    if (getThemeScheme(Preferences.THEMES[defaultKey]) === scheme) {
        return defaultKey;
    }
    return scheme === 'light' ? 'denim' : 'onyx';
}

const getDefaultLightTheme: (state: GlobalState) => Theme = createSelector(
    'getDefaultLightTheme',
    (state: GlobalState) => getConfig(state).DefaultLightTheme,
    getDefaultThemeKey,
    (configured, defaultKey) => Preferences.THEMES[getDefaultSchemeThemeKey(configured, defaultKey, 'light')],
);

const getDefaultDarkTheme: (state: GlobalState) => Theme = createSelector(
    'getDefaultDarkTheme',
    (state: GlobalState) => getConfig(state).DefaultDarkTheme,
    getDefaultThemeKey,
    (configured, defaultKey) => Preferences.THEMES[getDefaultSchemeThemeKey(configured, defaultKey, 'dark')],
);

function resolveTheme(preference: PreferenceType | undefined, defaultTheme: Theme): Theme {
    if (!preference?.value) {
        return defaultTheme;
    }

    // Older servers accepted malformed theme preferences. A bad slot shouldn't prevent loading the app.
    let theme: unknown;
    try {
        theme = JSON.parse(preference.value);
    } catch {
        return defaultTheme;
    }
    if (!theme || typeof theme !== 'object' || Array.isArray(theme)) {
        return defaultTheme;
    }

    for (const [key, value] of Object.entries(theme)) {
        if (value === null) {
            // A live preference event can precede a reload of the sanitized server value.
            // The server decodes null strings as "" and replaces invalid colors with white.
            (theme as Record<string, unknown>)[key] = ['image', 'type', 'codeTheme'].includes(key) ? '' : '#ffffff';
        } else if (typeof value !== 'string') {
            return defaultTheme;
        }
    }

    return setThemeDefaults(theme as Partial<Theme>);
}

const getGlobalThemePreference = (state: GlobalState) => getPreferenceObject(state, Preferences.CATEGORY_THEME, '');

// The global manual theme, used when OS sync is off and the current team has no theme of its own.
export const getGlobalTheme: (state: GlobalState) => Theme = createShallowSelector(
    'getGlobalTheme',
    getGlobalThemePreference,
    getDefaultTheme,
    resolveTheme,
);

export const getManualTheme: (state: GlobalState) => Theme = createShallowSelector(
    'getManualTheme',
    (state: GlobalState) => {
        const teamId = state.entities.teams.currentTeamId;
        return teamId ? getPreferenceObject(state, Preferences.CATEGORY_THEME, teamId) : undefined;
    },
    getGlobalTheme,
    resolveTheme,
);

// Until a light theme is saved, it is the saved global manual theme if that is light, or else the default light theme.
export const getLightTheme: (state: GlobalState) => Theme = createShallowSelector(
    'getLightTheme',
    (state: GlobalState) => getPreferenceObject(state, Preferences.CATEGORY_LIGHT_THEME, ''),
    getGlobalThemePreference,
    getDefaultLightTheme,
    (preference, globalPreference, defaultTheme) => {
        const manualTheme = resolveTheme(globalPreference, defaultTheme);
        return resolveTheme(preference, isDarkTheme(manualTheme) ? defaultTheme : manualTheme);
    },
);

// Until a dark theme is saved, it is the saved global manual theme if that is dark, or else the default dark theme.
export const getDarkTheme: (state: GlobalState) => Theme = createShallowSelector(
    'getDarkTheme',
    (state: GlobalState) => getPreferenceObject(state, Preferences.CATEGORY_DARK_THEME, ''),
    getGlobalThemePreference,
    getDefaultDarkTheme,
    (preference, globalPreference, defaultTheme) => {
        const manualTheme = resolveTheme(globalPreference, defaultTheme);
        return resolveTheme(preference, isDarkTheme(manualTheme) ? manualTheme : defaultTheme);
    },
);

export function getIsSystemThemeEnabled(state: GlobalState): boolean {
    return getConfig(state).EnableThemeSelection !== 'false' &&
        get(state, Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.SYNC_THEME_WITH_OS) === 'true';
}

export const getAllowedThemeKeys = createIdsSelector(
    'getAllowedThemeKeys',
    (state: GlobalState) => getConfig(state).AllowedThemes,
    getDefaultThemeKey,
    (allowedThemes, defaultKey) => {
        const configured = allowedThemes?.split(',').map((theme) => theme.trim().toLowerCase()).filter(Boolean) || [];
        const keys = Object.keys(Preferences.THEMES) as ThemeKey[];
        if (!configured.length) {
            return keys;
        }
        const allowed = keys.filter((key) => configured.includes(key));

        // Keep older invalid configurations usable without exposing every preset.
        return allowed.length ? allowed : [defaultKey];
    },
);

export function isThemeAllowed(theme: Theme, allowedKeys: ThemeKey[], allowCustom: boolean): boolean {
    const key = theme.type?.toLowerCase();
    const builtIn = key && Object.hasOwn(Preferences.THEMES, key);

    // Custom themes saved by older clients may have no type.
    return builtIn ? allowedKeys.some((allowed) => allowed === key) : allowCustom;
}

// getAllowedTheme returns the theme if policy allows it, or else an allowed preset of the given scheme,
// preferring the fallback.
function getAllowedTheme(theme: Theme, fallback: Theme, scheme: ThemeScheme, allowedKeys: ThemeKey[], allowCustom: boolean): Theme {
    if (isThemeAllowed(theme, allowedKeys, allowCustom)) {
        return theme;
    }
    const keys = filterThemeKeysForScheme(allowedKeys, scheme);
    if (keys.some((key) => Preferences.THEMES[key].type === fallback.type)) {
        return fallback;
    }

    return Preferences.THEMES[keys[0]];
}

export const getAllowCustomThemes = (state: GlobalState) => getConfig(state).AllowCustomThemes === 'true';

export const getSyncedLightTheme = createSelector(
    'getSyncedLightTheme',
    getLightTheme,
    getDefaultLightTheme,
    getAllowedThemeKeys,
    getAllowCustomThemes,
    (theme, defaultTheme, allowedKeys, allowCustom) => getAllowedTheme(theme, defaultTheme, 'light', allowedKeys, allowCustom),
);

export const getSyncedDarkTheme = createSelector(
    'getSyncedDarkTheme',
    getDarkTheme,
    getDefaultDarkTheme,
    getAllowedThemeKeys,
    getAllowCustomThemes,
    (theme, defaultTheme, allowedKeys, allowCustom) => getAllowedTheme(theme, defaultTheme, 'dark', allowedKeys, allowCustom),
);

export function getTheme(state: GlobalState): Theme {
    if (!getIsSystemThemeEnabled(state)) {
        return getManualTheme(state);
    }

    return getSystemDarkMode(state) ? getSyncedDarkTheme(state) : getSyncedLightTheme(state);
}

// getGlobalUserTheme is getTheme for pages outside any team, such as the System Console: it ignores team themes.
export function getGlobalUserTheme(state: GlobalState): Theme {
    return getIsSystemThemeEnabled(state) ? getTheme(state) : getGlobalTheme(state);
}

export function makeGetStyleFromTheme<Style>(): (state: GlobalState, getStyleFromTheme: (theme: Theme) => Style) => Style {
    return createSelector(
        'makeGetStyleFromTheme',
        getTheme,
        (state: GlobalState, getStyleFromTheme: (theme: Theme) => Style) => getStyleFromTheme,
        (theme, getStyleFromTheme) => {
            return getStyleFromTheme(theme);
        },
    );
}

export function shouldShowJoinLeaveMessages(state: GlobalState) {
    const config = getConfig(state);
    const enableJoinLeaveMessage = config.EnableJoinLeaveMessageByDefault === 'true';

    // This setting is true or not set if join/leave messages are to be displayed
    return getBool(state, Preferences.CATEGORY_ADVANCED_SETTINGS, Preferences.ADVANCED_FILTER_JOIN_LEAVE, enableJoinLeaveMessage);
}

// shouldShowUnreadsCategory returns true if the user has unereads grouped separately with the new sidebar enabled.
export const shouldShowUnreadsCategory: (state: GlobalState, userPreferences?: PreferencesType) => boolean = createSelector(
    'shouldShowUnreadsCategory',
    (state: GlobalState, userPreferences?: PreferencesType) => get(state, Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION, '', userPreferences),
    (state: GlobalState, userPreferences?: PreferencesType) => get(state, Preferences.CATEGORY_SIDEBAR_SETTINGS, '', '', userPreferences),
    (state: GlobalState) => getConfig(state).ExperimentalGroupUnreadChannels,
    (userPreference: string, oldUserPreference: string, serverDefault?: string): boolean => {
        // Prefer the show_unread_section user preference over the previous version
        if (userPreference) {
            return userPreference === 'true';
        }

        if (oldUserPreference) {
            return JSON.parse(oldUserPreference).unreads_at_top === 'true';
        }

        // The user setting is not set, so use the system default
        return serverDefault === General.DEFAULT_ON;
    },
);

export function getUnreadScrollPositionPreference(state: GlobalState, userPreferences?: PreferencesType): string {
    return get(state, Preferences.CATEGORY_ADVANCED_SETTINGS, Preferences.UNREAD_SCROLL_POSITION, Preferences.UNREAD_SCROLL_POSITION_START_FROM_LEFT, userPreferences);
}

export function getCollapsedThreadsPreference(state: GlobalState): string {
    const configValue = getConfig(state)?.CollapsedThreads;
    let preferenceDefault = Preferences.COLLAPSED_REPLY_THREADS_OFF;

    if (configValue === CollapsedThreads.DEFAULT_ON || configValue === CollapsedThreads.ALWAYS_ON) {
        preferenceDefault = Preferences.COLLAPSED_REPLY_THREADS_ON;
    }

    return get(
        state,
        Preferences.CATEGORY_DISPLAY_SETTINGS,
        Preferences.COLLAPSED_REPLY_THREADS,
        preferenceDefault,
    );
}

export function getCollapsedThreadsPreferenceFromPreferences(state: GlobalState, userPreferences: PreferencesType): string {
    const configValue = getConfig(state)?.CollapsedThreads;
    let preferenceDefault = Preferences.COLLAPSED_REPLY_THREADS_OFF;

    if (configValue === CollapsedThreads.DEFAULT_ON || configValue === CollapsedThreads.ALWAYS_ON) {
        preferenceDefault = Preferences.COLLAPSED_REPLY_THREADS_ON;
    }

    return getFromPreferences(
        userPreferences,
        Preferences.CATEGORY_DISPLAY_SETTINGS,
        Preferences.COLLAPSED_REPLY_THREADS,
        preferenceDefault,
    );
}

export function isCollapsedThreadsAllowed(state: GlobalState): boolean {
    return Boolean(getConfig(state)) && getConfig(state).CollapsedThreads !== undefined && getConfig(state).CollapsedThreads !== CollapsedThreads.DISABLED;
}

export function isCollapsedThreadsEnabled(state: GlobalState): boolean {
    const isAllowed = isCollapsedThreadsAllowed(state);
    const userPreference = getCollapsedThreadsPreference(state);

    return isAllowed && (userPreference === Preferences.COLLAPSED_REPLY_THREADS_ON || getConfig(state).CollapsedThreads === CollapsedThreads.ALWAYS_ON);
}

export function isCollapsedThreadsEnabledForUser(state: GlobalState, userPreferences: PreferencesType): boolean {
    const isAllowed = isCollapsedThreadsAllowed(state);
    const userPreference = getCollapsedThreadsPreferenceFromPreferences(state, userPreferences);

    return isAllowed && (userPreference === Preferences.COLLAPSED_REPLY_THREADS_ON || getConfig(state).CollapsedThreads === CollapsedThreads.ALWAYS_ON);
}

export function isGroupChannelManuallyVisible(state: GlobalState, channelId: string): boolean {
    return getBool(state, Preferences.CATEGORY_GROUP_CHANNEL_SHOW, channelId, false);
}

export function isCustomGroupsEnabled(state: GlobalState): boolean {
    return getConfig(state).EnableCustomGroups === 'true';
}

export function getIsOnboardingFlowEnabled(state: GlobalState): boolean {
    return getConfig(state).EnableOnboardingFlow === 'true';
}

export function getHasDismissedSystemConsoleLimitReached(state: GlobalState): boolean {
    return getBool(state, Preferences.CATEGORY_UPGRADE_CLOUD, Preferences.SYSTEM_CONSOLE_LIMIT_REACHED, false);
}

export function syncedDraftsAreAllowed(state: GlobalState): boolean {
    return getConfig(state).AllowSyncedDrafts === 'true';
}

export function syncedDraftsAreAllowedAndEnabled(state: GlobalState): boolean {
    const isConfiguredForFeature = getConfig(state).AllowSyncedDrafts === 'true';
    const isConfiguredForUser = getBool(state, Preferences.CATEGORY_ADVANCED_SETTINGS, Preferences.ADVANCED_SYNC_DRAFTS, true);

    return isConfiguredForFeature && isConfiguredForUser;
}

export function getVisibleDmGmLimit(state: GlobalState, userPreferences?: PreferencesType) {
    const defaultLimit = 40;
    return getInt(state, Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS, defaultLimit, userPreferences);
}

export function getWysiwygEditorPreference(state: GlobalState): boolean {
    return getBool(state, Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.WYSIWYG_EDITOR, Preferences.WYSIWYG_EDITOR_DEFAULT === 'true');
}

export const getOverageBannerPreferences = makeGetCategory('getOverageBannerPreferences', Preferences.CATEGORY_OVERAGE_USERS_BANNER);
export const getPostHistoryLimitBannerPreferences = makeGetCategory('getPostHistoryLimitBannerPreferences', Preferences.CATEGORY_POST_HISTORY_LIMIT_BANNER);
