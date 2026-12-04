// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {savePreferences} from 'mattermost-redux/actions/preferences';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {getSpacesSectionCollapsed} from 'selectors/views/space_sidebar';

import {Preferences} from 'utils/constants';

import type {ActionFuncAsync} from 'types/store';

export function toggleSpacesSectionCollapsed(): ActionFuncAsync {
    return (dispatch, getState) => {
        const state = getState();
        const userId = getCurrentUserId(state);

        return dispatch(savePreferences(userId, [{
            user_id: userId,
            category: Preferences.CATEGORY_SIDEBAR_SETTINGS,
            name: Preferences.SPACES_SECTION_COLLAPSED,
            value: String(!getSpacesSectionCollapsed(state)),
        }]));
    };
}
