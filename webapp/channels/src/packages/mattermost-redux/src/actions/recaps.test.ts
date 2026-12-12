// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {Recap, RecapLimitStatus, ScheduledRecap, ScheduledRecapInput} from '@mattermost/types/recaps';

import {RecapTypes, UserTypes} from 'mattermost-redux/action_types';
import {logError} from 'mattermost-redux/actions/errors';
import * as RecapActions from 'mattermost-redux/actions/recaps';
import {Client4} from 'mattermost-redux/client';
import type {ActionFuncAsync} from 'mattermost-redux/types/actions';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

// logError is mocked so the tests can assert that the right error was reported, instead of
// only seeing "some thunk was dispatched".
const LOG_ERROR = 'TEST_LOG_ERROR';
jest.mock('mattermost-redux/actions/errors', () => ({
    ...jest.requireActual('mattermost-redux/actions/errors'),
    logError: jest.fn((error: unknown) => ({type: 'TEST_LOG_ERROR', error})),
}));

const initialRecapsState = {byId: {}, allIds: [], scheduledRecaps: {}, limitStatus: null};

type DispatchedAction = {type: string; data?: unknown; error?: unknown};

// Runs a thunk against a real store (so the recaps reducer runs) and records every dispatched action.
async function run(factory: () => ActionFuncAsync<unknown>, preloadedState?: Parameters<typeof configureStore>[0]) {
    const store = configureStore(preloadedState);
    const dispatch = jest.fn((action: DispatchedAction) => store.dispatch(action));
    const result = await factory()(dispatch as never, store.getState, undefined);
    const actions = dispatch.mock.calls.map((c) => c[0]);
    return {
        result,
        actions,
        types: actions.map((a) => a.type),
        state: store.getState().entities.recaps,
    };
}

type Outcome = Awaited<ReturnType<typeof run>>;

function expectFailure(out: Outcome, message: string, {request, failure, mustNotDispatch}: {request: string; failure: string; mustNotDispatch: string[]}) {
    expect(out.result.data).toBeUndefined();
    expect(out.result.error).toMatchObject({message});

    // The request is always dispatched first; the relative order of the rest is not a contract.
    expect(out.types[0]).toBe(request);
    expect(out.types).toContain(failure);
    for (const type of mustNotDispatch) {
        expect(out.types).not.toContain(type);
    }
    expect(out.actions.find((a) => a.type === failure)?.error).toBe(out.result.error);

    // The error that was returned is the error that was logged.
    expect(logError).toHaveBeenCalledTimes(1);
    expect(logError).toHaveBeenCalledWith(out.result.error);
    expect(out.actions).toContainEqual({type: LOG_ERROR, error: out.result.error});

    // A failed call must not change the store.
    expect(out.state).toEqual(initialRecapsState);
}

describe('Actions.Recaps', () => {
    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    beforeEach(() => {
        (logError as jest.Mock).mockClear();
    });

    afterEach(() => {
        nock.cleanAll();
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    describe('getScheduledRecaps', () => {
        const recaps = [{id: 'sr1', title: 'First'}, {id: 'sr2', title: 'Second'}] as ScheduledRecap[];

        it('stores the recaps and returns them', async () => {
            nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query({page: '0', per_page: '60'}).
                reply(200, recaps);

            const out = await run(() => RecapActions.getScheduledRecaps());

            expect(out.result).toEqual({data: recaps});
            expect(out.types[0]).toBe(RecapTypes.GET_SCHEDULED_RECAPS_REQUEST);
            expect(out.types).toEqual(expect.arrayContaining([RecapTypes.RECEIVED_SCHEDULED_RECAPS, RecapTypes.GET_SCHEDULED_RECAPS_SUCCESS]));
            expect(out.state.scheduledRecaps).toEqual({sr1: recaps[0], sr2: recaps[1]});
            expect(logError).not.toHaveBeenCalled();
        });

        it('passes custom page and perPage to the server', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query({page: '2', per_page: '5'}).
                reply(200, []);

            const out = await run(() => RecapActions.getScheduledRecaps(2, 5));

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: []});
        });

        it('reports the failure and logs the error', async () => {
            nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query(true).
                reply(500, {message: 'boom', status_code: 500});

            const out = await run(() => RecapActions.getScheduledRecaps());

            expectFailure(out, 'boom', {
                request: RecapTypes.GET_SCHEDULED_RECAPS_REQUEST,
                failure: RecapTypes.GET_SCHEDULED_RECAPS_FAILURE,
                mustNotDispatch: [RecapTypes.GET_SCHEDULED_RECAPS_SUCCESS, RecapTypes.RECEIVED_SCHEDULED_RECAPS],
            });
        });

        it('logs the user out when the server answers 401', async () => {
            const originalToken = Client4.getToken();
            Client4.setToken('stale_token');
            nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query(true).
                reply(401, {message: 'unauthorized', status_code: 401});

            const out = await run(
                () => RecapActions.getScheduledRecaps(),
                {entities: {users: {currentUserId: 'user_id'}}},
            );

            expect(out.result.error).toMatchObject({status_code: 401});
            expect(out.types).toContain(UserTypes.LOGOUT_SUCCESS);
            expect(out.types).toContain(RecapTypes.GET_SCHEDULED_RECAPS_FAILURE);
            expect(Client4.getToken()).toBe('');
            expect(logError).toHaveBeenCalledWith(out.result.error);

            Client4.setToken(originalToken);
        });

        it('does not log the user out on other errors', async () => {
            nock(Client4.getBaseRoute()).
                get('/scheduled_recaps').
                query(true).
                reply(403, {message: 'forbidden', status_code: 403});

            const out = await run(
                () => RecapActions.getScheduledRecaps(),
                {entities: {users: {currentUserId: 'user_id'}}},
            );

            expect(out.types).not.toContain(UserTypes.LOGOUT_SUCCESS);
        });
    });

    describe.each([
        ['pauseScheduledRecap', 'pause', false, RecapActions.pauseScheduledRecap, RecapTypes.PAUSE_SCHEDULED_RECAP_REQUEST, RecapTypes.PAUSE_SCHEDULED_RECAP_SUCCESS, RecapTypes.PAUSE_SCHEDULED_RECAP_FAILURE],
        ['resumeScheduledRecap', 'resume', true, RecapActions.resumeScheduledRecap, RecapTypes.RESUME_SCHEDULED_RECAP_REQUEST, RecapTypes.RESUME_SCHEDULED_RECAP_SUCCESS, RecapTypes.RESUME_SCHEDULED_RECAP_FAILURE],
    ] as const)('%s', (_name, endpoint, enabled, action, REQUEST, SUCCESS, FAILURE) => {
        const updated = {id: 'sr1', title: 'First', enabled} as ScheduledRecap;
        const existing = {id: 'sr1', title: 'First', enabled: !enabled} as ScheduledRecap;
        const preloaded = {entities: {recaps: {scheduledRecaps: {sr1: existing}}}};

        it(`POSTs to the ${endpoint} endpoint with no body, replaces the stored recap and returns it`, async () => {
            let body: unknown;
            const scope = nock(Client4.getBaseRoute()).
                post(`/scheduled_recaps/sr1/${endpoint}`, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, updated);

            const out = await run(() => action('sr1'), preloaded);

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual('');
            expect(out.result).toEqual({data: updated});
            expect(out.types[0]).toBe(REQUEST);
            expect(out.types).toEqual(expect.arrayContaining([RecapTypes.RECEIVED_SCHEDULED_RECAP, SUCCESS]));
            expect(out.state.scheduledRecaps).toEqual({sr1: updated});
        });

        it('uses the given id in the URL', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post(`/scheduled_recaps/other_id/${endpoint}`).
                reply(200, {id: 'other_id'});

            const out = await run(() => action('other_id'));

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: {id: 'other_id'}});
            expect(out.state.scheduledRecaps).toEqual({other_id: {id: 'other_id'}});
        });

        it('reports the failure, logs the error and leaves the store alone', async () => {
            nock(Client4.getBaseRoute()).
                post(`/scheduled_recaps/sr1/${endpoint}`).
                reply(404, {message: 'not found', status_code: 404});

            const out = await run(() => action('sr1'));

            expectFailure(out, 'not found', {
                request: REQUEST,
                failure: FAILURE,
                mustNotDispatch: [SUCCESS, RecapTypes.RECEIVED_SCHEDULED_RECAP],
            });
        });
    });

    describe('createScheduledRecap', () => {
        const input = {title: 'Weekly', channel_ids: ['c1', 'c2'], agent_id: 'a1'} as ScheduledRecapInput;
        const created = {id: 'sr9', title: 'Weekly', enabled: true} as ScheduledRecap;

        it('POSTs the input, stores the new recap and returns it', async () => {
            let body: unknown;
            const scope = nock(Client4.getBaseRoute()).
                post('/scheduled_recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, created);

            const out = await run(() => RecapActions.createScheduledRecap(input));

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual(input);
            expect(out.result).toEqual({data: created});
            expect(out.types[0]).toBe(RecapTypes.CREATE_SCHEDULED_RECAP_REQUEST);
            expect(out.types).toContain(RecapTypes.CREATE_SCHEDULED_RECAP_SUCCESS);
            expect(out.state.scheduledRecaps).toEqual({sr9: created});
        });

        it('sends the caller-provided input, not a fixed payload', async () => {
            const other = {title: 'Other', channel_ids: ['z'], agent_id: 'a2'} as ScheduledRecapInput;
            let body: unknown;
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, {id: 'x'});

            const out = await run(() => RecapActions.createScheduledRecap(other));

            expect(body).toEqual(other);
            expect(out.result).toEqual({data: {id: 'x'}});
        });

        it('reports the failure, logs the error and leaves the store alone', async () => {
            nock(Client4.getBaseRoute()).
                post('/scheduled_recaps').
                reply(400, {message: 'invalid', status_code: 400});

            const out = await run(() => RecapActions.createScheduledRecap(input));

            expectFailure(out, 'invalid', {
                request: RecapTypes.CREATE_SCHEDULED_RECAP_REQUEST,
                failure: RecapTypes.CREATE_SCHEDULED_RECAP_FAILURE,
                mustNotDispatch: [RecapTypes.CREATE_SCHEDULED_RECAP_SUCCESS, RecapTypes.RECEIVED_SCHEDULED_RECAP],
            });
        });
    });

    describe('updateScheduledRecap', () => {
        const input = {title: 'Renamed', channel_ids: ['c1'], agent_id: 'a1'} as ScheduledRecapInput;
        const updated = {id: 'sr1', title: 'Renamed'} as ScheduledRecap;

        it('PUTs the input to the id URL, replaces the stored recap and returns it', async () => {
            let body: unknown;
            const scope = nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/sr1', (b) => {
                    body = b;
                    return true;
                }).
                reply(200, updated);

            const out = await run(
                () => RecapActions.updateScheduledRecap('sr1', input),
                {entities: {recaps: {scheduledRecaps: {sr1: {id: 'sr1', title: 'Old'}}}}},
            );

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual(input);
            expect(out.result).toEqual({data: updated});
            expect(out.types[0]).toBe(RecapTypes.UPDATE_SCHEDULED_RECAP_REQUEST);
            expect(out.types).toContain(RecapTypes.UPDATE_SCHEDULED_RECAP_SUCCESS);
            expect(out.state.scheduledRecaps).toEqual({sr1: updated});
        });

        it('uses the given id and caller-provided input', async () => {
            const other = {title: 'Other', channel_ids: ['z'], agent_id: 'a2'} as ScheduledRecapInput;
            let body: unknown;
            const scope = nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/other_id', (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {id: 'other_id'});

            const out = await run(() => RecapActions.updateScheduledRecap('other_id', other));

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual(other);
            expect(out.result).toEqual({data: {id: 'other_id'}});
        });

        it('reports the failure, logs the error and leaves the store alone', async () => {
            nock(Client4.getBaseRoute()).
                put('/scheduled_recaps/sr1').
                reply(400, {message: 'invalid', status_code: 400});

            const out = await run(() => RecapActions.updateScheduledRecap('sr1', input));

            expectFailure(out, 'invalid', {
                request: RecapTypes.UPDATE_SCHEDULED_RECAP_REQUEST,
                failure: RecapTypes.UPDATE_SCHEDULED_RECAP_FAILURE,
                mustNotDispatch: [RecapTypes.UPDATE_SCHEDULED_RECAP_SUCCESS, RecapTypes.RECEIVED_SCHEDULED_RECAP],
            });
        });
    });

    describe('getRecapLimitStatus', () => {
        const makeStatus = (used: number, limit: number, cooldownActive: boolean): RecapLimitStatus => ({
            effective_limits: {
                max_recaps_per_day: limit,
                max_scheduled_recaps: 3,
                max_channels_per_recap: 10,
                max_posts_per_recap: 500,
                max_tokens_per_recap: 8000,
                max_posts_per_day: 2000,
                cooldown_minutes: 5,
                source: 'system',
                source_id: '',
            },
            daily: {used, limit, reset_at: 1700000000000},
            cooldown: {is_active: cooldownActive, available_at: 1700000300000, retry_after_seconds: cooldownActive ? 300 : 0},
        });
        const status = makeStatus(2, 5, false);

        it('GETs the limit_status endpoint, stores the status and returns it', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(200, status);

            const out = await run(() => RecapActions.getRecapLimitStatus());

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: status});
            expect(out.types[0]).toBe(RecapTypes.GET_RECAP_LIMIT_STATUS_REQUEST);
            expect(out.types).toContain(RecapTypes.GET_RECAP_LIMIT_STATUS_SUCCESS);
            expect(out.state.limitStatus).toEqual(status);
        });

        it('passes through whatever the server returns', async () => {
            const other = makeStatus(1, 1, true);
            nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(200, other);

            const out = await run(() => RecapActions.getRecapLimitStatus());

            expect(out.result).toEqual({data: other});
            expect(out.state.limitStatus).toEqual(other);
        });

        it('reports the failure, logs the error and leaves the store alone', async () => {
            nock(Client4.getBaseRoute()).
                get('/recaps/limit_status').
                reply(500, {message: 'boom', status_code: 500});

            const out = await run(() => RecapActions.getRecapLimitStatus());

            expectFailure(out, 'boom', {
                request: RecapTypes.GET_RECAP_LIMIT_STATUS_REQUEST,
                failure: RecapTypes.GET_RECAP_LIMIT_STATUS_FAILURE,
                mustNotDispatch: [RecapTypes.GET_RECAP_LIMIT_STATUS_SUCCESS, RecapTypes.RECEIVED_RECAP_LIMIT_STATUS],
            });
        });
    });

    describe('deleteScheduledRecap', () => {
        const existing = {sr1: {id: 'sr1'}, sr2: {id: 'sr2'}};

        it('DELETEs the scheduled recap and removes only that recap from the store', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/scheduled_recaps/sr1').
                reply(200, {status: 'OK'});

            const out = await run(() => RecapActions.deleteScheduledRecap('sr1'), {entities: {recaps: {scheduledRecaps: existing}}});

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: true});
            expect(out.types[0]).toBe(RecapTypes.DELETE_SCHEDULED_RECAP_REQUEST);
            expect(out.actions).toContainEqual({type: RecapTypes.DELETE_SCHEDULED_RECAP_SUCCESS, data: {id: 'sr1'}});
            expect(out.state.scheduledRecaps).toEqual({sr2: {id: 'sr2'}});
        });

        it('uses the given id in the URL and success action', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/scheduled_recaps/other_id').
                reply(200, {status: 'OK'});

            const out = await run(() => RecapActions.deleteScheduledRecap('other_id'));

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: true});
            expect(out.actions).toContainEqual({type: RecapTypes.DELETE_SCHEDULED_RECAP_SUCCESS, data: {id: 'other_id'}});
        });

        it('reports the failure, logs the error and keeps the stored recaps', async () => {
            nock(Client4.getBaseRoute()).
                delete('/scheduled_recaps/sr1').
                reply(404, {message: 'not found', status_code: 404});

            const out = await run(() => RecapActions.deleteScheduledRecap('sr1'), {entities: {recaps: {scheduledRecaps: existing}}});

            expect(out.result.error).toMatchObject({message: 'not found'});
            expect(out.types).toContain(RecapTypes.DELETE_SCHEDULED_RECAP_FAILURE);
            expect(out.types).not.toContain(RecapTypes.DELETE_SCHEDULED_RECAP_SUCCESS);
            expect(logError).toHaveBeenCalledWith(out.result.error);
            expect(out.state.scheduledRecaps).toEqual(existing);
        });
    });

    describe('createRecap', () => {
        const created = {id: 'r1', title: 'My recap'} as Recap;

        it('POSTs title, channel_ids and agent_id, stores the recap and returns it', async () => {
            let body: unknown;
            const scope = nock(Client4.getBaseRoute()).
                post('/recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, created);

            const out = await run(() => RecapActions.createRecap('My recap', ['c1', 'c2'], 'agent1'));

            expect(scope.isDone()).toBe(true);
            expect(body).toEqual({title: 'My recap', channel_ids: ['c1', 'c2'], agent_id: 'agent1'});
            expect(out.result).toEqual({data: created});
            expect(out.types[0]).toBe(RecapTypes.CREATE_RECAP_REQUEST);
            expect(out.types).toEqual(expect.arrayContaining([RecapTypes.CREATE_RECAP_SUCCESS, RecapTypes.RECEIVED_RECAP]));
            expect(out.state.byId).toEqual({r1: created});
            expect(out.state.allIds).toEqual(['r1']);
        });

        it('sends the caller-provided arguments, not fixed values', async () => {
            let body: unknown;
            nock(Client4.getBaseRoute()).
                post('/recaps', (b) => {
                    body = b;
                    return true;
                }).
                reply(201, {id: 'r2'});

            const out = await run(() => RecapActions.createRecap('Other', ['z'], 'agent2'));

            expect(body).toEqual({title: 'Other', channel_ids: ['z'], agent_id: 'agent2'});
            expect(out.result).toEqual({data: {id: 'r2'}});
        });

        it('reports the failure, logs the error and leaves the store alone', async () => {
            nock(Client4.getBaseRoute()).
                post('/recaps').
                reply(400, {message: 'invalid', status_code: 400});

            const out = await run(() => RecapActions.createRecap('My recap', ['c1'], 'agent1'));

            expectFailure(out, 'invalid', {
                request: RecapTypes.CREATE_RECAP_REQUEST,
                failure: RecapTypes.CREATE_RECAP_FAILURE,
                mustNotDispatch: [RecapTypes.CREATE_RECAP_SUCCESS, RecapTypes.RECEIVED_RECAP],
            });
        });
    });

    describe('getRecap', () => {
        const recap = {id: 'r1', title: 'My recap'} as Recap;

        it('GETs the recap, stores it and returns it', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/recaps/r1').
                reply(200, recap);

            const out = await run(() => RecapActions.getRecap('r1'));

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: recap});
            expect(out.types[0]).toBe(RecapTypes.GET_RECAP_REQUEST);
            expect(out.types).toEqual(expect.arrayContaining([RecapTypes.GET_RECAP_SUCCESS, RecapTypes.RECEIVED_RECAP]));
            expect(out.state.byId).toEqual({r1: recap});
        });

        it('uses the given id in the URL', async () => {
            const scope = nock(Client4.getBaseRoute()).
                get('/recaps/other_id').
                reply(200, {id: 'other_id'});

            const out = await run(() => RecapActions.getRecap('other_id'));

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: {id: 'other_id'}});
        });

        it('reports the failure, logs the error and leaves the store alone', async () => {
            nock(Client4.getBaseRoute()).
                get('/recaps/r1').
                reply(404, {message: 'not found', status_code: 404});

            const out = await run(() => RecapActions.getRecap('r1'));

            expectFailure(out, 'not found', {
                request: RecapTypes.GET_RECAP_REQUEST,
                failure: RecapTypes.GET_RECAP_FAILURE,
                mustNotDispatch: [RecapTypes.GET_RECAP_SUCCESS, RecapTypes.RECEIVED_RECAP],
            });
        });
    });

    describe('deleteRecap', () => {
        const existing = {byId: {r1: {id: 'r1'}, r2: {id: 'r2'}}, allIds: ['r1', 'r2']};

        it('DELETEs the recap and removes only that recap from the store', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/recaps/r1').
                reply(200, {status: 'OK'});

            const out = await run(() => RecapActions.deleteRecap('r1'), {entities: {recaps: existing}});

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: true});
            expect(out.types[0]).toBe(RecapTypes.DELETE_RECAP_REQUEST);
            expect(out.actions).toContainEqual({type: RecapTypes.DELETE_RECAP_SUCCESS, data: {recapId: 'r1'}});
            expect(out.state.byId).toEqual({r2: {id: 'r2'}});
            expect(out.state.allIds).toEqual(['r2']);
        });

        it('uses the given id in the URL and success action', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/recaps/other_id').
                reply(200, {status: 'OK'});

            const out = await run(() => RecapActions.deleteRecap('other_id'));

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: true});
            expect(out.actions).toContainEqual({type: RecapTypes.DELETE_RECAP_SUCCESS, data: {recapId: 'other_id'}});
        });

        it('reports the failure, logs the error and keeps the stored recaps', async () => {
            const scope = nock(Client4.getBaseRoute()).
                delete('/recaps/r1').
                reply(404, {message: 'not found', status_code: 404});

            const out = await run(() => RecapActions.deleteRecap('r1'), {entities: {recaps: existing}});

            expect(scope.isDone()).toBe(true);
            expect(out.result.error).toMatchObject({message: 'not found'});
            expect(out.types).toContain(RecapTypes.DELETE_RECAP_FAILURE);
            expect(out.types).not.toContain(RecapTypes.DELETE_RECAP_SUCCESS);
            expect(out.actions.find((a) => a.type === RecapTypes.DELETE_RECAP_FAILURE)?.error).toBe(out.result.error);
            expect(logError).toHaveBeenCalledWith(out.result.error);
            expect(out.state.byId).toEqual(existing.byId);
        });

        // Current behaviour, not a contract: deleteRecap logs the error BEFORE dispatching the failure
        // action, while every other recap action dispatches the failure first. This looks like an
        // unintended inconsistency in actions/recaps.ts; if it is aligned, update this expectation.
        it('currently dispatches logError before the failure action (differs from the other recap actions)', async () => {
            nock(Client4.getBaseRoute()).
                delete('/recaps/r1').
                reply(404, {message: 'not found', status_code: 404});

            const out = await run(() => RecapActions.deleteRecap('r1'));

            expect(out.types.indexOf(LOG_ERROR)).toBeLessThan(out.types.indexOf(RecapTypes.DELETE_RECAP_FAILURE));
        });
    });

    describe.each([
        ['markRecapAsRead', 'read', RecapActions.markRecapAsRead, RecapTypes.MARK_RECAP_READ_REQUEST, RecapTypes.MARK_RECAP_READ_SUCCESS, RecapTypes.MARK_RECAP_READ_FAILURE],
        ['regenerateRecap', 'regenerate', RecapActions.regenerateRecap, RecapTypes.REGENERATE_RECAP_REQUEST, RecapTypes.REGENERATE_RECAP_SUCCESS, RecapTypes.REGENERATE_RECAP_FAILURE],
    ] as const)('%s', (_name, endpoint, action, REQUEST, SUCCESS, FAILURE) => {
        const recap = {id: 'r1', title: 'My recap'} as Recap;

        it(`POSTs to the ${endpoint} endpoint, stores the recap and returns it`, async () => {
            const scope = nock(Client4.getBaseRoute()).
                post(`/recaps/r1/${endpoint}`).
                reply(200, recap);

            const out = await run(() => action('r1'));

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: recap});
            expect(out.types[0]).toBe(REQUEST);
            expect(out.types).toEqual(expect.arrayContaining([SUCCESS, RecapTypes.RECEIVED_RECAP]));
            expect(out.state.byId).toEqual({r1: recap});
        });

        it('uses the given id in the URL', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post(`/recaps/other_id/${endpoint}`).
                reply(200, {id: 'other_id'});

            const out = await run(() => action('other_id'));

            expect(scope.isDone()).toBe(true);
            expect(out.result).toEqual({data: {id: 'other_id'}});
        });

        it('reports the failure, logs the error and leaves the store alone', async () => {
            nock(Client4.getBaseRoute()).
                post(`/recaps/r1/${endpoint}`).
                reply(404, {message: 'not found', status_code: 404});

            const out = await run(() => action('r1'));

            expectFailure(out, 'not found', {
                request: REQUEST,
                failure: FAILURE,
                mustNotDispatch: [SUCCESS, RecapTypes.RECEIVED_RECAP],
            });
        });
    });
});
