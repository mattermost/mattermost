// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import {RecapTypes} from 'mattermost-redux/action_types';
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
});
