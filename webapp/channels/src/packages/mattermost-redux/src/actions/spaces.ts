// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {batchActions} from 'redux-batched-actions';

import type {Channel} from '@mattermost/types/channels';
import type {SpaceChildResult, SpaceSummary} from '@mattermost/types/spaces';
import type {GlobalState} from '@mattermost/types/store';

import {ChannelTypes, SpaceTypes} from 'mattermost-redux/action_types';
import {Client4} from 'mattermost-redux/client';
import {getChannel} from 'mattermost-redux/selectors/entities/channels';
import {isSpacesEnabled} from 'mattermost-redux/selectors/entities/general';
import {getMyTeams} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import type {ActionFuncAsync, DispatchFunc, GetStateFunc} from 'mattermost-redux/types/actions';

import {addCreatedChannelToStore} from './channels';
import {logError} from './errors';
import {forceLogoutIfNecessary} from './helpers';

// Responses can arrive out of order when several space_updated events land together, so only the most recent
// request for a team is allowed to write to the store.
const latestFetchByTeam: Record<string, number> = {};

// A team whose summaries have not loaded hides its ordinary channels from pickers, so a failed load is retried
// instead of waiting for the next team switch: on its own after these delays, a bounded number of times, and
// whenever a picker asks for the teams that are still missing, at most once per cooldown for each team.
export const SPACE_FETCH_RETRY_DELAYS_MS = [2000, 10000, 30000];
export const SPACE_FETCH_RETRY_COOLDOWN_MS = 10000;

const pendingFetchesByTeam: Record<string, number> = {};
const lastFetchStartByTeam: Record<string, number> = {};
const retryTimerByTeam: Record<string, ReturnType<typeof setTimeout>> = {};

function hasLoadedSpaces(state: GlobalState, teamId: string): boolean {
    return Boolean(state.entities.spaces?.byTeam) && teamId in state.entities.spaces.byTeam;
}

export function fetchSpaces(teamId: string, retryAttempt = 0): ActionFuncAsync<SpaceSummary[]> {
    return async (dispatch, getState) => {
        if (!teamId || !isSpacesEnabled(getState())) {
            return {data: []};
        }

        const requestId = (latestFetchByTeam[teamId] ?? 0) + 1;
        latestFetchByTeam[teamId] = requestId;
        lastFetchStartByTeam[teamId] = Date.now();
        clearTimeout(retryTimerByTeam[teamId]);

        // Logging out clears the summaries, so a response to a request made before it must not put them back:
        // the next session would see the names of spaces it may not be allowed to.
        const requestUserId = getCurrentUserId(getState());

        let spaces: SpaceSummary[];
        pendingFetchesByTeam[teamId] = (pendingFetchesByTeam[teamId] ?? 0) + 1;
        try {
            spaces = await Client4.getSpaces(teamId);
        } catch (error) {
            forceLogoutIfNecessary(error, dispatch, getState);
            dispatch(logError(error));
            scheduleSpaceFetchRetry(dispatch, getState, teamId, requestId, requestUserId, retryAttempt);
            return {error};
        } finally {
            pendingFetchesByTeam[teamId]--;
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

function scheduleSpaceFetchRetry(
    dispatch: DispatchFunc,
    getState: GetStateFunc,
    teamId: string,
    requestId: number,
    requestUserId: string,
    retryAttempt: number,
) {
    if (retryAttempt >= SPACE_FETCH_RETRY_DELAYS_MS.length || hasLoadedSpaces(getState(), teamId)) {
        return;
    }

    retryTimerByTeam[teamId] = setTimeout(() => {
        // Another request for the team has started since, and it takes care of what follows.
        if (latestFetchByTeam[teamId] !== requestId) {
            return;
        }

        const state = getState();
        const stillMember = getMyTeams(state).some((team) => team.id === teamId);
        if (!stillMember || getCurrentUserId(state) !== requestUserId || hasLoadedSpaces(state, teamId)) {
            return;
        }

        dispatch(fetchSpaces(teamId, retryAttempt + 1));
    }, SPACE_FETCH_RETRY_DELAYS_MS[retryAttempt]);
}

// Fetches the summaries of the teams that have none, because an earlier load failed or has not started. A team
// that is loading, or was tried less than a cooldown ago, is left alone, so a picker can ask on every keystroke.
export function fetchMissingSpaces(): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();
        if (!isSpacesEnabled(state)) {
            return {data: true};
        }

        const now = Date.now();
        const missing = getMyTeams(state).filter((team) => {
            return !hasLoadedSpaces(state, team.id) &&
                !pendingFetchesByTeam[team.id] &&
                now - (lastFetchStartByTeam[team.id] ?? -Infinity) >= SPACE_FETCH_RETRY_COOLDOWN_MS;
        });

        await Promise.all(missing.map((team) => dispatch(fetchSpaces(team.id))));
        return {data: true};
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

        await dispatch(addCreatedChannelToStore(created, getCurrentUserId(getState()), true));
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
