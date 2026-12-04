// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {SpaceSummary} from '@mattermost/types/spaces';

import * as Actions from 'mattermost-redux/actions/spaces';
import {Client4} from 'mattermost-redux/client';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

function makeSummary(id: string, overrides: Partial<SpaceSummary> = {}): SpaceSummary {
    return {id, team_id: 'team1', name: id, display_name: id, type: 'O', purpose: '', is_member: true, ...overrides};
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
    });
});
