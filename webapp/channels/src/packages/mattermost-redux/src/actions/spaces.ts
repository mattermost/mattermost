// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {batchActions} from 'redux-batched-actions';

import type {Channel} from '@mattermost/types/channels';
import type {SpaceChildResult, SpaceSummary} from '@mattermost/types/spaces';

import {ChannelTypes, SpaceTypes} from 'mattermost-redux/action_types';
import {Client4} from 'mattermost-redux/client';
import {getChannel} from 'mattermost-redux/selectors/entities/channels';
import {isSpacesEnabled} from 'mattermost-redux/selectors/entities/general';
import {getMyTeams} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import type {ActionFuncAsync} from 'mattermost-redux/types/actions';

import {addCreatedChannelToStore} from './channels';
import {logError} from './errors';
import {forceLogoutIfNecessary} from './helpers';

// Responses can arrive out of order when several space_updated events land together, so only the most recent
// request for a team is allowed to write to the store.
const latestFetchByTeam: Record<string, number> = {};

export function fetchSpaces(teamId: string): ActionFuncAsync<SpaceSummary[]> {
    return async (dispatch, getState) => {
        if (!teamId || !isSpacesEnabled(getState())) {
            return {data: []};
        }

        const requestId = (latestFetchByTeam[teamId] ?? 0) + 1;
        latestFetchByTeam[teamId] = requestId;

        // Logging out clears the summaries, so a response to a request made before it must not put them back:
        // the next session would see the names of spaces it may not be allowed to.
        const requestUserId = getCurrentUserId(getState());

        let spaces: SpaceSummary[];
        try {
            spaces = await Client4.getSpaces(teamId);
        } catch (error) {
            forceLogoutIfNecessary(error, dispatch, getState);
            dispatch(logError(error));
            return {error};
        }

        if (latestFetchByTeam[teamId] === requestId && getCurrentUserId(getState()) === requestUserId) {
            dispatch({
                type: SpaceTypes.RECEIVED_SPACES,
                data: {teamId, spaces: spaces ?? []},
            });
        }

        return {data: spaces};
    };
}

// Summaries are kept for every team the user is in, not only the current one: they are what tells a space from a
// channel in lists that span teams, such as the places a post can be forwarded to.
export function fetchSpacesForMyTeams(): ActionFuncAsync {
    return async (dispatch, getState) => {
        if (!isSpacesEnabled(getState())) {
            return {data: true};
        }

        await Promise.all(getMyTeams(getState()).map((team) => dispatch(fetchSpaces(team.id))));
        return {data: true};
    };
}

export function createSpace(teamId: string, channel: Partial<Channel> & Pick<Channel, 'name' | 'display_name' | 'type'>): ActionFuncAsync<Channel> {
    return async (dispatch, getState) => {
        let created;
        try {
            created = await Client4.createSpace(teamId, channel);
        } catch (error) {
            forceLogoutIfNecessary(error, dispatch, getState);
            dispatch({type: ChannelTypes.CREATE_CHANNEL_FAILURE, error});
            dispatch(logError(error));
            return {error};
        }

        await dispatch(addCreatedChannelToStore(created, getCurrentUserId(getState())));
        await dispatch(fetchSpaces(teamId));

        return {data: created};
    };
}

// A response to an add or remove can arrive after a websocket event has already moved the channel somewhere
// else, so it only changes a channel that is still where the request left it.
function receivedChannelSpaceIds(
    channelIds: string[],
    spaceId: string,
    getChannelFromState: (id: string) => Channel | undefined,
    isExpectedPriorSpaceId: (currentSpaceId: string) => boolean,
) {
    const actions = [];
    for (const channelId of channelIds) {
        const channel = getChannelFromState(channelId);
        const currentSpaceId = channel?.space_id ?? '';
        if (channel && currentSpaceId !== spaceId && isExpectedPriorSpaceId(currentSpaceId)) {
            actions.push({type: ChannelTypes.RECEIVED_CHANNEL, data: {...channel, space_id: spaceId}});
        }
    }
    return actions;
}

export function addSpaceChildren(spaceId: string, channelIds: string[]): ActionFuncAsync<SpaceChildResult[]> {
    return async (dispatch, getState) => {
        let results: SpaceChildResult[];
        try {
            results = await Client4.addSpaceChildren(spaceId, channelIds);
        } catch (error) {
            forceLogoutIfNecessary(error, dispatch, getState);
            dispatch(logError(error));
            return {error};
        }

        const state = getState();
        const addedIds = results.filter((result) => !result.error).map((result) => result.channel_id);
        const actions = receivedChannelSpaceIds(addedIds, spaceId, (id) => getChannel(state, id), (current) => current === '');
        if (actions.length > 0) {
            dispatch(batchActions(actions));
        }

        const space = getChannel(state, spaceId);
        if (space?.team_id) {
            dispatch(fetchSpaces(space.team_id));
        }

        return {data: results};
    };
}

export function removeSpaceChild(spaceId: string, childId: string): ActionFuncAsync {
    return async (dispatch, getState) => {
        try {
            await Client4.removeSpaceChild(spaceId, childId);
        } catch (error) {
            forceLogoutIfNecessary(error, dispatch, getState);
            dispatch(logError(error));
            return {error};
        }

        const state = getState();
        const actions = receivedChannelSpaceIds([childId], '', (id) => getChannel(state, id), (current) => current === spaceId);
        if (actions.length > 0) {
            dispatch(batchActions(actions));
        }

        const space = getChannel(state, spaceId);
        if (space?.team_id) {
            dispatch(fetchSpaces(space.team_id));
        }

        return {data: true};
    };
}
