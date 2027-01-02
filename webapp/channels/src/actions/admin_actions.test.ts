// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import React from 'react';

import {Client4} from 'mattermost-redux/client';

import configureStore from 'store';

import {TestHelper} from 'utils/test_helper';

import * as Actions from './admin_actions';

Client4.setUrl('http://localhost:8065');

describe('Actions.Admin', () => {
    // These actions type `component` as a React.Component instance, but every caller
    // (including the plugin registry) passes the component class itself.
    const componentClass = React.Component as unknown as React.Component;

    let store = configureStore();
    beforeEach(async () => {
        store = await configureStore();
    });

    test('Register a plugin adds the plugin to the state', async () => {
        const func = jest.fn();
        expect(store.getState().plugins.adminConsoleReducers).toEqual({});
        store.dispatch(Actions.registerAdminConsolePlugin('plugin-id', func));
        expect(store.getState().plugins.adminConsoleReducers).toEqual({'plugin-id': func});
    });

    test('Unregister a plugin removes an existing plugin from the state', async () => {
        const func = jest.fn();
        expect(store.getState().plugins.adminConsoleReducers).toEqual({});
        store.dispatch(Actions.registerAdminConsolePlugin('plugin-id', func));
        expect(store.getState().plugins.adminConsoleReducers).toEqual({'plugin-id': func});

        store.dispatch(Actions.unregisterAdminConsolePlugin('plugin-id'));
        expect(store.getState().plugins.adminConsoleReducers).toEqual({});
    });

    test('Unregister an unexisting plugin do nothing', async () => {
        const func = jest.fn();
        expect(store.getState().plugins.adminConsoleReducers).toEqual({});
        store.dispatch(Actions.registerAdminConsolePlugin('plugin-id', func));
        expect(store.getState().plugins.adminConsoleReducers).toEqual({'plugin-id': func});

        store.dispatch(Actions.unregisterAdminConsolePlugin('invalid-plugin-id'));
        expect(store.getState().plugins.adminConsoleReducers).toEqual({'plugin-id': func});
    });

    test('Register a custom plugin setting adds the component to the state', async () => {
        expect(store.getState().plugins.adminConsoleCustomComponents).toEqual({});

        store.dispatch(Actions.registerAdminConsoleCustomSetting('plugin-id', 'settingA', componentClass, {showTitle: true}));
        expect(store.getState().plugins.adminConsoleCustomComponents).toEqual(
            {'plugin-id': {
                settinga: {
                    key: 'settingA',
                    pluginId: 'plugin-id',
                    component: React.Component,
                    options: {
                        showTitle: true,
                    },
                }}});
    });

    test('Register a custom plugin section adds the component to the state', async () => {
        expect(store.getState().plugins.adminConsoleCustomSections).toEqual({});

        store.dispatch(Actions.registerAdminConsoleCustomSection('plugin-id', 'sectionA', componentClass));
        expect(store.getState().plugins.adminConsoleCustomSections).toEqual(
            {'plugin-id': {
                sectiona: {
                    key: 'sectionA',
                    pluginId: 'plugin-id',
                    component: React.Component,
                }}});
    });
});

describe('getPrevTrialLicenseIfNeeded', () => {
    const prevTrialLicense = {IsLicensed: 'true', IsTrial: 'true'};

    const stateForRoles = (roles: string) => ({
        entities: {
            users: {
                currentUserId: 'user_id',
                profiles: {
                    user_id: TestHelper.getUserMock({id: 'user_id', roles}),
                },
            },
        },
    });

    beforeEach(() => {
        nock.cleanAll();
    });

    afterEach(() => {
        nock.cleanAll();
    });

    test('should not request the previous trial license for a regular user', async () => {
        const scope = nock(Client4.getBaseRoute()).get('/trial-license/prev').reply(200, prevTrialLicense);
        const store = configureStore(stateForRoles('system_user'));

        await store.dispatch(Actions.getPrevTrialLicenseIfNeeded());

        expect(scope.isDone()).toBe(false);
        expect(store.getState().entities.admin.prevTrialLicense).toEqual({});
    });

    test('should store the previous trial license for a system admin', async () => {
        const scope = nock(Client4.getBaseRoute()).get('/trial-license/prev').reply(200, prevTrialLicense);
        const store = configureStore(stateForRoles('system_user system_admin'));

        await store.dispatch(Actions.getPrevTrialLicenseIfNeeded());

        expect(scope.isDone()).toBe(true);
        expect(store.getState().entities.admin.prevTrialLicense).toEqual(prevTrialLicense);
    });

    test('should send a single request when several components ask at once', async () => {
        let requests = 0;
        nock(Client4.getBaseRoute()).get('/trial-license/prev').times(2).reply(200, () => {
            requests++;
            return prevTrialLicense;
        });
        const store = configureStore(stateForRoles('system_user system_admin'));

        await Promise.all([
            store.dispatch(Actions.getPrevTrialLicenseIfNeeded()),
            store.dispatch(Actions.getPrevTrialLicenseIfNeeded()),
        ]);

        expect(requests).toBe(1);
        expect(store.getState().entities.admin.prevTrialLicense).toEqual(prevTrialLicense);
    });

    test('should not request the previous trial license again once it is loaded', async () => {
        let requests = 0;
        nock(Client4.getBaseRoute()).get('/trial-license/prev').times(2).reply(200, () => {
            requests++;
            return prevTrialLicense;
        });
        const store = configureStore(stateForRoles('system_user system_admin'));

        await store.dispatch(Actions.getPrevTrialLicenseIfNeeded());
        await store.dispatch(Actions.getPrevTrialLicenseIfNeeded());

        expect(requests).toBe(1);
    });

    test('should retry after a failed request', async () => {
        nock(Client4.getBaseRoute()).get('/trial-license/prev').reply(500, {message: 'error'});
        nock(Client4.getBaseRoute()).get('/trial-license/prev').reply(200, prevTrialLicense);
        const store = configureStore(stateForRoles('system_user system_admin'));

        const failed = await store.dispatch(Actions.getPrevTrialLicenseIfNeeded());
        expect(failed.error).toBeTruthy();
        expect(store.getState().entities.admin.prevTrialLicense).toEqual({});

        await store.dispatch(Actions.getPrevTrialLicenseIfNeeded());
        expect(store.getState().entities.admin.prevTrialLicense).toEqual(prevTrialLicense);
    });
});
