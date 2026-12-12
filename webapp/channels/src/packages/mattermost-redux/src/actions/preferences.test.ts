// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import {CollapsedThreads} from '@mattermost/types/config';

import {PreferenceTypes, UserTypes} from 'mattermost-redux/action_types';
import * as Actions from 'mattermost-redux/actions/preferences';
import {loadMe} from 'mattermost-redux/actions/users';
import {Client4} from 'mattermost-redux/client';
import {Preferences} from 'mattermost-redux/constants';
import type {Theme} from 'mattermost-redux/selectors/entities/preferences';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

const OK_RESPONSE = {status: 'OK'};

describe('Actions.Preferences', () => {
    let store = configureStore();
    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    beforeEach(() => {
        store = configureStore({
            entities: {
                users: {
                    currentUserId: TestHelper.basicUser!.id,
                },
                general: {
                    config: {
                        CollapsedThreads: CollapsedThreads.ALWAYS_ON,
                    },
                },
            },
        });
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    it('getMyPreferences', async () => {
        const user = TestHelper.basicUser!;
        const existingPreferences = [
            {
                user_id: user.id,
                category: 'test',
                name: 'test1',
                value: 'test',
            },
            {
                user_id: user.id,
                category: 'test',
                name: 'test2',
                value: 'test',
            },
        ];

        nock(Client4.getUsersRoute()).
            put(`/${TestHelper.basicUser!.id}/preferences`).
            reply(200, OK_RESPONSE);
        await Client4.savePreferences(user.id, existingPreferences);

        nock(Client4.getUsersRoute()).
            get('/me/preferences').
            reply(200, existingPreferences);
        await store.dispatch(Actions.getMyPreferences());

        const state = store.getState();
        const {myPreferences} = state.entities.preferences;

        // first preference doesn't exist
        expect(myPreferences['test--test1']).toBeTruthy();
        expect(existingPreferences[0]).toEqual(myPreferences['test--test1']);

        // second preference doesn't exist
        expect(myPreferences['test--test2']).toBeTruthy();
        expect(existingPreferences[1]).toEqual(myPreferences['test--test2']);
    });

    it('savePrefrences', async () => {
        const user = TestHelper.basicUser!;
        const existingPreferences = [
            {
                user_id: user.id,
                category: 'test',
                name: 'test1',
                value: 'test',
            },
        ];

        nock(Client4.getUsersRoute()).
            put(`/${TestHelper.basicUser!.id}/preferences`).
            reply(200, OK_RESPONSE);
        await Client4.savePreferences(user.id, existingPreferences);

        nock(Client4.getUsersRoute()).
            get('/me/preferences').
            reply(200, existingPreferences);
        await store.dispatch(Actions.getMyPreferences());

        const preferences = [
            {
                user_id: user.id,
                category: 'test',
                name: 'test2',
                value: 'test',
            },
            {
                user_id: user.id,
                category: 'test',
                name: 'test3',
                value: 'test',
            },
        ];

        nock(Client4.getUsersRoute()).
            put(`/${TestHelper.basicUser!.id}/preferences`).
            reply(200, OK_RESPONSE);
        await store.dispatch(Actions.savePreferences(user.id, preferences));

        const state = store.getState();
        const {myPreferences} = state.entities.preferences;

        // first preference doesn't exist
        expect(myPreferences['test--test1']).toBeTruthy();
        expect(existingPreferences[0]).toEqual(myPreferences['test--test1']);

        // second preference doesn't exist
        expect(myPreferences['test--test2']).toBeTruthy();
        expect(preferences[0]).toEqual(myPreferences['test--test2']);

        // third preference doesn't exist
        expect(myPreferences['test--test3']).toBeTruthy();
        expect(preferences[1]).toEqual(myPreferences['test--test3']);
    });

    it('deletePreferences', async () => {
        const user = TestHelper.basicUser!;
        const existingPreferences = [
            {
                user_id: user.id,
                category: 'test',
                name: 'test1',
                value: 'test',
            },
            {
                user_id: user.id,
                category: 'test',
                name: 'test2',
                value: 'test',
            },
            {
                user_id: user.id,
                category: 'test',
                name: 'test3',
                value: 'test',
            },
        ];

        nock(Client4.getUsersRoute()).
            put(`/${TestHelper.basicUser!.id}/preferences`).
            reply(200, OK_RESPONSE);
        await Client4.savePreferences(user.id, existingPreferences);

        nock(Client4.getUsersRoute()).
            get('/me/preferences').
            reply(200, existingPreferences);
        await store.dispatch(Actions.getMyPreferences());

        nock(Client4.getUsersRoute()).
            post(`/${TestHelper.basicUser!.id}/preferences/delete`).
            reply(200, OK_RESPONSE);
        await store.dispatch(Actions.deletePreferences(user.id, [
            existingPreferences[0],
            existingPreferences[2],
        ]));

        const state = store.getState();
        const {myPreferences} = state.entities.preferences;

        // deleted preference still exists
        expect(!myPreferences['test--test1']).toBeTruthy();

        // second preference doesn't exist
        expect(myPreferences['test--test2']).toBeTruthy();
        expect(existingPreferences[1]).toEqual(myPreferences['test--test2']);

        // third preference doesn't exist
        expect(!myPreferences['test--test3']).toBeTruthy();
    });

    it('deletePreferences for another user leaves the current user preferences alone', async () => {
        const user = TestHelper.basicUser!;
        const otherUserId = 'other_user_id';
        const mine = {user_id: user.id, category: 'test', name: 'mine', value: 'test'};
        const theirs = [
            {user_id: otherUserId, category: 'test', name: 'a', value: 'x'},
            {user_id: otherUserId, category: 'test', name: 'mine', value: 'y'},
        ];

        nock(Client4.getUsersRoute()).
            get('/me/preferences').
            reply(200, [mine]);
        await store.dispatch(Actions.getMyPreferences());

        nock(Client4.getUsersRoute()).
            get(`/${otherUserId}/preferences`).
            reply(200, theirs);
        await store.dispatch(Actions.getUserPreferences(otherUserId));

        nock(Client4.getUsersRoute()).
            post(`/${otherUserId}/preferences/delete`).
            reply(200, OK_RESPONSE);
        await store.dispatch(Actions.deletePreferences(otherUserId, [theirs[1]]));

        const {myPreferences, userPreferences} = store.getState().entities.preferences;

        // The current user's preference with the same category and name is untouched
        expect(myPreferences['test--mine']).toEqual(mine);

        // The other user's cached preferences reflect the deletion
        expect(userPreferences[otherUserId]['test--mine']).toBeUndefined();
        expect(userPreferences[otherUserId]['test--a']).toEqual(theirs[0]);
    });

    it('saveTheme', async () => {
        const user = TestHelper.basicUser!;
        const team = TestHelper.basicTeam!;
        const existingPreferences = [
            {
                user_id: user.id,
                category: 'theme',
                name: team.id,
                value: JSON.stringify({
                    type: 'Mattermost',
                }),
            },
        ];

        nock(Client4.getUsersRoute()).
            put(`/${TestHelper.basicUser!.id}/preferences`).
            reply(200, OK_RESPONSE);
        await Client4.savePreferences(user.id, existingPreferences);

        nock(Client4.getUsersRoute()).
            get('/me/preferences').
            reply(200, existingPreferences);
        await store.dispatch(Actions.getMyPreferences());

        const newTheme = {
            type: 'Mattermost Dark',
        } as unknown as Theme;
        nock(Client4.getUsersRoute()).
            put(`/${TestHelper.basicUser!.id}/preferences`).
            reply(200, OK_RESPONSE);
        await store.dispatch(Actions.saveTheme(team.id, newTheme));

        const state = store.getState();
        const {myPreferences} = state.entities.preferences;

        // theme preference doesn't exist
        expect(myPreferences[`theme--${team.id}`]).toBeTruthy();
        expect(myPreferences[`theme--${team.id}`].value).toEqual(JSON.stringify(newTheme));
    });

    describe('saveSystemThemePreferences', () => {
        it('saves the flag and both global slots in one request, preserving the team theme', async () => {
            const userId = TestHelper.basicUser!.id;
            const teamTheme = {user_id: userId, category: 'theme', name: 'team1', value: '{"type":"Sapphire"}'};
            store.dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: [teamTheme]});

            const light = Preferences.THEMES.quartz;
            const dark = Preferences.THEMES.indigo;
            const flag = {user_id: userId, category: 'display_settings', name: 'sync_theme_with_os', value: 'true'};
            const lightPreference = {user_id: userId, category: 'light_theme', name: '', value: JSON.stringify(light)};
            const darkPreference = {user_id: userId, category: 'dark_theme', name: '', value: JSON.stringify(dark)};
            const request = nock(Client4.getUsersRoute()).
                put(`/${userId}/preferences`, [flag, lightPreference, darkPreference]).
                reply(200, OK_RESPONSE);

            const save = store.dispatch(Actions.saveSystemThemePreferences({enabled: true, light, dark}));
            expect(store.getState().entities.preferences.myPreferences).toEqual({'theme--team1': teamTheme});
            expect(await save).toEqual({data: true});
            expect(request.isDone()).toBe(true);

            const disabledFlag = {...flag, value: 'false'};
            const disable = nock(Client4.getUsersRoute()).
                put(`/${userId}/preferences`, [disabledFlag]).
                reply(200, OK_RESPONSE);

            expect(await store.dispatch(Actions.saveSystemThemePreferences({enabled: false}))).toEqual({data: true});
            expect(disable.isDone()).toBe(true);
            expect(store.getState().entities.preferences.myPreferences).toEqual({
                'display_settings--sync_theme_with_os': disabledFlag,
                'light_theme--': lightPreference,
                'dark_theme--': darkPreference,
                'theme--team1': teamTheme,
            });
        });

        it('disables sync and changes the selected team theme in a single request', async () => {
            const userId = TestHelper.basicUser!.id;
            const manual = Preferences.THEMES.indigo;
            const request = nock(Client4.getUsersRoute()).
                put(`/${userId}/preferences`, [
                    {user_id: userId, category: 'display_settings', name: 'sync_theme_with_os', value: 'false'},
                    {user_id: userId, category: 'theme', name: 'team1', value: JSON.stringify(manual)},
                ]).
                reply(200, OK_RESPONSE);

            expect(await store.dispatch(Actions.saveSystemThemePreferences({enabled: false, manual, teamId: 'team1'}))).toEqual({data: true});
            expect(request.isDone()).toBe(true);
        });

        it('returns a failed partial-slot save without losing the previous preferences', async () => {
            const userId = TestHelper.basicUser!.id;
            const oldDark = {user_id: userId, category: 'dark_theme', name: '', value: '{"type":"Onyx"}'};
            const oldFlag = {user_id: userId, category: 'display_settings', name: 'sync_theme_with_os', value: 'false'};
            store.dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: [oldDark, oldFlag]});

            const dark = Preferences.THEMES.indigo;
            const request = nock(Client4.getUsersRoute()).
                put(`/${userId}/preferences`, [{...oldFlag, value: 'true'}, {...oldDark, value: JSON.stringify(dark)}]).
                reply(400, {id: 'bad.preference', message: 'Save failed', status_code: 400});

            const result = await store.dispatch(Actions.saveSystemThemePreferences({enabled: true, dark}));
            expect(request.isDone()).toBe(true);
            expect(result.error).toMatchObject({message: 'Save failed'});
            expect(result.data).toBeUndefined();
            expect(store.getState().entities.preferences.myPreferences).toEqual({
                'dark_theme--': oldDark,
                'display_settings--sync_theme_with_os': oldFlag,
            });
        });
    });

    it('retains failed override deletions and retries only the remaining teams', async () => {
        const userId = TestHelper.basicUser!.id;
        const overrides = Array.from({length: 101}, (_, i) => ({
            user_id: userId, category: 'theme', name: `team${i}`, value: '{"type":"Sapphire"}',
        }));
        const globalTheme = {...overrides[0], name: ''};
        store.dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: [globalTheme, ...overrides]});

        const route = `/${userId}/preferences/delete`;
        nock(Client4.getUsersRoute()).post(route, overrides.slice(0, 100)).reply(200, OK_RESPONSE);
        nock(Client4.getUsersRoute()).post(route, overrides.slice(100)).reply(503, {message: 'Unavailable'});
        const remaining = {'theme--': globalTheme, 'theme--team100': overrides[100]};

        expect((await store.dispatch(Actions.deleteTeamSpecificThemes(userId))).error).toBeDefined();
        expect(store.getState().entities.preferences.myPreferences).toEqual(remaining);

        nock(Client4.getUsersRoute()).post(route, overrides.slice(100)).reply(200, OK_RESPONSE);
        expect(await store.dispatch(Actions.deleteTeamSpecificThemes(userId))).toEqual({data: true});
        expect(store.getState().entities.preferences.myPreferences).toEqual({'theme--': globalTheme});
    });

    it('does not delete another account’s overrides when the account changes before cleanup', async () => {
        const userId = TestHelper.basicUser!.id;
        const override = {user_id: userId, category: 'theme', name: 'team', value: '{"type":"Sapphire"}'};
        store.dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: [override]});
        expect(await store.dispatch(Actions.deleteTeamSpecificThemes('previous-user'))).toEqual({data: false});
        expect(store.getState().entities.preferences.myPreferences).toEqual({'theme--team': override});
    });

    it('does not apply a stale deletion response or start another batch after the account changes', async () => {
        const userId = TestHelper.basicUser!.id;
        const overrides = Array.from({length: 101}, (_, i) => ({
            user_id: userId, category: 'theme', name: `team${i}`, value: '{"type":"Sapphire"}',
        }));
        store.dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: overrides});

        const firstBatch = nock(Client4.getUsersRoute()).post(`/${userId}/preferences/delete`, overrides.slice(0, 100)).reply(() => {
            store.dispatch({type: UserTypes.RECEIVED_ME, data: {...TestHelper.basicUser!, id: 'other-user'}});
            return [200, OK_RESPONSE];
        });
        expect(await store.dispatch(Actions.deleteTeamSpecificThemes(userId))).toEqual({data: false});
        expect(firstBatch.isDone()).toBe(true);
        expect(Object.values(store.getState().entities.preferences.myPreferences)).toHaveLength(101);
    });

    it('deleteTeamSpecificThemes', async () => {
        const user = TestHelper.basicUser!;
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(loadMe());

        const theme = {
            type: 'Mattermost Dark',
        };
        const existingPreferences = [
            {
                user_id: user.id,
                category: 'theme',
                name: '',
                value: JSON.stringify(theme),
            },
            {
                user_id: user.id,
                category: 'theme',
                name: TestHelper.generateId(),
                value: JSON.stringify({
                    type: 'Mattermost',
                }),
            },
            {
                user_id: user.id,
                category: 'theme',
                name: TestHelper.generateId(),
                value: JSON.stringify({
                    type: 'Mattermost',
                }),
            },
        ];

        nock(Client4.getUsersRoute()).
            put(`/${user.id}/preferences`).
            reply(200, OK_RESPONSE);
        await Client4.savePreferences(user.id, existingPreferences);

        nock(Client4.getUsersRoute()).
            get('/me/preferences').
            reply(200, existingPreferences);
        await store.dispatch(Actions.getMyPreferences());

        nock(Client4.getUsersRoute()).
            post(`/${user.id}/preferences/delete`).
            reply(200, OK_RESPONSE);
        await store.dispatch(Actions.deleteTeamSpecificThemes(user.id));

        const state = store.getState();
        const {myPreferences} = state.entities.preferences;

        expect(Object.entries(myPreferences).length).toBe(1);

        // theme preference doesn't exist
        expect(myPreferences['theme--']).toBeTruthy();
    });
});
