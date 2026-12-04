// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {saveTheme, deleteTeamSpecificThemes, saveSystemThemePreferences} from 'mattermost-redux/actions/preferences';
import {getSystemDarkMode} from 'mattermost-redux/selectors/entities/general';
import {getTheme, getThemePreferences, getManualTheme, getSyncedLightTheme, getSyncedDarkTheme, getIsSystemThemeEnabled} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentTeamId, getMyTeamsCount} from 'mattermost-redux/selectors/entities/teams';

import type {GlobalState} from 'types/store';

import UserSettingsTheme from './user_settings_theme';

function mapStateToProps(state: GlobalState) {
    return {
        currentTeamId: getCurrentTeamId(state),
        theme: getTheme(state),
        manualTheme: getManualTheme(state),
        lightTheme: getSyncedLightTheme(state),
        darkTheme: getSyncedDarkTheme(state),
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
        }, dispatch),
    };
}

export default connect(mapStateToProps, mapDispatchToProps)(UserSettingsTheme);
