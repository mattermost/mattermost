// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {getLogErrorAction} from 'mattermost-redux/actions/errors';
import {saveTheme, deleteTeamSpecificThemes, saveSystemThemePreferences} from 'mattermost-redux/actions/preferences';
import {getSystemDarkMode} from 'mattermost-redux/selectors/entities/general';
import {getTheme, getThemePreferences, getManualTheme, getLightTheme, getDarkTheme, getSyncedLightTheme, getSyncedDarkTheme, getIsSystemThemeEnabled, getAllowedThemeKeys, getCustomDefaultTheme} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentTeamId, getMyTeamsCount} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {AnnouncementBarTypes} from 'utils/constants';
import {localizeMessage} from 'utils/utils';

import type {GlobalState, ThunkActionFunc} from 'types/store';

import UserSettingsTheme, {saveFailedMessage} from './user_settings_theme';

export function getApplyToAllTeams(state: GlobalState) {
    // Without the scope checkbox, a global save is the only way to update the theme used by teams joined later.
    return getMyTeamsCount(state) <= 1 || getThemePreferences(state).every((pref) => !pref.name);
}

// getHasManualTheme tells whether the user has chosen a theme for when sync is off, for all teams or this one.
export function getHasManualTheme(state: GlobalState) {
    const currentTeamId = getCurrentTeamId(state);
    return getThemePreferences(state).some((pref) => !pref.name || pref.name === currentTeamId);
}

function mapStateToProps(state: GlobalState) {
    return {
        currentTeamId: getCurrentTeamId(state),
        currentUserId: getCurrentUserId(state),
        allowedThemeKeys: getAllowedThemeKeys(state),
        customDefaultLight: getCustomDefaultTheme(state, 'light'),
        customDefaultDark: getCustomDefaultTheme(state, 'dark'),
        customDefaultManual: getCustomDefaultTheme(state),
        theme: getTheme(state),
        manualTheme: getManualTheme(state),
        lightTheme: getSyncedLightTheme(state),
        darkTheme: getSyncedDarkTheme(state),
        savedLightTheme: getLightTheme(state),
        savedDarkTheme: getDarkTheme(state),
        syncEnabled: getIsSystemThemeEnabled(state),
        systemDarkMode: getSystemDarkMode(state),
        applyToAllTeams: getApplyToAllTeams(state),
        hasManualTheme: getHasManualTheme(state),
        showAllTeamsCheckbox: getMyTeamsCount(state) > 1,
    };
}

export function notifySaveFailed(userId: string): ThunkActionFunc<void> {
    return (dispatch, getState) => {
        if (getCurrentUserId(getState()) !== userId) {
            return;
        }

        // The announcement bar treats a string message as a message id, and English loads no message file.
        dispatch(getLogErrorAction({type: AnnouncementBarTypes.WARNING, message: localizeMessage(saveFailedMessage)}, true));
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators({
            saveTheme,
            deleteTeamSpecificThemes,
            saveSystemThemePreferences,
            notifySaveFailed,
        }, dispatch),
    };
}

export default connect(mapStateToProps, mapDispatchToProps)(UserSettingsTheme);
