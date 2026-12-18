// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PreferenceType} from '@mattermost/types/preferences';

import {PreferenceTypes} from 'mattermost-redux/action_types';
import {Client4} from 'mattermost-redux/client';
import {getMyPreferences as getMyPreferencesSelector, getThemePreferences, getUserPreferences as getUserPreferencesSelector} from 'mattermost-redux/selectors/entities/preferences';
import type {Theme} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import type {ActionFuncAsync, ThunkActionFunc} from 'mattermost-redux/types/actions';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import {bindClientFunc} from './helpers';

import {Preferences} from '../constants';

export function deletePreferences(userId: string, preferences: PreferenceType[]): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();

        // Preferences of another user (for example, an admin using Manage User Settings) live in
        // the userPreferences store, so they must not be removed from the signed-in user's preferences.
        const isCurrentUser = userId === getCurrentUserId(state);
        const storedPreferences = isCurrentUser ? getMyPreferencesSelector(state) : getUserPreferencesSelector(state, userId) || {};
        const currentPreferences = preferences.
            map((pref) => storedPreferences[getPreferenceKey(pref.category, pref.name)]).
            filter(Boolean);

        (async function deletePreferencesWrapper() {
            try {
                dispatch({
                    type: isCurrentUser ? PreferenceTypes.DELETED_PREFERENCES : PreferenceTypes.DELETED_USER_PREFERENCES,
                    data: preferences,
                });

                await Client4.deletePreferences(userId, preferences);
            } catch {
                dispatch({
                    type: isCurrentUser ? PreferenceTypes.RECEIVED_PREFERENCES : PreferenceTypes.RECEIVED_USER_PREFERENCES,
                    data: currentPreferences,
                });
            }
        }());

        return {data: true};
    };
}

export function getMyPreferences() {
    return bindClientFunc({
        clientFunc: Client4.getMyPreferences,
        onSuccess: PreferenceTypes.RECEIVED_ALL_PREFERENCES,
    });
}

// used for fetching some other user's preferences other than current user
export function getUserPreferences(userID: string) {
    return bindClientFunc({
        clientFunc: () => Client4.getUserPreferences(userID),
        onSuccess: PreferenceTypes.RECEIVED_USER_ALL_PREFERENCES,
    });
}

export function setCustomStatusInitialisationState(initializationState: Record<string, boolean>): ThunkActionFunc<void> {
    return async (dispatch, getState) => {
        const state = getState();
        const currentUserId = getCurrentUserId(state);
        const preference: PreferenceType = {
            user_id: currentUserId,
            category: Preferences.CATEGORY_CUSTOM_STATUS,
            name: Preferences.NAME_CUSTOM_STATUS_TUTORIAL_STATE,
            value: JSON.stringify(initializationState),
        };
        await dispatch(savePreferences(currentUserId, [preference]));
    };
}

export function savePreferences(userId: string, preferences: PreferenceType[]): ActionFuncAsync {
    return async (dispatch, getState) => {
        (async function savePreferencesWrapper() {
            const state = getState();
            const currentUserId = getCurrentUserId(state);
            const actionType = userId === currentUserId ? PreferenceTypes.RECEIVED_PREFERENCES : PreferenceTypes.RECEIVED_USER_PREFERENCES;

            try {
                dispatch({
                    type: actionType,
                    data: preferences,
                });

                await Client4.savePreferences(userId, preferences);
            } catch {
                dispatch({
                    type: PreferenceTypes.DELETED_PREFERENCES,
                    data: preferences,
                });
            }
        }());

        return {data: true};
    };
}

export function saveTheme(teamId: string, theme: Theme): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();
        const currentUserId = getCurrentUserId(state);
        const preference: PreferenceType = {
            user_id: currentUserId,
            category: Preferences.CATEGORY_THEME,
            name: teamId || '',
            value: JSON.stringify(theme),
        };

        return dispatch(saveThemePreferences(currentUserId, [preference]));
    };
}

type ThemeSelection = {enabled: true; light?: Theme; dark?: Theme} | {enabled: false; manual?: Theme; teamId?: string};

export function saveSystemThemePreferences(selection: ThemeSelection): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const userId = getCurrentUserId(getState());
        const preferences: PreferenceType[] = [{
            user_id: userId,
            category: Preferences.CATEGORY_DISPLAY_SETTINGS,
            name: Preferences.SYNC_THEME_WITH_OS,
            value: String(selection.enabled),
        }];
        if (selection.enabled && selection.light) {
            preferences.push({user_id: userId, category: Preferences.CATEGORY_LIGHT_THEME, name: '', value: JSON.stringify(selection.light)});
        }
        if (!selection.enabled && selection.manual) {
            preferences.push({user_id: userId, category: Preferences.CATEGORY_THEME, name: selection.teamId ?? '', value: JSON.stringify(selection.manual)});
        }
        if (selection.enabled && selection.dark) {
            preferences.push({user_id: userId, category: Preferences.CATEGORY_DARK_THEME, name: '', value: JSON.stringify(selection.dark)});
        }

        return dispatch(saveThemePreferences(userId, preferences));
    };
}

function saveThemePreferences(userId: string, preferences: PreferenceType[]): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const {error} = await dispatch(bindClientFunc({
            clientFunc: Client4.savePreferences,
            params: [userId, preferences],
        }));
        if (error) {
            return {error};
        }

        if (userId !== getCurrentUserId(getState())) {
            return {data: false};
        }
        dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: preferences});
        return {data: true};
    };
}

export function deleteTeamSpecificThemes(currentUserId: string): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();

        if (currentUserId !== getCurrentUserId(state)) {
            return {data: false};
        }

        const themePreferences: PreferenceType[] = getThemePreferences(state);
        const toDelete = themePreferences.filter((pref) => pref.name !== '');

        // The preferences API accepts up to 100 entries per request.
        const batchSize = 100;
        for (let i = 0; i < toDelete.length; i += batchSize) {
            const batch = toDelete.slice(i, i + batchSize);

            // Stop at the first failed batch so the remaining overrides can be retried.
            // eslint-disable-next-line no-await-in-loop
            const {error} = await dispatch(bindClientFunc({
                clientFunc: Client4.deletePreferences,
                params: [currentUserId, batch],
            }));
            if (error) {
                return {error};
            }
            if (currentUserId !== getCurrentUserId(getState())) {
                return {data: false};
            }
            dispatch({type: PreferenceTypes.DELETED_PREFERENCES, data: batch});
        }

        return {data: true};
    };
}
