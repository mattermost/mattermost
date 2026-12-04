// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PreferenceType} from '@mattermost/types/preferences';

import {PreferenceTypes} from 'mattermost-redux/action_types';
import {Client4} from 'mattermost-redux/client';
import {getMyPreferences as getMyPreferencesSelector, getThemePreferences} from 'mattermost-redux/selectors/entities/preferences';
import type {Theme} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import type {ActionFuncAsync, ThunkActionFunc} from 'mattermost-redux/types/actions';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import {bindClientFunc} from './helpers';

import {Preferences} from '../constants';

export function deletePreferences(userId: string, preferences: PreferenceType[]): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();
        const myPreferences = getMyPreferencesSelector(state);
        const currentPreferences = preferences.map((pref) => myPreferences[getPreferenceKey(pref.category, pref.name)]);

        (async function deletePreferencesWrapper() {
            try {
                dispatch({
                    type: PreferenceTypes.DELETED_PREFERENCES,
                    data: preferences,
                });

                await Client4.deletePreferences(userId, preferences);
            } catch {
                dispatch({
                    type: PreferenceTypes.RECEIVED_PREFERENCES,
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

        await dispatch(savePreferences(currentUserId, [preference]));
        return {data: true};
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
        const theme = selection.enabled ? selection.light : selection.manual;
        if (theme) {
            const name = selection.enabled ? '' : selection.teamId ?? '';
            preferences.push({user_id: userId, category: Preferences.CATEGORY_THEME, name, value: JSON.stringify(theme)});
        }
        if (selection.enabled && selection.dark) {
            preferences.push({user_id: userId, category: Preferences.CATEGORY_DARK_THEME, name: '', value: JSON.stringify(selection.dark)});
        }

        const {error} = await dispatch(bindClientFunc({
            clientFunc: Client4.savePreferences,
            params: [userId, preferences],
        }));
        if (error) {
            return {error};
        }

        if (userId === getCurrentUserId(getState())) {
            dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: preferences});
        }
        return {data: true};
    };
}

export function deleteTeamSpecificThemes(): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();

        const themePreferences: PreferenceType[] = getThemePreferences(state);
        const currentUserId = getCurrentUserId(state);

        const toDelete = themePreferences.filter((pref) => pref.name !== '');
        if (toDelete.length > 0) {
            await dispatch(deletePreferences(currentUserId, toDelete));
        }

        return {data: true};
    };
}
