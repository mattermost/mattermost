// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import {RecapTypes} from 'mattermost-redux/action_types';
import * as RecapActions from 'mattermost-redux/actions/recaps';
import {Client4} from 'mattermost-redux/client';

import TestHelper from '../../test/test_helper';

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

    describe('getScheduledRecaps', () => {
        const recaps = [{id: 'sr1', title: 'First'}, {id: 'sr2', title: 'Second'}];

        const run = async (...args: Parameters<typeof RecapActions.getScheduledRecaps>) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.getScheduledRecaps(...args)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('dispatches request, received and success in order and returns the data', async () => {
            nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query({page: '0', per_page: '60'}).
                reply(200, recaps);

            const {result, dispatch} = await run();

            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(recaps);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.GET_SCHEDULED_RECAPS_REQUEST});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.RECEIVED_SCHEDULED_RECAPS, data: recaps});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.GET_SCHEDULED_RECAPS_SUCCESS});
        });

        it('passes custom page and perPage to the server', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query({page: '2', per_page: '5'}).
                reply(200, []);

            const {result} = await run(2, 5);

            expect(scope.isDone()).toBe(true);
            expect(result.data).toEqual([]);
        });

        it('dispatches failure and logError, returns the error, and never reports success', async () => {
            nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query(true).
                reply(500, {message: 'boom', status_code: 500});

            const {result, dispatch} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('boom');

            const plain = dispatch.mock.calls.map((c) => c[0]).filter((a) => typeof a === 'object');
            const types = plain.map((a) => a.type);
            expect(types).toEqual([RecapTypes.GET_SCHEDULED_RECAPS_REQUEST, RecapTypes.GET_SCHEDULED_RECAPS_FAILURE]);
            expect(plain[1].error).toBe(result.error);

            // logError is a thunk dispatched after the failure action
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');
        });
    });

    describe('pauseScheduledRecap', () => {
        const paused = {id: 'sr1', title: 'First', enabled: false};

        const run = async (id: string) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.pauseScheduledRecap(id)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('POSTs to the pause endpoint, dispatches request, received and success in order, returns data', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/sr1/pause').
                reply(200, paused);

            const {result, dispatch} = await run('sr1');

            expect(scope.isDone()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(paused);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.PAUSE_SCHEDULED_RECAP_REQUEST});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.RECEIVED_SCHEDULED_RECAP, data: paused});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.PAUSE_SCHEDULED_RECAP_SUCCESS});
        });

        it('uses the given id in the URL', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/other_id/pause').
                reply(200, {id: 'other_id'});

            const {result} = await run('other_id');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toEqual({id: 'other_id'});
        });

        it('dispatches failure then logError, returns the error, and never reports received/success', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/sr1/pause').
                reply(404, {message: 'not found', status_code: 404});

            const {result, dispatch} = await run('sr1');

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('not found');

            const plain = dispatch.mock.calls.map((c) => c[0]).filter((a) => typeof a === 'object');
            expect(plain.map((a) => a.type)).toEqual([
                RecapTypes.PAUSE_SCHEDULED_RECAP_REQUEST,
                RecapTypes.PAUSE_SCHEDULED_RECAP_FAILURE,
            ]);
            expect(plain[1].error).toBe(result.error);

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');
        });
    });

    describe('resumeScheduledRecap', () => {
        const resumed = {id: 'sr1', title: 'First', enabled: true};

        const run = async (id: string) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.resumeScheduledRecap(id)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('POSTs to the resume endpoint, dispatches request, received and success in order, returns data', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/sr1/resume').
                reply(200, resumed);

            const {result, dispatch} = await run('sr1');

            expect(scope.isDone()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(resumed);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.RESUME_SCHEDULED_RECAP_REQUEST});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.RECEIVED_SCHEDULED_RECAP, data: resumed});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.RESUME_SCHEDULED_RECAP_SUCCESS});
        });

        it('uses the given id in the URL', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/other_id/resume').
                reply(200, {id: 'other_id'});

            const {result} = await run('other_id');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toEqual({id: 'other_id'});
        });

        it('dispatches failure then logError, returns the error, and never reports received/success', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps/sr1/resume').
                reply(404, {message: 'not found', status_code: 404});

            const {result, dispatch} = await run('sr1');

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('not found');

            const plain = dispatch.mock.calls.map((c) => c[0]).filter((a) => typeof a === 'object');
            expect(plain.map((a) => a.type)).toEqual([
                RecapTypes.RESUME_SCHEDULED_RECAP_REQUEST,
                RecapTypes.RESUME_SCHEDULED_RECAP_FAILURE,
            ]);
            expect(plain[1].error).toBe(result.error);

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');
        });
    });

    describe('createScheduledRecap', () => {
        const input: any = {title: 'Weekly', channel_ids: ['c1', 'c2'], agent_id: 'a1'};
        const created = {id: 'sr9', title: 'Weekly', enabled: true};

        const run = async (arg: any) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.createScheduledRecap(arg)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('POSTs the input, dispatches request, received and success in order, returns data', async () => {
            let body: any;
            const scope = nock(Client4.getBaseRoute()).
                post('/scheduled_recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, created);

            const {result, dispatch} = await run(input);

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual(input);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(created);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.CREATE_SCHEDULED_RECAP_REQUEST});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.RECEIVED_SCHEDULED_RECAP, data: created});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.CREATE_SCHEDULED_RECAP_SUCCESS});
        });

        it('sends the caller-provided input, not a fixed payload', async () => {
            const other = {title: 'Other', channel_ids: ['z'], agent_id: 'a2'};
            let body: any;
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, {id: 'x'});

            const {result} = await run(other);

            expect(body).toEqual(other);
            expect(result.data).toEqual({id: 'x'});
        });

        it('dispatches failure then logError, returns the error, and never reports received/success', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps').
                reply(400, {message: 'invalid', status_code: 400});

            const {result, dispatch} = await run(input);

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('invalid');

            const plain = dispatch.mock.calls.map((c) => c[0]).filter((a) => typeof a === 'object');
            expect(plain.map((a) => a.type)).toEqual([
                RecapTypes.CREATE_SCHEDULED_RECAP_REQUEST,
                RecapTypes.CREATE_SCHEDULED_RECAP_FAILURE,
            ]);
            expect(plain[1].error).toBe(result.error);

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');
        });
    });

    describe('updateScheduledRecap', () => {
        const input: any = {title: 'Renamed', channel_ids: ['c1'], agent_id: 'a1'};
        const updated = {id: 'sr1', title: 'Renamed', enabled: true};

        const run = async (id: string, arg: any) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.updateScheduledRecap(id, arg)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('PUTs the input to the id URL, dispatches request, received and success in order, returns data', async () => {
            let body: any;
            const scope = nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/sr1', (b) => {
                    body = b;
                    return true;
                }).
                reply(200, updated);

            const {result, dispatch} = await run('sr1', input);

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual(input);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(updated);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.UPDATE_SCHEDULED_RECAP_REQUEST});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.RECEIVED_SCHEDULED_RECAP, data: updated});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.UPDATE_SCHEDULED_RECAP_SUCCESS});
        });

        it('uses the given id and caller-provided input', async () => {
            const other = {title: 'Other', channel_ids: ['z'], agent_id: 'a2'};
            let body: any;
            const scope = nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/other_id', (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {id: 'other_id'});

            const {result} = await run('other_id', other);

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual(other);
            expect(result.data).toEqual({id: 'other_id'});
        });

        it('dispatches failure then logError, returns the error, and never reports received/success', async () => {
            nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/sr1').
                reply(404, {message: 'not found', status_code: 404});

            const {result, dispatch} = await run('sr1', input);

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('not found');

            const plain = dispatch.mock.calls.map((c) => c[0]).filter((a) => typeof a === 'object');
            expect(plain.map((a) => a.type)).toEqual([
                RecapTypes.UPDATE_SCHEDULED_RECAP_REQUEST,
                RecapTypes.UPDATE_SCHEDULED_RECAP_FAILURE,
            ]);
            expect(plain[1].error).toBe(result.error);

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');
        });
    });

    describe('getRecapLimitStatus', () => {
        const status: any = {limit: 5, used: 2, remaining: 3};

        const run = async () => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.getRecapLimitStatus()(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('GETs the limit_status endpoint, dispatches request, received and success in order, returns data', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(200, status);

            const {result, dispatch} = await run();

            expect(scope.isDone()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(status);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.GET_RECAP_LIMIT_STATUS_REQUEST});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.RECEIVED_RECAP_LIMIT_STATUS, data: status});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.GET_RECAP_LIMIT_STATUS_SUCCESS});
        });

        it('passes through whatever the server returns', async () => {
            const other = {limit: 1, used: 1, remaining: 0};
            nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(200, other);

            const {result, dispatch} = await run();

            expect(result.data).toEqual(other);
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.RECEIVED_RECAP_LIMIT_STATUS, data: other});
        });

        it('dispatches failure then logError, returns the error, and never reports received/success', async () => {
            nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(500, {message: 'boom', status_code: 500});

            const {result, dispatch} = await run();

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('boom');

            const plain = dispatch.mock.calls.map((c) => c[0]).filter((a) => typeof a === 'object');
            expect(plain.map((a) => a.type)).toEqual([
                RecapTypes.GET_RECAP_LIMIT_STATUS_REQUEST,
                RecapTypes.GET_RECAP_LIMIT_STATUS_FAILURE,
            ]);
            expect(plain[1].error).toBe(result.error);

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');
        });
    });

    describe('deleteScheduledRecap', () => {
        const run = async (id: string) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.deleteScheduledRecap(id)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('DELETEs the scheduled recap, dispatches request then success with the id, returns data true', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/scheduled_recaps/sr1').
                reply(200, {status: 'OK'});

            const {result, dispatch} = await run('sr1');

            expect(scope.isDone()).toBe(true);
            expect(result).toEqual({data: true});
            expect(dispatch).toHaveBeenCalledTimes(2);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.DELETE_SCHEDULED_RECAP_REQUEST});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.DELETE_SCHEDULED_RECAP_SUCCESS, data: {id: 'sr1'}});
        });

        it('uses the given id in the URL and success action', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/scheduled_recaps/other_id').
                reply(200, {status: 'OK'});

            const {result, dispatch} = await run('other_id');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toBe(true);
            expect(dispatch.mock.calls[1][0].data).toEqual({id: 'other_id'});
        });

        it('on failure dispatches request, failure, logError; returns the error and never reports success', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/scheduled_recaps/sr1').
                reply(404, {message: 'not found', status_code: 404});

            const {result, dispatch} = await run('sr1');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('not found');

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.DELETE_SCHEDULED_RECAP_REQUEST});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.DELETE_SCHEDULED_RECAP_FAILURE, error: result.error});
            expect(dispatch.mock.calls[1][0].error).toBe(result.error);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');

            const types = dispatch.mock.calls.map((c) => c[0].type);
            expect(types).not.toContain(RecapTypes.DELETE_SCHEDULED_RECAP_SUCCESS);
        });
    });

    describe('createRecap', () => {
        const created: any = {id: 'r1', title: 'My recap'};

        const run = async (title: string, channelIds: string[], agentId: string) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.createRecap(title, channelIds, agentId)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('POSTs title, channel_ids and agent_id; dispatches request, success, received in order; returns data', async () => {
            let body: any;
            const scope = nock(Client4.getBaseRoute()).
                post('/recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, created);

            const {result, dispatch} = await run('My recap', ['c1', 'c2'], 'agent1');

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual({title: 'My recap', channel_ids: ['c1', 'c2'], agent_id: 'agent1'});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(created);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.CREATE_RECAP_REQUEST, data: null});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.CREATE_RECAP_SUCCESS, data: null});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.RECEIVED_RECAP, data: created});
        });

        it('sends the caller-provided arguments, not fixed values', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post('/recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, {id: 'r2'});

            const {result} = await run('Other', ['z'], 'agent2');

            expect(body).toEqual({title: 'Other', channel_ids: ['z'], agent_id: 'agent2'});
            expect(result.data).toEqual({id: 'r2'});
        });

        it('on failure dispatches request, failure, logError; returns the error and never reports success/received', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/recaps').
                reply(400, {message: 'invalid', status_code: 400});

            const {result, dispatch} = await run('My recap', ['c1'], 'agent1');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('invalid');

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.CREATE_RECAP_REQUEST, data: null});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.CREATE_RECAP_FAILURE, error: result.error});
            expect(dispatch.mock.calls[1][0].error).toBe(result.error);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');

            const types = dispatch.mock.calls.map((c) => c[0].type);
            expect(types).not.toContain(RecapTypes.CREATE_RECAP_SUCCESS);
            expect(types).not.toContain(RecapTypes.RECEIVED_RECAP);
        });
    });

    describe('getRecap', () => {
        const recap: any = {id: 'r1', title: 'My recap'};

        const run = async (id: string) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.getRecap(id)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('GETs the recap, dispatches request, success, received in order; returns data', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/recaps/r1').
                reply(200, recap);

            const {result, dispatch} = await run('r1');

            expect(scope.isDone()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(recap);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.GET_RECAP_REQUEST, data: null});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.GET_RECAP_SUCCESS, data: null});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.RECEIVED_RECAP, data: recap});
        });

        it('uses the given id in the URL', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/recaps/other_id').
                reply(200, {id: 'other_id'});

            const {result, dispatch} = await run('other_id');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toEqual({id: 'other_id'});
            expect(dispatch.mock.calls[2][0].data).toEqual({id: 'other_id'});
        });

        it('on failure dispatches request, failure, logError; returns the error and never reports success/received', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/recaps/r1').
                reply(404, {message: 'not found', status_code: 404});

            const {result, dispatch} = await run('r1');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('not found');

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.GET_RECAP_REQUEST, data: null});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.GET_RECAP_FAILURE, error: result.error});
            expect(dispatch.mock.calls[1][0].error).toBe(result.error);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');

            const types = dispatch.mock.calls.map((c) => c[0].type);
            expect(types).not.toContain(RecapTypes.GET_RECAP_SUCCESS);
            expect(types).not.toContain(RecapTypes.RECEIVED_RECAP);
        });
    });

    describe('deleteRecap', () => {
        const run = async (id: string) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.deleteRecap(id)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('DELETEs the recap, dispatches request then success with the id, returns data true', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/recaps/r1').
                reply(200, {status: 'OK'});

            const {result, dispatch} = await run('r1');

            expect(scope.isDone()).toBe(true);
            expect(result).toEqual({data: true});
            expect(dispatch).toHaveBeenCalledTimes(2);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.DELETE_RECAP_REQUEST, data: 'r1'});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.DELETE_RECAP_SUCCESS, data: {recapId: 'r1'}});
        });

        it('uses the given id in the URL and actions', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/recaps/other_id').
                reply(200, {status: 'OK'});

            const {result, dispatch} = await run('other_id');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toBe(true);
            expect(dispatch.mock.calls[0][0].data).toBe('other_id');
            expect(dispatch.mock.calls[1][0].data).toEqual({recapId: 'other_id'});
        });

        it('on failure dispatches request, logError, failure; returns the error and never reports success', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/recaps/r1').
                reply(404, {message: 'not found', status_code: 404});

            const {result, dispatch} = await run('r1');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('not found');

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.DELETE_RECAP_REQUEST, data: 'r1'});
            expect(typeof dispatch.mock.calls[1][0]).toBe('function');
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.DELETE_RECAP_FAILURE, error: result.error});
            expect(dispatch.mock.calls[2][0].error).toBe(result.error);

            const types = dispatch.mock.calls.map((c) => c[0].type);
            expect(types).not.toContain(RecapTypes.DELETE_RECAP_SUCCESS);
        });
    });

    describe('markRecapAsRead', () => {
        const recap: any = {id: 'r1', title: 'My recap', read_at: 123};

        const run = async (id: string) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.markRecapAsRead(id)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('POSTs to the read endpoint, dispatches request, success, received in order; returns data', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/recaps/r1/read').
                reply(200, recap);

            const {result, dispatch} = await run('r1');

            expect(scope.isDone()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(recap);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.MARK_RECAP_READ_REQUEST, data: null});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.MARK_RECAP_READ_SUCCESS, data: null});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.RECEIVED_RECAP, data: recap});
        });

        it('uses the given id in the URL', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/recaps/other_id/read').
                reply(200, {id: 'other_id'});

            const {result, dispatch} = await run('other_id');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toEqual({id: 'other_id'});
            expect(dispatch.mock.calls[2][0].data).toEqual({id: 'other_id'});
        });

        it('on failure dispatches request, failure, logError; returns the error and never reports success/received', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/recaps/r1/read').
                reply(404, {message: 'not found', status_code: 404});

            const {result, dispatch} = await run('r1');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('not found');

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.MARK_RECAP_READ_REQUEST, data: null});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.MARK_RECAP_READ_FAILURE, error: result.error});
            expect(dispatch.mock.calls[1][0].error).toBe(result.error);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');

            const types = dispatch.mock.calls.map((c) => c[0].type);
            expect(types).not.toContain(RecapTypes.MARK_RECAP_READ_SUCCESS);
            expect(types).not.toContain(RecapTypes.RECEIVED_RECAP);
        });
    });

    describe('regenerateRecap', () => {
        const recap: any = {id: 'r1', title: 'My recap', status: 'pending'};

        const run = async (id: string) => {
            const dispatch = jest.fn();
            const getState = jest.fn(() => ({entities: {users: {currentUserId: 'user_id'}}}));
            const result: any = await RecapActions.regenerateRecap(id)(dispatch, getState as any, undefined);
            return {result, dispatch};
        };

        it('POSTs to the regenerate endpoint, dispatches request, success, received in order; returns data', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/recaps/r1/regenerate').
                reply(200, recap);

            const {result, dispatch} = await run('r1');

            expect(scope.isDone()).toBe(true);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(recap);
            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.REGENERATE_RECAP_REQUEST, data: null});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.REGENERATE_RECAP_SUCCESS, data: null});
            expect(dispatch.mock.calls[2][0]).toEqual({type: RecapTypes.RECEIVED_RECAP, data: recap});
        });

        it('uses the given id in the URL', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/recaps/other_id/regenerate').
                reply(200, {id: 'other_id'});

            const {result, dispatch} = await run('other_id');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toEqual({id: 'other_id'});
            expect(dispatch.mock.calls[2][0].data).toEqual({id: 'other_id'});
        });

        it('on failure dispatches request, failure, logError; returns the error and never reports success/received', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post('/recaps/r1/regenerate').
                reply(404, {message: 'not found', status_code: 404});

            const {result, dispatch} = await run('r1');

            expect(scope.isDone()).toBe(true);
            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('not found');

            expect(dispatch).toHaveBeenCalledTimes(3);
            expect(dispatch.mock.calls[0][0]).toEqual({type: RecapTypes.REGENERATE_RECAP_REQUEST, data: null});
            expect(dispatch.mock.calls[1][0]).toEqual({type: RecapTypes.REGENERATE_RECAP_FAILURE, error: result.error});
            expect(dispatch.mock.calls[1][0].error).toBe(result.error);
            expect(typeof dispatch.mock.calls[2][0]).toBe('function');

            const types = dispatch.mock.calls.map((c) => c[0].type);
            expect(types).not.toContain(RecapTypes.REGENERATE_RECAP_SUCCESS);
            expect(types).not.toContain(RecapTypes.RECEIVED_RECAP);
        });
    });
});
