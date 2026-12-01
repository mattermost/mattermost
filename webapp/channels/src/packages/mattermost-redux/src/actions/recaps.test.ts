// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import {RecapTypes, UserTypes} from 'mattermost-redux/action_types';
import * as RecapActions from 'mattermost-redux/actions/recaps';
import {Client4} from 'mattermost-redux/client';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

describe('Actions.Recaps', () => {
    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    afterEach(() => {
        nock.cleanAll();
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    describe('createRecap', () => {
        const recap = {id: 'recap1', title: 'My recap', channel_ids: ['c1', 'c2'], agent_id: 'agent1'};

        const run = async () => {
            const dispatch = jest.fn();
            const getState = configureStore().getState;
            const result: any = await (RecapActions.createRecap('My recap', ['c1', 'c2'], 'agent1') as any)(dispatch, getState);
            const plainActions = dispatch.mock.calls.
                map((call) => call[0]).
                filter((action) => typeof action !== 'function');
            return {result, dispatch, plainActions};
        };

        it('posts the request body and returns the created recap with request/success/received actions in order', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post('/recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, recap);

            const {result, plainActions} = await run();

            expect(body).toEqual({title: 'My recap', channel_ids: ['c1', 'c2'], agent_id: 'agent1'});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(recap);
            expect(plainActions).toEqual([
                {type: RecapTypes.CREATE_RECAP_REQUEST, data: null},
                {type: RecapTypes.CREATE_RECAP_SUCCESS, data: null},
                {type: RecapTypes.RECEIVED_RECAP, data: recap},
            ]);
        });

        it('returns the error, dispatches the failure action and no success actions on a server error', async () => {
            nock(Client4.getBaseRoute()).
                post('/recaps').
                reply(500, {message: 'boom', status_code: 500});

            const {result, dispatch, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('boom');

            const types = plainActions.map((a) => a.type);
            expect(types).toEqual([RecapTypes.CREATE_RECAP_REQUEST, RecapTypes.CREATE_RECAP_FAILURE]);
            expect(plainActions[1].error).toBe(result.error);

            // the error is also reported through logError (a thunk)
            expect(dispatch.mock.calls.some((call) => typeof call[0] === 'function')).toBe(true);
        });
    });

    describe('getScheduledRecaps', () => {
        const scheduled = [{id: 's1', title: 'Weekly'}, {id: 's2', title: 'Daily'}];

        const run = async (...args: [number?, number?]) => {
            const dispatch = jest.fn();
            const getState = configureStore().getState;
            const result: any = await (RecapActions.getScheduledRecaps(...args) as any)(dispatch, getState);
            const plainActions = dispatch.mock.calls.
                map((call) => call[0]).
                filter((action) => typeof action !== 'function');
            return {result, dispatch, plainActions};
        };

        it('returns the data and dispatches request, received, success in order', async () => {
            nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query({page: '0', per_page: '60'}).
                reply(200, scheduled);

            const {result, dispatch, plainActions} = await run();

            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(scheduled);
            expect(plainActions).toEqual([
                {type: RecapTypes.GET_SCHEDULED_RECAPS_REQUEST},
                {type: RecapTypes.RECEIVED_SCHEDULED_RECAPS, data: scheduled},
                {type: RecapTypes.GET_SCHEDULED_RECAPS_SUCCESS},
            ]);

            // no logError thunk on success
            expect(dispatch.mock.calls.some((call) => typeof call[0] === 'function')).toBe(false);
        });

        it('forwards custom page and perPage as query parameters', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query({page: '2', per_page: '5'}).
                reply(200, []);

            const {result, plainActions} = await run(2, 5);

            expect(scope.isDone()).toBe(true);
            expect(result.data).toEqual([]);
            expect(plainActions[1]).toEqual({type: RecapTypes.RECEIVED_SCHEDULED_RECAPS, data: []});
        });

        it('returns the error, dispatches failure then logError, and no received/success on a server error', async () => {
            nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query(true).
                reply(500, {message: 'boom', status_code: 500});

            const {result, dispatch, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('boom');
            expect(plainActions).toHaveLength(2);
            expect(plainActions[0]).toEqual({type: RecapTypes.GET_SCHEDULED_RECAPS_REQUEST});
            expect(plainActions[1].type).toBe(RecapTypes.GET_SCHEDULED_RECAPS_FAILURE);
            expect(plainActions[1].error).toBe(result.error);

            // failure action comes before the logError thunk
            const calls = dispatch.mock.calls.map((call) => call[0]);
            expect(calls).toHaveLength(3);
            expect(typeof calls[2]).toBe('function');
        });

        it('forces logout on a 401 error', async () => {
            nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query(true).
                reply(401, {message: 'unauthorized', status_code: 401});

            const dispatch = jest.fn();
            const baseState = configureStore().getState();
            const getState = () => ({
                ...baseState,
                entities: {...baseState.entities, users: {...baseState.entities.users, currentUserId: 'user1'}},
            });
            const result: any = await (RecapActions.getScheduledRecaps() as any)(dispatch, getState);

            expect(result.error.status_code).toBe(401);
            const types = dispatch.mock.calls.
                map((call) => call[0]).
                filter((action) => typeof action !== 'function').
                map((action) => action.type);
            expect(types).toEqual([
                RecapTypes.GET_SCHEDULED_RECAPS_REQUEST,
                UserTypes.LOGOUT_SUCCESS,
                RecapTypes.GET_SCHEDULED_RECAPS_FAILURE,
            ]);
        });
    });

    describe('pauseScheduledRecap', () => {
        const paused = {id: 's1', title: 'Weekly', enabled: false};

        const run = async (getStateOverride?: () => any) => {
            const dispatch = jest.fn();
            const getState = getStateOverride || configureStore().getState;
            const result: any = await (RecapActions.pauseScheduledRecap('s1') as any)(dispatch, getState);
            const plainActions = dispatch.mock.calls.
                map((call) => call[0]).
                filter((action) => typeof action !== 'function');
            return {result, dispatch, plainActions};
        };

        it('posts to the pause endpoint and dispatches request, received, success in order', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/s1/pause').
                reply(200, paused);

            const {result, dispatch, plainActions} = await run();

            expect(scope.isDone()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(paused);
            expect(plainActions).toEqual([
                {type: RecapTypes.PAUSE_SCHEDULED_RECAP_REQUEST},
                {type: RecapTypes.RECEIVED_SCHEDULED_RECAP, data: paused},
                {type: RecapTypes.PAUSE_SCHEDULED_RECAP_SUCCESS},
            ]);
            expect(dispatch.mock.calls).toHaveLength(3);
        });

        it('returns the error, dispatches failure then logError, and no received/success on a server error', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/s1/pause').
                reply(500, {message: 'boom', status_code: 500});

            const {result, dispatch, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.message).toBe('boom');
            expect(plainActions).toHaveLength(2);
            expect(plainActions[0]).toEqual({type: RecapTypes.PAUSE_SCHEDULED_RECAP_REQUEST});
            expect(plainActions[1].type).toBe(RecapTypes.PAUSE_SCHEDULED_RECAP_FAILURE);
            expect(plainActions[1].error).toBe(result.error);

            const calls = dispatch.mock.calls.map((call) => call[0]);
            expect(calls).toHaveLength(3);
            expect(typeof calls[2]).toBe('function');
        });

        it('returns a not-found error without received/success actions on 404', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/s1/pause').
                reply(404, {message: 'not found', status_code: 404});

            const {result, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.status_code).toBe(404);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.PAUSE_SCHEDULED_RECAP_REQUEST,
                RecapTypes.PAUSE_SCHEDULED_RECAP_FAILURE,
            ]);
        });

        it('forces logout on a 401 error', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/s1/pause').
                reply(401, {message: 'unauthorized', status_code: 401});

            const baseState = configureStore().getState();
            const getState = () => ({
                ...baseState,
                entities: {...baseState.entities, users: {...baseState.entities.users, currentUserId: 'user1'}},
            });
            const {result, plainActions} = await run(getState);

            expect(result.error.status_code).toBe(401);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.PAUSE_SCHEDULED_RECAP_REQUEST,
                UserTypes.LOGOUT_SUCCESS,
                RecapTypes.PAUSE_SCHEDULED_RECAP_FAILURE,
            ]);
        });
    });

    describe('resumeScheduledRecap', () => {
        const resumed = {id: 's1', title: 'Weekly', enabled: true};

        const run = async (getStateOverride?: () => any) => {
            const dispatch = jest.fn();
            const getState = getStateOverride || configureStore().getState;
            const result: any = await (RecapActions.resumeScheduledRecap('s1') as any)(dispatch, getState);
            const plainActions = dispatch.mock.calls.
                map((call) => call[0]).
                filter((action) => typeof action !== 'function');
            return {result, dispatch, plainActions};
        };

        it('posts to the resume endpoint and dispatches request, received, success in order', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/s1/resume').
                reply(200, resumed);

            const {result, dispatch, plainActions} = await run();

            expect(scope.isDone()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(resumed);
            expect(plainActions).toEqual([
                {type: RecapTypes.RESUME_SCHEDULED_RECAP_REQUEST},
                {type: RecapTypes.RECEIVED_SCHEDULED_RECAP, data: resumed},
                {type: RecapTypes.RESUME_SCHEDULED_RECAP_SUCCESS},
            ]);
            expect(dispatch.mock.calls).toHaveLength(3);
        });

        it('returns the error, dispatches failure then logError, and no received/success on a server error', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/s1/resume').
                reply(500, {message: 'boom', status_code: 500});

            const {result, dispatch, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.message).toBe('boom');
            expect(plainActions).toHaveLength(2);
            expect(plainActions[0]).toEqual({type: RecapTypes.RESUME_SCHEDULED_RECAP_REQUEST});
            expect(plainActions[1].type).toBe(RecapTypes.RESUME_SCHEDULED_RECAP_FAILURE);
            expect(plainActions[1].error).toBe(result.error);

            const calls = dispatch.mock.calls.map((call) => call[0]);
            expect(calls).toHaveLength(3);
            expect(typeof calls[2]).toBe('function');
        });

        it('returns a not-found error without received/success actions on 404', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/s1/resume').
                reply(404, {message: 'not found', status_code: 404});

            const {result, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.status_code).toBe(404);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.RESUME_SCHEDULED_RECAP_REQUEST,
                RecapTypes.RESUME_SCHEDULED_RECAP_FAILURE,
            ]);
        });

        it('forces logout on a 401 error', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/s1/resume').
                reply(401, {message: 'unauthorized', status_code: 401});

            const baseState = configureStore().getState();
            const getState = () => ({
                ...baseState,
                entities: {...baseState.entities, users: {...baseState.entities.users, currentUserId: 'user1'}},
            });
            const {result, plainActions} = await run(getState);

            expect(result.error.status_code).toBe(401);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.RESUME_SCHEDULED_RECAP_REQUEST,
                UserTypes.LOGOUT_SUCCESS,
                RecapTypes.RESUME_SCHEDULED_RECAP_FAILURE,
            ]);
        });
    });

    describe('createScheduledRecap', () => {
        const input: any = {
            title: 'Weekly',
            days_of_week: 5,
            time_of_day: '09:00',
            timezone: 'UTC',
            time_period: 'last_7_days',
            channel_mode: 'specific',
            channel_ids: ['c1'],
            agent_id: 'agent1',
            is_recurring: true,
        };
        const created = {...input, id: 's1', enabled: true};

        const run = async (getStateOverride?: () => any) => {
            const dispatch = jest.fn();
            const getState = getStateOverride || configureStore().getState;
            const result: any = await (RecapActions.createScheduledRecap(input) as any)(dispatch, getState);
            const plainActions = dispatch.mock.calls.
                map((call) => call[0]).
                filter((action) => typeof action !== 'function');
            return {result, dispatch, plainActions};
        };

        it('posts the input body and dispatches request, received, success in order', async () => {
            let body: any;
            const scope = nock(Client4.getBaseRoute()).
                post('/scheduled_recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, created);

            const {result, dispatch, plainActions} = await run();

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual(input);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(created);
            expect(plainActions).toEqual([
                {type: RecapTypes.CREATE_SCHEDULED_RECAP_REQUEST},
                {type: RecapTypes.RECEIVED_SCHEDULED_RECAP, data: created},
                {type: RecapTypes.CREATE_SCHEDULED_RECAP_SUCCESS},
            ]);

            // no logError thunk on success
            expect(dispatch.mock.calls).toHaveLength(3);
        });

        it('returns the error, dispatches failure then logError, and no received/success on a server error', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps').
                reply(500, {message: 'boom', status_code: 500});

            const {result, dispatch, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.message).toBe('boom');
            expect(plainActions).toHaveLength(2);
            expect(plainActions[0]).toEqual({type: RecapTypes.CREATE_SCHEDULED_RECAP_REQUEST});
            expect(plainActions[1].type).toBe(RecapTypes.CREATE_SCHEDULED_RECAP_FAILURE);
            expect(plainActions[1].error).toBe(result.error);

            const calls = dispatch.mock.calls.map((call) => call[0]);
            expect(calls).toHaveLength(3);
            expect(typeof calls[2]).toBe('function');
        });

        it('returns a validation error without received/success actions on 400', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps').
                reply(400, {message: 'invalid', status_code: 400});

            const {result, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.status_code).toBe(400);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.CREATE_SCHEDULED_RECAP_REQUEST,
                RecapTypes.CREATE_SCHEDULED_RECAP_FAILURE,
            ]);
        });

        it('forces logout on a 401 error', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps').
                reply(401, {message: 'unauthorized', status_code: 401});

            const baseState = configureStore().getState();
            const getState = () => ({
                ...baseState,
                entities: {...baseState.entities, users: {...baseState.entities.users, currentUserId: 'user1'}},
            });
            const {result, plainActions} = await run(getState);

            expect(result.error.status_code).toBe(401);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.CREATE_SCHEDULED_RECAP_REQUEST,
                UserTypes.LOGOUT_SUCCESS,
                RecapTypes.CREATE_SCHEDULED_RECAP_FAILURE,
            ]);
        });
    });

    describe('updateScheduledRecap', () => {
        const input: any = {
            title: 'Weekly updated',
            days_of_week: 3,
            time_of_day: '10:30',
            timezone: 'UTC',
            time_period: 'last_7_days',
            channel_mode: 'specific',
            channel_ids: ['c1', 'c2'],
            agent_id: 'agent1',
            is_recurring: true,
        };
        const updated = {...input, id: 's1', enabled: true};

        const run = async (getStateOverride?: () => any) => {
            const dispatch = jest.fn();
            const getState = getStateOverride || configureStore().getState;
            const result: any = await (RecapActions.updateScheduledRecap('s1', input) as any)(dispatch, getState);
            const plainActions = dispatch.mock.calls.
                map((call) => call[0]).
                filter((action) => typeof action !== 'function');
            return {result, dispatch, plainActions};
        };

        it('PUTs the input body to the id endpoint and dispatches request, received, success in order', async () => {
            let body: any;
            const scope = nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/s1', (b) => {
                    body = b;
                    return true;
                }).
                reply(200, updated);

            const {result, dispatch, plainActions} = await run();

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual(input);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(updated);
            expect(plainActions).toEqual([
                {type: RecapTypes.UPDATE_SCHEDULED_RECAP_REQUEST},
                {type: RecapTypes.RECEIVED_SCHEDULED_RECAP, data: updated},
                {type: RecapTypes.UPDATE_SCHEDULED_RECAP_SUCCESS},
            ]);

            // no logError thunk on success
            expect(dispatch.mock.calls).toHaveLength(3);
        });

        it('returns the error, dispatches failure then logError, and no received/success on a server error', async () => {
            nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/s1').
                reply(500, {message: 'boom', status_code: 500});

            const {result, dispatch, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.message).toBe('boom');
            expect(plainActions).toHaveLength(2);
            expect(plainActions[0]).toEqual({type: RecapTypes.UPDATE_SCHEDULED_RECAP_REQUEST});
            expect(plainActions[1].type).toBe(RecapTypes.UPDATE_SCHEDULED_RECAP_FAILURE);
            expect(plainActions[1].error).toBe(result.error);

            const calls = dispatch.mock.calls.map((call) => call[0]);
            expect(calls).toHaveLength(3);
            expect(typeof calls[2]).toBe('function');
        });

        it('returns a not-found error without received/success actions on 404', async () => {
            nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/s1').
                reply(404, {message: 'not found', status_code: 404});

            const {result, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.status_code).toBe(404);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.UPDATE_SCHEDULED_RECAP_REQUEST,
                RecapTypes.UPDATE_SCHEDULED_RECAP_FAILURE,
            ]);
        });

        it('forces logout on a 401 error', async () => {
            nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/s1').
                reply(401, {message: 'unauthorized', status_code: 401});

            const baseState = configureStore().getState();
            const getState = () => ({
                ...baseState,
                entities: {...baseState.entities, users: {...baseState.entities.users, currentUserId: 'user1'}},
            });
            const {result, plainActions} = await run(getState);

            expect(result.error.status_code).toBe(401);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.UPDATE_SCHEDULED_RECAP_REQUEST,
                UserTypes.LOGOUT_SUCCESS,
                RecapTypes.UPDATE_SCHEDULED_RECAP_FAILURE,
            ]);
        });
    });

    describe('getRecapLimitStatus', () => {
        const status: any = {limit: 5, used: 2, remaining: 3};

        const run = async (getStateOverride?: () => any) => {
            const dispatch = jest.fn();
            const getState = getStateOverride || configureStore().getState;
            const result: any = await (RecapActions.getRecapLimitStatus() as any)(dispatch, getState);
            const plainActions = dispatch.mock.calls.
                map((call) => call[0]).
                filter((action) => typeof action !== 'function');
            return {result, dispatch, plainActions};
        };

        it('GETs the limit_status endpoint and dispatches request, received, success in order', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(200, status);

            const {result, dispatch, plainActions} = await run();

            expect(scope.isDone()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(status);
            expect(plainActions).toEqual([
                {type: RecapTypes.GET_RECAP_LIMIT_STATUS_REQUEST},
                {type: RecapTypes.RECEIVED_RECAP_LIMIT_STATUS, data: status},
                {type: RecapTypes.GET_RECAP_LIMIT_STATUS_SUCCESS},
            ]);

            // no logError thunk on success
            expect(dispatch.mock.calls).toHaveLength(3);
        });

        it('returns the error, dispatches failure then logError, and no received/success on a server error', async () => {
            nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(500, {message: 'boom', status_code: 500});

            const {result, dispatch, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.message).toBe('boom');
            expect(plainActions).toHaveLength(2);
            expect(plainActions[0]).toEqual({type: RecapTypes.GET_RECAP_LIMIT_STATUS_REQUEST});
            expect(plainActions[1].type).toBe(RecapTypes.GET_RECAP_LIMIT_STATUS_FAILURE);
            expect(plainActions[1].error).toBe(result.error);

            const calls = dispatch.mock.calls.map((call) => call[0]);
            expect(calls).toHaveLength(3);
            expect(typeof calls[2]).toBe('function');
        });

        it('returns a forbidden error without received/success actions on 403', async () => {
            nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(403, {message: 'forbidden', status_code: 403});

            const {result, plainActions} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error.status_code).toBe(403);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.GET_RECAP_LIMIT_STATUS_REQUEST,
                RecapTypes.GET_RECAP_LIMIT_STATUS_FAILURE,
            ]);
        });

        it('forces logout on a 401 error', async () => {
            nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(401, {message: 'unauthorized', status_code: 401});

            const baseState = configureStore().getState();
            const getState = () => ({
                ...baseState,
                entities: {...baseState.entities, users: {...baseState.entities.users, currentUserId: 'user1'}},
            });
            const {result, plainActions} = await run(getState);

            expect(result.error.status_code).toBe(401);
            expect(plainActions.map((a) => a.type)).toEqual([
                RecapTypes.GET_RECAP_LIMIT_STATUS_REQUEST,
                UserTypes.LOGOUT_SUCCESS,
                RecapTypes.GET_RECAP_LIMIT_STATUS_FAILURE,
            ]);
        });
    });
});
