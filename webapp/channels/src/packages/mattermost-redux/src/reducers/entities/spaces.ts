// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {combineReducers} from 'redux';

import type {SpaceSummary, SpacesState} from '@mattermost/types/spaces';

import type {MMReduxAction} from 'mattermost-redux/action_types';
import {SpaceTypes, TeamTypes, UserTypes} from 'mattermost-redux/action_types';

function byTeam(state: SpacesState['byTeam'] = {}, action: MMReduxAction): SpacesState['byTeam'] {
    switch (action.type) {
    case SpaceTypes.RECEIVED_SPACES: {
        const {teamId, spaces} = action.data as {teamId: string; spaces: SpaceSummary[]};
        return {...state, [teamId]: spaces};
    }
    case TeamTypes.LEAVE_TEAM: {
        const teamId = action.data?.id;
        if (!teamId || !(teamId in state)) {
            return state;
        }

        const nextState = {...state};
        Reflect.deleteProperty(nextState, teamId);
        return nextState;
    }
    case UserTypes.LOGOUT_SUCCESS:
        return {};
    default:
        return state;
    }
}

export default combineReducers({
    byTeam,
});
