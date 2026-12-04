// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {StatusOK} from '@mattermost/types/client4';
import type {SpaceChildResult, SpaceSummary} from '@mattermost/types/spaces';

import {UserTypes} from 'mattermost-redux/action_types';
import * as Actions from 'mattermost-redux/actions/spaces';
import {Client4} from 'mattermost-redux/client';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

function makeSummary(id: string, overrides: Partial<SpaceSummary> = {}): SpaceSummary {
    return {id, team_id: 'team1', name: id, display_name: id, type: 'O', purpose: '', is_member: true, ...overrides};
}

function defer<T>() {
    let resolve: (value: T) => void = () => {};
    const promise = new Promise<T>((res) => {
        resolve = res;
    });
    return {promise, resolve};
}

describe('Actions.Spaces', () => {
    const teamId = 'team1';

    function makeStore(flag = 'true') {
        return configureStore({
            entities: {
                general: {config: {FeatureFlagSpaces: flag}},
                teams: {currentTeamId: teamId},
                users: {currentUserId: 'user1'},
            },
        } as any);
    }

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    afterEach(() => {
        jest.restoreAllMocks();
        nock.cleanAll();
    });

    describe('fetchSpaces', () => {
        it('stores the summaries of the team', async () => {
            const store = makeStore();
            nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(200, [makeSummary('space1'), makeSummary('space2', {is_member: false})]);

            const result = await store.dispatch(Actions.fetchSpaces(teamId));

            expect(result.error).toBeUndefined();
            expect(store.getState().entities.spaces.byTeam[teamId].map((space: SpaceSummary) => space.id)).toEqual(['space1', 'space2']);
        });

        it('does not call the server when the feature is off', async () => {
            const store = makeStore('false');
            const scope = nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(200, [makeSummary('space1')]);

            await store.dispatch(Actions.fetchSpaces(teamId));

            expect(scope.isDone()).toBe(false);
            expect(store.getState().entities.spaces.byTeam).toEqual({});
        });

        it('returns the error and keeps the old summaries when the request fails', async () => {
            const store = makeStore();
            nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(200, [makeSummary('space1')]);
            await store.dispatch(Actions.fetchSpaces(teamId));

            nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(500, {message: 'failed'});
            const result = await store.dispatch(Actions.fetchSpaces(teamId));

            expect(result.error).toBeDefined();
            expect(store.getState().entities.spaces.byTeam[teamId].map((space: SpaceSummary) => space.id)).toEqual(['space1']);
        });
    });

    describe('fetchSpaces across logout', () => {
        it('does not store a response that arrives after logout', async () => {
            const store = makeStore();
            const deferred = defer<SpaceSummary[]>();
            jest.spyOn(Client4, 'getSpaces').mockReturnValueOnce(deferred.promise);

            const pending = store.dispatch(Actions.fetchSpaces(teamId));
            await store.dispatch({type: UserTypes.LOGOUT_SUCCESS, data: {}});
            deferred.resolve([makeSummary('privateSpace')]);
            await pending;

            expect(store.getState().entities.spaces.byTeam).toEqual({});
        });
    });

    describe('fetchSpacesForMyTeams', () => {
        it('loads the summaries of every team the user is in', async () => {
            const store = configureStore({
                entities: {
                    general: {config: {FeatureFlagSpaces: 'true'}},
                    teams: {
                        currentTeamId: 'team1',
                        teams: {team1: {id: 'team1', delete_at: 0}, team2: {id: 'team2', delete_at: 0}, team3: {id: 'team3', delete_at: 0}},
                        myMembers: {team1: {team_id: 'team1'}, team2: {team_id: 'team2'}},
                    },
                    users: {currentUserId: 'user1'},
                },
            } as any);
            nock(Client4.getBaseRoute()).get('/teams/team1/spaces').reply(200, [makeSummary('space1')]);
            nock(Client4.getBaseRoute()).get('/teams/team2/spaces').reply(200, []);
            const notMine = nock(Client4.getBaseRoute()).get('/teams/team3/spaces').reply(200, []);

            await store.dispatch(Actions.fetchSpacesForMyTeams());

            const byTeam = store.getState().entities.spaces.byTeam;
            expect(Object.keys(byTeam).sort()).toEqual(['team1', 'team2']);
            expect(byTeam.team1.map((space: SpaceSummary) => space.id)).toEqual(['space1']);
            expect(notMine.isDone()).toBe(false);
        });

        it('does nothing while the feature is off', async () => {
            const store = makeStore('false');

            await store.dispatch(Actions.fetchSpacesForMyTeams());

            expect(store.getState().entities.spaces.byTeam).toEqual({});
        });
    });

    describe('retrying a failed load', () => {
        function makeTeamsStore(teamIds: string[], loaded: Record<string, SpaceSummary[]> = {}) {
            const teams: Record<string, {id: string; delete_at: number}> = {};
            const myMembers: Record<string, {team_id: string}> = {};
            for (const id of teamIds) {
                teams[id] = {id, delete_at: 0};
                myMembers[id] = {team_id: id};
            }
            return configureStore({
                entities: {
                    general: {config: {FeatureFlagSpaces: 'true'}},
                    teams: {currentTeamId: teamIds[0], teams, myMembers},
                    users: {currentUserId: 'user1'},
                    spaces: {byTeam: loaded},
                },
            } as any);
        }

        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            jest.clearAllTimers();
            jest.useRealTimers();
        });

        it('retries on its own after a delay and stores the summaries once a retry succeeds', async () => {
            const store = makeTeamsStore(['retryBackoff']);
            const getSpaces = jest.spyOn(Client4, 'getSpaces').
                mockRejectedValueOnce(new Error('down')).
                mockRejectedValueOnce(new Error('still down')).
                mockResolvedValueOnce([makeSummary('space1', {team_id: 'retryBackoff'})]);

            await store.dispatch(Actions.fetchSpaces('retryBackoff'));
            expect(store.getState().entities.spaces.byTeam).toEqual({});

            await jest.advanceTimersByTimeAsync(Actions.SPACE_FETCH_RETRY_DELAYS_MS[0]);
            expect(getSpaces).toHaveBeenCalledTimes(2);
            expect(store.getState().entities.spaces.byTeam).toEqual({});

            await jest.advanceTimersByTimeAsync(Actions.SPACE_FETCH_RETRY_DELAYS_MS[1]);
            expect(getSpaces).toHaveBeenCalledTimes(3);
            expect(store.getState().entities.spaces.byTeam.retryBackoff.map((space: SpaceSummary) => space.id)).toEqual(['space1']);

            await jest.advanceTimersByTimeAsync(120000);
            expect(getSpaces).toHaveBeenCalledTimes(3);
        });

        it('gives up after a bounded number of retries', async () => {
            const store = makeTeamsStore(['retryBounded']);
            const getSpaces = jest.spyOn(Client4, 'getSpaces').mockRejectedValue(new Error('down'));

            await store.dispatch(Actions.fetchSpaces('retryBounded'));
            await jest.advanceTimersByTimeAsync(10 * 60 * 1000);

            expect(getSpaces).toHaveBeenCalledTimes(1 + Actions.SPACE_FETCH_RETRY_DELAYS_MS.length);
            expect(store.getState().entities.spaces.byTeam).toEqual({});
        });

        it('stops retrying once the user is no longer in the team', async () => {
            const store = makeTeamsStore(['retryLeft']);
            const getSpaces = jest.spyOn(Client4, 'getSpaces').mockRejectedValue(new Error('down'));

            await store.dispatch(Actions.fetchSpaces('retryLeft'));
            await store.dispatch({type: UserTypes.LOGOUT_SUCCESS, data: {}});
            await jest.advanceTimersByTimeAsync(10 * 60 * 1000);

            expect(getSpaces).toHaveBeenCalledTimes(1);
        });

        it('fetchMissingSpaces loads only the teams that have no summaries yet', async () => {
            const store = makeTeamsStore(['missingLoaded', 'missingNew'], {missingLoaded: []});
            const getSpaces = jest.spyOn(Client4, 'getSpaces').mockResolvedValue([makeSummary('space1', {team_id: 'missingNew'})]);

            await store.dispatch(Actions.fetchMissingSpaces());

            expect(getSpaces).toHaveBeenCalledTimes(1);
            expect(getSpaces).toHaveBeenCalledWith('missingNew');
            expect(Object.keys(store.getState().entities.spaces.byTeam).sort()).toEqual(['missingLoaded', 'missingNew']);

            await store.dispatch(Actions.fetchMissingSpaces());
            expect(getSpaces).toHaveBeenCalledTimes(1);
        });

        it('fetchMissingSpaces retries a failed team on demand, but not more than once per cooldown', async () => {
            const store = makeTeamsStore(['missingFailed']);
            const getSpaces = jest.spyOn(Client4, 'getSpaces').
                mockRejectedValueOnce(new Error('down')).
                mockResolvedValueOnce([makeSummary('space1', {team_id: 'missingFailed'})]);

            await store.dispatch(Actions.fetchSpaces('missingFailed'));
            expect(getSpaces).toHaveBeenCalledTimes(1);

            await store.dispatch(Actions.fetchMissingSpaces());
            expect(getSpaces).toHaveBeenCalledTimes(1);

            jest.setSystemTime(Date.now() + Actions.SPACE_FETCH_RETRY_COOLDOWN_MS + 1);
            await store.dispatch(Actions.fetchMissingSpaces());
            expect(getSpaces).toHaveBeenCalledTimes(2);
            expect(store.getState().entities.spaces.byTeam.missingFailed.map((space: SpaceSummary) => space.id)).toEqual(['space1']);

            await jest.advanceTimersByTimeAsync(120000);
            expect(getSpaces).toHaveBeenCalledTimes(2);
        });

        it('fetchMissingSpaces does not start a second request for a team that is loading', async () => {
            const store = makeTeamsStore(['missingPending']);
            const deferred = defer<SpaceSummary[]>();
            const getSpaces = jest.spyOn(Client4, 'getSpaces').mockReturnValueOnce(deferred.promise);

            const first = store.dispatch(Actions.fetchSpaces('missingPending'));
            jest.setSystemTime(Date.now() + Actions.SPACE_FETCH_RETRY_COOLDOWN_MS + 1);
            await store.dispatch(Actions.fetchMissingSpaces());
            expect(getSpaces).toHaveBeenCalledTimes(1);

            deferred.resolve([]);
            await first;
            expect(store.getState().entities.spaces.byTeam.missingPending).toEqual([]);
        });

        it('fetchMissingSpaces does nothing while the feature is off', async () => {
            const store = makeStore('false');
            const getSpaces = jest.spyOn(Client4, 'getSpaces');

            await store.dispatch(Actions.fetchMissingSpaces());

            expect(getSpaces).not.toHaveBeenCalled();
        });
    });

    describe('createSpace', () => {
        it('adds the new space to the store as a channel and refetches the summaries', async () => {
            const store = makeStore();
            const created = TestHelper.fakeChannelWithId(teamId);
            nock(Client4.getBaseRoute()).post(`/teams/${teamId}/spaces`).reply(201, created);
            nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(200, [makeSummary(created.id)]);

            const result = await store.dispatch(Actions.createSpace(teamId, {name: created.name, display_name: created.display_name, type: 'O'}));

            expect(result.data?.id).toBe(created.id);
            const state = store.getState();
            expect(state.entities.channels.channels[created.id]).toBeDefined();
            expect(state.entities.channels.myMembers[created.id]).toBeDefined();
            expect(state.entities.spaces.byTeam[teamId].map((space: SpaceSummary) => space.id)).toEqual([created.id]);
        });

        it('returns the error and stores nothing when the server refuses', async () => {
            const store = makeStore();
            nock(Client4.getBaseRoute()).post(`/teams/${teamId}/spaces`).reply(400, {message: 'nope', id: 'store.sql_channel.save_channel.exists.app_error'});

            const result = await store.dispatch(Actions.createSpace(teamId, {name: 'space', display_name: 'Space', type: 'O'}));

            expect(result.error).toBeDefined();
            expect(store.getState().entities.spaces.byTeam).toEqual({});
        });
    });

    describe('addSpaceChildren and removeSpaceChild', () => {
        it('sets and clears space_id on the channels the server accepted', async () => {
            const store = makeStore();
            const space = TestHelper.fakeChannelWithId(teamId);
            const added = TestHelper.fakeChannelWithId(teamId);
            const rejected = TestHelper.fakeChannelWithId(teamId);
            await store.dispatch({type: 'RECEIVED_CHANNELS', data: [space, added, rejected]});

            nock(Client4.getBaseRoute()).post(`/channels/${space.id}/space/children`).reply(200, [
                {channel_id: added.id},
                {channel_id: rejected.id, error: 'app.channel.space.not_allowed'},
            ]);
            nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(200, [makeSummary(space.id)]);

            const addResult = await store.dispatch(Actions.addSpaceChildren(space.id, [added.id, rejected.id]));

            expect(addResult.data).toHaveLength(2);
            expect(store.getState().entities.channels.channels[added.id].space_id).toBe(space.id);
            expect(store.getState().entities.channels.channels[rejected.id].space_id).toBeFalsy();

            nock(Client4.getBaseRoute()).delete(`/channels/${space.id}/space/children/${added.id}`).reply(200, {status: 'OK'});
            nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(200, [makeSummary(space.id)]);

            const removeResult = await store.dispatch(Actions.removeSpaceChild(space.id, added.id));

            expect(removeResult.error).toBeUndefined();
            expect(store.getState().entities.channels.channels[added.id].space_id).toBe('');
        });

        it('does not move a channel a websocket event already moved while the add was in flight', async () => {
            const store = makeStore();
            const space = TestHelper.fakeChannelWithId(teamId);
            const channel = TestHelper.fakeChannelWithId(teamId);
            await store.dispatch({type: 'RECEIVED_CHANNELS', data: [space, channel]});

            const deferred = defer<SpaceChildResult[]>();
            jest.spyOn(Client4, 'addSpaceChildren').mockReturnValueOnce(deferred.promise);
            nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(200, [makeSummary(space.id)]);

            const pending = store.dispatch(Actions.addSpaceChildren(space.id, [channel.id]));
            await store.dispatch({type: 'RECEIVED_CHANNEL', data: {...channel, space_id: 'otherSpace'}});
            deferred.resolve([{channel_id: channel.id}]);
            await pending;

            expect(store.getState().entities.channels.channels[channel.id].space_id).toBe('otherSpace');
        });

        it('does not clear a channel a websocket event already moved to another space while the remove was in flight', async () => {
            const store = makeStore();
            const space = TestHelper.fakeChannelWithId(teamId);
            const channel = {...TestHelper.fakeChannelWithId(teamId), space_id: space.id};
            await store.dispatch({type: 'RECEIVED_CHANNELS', data: [space, channel]});

            const deferred = defer<StatusOK>();
            jest.spyOn(Client4, 'removeSpaceChild').mockReturnValueOnce(deferred.promise);
            nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(200, [makeSummary(space.id)]);

            const pending = store.dispatch(Actions.removeSpaceChild(space.id, channel.id));
            await store.dispatch({type: 'RECEIVED_CHANNEL', data: {...channel, space_id: 'otherSpace'}});
            deferred.resolve({status: 'OK'});
            await pending;

            expect(store.getState().entities.channels.channels[channel.id].space_id).toBe('otherSpace');
        });

        it('still applies the response when the channel is where the request left it', async () => {
            const store = makeStore();
            const space = TestHelper.fakeChannelWithId(teamId);
            const channel = {...TestHelper.fakeChannelWithId(teamId), space_id: space.id};
            await store.dispatch({type: 'RECEIVED_CHANNELS', data: [space, channel]});
            nock(Client4.getBaseRoute()).delete(`/channels/${space.id}/space/children/${channel.id}`).reply(200, {status: 'OK'});
            nock(Client4.getBaseRoute()).get(`/teams/${teamId}/spaces`).reply(200, [makeSummary(space.id)]);

            await store.dispatch(Actions.removeSpaceChild(space.id, channel.id));

            expect(store.getState().entities.channels.channels[channel.id].space_id).toBe('');
        });
    });
});
