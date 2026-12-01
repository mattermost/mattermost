// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {Recap} from '@mattermost/types/recaps';

import {RecapTypes} from 'mattermost-redux/action_types';
import * as RecapActions from 'mattermost-redux/actions/recaps';
import {Client4} from 'mattermost-redux/client';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

describe('Actions.Recaps', () => {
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

    describe('deleteRecap', () => {
        const recap1 = {id: 'recap1', title: 'One'} as Recap;
        const recap2 = {id: 'recap2', title: 'Two'} as Recap;

        const seed = () => {
            store.dispatch({type: RecapTypes.RECEIVED_RECAP, data: recap1});
            store.dispatch({type: RecapTypes.RECEIVED_RECAP, data: recap2});
        };

        it('calls DELETE on the recap, returns {data: true} and removes only that recap from state', async () => {
            seed();
            const scope = nock(Client4.getBaseRoute()).
                delete('/recaps/recap1').
                reply(200, {status: 'OK'});

            const result = await store.dispatch(RecapActions.deleteRecap('recap1'));

            expect(result).toEqual({data: true});
            expect(scope.isDone()).toBe(true);
            const recaps = store.getState().entities.recaps;
            expect(recaps.byId.recap1).toBeUndefined();
            expect(recaps.byId.recap2).toEqual(recap2);
            expect(recaps.allIds).toEqual(['recap2']);
        });

        it('dispatches request then success (with the recap id) and no failure on success', async () => {
            nock(Client4.getBaseRoute()).
                delete('/recaps/recap1').
                reply(200, {status: 'OK'});

            const dispatch = jest.fn();
            const result = await RecapActions.deleteRecap('recap1')(dispatch, store.getState, undefined);

            expect(result).toEqual({data: true});
            expect(dispatch).toHaveBeenCalledTimes(2);
            expect(dispatch).toHaveBeenNthCalledWith(1, {type: RecapTypes.DELETE_RECAP_REQUEST, data: 'recap1'});
            expect(dispatch).toHaveBeenNthCalledWith(2, {type: RecapTypes.DELETE_RECAP_SUCCESS, data: {recapId: 'recap1'}});
        });

        it('returns the error, dispatches failure (not success) and keeps the recap on a server error', async () => {
            seed();
            nock(Client4.getBaseRoute()).
                delete('/recaps/recap1').
                reply(404, {message: 'not found', status_code: 404});

            const dispatch = jest.fn();
            const result: any = await RecapActions.deleteRecap('recap1')(dispatch, store.getState, undefined);

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.status_code).toBe(404);

            const types = dispatch.mock.calls.map((c) => c[0]?.type).filter(Boolean);
            expect(types).toEqual([RecapTypes.DELETE_RECAP_REQUEST, RecapTypes.DELETE_RECAP_FAILURE]);
            const failure = dispatch.mock.calls.find((c) => c[0]?.type === RecapTypes.DELETE_RECAP_FAILURE)![0];
            expect(failure.error).toBe(result.error);
            // logError thunk is dispatched as well
            expect(dispatch.mock.calls.some((c) => typeof c[0] === 'function')).toBe(true);
        });

        it('leaves state untouched when the request fails through the real store', async () => {
            seed();
            nock(Client4.getBaseRoute()).
                delete('/recaps/recap1').
                reply(500, {message: 'boom', status_code: 500});

            const result: any = await store.dispatch(RecapActions.deleteRecap('recap1'));

            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            const recaps = store.getState().entities.recaps;
            expect(recaps.byId.recap1).toEqual(recap1);
            expect(recaps.allIds).toEqual(['recap1', 'recap2']);
        });
    });

    describe('markRecapsAsViewed', () => {
        it('returns the server payload on success', async () => {
            nock(Client4.getBaseRoute()).
                post('/recaps/mark_viewed').
                reply(200, {recap_ids: ['a', 'b']});

            const result = await store.dispatch(RecapActions.markRecapsAsViewed());

            expect(result).toEqual({data: {recap_ids: ['a', 'b']}});
        });

        it('returns an error on failure', async () => {
            nock(Client4.getBaseRoute()).
                post('/recaps/mark_viewed').
                reply(500, {message: 'boom', status_code: 500});

            const result: any = await store.dispatch(RecapActions.markRecapsAsViewed());

            expect(result.data).toBeUndefined();
            expect(result.error.status_code).toBe(500);
        });
    });
});
