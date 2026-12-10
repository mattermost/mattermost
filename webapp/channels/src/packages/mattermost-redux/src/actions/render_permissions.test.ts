// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import {
    clearRenderDecisions,
    fetchDelegatedAdminActions,
} from 'mattermost-redux/actions/render_permissions';
import {Client4} from 'mattermost-redux/client';
import {
    areDelegatedAdminActionsLoaded,
    getDelegatedAdminActionDecisions,
    hasAnyDelegatedAdminAction,
} from 'mattermost-redux/selectors/entities/render_permissions';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

describe('Actions.RenderPermissions - fetchDelegatedAdminActions', () => {
    let store = configureStore();

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    beforeEach(() => {
        store = configureStore();
        nock.cleanAll();
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    it('stores delegated admin action decisions and updates selectors', async () => {
        expect(areDelegatedAdminActionsLoaded(store.getState())).toBe(false);
        expect(hasAnyDelegatedAdminAction(store.getState())).toBe(false);
        expect(getDelegatedAdminActionDecisions(store.getState())).toBeUndefined();

        nock(Client4.getBaseRoute()).
            get('/access_control/decisions/actions/admin').
            reply(200, {
                resource: {type: 'permission', id: ''},
                results: [
                    {
                        resource: {type: 'permission', id: ''},
                        action: 'run_compliance_export',
                        allowed: true,
                        evaluated: true,
                    },
                    {
                        resource: {type: 'permission', id: ''},
                        action: 'sysconsole_read_reporting',
                        allowed: false,
                        evaluated: true,
                    },
                ],
                decisions: {
                    run_compliance_export: {allowed: true, evaluated: true},
                    sysconsole_read_reporting: {allowed: false, evaluated: true},
                },
            });

        const result = await store.dispatch(fetchDelegatedAdminActions());
        expect(result.error).toBeUndefined();

        expect(areDelegatedAdminActionsLoaded(store.getState())).toBe(true);
        expect(hasAnyDelegatedAdminAction(store.getState())).toBe(true);
        expect(getDelegatedAdminActionDecisions(store.getState())).toEqual({
            run_compliance_export: {allowed: true, evaluated: true, generation: expect.any(Number)},
            sysconsole_read_reporting: {allowed: false, evaluated: true, generation: expect.any(Number)},
        });

        store.dispatch(clearRenderDecisions());
        expect(areDelegatedAdminActionsLoaded(store.getState())).toBe(false);
        expect(hasAnyDelegatedAdminAction(store.getState())).toBe(false);
    });

    it('marks delegated admin actions loaded even when server returns empty decisions', async () => {
        nock(Client4.getBaseRoute()).
            get('/access_control/decisions/actions/admin').
            reply(200, {
                resource: {type: 'permission', id: ''},
                results: [],
                decisions: {},
            });

        const result = await store.dispatch(fetchDelegatedAdminActions());
        expect(result.error).toBeUndefined();

        expect(areDelegatedAdminActionsLoaded(store.getState())).toBe(true);
        expect(hasAnyDelegatedAdminAction(store.getState())).toBe(false);
        expect(getDelegatedAdminActionDecisions(store.getState())).toEqual({});
    });

    it('returns error without marking loaded when request fails', async () => {
        nock(Client4.getBaseRoute()).
            get('/access_control/decisions/actions/admin').
            reply(500, {message: 'server error'});

        const result = await store.dispatch(fetchDelegatedAdminActions());
        expect(result.error).toBeDefined();
        expect(areDelegatedAdminActionsLoaded(store.getState())).toBe(false);
        expect(hasAnyDelegatedAdminAction(store.getState())).toBe(false);
    });
});
