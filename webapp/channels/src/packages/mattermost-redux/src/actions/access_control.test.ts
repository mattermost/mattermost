// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {AccessControlPolicy, AccessControlPolicyActiveUpdate, PolicySimulationByUsersParams} from '@mattermost/types/access_control';
import type {Channel, ChannelSearchOpts} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import {AdminTypes, ChannelTypes, UserTypes} from 'mattermost-redux/action_types';
import * as AccessControlActions from 'mattermost-redux/actions/access_control';
import {Client4} from 'mattermost-redux/client';
import type {ActionResult} from 'mattermost-redux/types/actions';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

describe('Actions.AccessControl', () => {
    let store = configureStore();

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    beforeEach(() => {
        store = configureStore();
    });

    afterEach(() => {
        nock.cleanAll();
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    // Mocks one request and records the JSON body it received. Always assert
    // done() so a request that never fired fails the test.
    const mockRequest = (method: 'post' | 'put', path: string, status: number, reply: unknown, query?: Record<string, string>) => {
        let body: Record<string, unknown> = {};
        const interceptor = nock(Client4.getBaseRoute())[method](path, (b) => {
            body = b;
            return true;
        });
        if (query) {
            interceptor.query(query);
        }
        const scope = interceptor.reply(status, reply as nock.Body);
        return {done: () => scope.isDone(), body: () => body};
    };

    // Runs a thunk against a jest.fn() dispatch so tests can assert exactly
    // which actions it dispatched, while the real store still supplies state.
    const runWithSpy = async (thunk: (dispatch: jest.Mock, getState: typeof store.getState, extra: undefined) => Promise<ActionResult>) => {
        const dispatch = jest.fn((action) => action);
        const result = await thunk(dispatch, store.getState, undefined);
        return {result, dispatch};
    };

    const makePolicy = (id: string, type: string) => ({id, name: `Policy ${id.replace(/^\D+/, '')}`, type}) as AccessControlPolicy;
    const makeUser = (id: string, username: string) => ({id, username}) as UserProfile;
    const makeChannel = (id: string, name: string) => ({id, name, team_id: 'team1'}) as Channel;

    const seedPolicy = (policy: AccessControlPolicy) => {
        store.dispatch({type: AdminTypes.RECEIVED_ACCESS_CONTROL_POLICY, data: policy});
    };
    const seedProfile = (user: UserProfile) => {
        store.dispatch({type: UserTypes.RECEIVED_PROFILES, data: [user]});
    };

    describe('searchAccessControlPolicyChannels', () => {
        const channels = [makeChannel('chan1', 'one'), makeChannel('chan2', 'two')];
        const route = '/access_control_policies/policy1/resources/channels/search';

        it('posts term and opts, stores channel ids under the policy, and returns the data', async () => {
            const req = mockRequest('post', route, 200, {channels, total_count: 2});

            const result = await store.dispatch(AccessControlActions.searchAccessControlPolicyChannels('policy1', 'foo', {per_page: 5} as ChannelSearchOpts));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({term: 'foo', per_page: 5});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({channels, total_count: 2});

            const state = store.getState();
            expect(state.entities.admin.channelsForAccessControlPolicy.policy1).toEqual(['chan1', 'chan2']);
            expect(state.entities.channels.channels.chan1).toMatchObject({id: 'chan1', name: 'one'});
            expect(state.entities.channels.channels.chan2).toMatchObject({id: 'chan2', name: 'two'});
        });

        it('passes team_id as a query param when teamId is given', async () => {
            const req = mockRequest('post', route, 200, {channels: [channels[0]], total_count: 1}, {team_id: 'team1'});

            const result = await store.dispatch(AccessControlActions.searchAccessControlPolicyChannels('policy1', '', {} as ChannelSearchOpts, 'team1'));

            expect(req.done()).toBe(true);
            expect(result.data?.total_count).toBe(1);
            expect(store.getState().entities.admin.channelsForAccessControlPolicy.policy1).toEqual(['chan1']);
        });

        it('stores an empty list for the policy when no channels match', async () => {
            const req = mockRequest('post', route, 200, {channels: [], total_count: 0});

            const result = await store.dispatch(AccessControlActions.searchAccessControlPolicyChannels('policy1', 'zzz', {} as ChannelSearchOpts));

            expect(req.done()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({channels: [], total_count: 0});
            expect(store.getState().entities.admin.channelsForAccessControlPolicy.policy1).toEqual([]);
        });

        it('returns the error and keeps existing state on a server failure', async () => {
            store.dispatch({type: AdminTypes.RECEIVED_ACCESS_CONTROL_CHILD_POLICIES, data: {policy1: ['existing']}});
            store.dispatch({type: ChannelTypes.RECEIVED_CHANNELS, data: [makeChannel('existing', 'kept')]});
            const before = store.getState();

            const req = mockRequest('post', route, 403, {message: 'forbidden'});

            const result = await store.dispatch(AccessControlActions.searchAccessControlPolicyChannels('policy1', 'foo', {} as ChannelSearchOpts));

            expect(req.done()).toBe(true);
            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            const state = store.getState();
            expect(state.entities.admin.channelsForAccessControlPolicy).toEqual({policy1: ['existing']});
            expect(state.entities.channels.channels).toEqual(before.entities.channels.channels);
            expect(state.entities.channels.channels.chan1).toBeUndefined();
        });
    });

    // The three search thunks share their behavior and differ only in how the request is built.
    describe.each([
        {
            name: 'searchAccessControlPolicies',
            type: 'parent',
            call: () => AccessControlActions.searchAccessControlPolicies('foo', 'parent', 'cursor1', 7),
            callEmpty: () => AccessControlActions.searchAccessControlPolicies('', 'parent', '', 10),
            expectedBody: {term: 'foo', type: 'parent', cursor: {id: 'cursor1'}, limit: 7},
        },
        {
            name: 'searchPermissionPolicies',
            type: 'permission',
            call: () => AccessControlActions.searchPermissionPolicies('foo', 'cursor1', 7),
            callEmpty: () => AccessControlActions.searchPermissionPolicies('', '', 10),
            expectedBody: {term: 'foo', type: 'permission', cursor: {id: 'cursor1'}, limit: 7},
        },
        {
            name: 'searchTeamAccessControlPolicies',
            type: 'parent',
            call: () => AccessControlActions.searchTeamAccessControlPolicies('team1', 'foo', 'parent', 'cursor1', 7),
            callEmpty: () => AccessControlActions.searchTeamAccessControlPolicies('team1', '', 'parent', '', 10),
            expectedBody: {term: 'foo', type: 'parent', cursor: {id: 'cursor1'}, limit: 7, team_id: 'team1'},
        },
    ])('$name', ({type, call, callEmpty, expectedBody}) => {
        const route = '/access_control_policies/search';
        const policies = [makePolicy('p1', type), makePolicy('p2', type)];

        it('posts the search params, stores policies, and returns the data', async () => {
            const req = mockRequest('post', route, 200, {policies, total: 2});

            const result = await store.dispatch(call());

            expect(req.done()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({policies, total: 2});
            expect(req.body()).toMatchObject(expectedBody);
            expect(Object.keys(store.getState().entities.admin.accessControlPolicies).sort()).toEqual(['p1', 'p2']);
            expect(store.getState().entities.admin.accessControlPolicies.p1).toMatchObject({id: 'p1', name: 'Policy 1'});
        });

        it('dispatches the search-received action with the policies only', async () => {
            const req = mockRequest('post', route, 200, {policies, total: 2});

            const {result, dispatch} = await runWithSpy(callEmpty());

            expect(req.done()).toBe(true);
            expect(dispatch.mock.calls).toEqual([[{type: AdminTypes.RECEIVED_ACCESS_CONTROL_POLICIES_SEARCH, data: policies}]]);
            expect(result).toEqual({data: {policies, total: 2}});
        });

        it('returns the error and keeps existing policies on a server failure', async () => {
            const existing = makePolicy('existing', 'parent');
            seedPolicy(existing);

            const req = mockRequest('post', route, 403, {message: 'forbidden'});

            const result = await store.dispatch(call());

            expect(req.done()).toBe(true);
            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(store.getState().entities.admin.accessControlPolicies).toEqual({existing});
        });
    });

    describe('searchAccessControlPolicies body', () => {
        it('omits team_id from the body', async () => {
            const req = mockRequest('post', '/access_control_policies/search', 200, {policies: [], total: 0});

            await store.dispatch(AccessControlActions.searchAccessControlPolicies('foo', 'parent', 'cursor1', 7));

            expect(req.done()).toBe(true);
            expect(req.body().team_id).toBeUndefined();
        });
    });

    describe('searchTeamAccessControlPolicies teamId guard', () => {
        it('rejects an empty teamId without calling the server or dispatching', async () => {
            const req = mockRequest('post', '/access_control_policies/search', 200, {policies: [], total: 0});
            const existing = makePolicy('existing', 'parent');
            seedPolicy(existing);

            const {result, dispatch} = await runWithSpy(AccessControlActions.searchTeamAccessControlPolicies('', 'foo', 'parent', '', 10));

            expect(result.data).toBeUndefined();
            expect(result.error).toBeInstanceOf(Error);
            expect(result.error.message).toBe('teamId is required for team-scoped policy search');
            expect(req.done()).toBe(false);
            expect(dispatch).not.toHaveBeenCalled();
            expect(store.getState().entities.admin.accessControlPolicies).toEqual({existing});
        });
    });

    describe('simulatePolicyForUsers', () => {
        const route = '/access_control_policies/cel/simulate_users';
        const params = {
            policy: makePolicy('policy1', 'parent'),
            actions: ['membership'],
            users: [{user_id: 'user1'}, {user_id: 'user2'}],
        } as PolicySimulationByUsersParams;

        it('posts the params, stores returned user profiles, and returns the response', async () => {
            const req = mockRequest('post', route, 200, {
                results: [
                    {user: makeUser('user1', 'one'), decisions: {}},
                    {user: makeUser('user2', 'two'), decisions: {}},
                ],
                total: 2,
            });

            const result = await store.dispatch(AccessControlActions.simulatePolicyForUsers(params));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual(params);
            expect(result.error).toBeUndefined();
            expect(result.data?.total).toBe(2);
            expect(result.data?.results).toHaveLength(2);

            const profiles = store.getState().entities.users.profiles;
            expect(profiles.user1).toMatchObject({id: 'user1', username: 'one'});
            expect(profiles.user2).toMatchObject({id: 'user2', username: 'two'});
        });

        it('only stores results that carry a user', async () => {
            const req = mockRequest('post', route, 200, {
                results: [
                    {user: makeUser('user1', 'one')},
                    {decisions: {}},
                ],
                total: 2,
            });

            const result = await store.dispatch(AccessControlActions.simulatePolicyForUsers(params));

            expect(req.done()).toBe(true);
            expect(result.data?.results).toHaveLength(2);
            expect(Object.keys(store.getState().entities.users.profiles)).toEqual(['user1']);
        });

        it('does not dispatch profiles when results are empty', async () => {
            const existing = makeUser('existing', 'kept');
            seedProfile(existing);
            const req = mockRequest('post', route, 200, {results: [], total: 0});

            const {result, dispatch} = await runWithSpy(AccessControlActions.simulatePolicyForUsers(params));

            expect(req.done()).toBe(true);
            expect(result).toEqual({data: {results: [], total: 0}});
            expect(dispatch).not.toHaveBeenCalled();
            expect(store.getState().entities.users.profiles).toEqual({existing});
        });

        it('tolerates a response without results', async () => {
            const existing = makeUser('existing', 'kept');
            seedProfile(existing);
            const req = mockRequest('post', route, 200, {total: 0});

            const result = await store.dispatch(AccessControlActions.simulatePolicyForUsers(params));

            expect(req.done()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({total: 0});
            expect(store.getState().entities.users.profiles).toEqual({existing});
        });

        it('returns the error and keeps existing profiles on a server failure', async () => {
            const existing = makeUser('existing', 'kept');
            seedProfile(existing);
            const req = mockRequest('post', route, 403, {message: 'forbidden'});

            const result = await store.dispatch(AccessControlActions.simulatePolicyForUsers(params));

            expect(req.done()).toBe(true);
            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(store.getState().entities.users.profiles).toEqual({existing});
        });
    });

    describe('createAccessControlPolicy', () => {
        const policy = makePolicy('policy1', 'parent');

        it('puts the policy, stores it in state, and returns the server data', async () => {
            const req = mockRequest('put', '/access_control_policies', 200, {...policy, active: true});

            const result = await store.dispatch(AccessControlActions.createAccessControlPolicy(policy));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual(policy);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({...policy, active: true});
            expect(store.getState().entities.admin.accessControlPolicies.policy1).toMatchObject({id: 'policy1', name: 'Policy 1', active: true});
        });

        it('dispatches exactly one success action carrying the data', async () => {
            const req = mockRequest('put', '/access_control_policies', 200, policy);

            const {result, dispatch} = await runWithSpy(AccessControlActions.createAccessControlPolicy(policy));

            expect(req.done()).toBe(true);
            expect(dispatch.mock.calls).toEqual([[{type: AdminTypes.CREATE_ACCESS_CONTROL_POLICY_SUCCESS, data: policy}]]);
            expect(result).toEqual({data: policy});
        });

        it('passes team_id as a query param when teamId is given', async () => {
            const req = mockRequest('put', '/access_control_policies', 200, policy, {team_id: 'team1'});

            const result = await store.dispatch(AccessControlActions.createAccessControlPolicy(policy, 'team1'));

            expect(req.done()).toBe(true);
            expect(result.data).toEqual(policy);
        });

        it('returns the error and keeps existing policies on a server failure', async () => {
            const existing = makePolicy('existing', 'parent');
            seedPolicy(existing);
            const req = mockRequest('put', '/access_control_policies', 403, {message: 'forbidden'});

            const result = await store.dispatch(AccessControlActions.createAccessControlPolicy(policy));

            expect(req.done()).toBe(true);
            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(store.getState().entities.admin.accessControlPolicies).toEqual({existing});
        });
    });

    describe('searchUsersForExpression', () => {
        const route = '/access_control_policies/cel/test';
        const users = [makeUser('user1', 'one'), makeUser('user2', 'two')];

        it('posts the expression params, stores returned profiles, and returns the data', async () => {
            const req = mockRequest('post', route, 200, {users, total: 2});

            const result = await store.dispatch(AccessControlActions.searchUsersForExpression('user.attributes.a == "b"', 'foo', 'cursor1', 7, 'chan1', 'team1'));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({expression: 'user.attributes.a == "b"', term: 'foo', after: 'cursor1', limit: 7, channelId: 'chan1', teamId: 'team1'});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({users, total: 2});

            const profiles = store.getState().entities.users.profiles;
            expect(profiles.user1).toMatchObject({id: 'user1', username: 'one'});
            expect(profiles.user2).toMatchObject({id: 'user2', username: 'two'});
        });

        it('omits channelId and teamId from the body when not given', async () => {
            const req = mockRequest('post', route, 200, {users: [], total: 0});

            await store.dispatch(AccessControlActions.searchUsersForExpression('expr', '', '', 10));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({expression: 'expr', term: '', after: '', limit: 10});
        });

        it('dispatches exactly one received-profiles action with the users', async () => {
            const req = mockRequest('post', route, 200, {users, total: 2});

            const {result, dispatch} = await runWithSpy(AccessControlActions.searchUsersForExpression('expr', '', '', 10));

            expect(req.done()).toBe(true);
            expect(dispatch.mock.calls).toEqual([[{type: UserTypes.RECEIVED_PROFILES, data: users}]]);
            expect(result).toEqual({data: {users, total: 2}});
        });

        it('returns the error and keeps existing profiles on a server failure', async () => {
            const existing = makeUser('existing', 'kept');
            seedProfile(existing);
            const req = mockRequest('post', route, 403, {message: 'forbidden'});

            const result = await store.dispatch(AccessControlActions.searchUsersForExpression('expr', 'foo', '', 10));

            expect(req.done()).toBe(true);
            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(store.getState().entities.users.profiles).toEqual({existing});
        });
    });

    describe('validateExpressionAgainstRequester', () => {
        const route = '/access_control_policies/cel/validate_requester';

        it('posts the expression with channelId and teamId, returns the data and dispatches nothing', async () => {
            const req = mockRequest('post', route, 200, {requester_matches: true});

            const {result, dispatch} = await runWithSpy(AccessControlActions.validateExpressionAgainstRequester('user.attributes.a == "b"', 'chan1', 'team1'));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({expression: 'user.attributes.a == "b"', channelId: 'chan1', teamId: 'team1'});
            expect(result).toEqual({data: {requester_matches: true}});
            expect(dispatch).not.toHaveBeenCalled();
        });

        it('returns requester_matches false as data, not as an error', async () => {
            const req = mockRequest('post', route, 200, {requester_matches: false});

            const result = await store.dispatch(AccessControlActions.validateExpressionAgainstRequester('expr'));

            expect(req.done()).toBe(true);
            expect(result).toEqual({data: {requester_matches: false}});
        });

        it('omits channelId and teamId from the body when not given', async () => {
            const req = mockRequest('post', route, 200, {requester_matches: true});

            await store.dispatch(AccessControlActions.validateExpressionAgainstRequester('expr'));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({expression: 'expr'});
        });

        it('returns the error and no data on a server failure', async () => {
            const req = mockRequest('post', route, 403, {message: 'forbidden'});

            const {result, dispatch} = await runWithSpy(AccessControlActions.validateExpressionAgainstRequester('expr', 'chan1', 'team1'));

            expect(req.done()).toBe(true);
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('forbidden');
            expect(result.data).toBeUndefined();
            expect(dispatch).not.toHaveBeenCalled();
        });
    });

    describe.each([
        {
            name: 'createAccessControlSyncJob',
            jobType: 'access_control_sync',
            call: (data: {policy_id?: string; team_id?: string}) => AccessControlActions.createAccessControlSyncJob(data),
            data: {policy_id: 'policy1', team_id: 'team1'},
        },
        {
            name: 'createAccessControlTeamSyncJob',
            jobType: 'access_control_team_sync',
            call: (data: {policy_id?: string}) => AccessControlActions.createAccessControlTeamSyncJob(data),
            data: {policy_id: 'policy1'},
        },
    ])('$name', ({jobType, call, data}) => {
        it('posts the job data, returns the created job as data and dispatches nothing', async () => {
            const job = {id: 'job1', type: jobType};
            const req = mockRequest('post', '/jobs', 201, job);

            const {result, dispatch} = await runWithSpy(call(data));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({type: jobType, data});
            expect(result).toEqual({data: job});
            expect(dispatch).not.toHaveBeenCalled();
        });

        it('returns the error and no data on a server failure', async () => {
            const req = mockRequest('post', '/jobs', 403, {message: 'forbidden'});

            const {result, dispatch} = await runWithSpy(call({policy_id: 'policy1'}));

            expect(req.done()).toBe(true);
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('forbidden');
            expect(result.data).toBeUndefined();
            expect(dispatch).not.toHaveBeenCalled();
        });
    });

    describe('getVisualAST', () => {
        const route = '/access_control_policies/cel/visual_ast';
        const ast = {conditions: [{attribute: 'user.attributes.a', operator: '==', value: 'b', value_type: 0}]};

        it('posts the expression with channelId and teamId, returns the AST and dispatches nothing', async () => {
            const req = mockRequest('post', route, 200, ast);

            const {result, dispatch} = await runWithSpy(AccessControlActions.getVisualAST('user.attributes.a == "b"', 'chan1', 'team1'));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({expression: 'user.attributes.a == "b"', channelId: 'chan1', teamId: 'team1'});
            expect(result).toEqual({data: ast});
            expect(dispatch).not.toHaveBeenCalled();
        });

        it('omits channelId and teamId from the body when not given', async () => {
            const req = mockRequest('post', route, 200, ast);

            const result = await store.dispatch(AccessControlActions.getVisualAST('expr'));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({expression: 'expr'});
            expect(result).toEqual({data: ast});
        });

        it('returns the error and no data on a server failure', async () => {
            const req = mockRequest('post', route, 400, {message: 'invalid expression'});

            const result = await store.dispatch(AccessControlActions.getVisualAST('bad', 'chan1', 'team1'));

            expect(req.done()).toBe(true);
            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('invalid expression');
        });
    });

    describe('updateAccessControlPoliciesActive', () => {
        const route = '/access_control_policies/activate';
        const states: AccessControlPolicyActiveUpdate[] = [{id: 'policy1', active: true}, {id: 'policy2', active: false}];

        it('puts the entries without team_id, returns the updated policies and dispatches nothing', async () => {
            const req = mockRequest('put', route, 200, states);

            const {result, dispatch} = await runWithSpy(AccessControlActions.updateAccessControlPoliciesActive(states));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({entries: states});
            expect(result).toEqual({data: states});
            expect(dispatch).not.toHaveBeenCalled();
        });

        it('includes team_id in the body when teamId is given', async () => {
            const req = mockRequest('put', route, 200, states);

            const result = await store.dispatch(AccessControlActions.updateAccessControlPoliciesActive(states, 'team1'));

            expect(req.done()).toBe(true);
            expect(req.body()).toEqual({entries: states, team_id: 'team1'});
            expect(result.data).toEqual(states);
        });

        it('returns the error and no data on a server failure', async () => {
            const req = mockRequest('put', route, 403, {message: 'forbidden'});

            const result = await store.dispatch(AccessControlActions.updateAccessControlPoliciesActive(states, 'team1'));

            expect(req.done()).toBe(true);
            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('forbidden');
        });
    });

    describe('deleteAccessControlPolicy', () => {
        const policy = makePolicy('policy1', 'team');

        it('removes the policy from state and reports success on a 200 OK body', async () => {
            seedPolicy(policy);
            expect(store.getState().entities.admin.accessControlPolicies.policy1).toBeDefined();

            nock(Client4.getBaseRoute()).
                delete('/access_control_policies/policy1').
                reply(200, {status: 'OK'});

            const result = await store.dispatch(AccessControlActions.deleteAccessControlPolicy('policy1'));

            expect(result.error).toBeUndefined();
            expect(store.getState().entities.admin.accessControlPolicies.policy1).toBeUndefined();
        });

        it('returns an error and keeps the policy on a server failure', async () => {
            seedPolicy(policy);

            nock(Client4.getBaseRoute()).
                delete('/access_control_policies/policy1').
                reply(403, {message: 'forbidden'});

            const result = await store.dispatch(AccessControlActions.deleteAccessControlPolicy('policy1'));

            expect(result.error).toBeDefined();
            expect(store.getState().entities.admin.accessControlPolicies.policy1).toBeDefined();
        });
    });
});
