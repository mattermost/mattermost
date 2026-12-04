// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {getLogErrorAction} from 'mattermost-redux/actions/errors';
import {saveTheme, deleteTeamSpecificThemes, saveSystemThemePreferences} from 'mattermost-redux/actions/preferences';
import {getSystemDarkMode} from 'mattermost-redux/selectors/entities/general';
import {getTheme, getThemePreferences, getManualTheme, getLightTheme, getDarkTheme, getSyncedLightTheme, getSyncedDarkTheme, getIsSystemThemeEnabled, getAllowedThemeKeys} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentTeamId, getMyTeamsCount} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {AnnouncementBarTypes} from 'utils/constants';

import type {GlobalState, ThunkActionFunc} from 'types/store';

import UserSettingsTheme from './user_settings_theme';

function mapStateToProps(state: GlobalState) {
    return {
        currentTeamId: getCurrentTeamId(state),
        currentUserId: getCurrentUserId(state),
        allowedThemeKeys: getAllowedThemeKeys(state),
        theme: getTheme(state),
        manualTheme: getManualTheme(state),
        lightTheme: getSyncedLightTheme(state),
        darkTheme: getSyncedDarkTheme(state),
        savedLightTheme: getLightTheme(state),
        savedDarkTheme: getDarkTheme(state),
        syncEnabled: getIsSystemThemeEnabled(state),
        systemDarkMode: getSystemDarkMode(state),
        applyToAllTeams: getThemePreferences(state).every((pref) => !pref.name),
        showAllTeamsCheckbox: getMyTeamsCount(state) > 1,
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators({
            saveTheme,
            deleteTeamSpecificThemes,
            saveSystemThemePreferences,
            notifySaveFailed: (userId: string): ThunkActionFunc<void> => (send, getState) => {
                if (getCurrentUserId(getState()) === userId) {
                    send(getLogErrorAction({type: AnnouncementBarTypes.WARNING, message: 'user.settings.display.theme.saveFailed'}, true));
                }
            },
        }, dispatch),
    };
}

export default connect(mapStateToProps, mapDispatchToProps)(UserSettingsTheme);
