// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'fs';

import nock from 'nock';

import {CollapsedThreads} from '@mattermost/types/config';
import type {UserProfile} from '@mattermost/types/users';

import {GeneralTypes, UserTypes} from 'mattermost-redux/action_types';
import * as Actions from 'mattermost-redux/actions/users';
import {Client4} from 'mattermost-redux/client';
import {General, RequestStatus} from 'mattermost-redux/constants';
import deepFreeze from 'mattermost-redux/utils/deep_freeze';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

const OK_RESPONSE = {status: 'OK'};

describe('Actions.Users', () => {
    let store = configureStore();

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    beforeEach(() => {
        store = configureStore({
            entities: {
                general: {
                    config: {
                        CollapsedThreads: CollapsedThreads.ALWAYS_ON,
                    },
                },
            },
        });

        Client4.setUserId('');
        Client4.setUserRoles('');
    });

    afterEach(() => {
        nock.cleanAll();
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    it('createUser', async () => {
        const userToCreate = TestHelper.fakeUser();
        nock(Client4.getBaseRoute()).
            post('/users').
            reply(201, {...userToCreate, id: TestHelper.generateId()});

        const response = await store.dispatch(Actions.createUser(userToCreate, '', '', ''));
        const user = response.data!;

        const state = store.getState();
        const {profiles} = state.entities.users;

        expect(profiles).toBeTruthy();
        expect(profiles[user.id]).toBeTruthy();
    });

    it('getTermsOfService', async () => {
        const response = {
            create_at: 1537976679426,
            id: '1234',
            text: 'Terms of Service',
            user_id: '1',
        };

        nock(Client4.getBaseRoute()).
            get('/terms_of_service').
            reply(200, response);

        const {data} = await store.dispatch(Actions.getTermsOfService());

        expect(data).toEqual(response);
    });

    it('updateMyTermsOfServiceStatus accept terms', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            reply(201, {...TestHelper.fakeUserWithId()});

        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        nock(Client4.getBaseRoute()).
            post('/users/me/terms_of_service').
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.updateMyTermsOfServiceStatus('1', true));

        const {currentUserId} = store.getState().entities.users;
        const currentUser = store.getState().entities.users.profiles[currentUserId];

        expect(currentUserId).toBeTruthy();
        expect(currentUser.terms_of_service_id).toBeTruthy();
        expect(currentUser.terms_of_service_create_at).toBeTruthy();
        expect(currentUser.terms_of_service_id).toEqual('1');
    });

    it('updateMyTermsOfServiceStatus reject terms', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            reply(201, {...TestHelper.fakeUserWithId()});

        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        nock(Client4.getBaseRoute()).
            post('/users/me/terms_of_service').
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.updateMyTermsOfServiceStatus('1', false));

        const {currentUserId, profiles} = store.getState().entities.users;

        expect(currentUserId).toBeTruthy();
        expect(profiles[currentUserId]).not.toEqual('1');
    });

    it('logout', async () => {
        nock(Client4.getBaseRoute()).
            post('/users/logout').
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.logout());

        const state = store.getState();
        const logoutRequest = state.requests.users.logout;
        const general = state.entities.general;
        const users = state.entities.users;
        const teams = state.entities.teams;
        const channels = state.entities.channels;
        const posts = state.entities.posts;
        const preferences = state.entities.preferences;

        if (logoutRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(logoutRequest.error));
        }

        // config not empty
        expect(general.config).toEqual({});

        // license not empty
        expect(general.license).toEqual({});

        // current user id not empty
        expect(users.currentUserId).toEqual('');

        // user sessions not empty
        expect(users.mySessions).toEqual([]);

        // user audits not empty
        expect(users.myAudits).toEqual([]);

        // user profiles not empty
        expect(users.profiles).toEqual({});

        // users profiles in team not empty
        expect(users.profilesInTeam).toEqual({});

        // users profiles in channel not empty
        expect(users.profilesInChannel).toEqual({});

        // users profiles NOT in channel not empty
        expect(users.profilesNotInChannel).toEqual({});

        // users statuses not empty
        expect(users.statuses).toEqual({});

        // current team id is not empty
        expect(teams.currentTeamId).toEqual('');

        // teams is not empty
        expect(teams.teams).toEqual({});

        // team members is not empty
        expect(teams.myMembers).toEqual({});

        // members in team is not empty
        expect(teams.membersInTeam).toEqual({});

        // team stats is not empty
        expect(teams.stats).toEqual({});

        // current channel id is not empty
        expect(channels.currentChannelId).toEqual('');

        // channels is not empty
        expect(channels.channels).toEqual({});

        // channelsInTeam is not empty
        expect(channels.channelsInTeam).toEqual({});

        // channel members is not empty
        expect(channels.myMembers).toEqual({});

        // channel stats is not empty
        expect(channels.stats).toEqual({});

        // current focused post id is not empty
        expect(posts.currentFocusedPostId).toEqual('');

        // posts is not empty
        expect(posts.posts).toEqual({});

        // posts by channel is not empty
        expect(posts.postsInChannel).toEqual({});

        // user preferences not empty
        expect(preferences.myPreferences).toEqual({});

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, TestHelper.basicUser!);
        await TestHelper.basicClient4!.login(TestHelper.basicUser!.email, 'password1');
    });

    it('getProfiles', async () => {
        nock(Client4.getBaseRoute()).
            get('/users').
            query(true).
            reply(200, [TestHelper.basicUser]);

        await store.dispatch(Actions.getProfiles(0));
        const {profiles} = store.getState().entities.users;

        expect(Object.keys(profiles).length).toBeTruthy();
    });

    it('getProfilesByIds', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            reply(200, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(TestHelper.fakeUser(), '', '');

        nock(Client4.getBaseRoute()).
            post('/users/ids').
            reply(200, [user]);

        await store.dispatch(Actions.getProfilesByIds([user.id]));
        const {profiles} = store.getState().entities.users;

        expect(profiles[user.id]).toBeTruthy();
    });

    describe('getMissingProfilesByIds', () => {
        const testUserId1 = 'testUser1';
        const testUserId2 = 'testUser2';
        const testUserId3 = 'testUser3';

        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            // Clear all pending timers before checking count
            jest.clearAllTimers();
            jest.runAllTimers();
            expect(jest.getTimerCount()).toBe(0);
            jest.useRealTimers();
        });

        test('should be able to get a single user', async () => {
            const profileMock = nock(Client4.getBaseRoute()).
                post('/users/ids', [testUserId1]).
                reply(200, [TestHelper.getUserMock({id: testUserId1})]);
            const statusMock = nock(Client4.getBaseRoute()).
                post('/users/status/ids', [testUserId1]).
                reply(200, [{user_id: testUserId1, status: General.ONLINE}]);

            const promise = store.dispatch(Actions.getMissingProfilesByIds([testUserId1]));

            jest.advanceTimersToNextTimer();

            await promise;

            expect(profileMock.isDone()).toBe(true);
            expect(statusMock.isDone()).toBe(true);
            expect(store.getState().entities.users.profiles[testUserId1]).toMatchObject({id: testUserId1});
            expect(store.getState().entities.users.statuses[testUserId1]).toEqual(General.ONLINE);
        });

        test('should be able to get multiple users', async () => {
            const profileMock = nock(Client4.getBaseRoute()).
                post('/users/ids', [testUserId1, testUserId2, testUserId3]).
                reply(200, [
                    TestHelper.getUserMock({id: testUserId1}),
                    TestHelper.getUserMock({id: testUserId2}),
                    TestHelper.getUserMock({id: testUserId3}),
                ]);
            const statusMock = nock(Client4.getBaseRoute()).
                post('/users/status/ids', [testUserId1, testUserId2, testUserId3]).
                reply(200, [
                    {user_id: testUserId1, status: General.ONLINE},
                    {user_id: testUserId2, status: General.ONLINE},
                    {user_id: testUserId3, status: General.ONLINE},
                ]);

            const promise = store.dispatch(Actions.getMissingProfilesByIds([testUserId1, testUserId2, testUserId3]));

            jest.advanceTimersToNextTimer();

            await promise;

            expect(profileMock.isDone()).toBe(true);
            expect(statusMock.isDone()).toBe(true);
            expect(store.getState().entities.users.profiles[testUserId1]).toMatchObject({id: testUserId1});
            expect(store.getState().entities.users.statuses[testUserId1]).toEqual(General.ONLINE);
            expect(store.getState().entities.users.profiles[testUserId2]).toMatchObject({id: testUserId2});
            expect(store.getState().entities.users.statuses[testUserId2]).toEqual(General.ONLINE);
            expect(store.getState().entities.users.profiles[testUserId3]).toMatchObject({id: testUserId3});
            expect(store.getState().entities.users.statuses[testUserId3]).toEqual(General.ONLINE);
        });

        test('should batch requests to get users across multiple calls and dedupe IDs', async () => {
            const profileMock = nock(Client4.getBaseRoute()).
                post('/users/ids', [testUserId1, testUserId2, testUserId3]).
                reply(200, [
                    TestHelper.getUserMock({id: testUserId1}),
                    TestHelper.getUserMock({id: testUserId2}),
                    TestHelper.getUserMock({id: testUserId3}),
                ]);
            const statusMock = nock(Client4.getBaseRoute()).
                post('/users/status/ids', [testUserId1, testUserId2, testUserId3]).
                reply(200, [
                    {user_id: testUserId1, status: General.ONLINE},
                    {user_id: testUserId2, status: General.ONLINE},
                    {user_id: testUserId3, status: General.ONLINE},
                ]);

            const promise = Promise.all([
                store.dispatch(Actions.getMissingProfilesByIds([testUserId1])),
                store.dispatch(Actions.getMissingProfilesByIds([testUserId2, testUserId3])),
                store.dispatch(Actions.getMissingProfilesByIds([testUserId2])),
            ]);

            jest.advanceTimersToNextTimer();

            await promise;

            expect(profileMock.isDone()).toBe(true);
            expect(statusMock.isDone()).toBe(true);
            expect(store.getState().entities.users.profiles[testUserId1]).toMatchObject({id: testUserId1});
            expect(store.getState().entities.users.statuses[testUserId1]).toEqual(General.ONLINE);
            expect(store.getState().entities.users.profiles[testUserId2]).toMatchObject({id: testUserId2});
            expect(store.getState().entities.users.statuses[testUserId2]).toEqual(General.ONLINE);
            expect(store.getState().entities.users.profiles[testUserId3]).toMatchObject({id: testUserId3});
            expect(store.getState().entities.users.statuses[testUserId3]).toEqual(General.ONLINE);
        });

        test('should split requests for user IDs into multiple requests when necessary', async () => {
            const idsPerBatch = Actions.maxUserIdsPerProfilesRequest;
            const testUserIds: string[] = [];
            for (let i = 0; i < idsPerBatch * 2.5; i++) {
                testUserIds.push('testUser' + i);
            }

            const testUserIds1 = testUserIds.slice(0, idsPerBatch);
            const testUserIds2 = testUserIds.slice(idsPerBatch, idsPerBatch * 2);
            const testUserIds3 = testUserIds.slice(idsPerBatch * 2, idsPerBatch * 3);

            const profileMock1 = nock(Client4.getBaseRoute()).
                post('/users/ids', testUserIds1).
                reply(200, testUserIds1.map((id) => TestHelper.getUserMock({id})));
            const statusMock1 = nock(Client4.getBaseRoute()).
                post('/users/status/ids', testUserIds1).
                reply(200, testUserIds1.map((id) => ({user_id: id, status: General.ONLINE})));
            const profileMock2 = nock(Client4.getBaseRoute()).
                post('/users/ids', testUserIds2).
                reply(200, testUserIds2.map((id) => TestHelper.getUserMock({id})));
            const statusMock2 = nock(Client4.getBaseRoute()).
                post('/users/status/ids', testUserIds2).
                reply(200, testUserIds2.map((id) => ({user_id: id, status: General.ONLINE})));
            const profileMock3 = nock(Client4.getBaseRoute()).
                post('/users/ids', testUserIds3).
                reply(200, testUserIds3.map((id) => TestHelper.getUserMock({id})));
            const statusMock3 = nock(Client4.getBaseRoute()).
                post('/users/status/ids', testUserIds3).
                reply(200, testUserIds3.map((id) => ({user_id: id, status: General.ONLINE})));

            for (const id of testUserIds) {
                expect(store.getState().entities.users.profiles[id]).not.toBeDefined();
                expect(store.getState().entities.users.statuses[id]).not.toEqual(General.ONLINE);
            }

            const promise = store.dispatch(Actions.getMissingProfilesByIds(testUserIds));

            jest.advanceTimersToNextTimer();
            jest.advanceTimersToNextTimer();
            jest.advanceTimersToNextTimer();

            await promise;

            // Ensure that each of those requests were made
            expect(profileMock1.isDone()).toBe(true);
            expect(statusMock1.isDone()).toBe(true);
            expect(profileMock2.isDone()).toBe(true);
            expect(statusMock2.isDone()).toBe(true);
            expect(profileMock3.isDone()).toBe(true);
            expect(statusMock3.isDone()).toBe(true);

            // And that all of the users were loaded
            for (const id of testUserIds) {
                expect(store.getState().entities.users.profiles[id]).toBeDefined();
                expect(store.getState().entities.users.statuses[id]).toEqual(General.ONLINE);
            }
        });

        test('should not request statuses when those are disabled', async () => {
            const profileMock = nock(Client4.getBaseRoute()).
                post('/users/ids', [testUserId1]).
                reply(200, [TestHelper.getUserMock({id: testUserId1})]);
            const statusMock = nock(Client4.getBaseRoute()).
                post('/users/status/ids', [testUserId1]).
                reply(200, [{user_id: testUserId1, status: General.ONLINE}]);

            store.dispatch({
                type: GeneralTypes.CLIENT_CONFIG_RECEIVED,
                data: {
                    EnableUserStatuses: 'false',
                },
            });

            const promise = store.dispatch(Actions.getMissingProfilesByIds([testUserId1]));

            jest.advanceTimersToNextTimer();

            await promise;

            expect(profileMock.isDone()).toBe(true);
            expect(statusMock.isDone()).toBe(false);
            expect(store.getState().entities.users.profiles[testUserId1]).toMatchObject({id: testUserId1});
            expect(store.getState().entities.users.statuses[testUserId1]).toBeUndefined();
        });
    });

    describe('getMissingProfilesByUsernames', () => {
        const testUserId1 = 'testUser1';
        const testUsername1 = 'test_user_1';
        const testUserId2 = 'testUser2';
        const testUsername2 = 'test_user_2';
        const testUserId3 = 'testUser3';
        const testUsername3 = 'test_user_3';

        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            // Clear all pending timers before checking count
            jest.clearAllTimers();
            jest.runAllTimers();
            expect(jest.getTimerCount()).toBe(0);
            jest.useRealTimers();
        });

        test('should be able to get a single user', async () => {
            const profileMock = nock(Client4.getBaseRoute()).
                post('/users/usernames', [testUsername1]).
                reply(200, [TestHelper.getUserMock({id: testUserId1, username: testUsername1})]);

            const promise = store.dispatch(Actions.getMissingProfilesByUsernames([testUsername1]));

            jest.advanceTimersToNextTimer();

            await promise;

            expect(profileMock.isDone()).toBe(true);
            expect(store.getState().entities.users.profiles[testUserId1]).toMatchObject({id: testUserId1});
        });

        test('should be able to get multiple users', async () => {
            const profileMock = nock(Client4.getBaseRoute()).
                post('/users/usernames', [testUsername1, testUsername2, testUsername3]).
                reply(200, [
                    TestHelper.getUserMock({id: testUserId1, username: testUsername1}),
                    TestHelper.getUserMock({id: testUserId2, username: testUsername2}),
                    TestHelper.getUserMock({id: testUserId3, username: testUsername3}),
                ]);

            const promise = store.dispatch(Actions.getMissingProfilesByUsernames([
                testUsername1,
                testUsername2,
                testUsername3,
            ]));

            jest.advanceTimersToNextTimer();

            await promise;

            expect(profileMock.isDone()).toBe(true);
            expect(store.getState().entities.users.profiles[testUserId1]).toMatchObject({id: testUserId1});
            expect(store.getState().entities.users.profiles[testUserId2]).toMatchObject({id: testUserId2});
            expect(store.getState().entities.users.profiles[testUserId3]).toMatchObject({id: testUserId3});
        });
    });

    it('getProfilesByUsernames', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            reply(200, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(TestHelper.fakeUser(), '', '');

        nock(Client4.getBaseRoute()).
            post('/users/usernames').
            reply(200, [user]);

        await store.dispatch(Actions.getProfilesByUsernames([user.username]));
        const {profiles} = store.getState().entities.users;

        expect(profiles[user.id]).toBeTruthy();
    });

    it('getProfilesInTeam', async () => {
        nock(Client4.getBaseRoute()).
            get('/users').
            query(true).
            reply(200, [TestHelper.basicUser]);

        await store.dispatch(Actions.getProfilesInTeam(TestHelper.basicTeam!.id, 0));

        const {profilesInTeam, profiles} = store.getState().entities.users;
        const team = profilesInTeam[TestHelper.basicTeam!.id];

        expect(team).toBeTruthy();
        expect(team.has(TestHelper.basicUser!.id)).toBeTruthy();

        // profiles != profiles in team
        expect(Object.keys(profiles).length).toEqual(team.size);
    });

    it('getProfilesNotInTeam', async () => {
        const team = TestHelper.basicTeam;

        nock(Client4.getBaseRoute()).
            post('/users').
            reply(200, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(TestHelper.fakeUser(), '', '');

        nock(Client4.getBaseRoute()).
            get('/users').
            query(true).
            reply(200, [user]);

        await store.dispatch(Actions.getProfilesNotInTeam(team!.id, false, 0));

        const {profilesNotInTeam} = store.getState().entities.users;
        const notInTeam = profilesNotInTeam[team!.id];

        expect(notInTeam).toBeTruthy();
        expect(notInTeam.size > 0).toBeTruthy();
    });

    it('getProfilesInChannel', async () => {
        nock(Client4.getBaseRoute()).
            get('/users').
            query(true).
            reply(200, [TestHelper.basicUser]);

        await store.dispatch(Actions.getProfilesInChannel(
            TestHelper.basicChannel!.id,
            0,
        ));

        const {profiles, profilesInChannel} = store.getState().entities.users;

        const channel = profilesInChannel[TestHelper.basicChannel!.id];
        expect(channel.has(TestHelper.basicUser!.id)).toBeTruthy();

        // profiles != profiles in channel
        expect(Object.keys(profiles).length).toEqual(channel.size);
    });

    it('getProfilesNotInChannel', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(200, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            get('/users').
            query(true).
            reply(200, [user]);

        await store.dispatch(Actions.getProfilesNotInChannel(
            TestHelper.basicTeam!.id,
            TestHelper.basicChannel!.id,
            false,
            0,
        ));

        const {profiles, profilesNotInChannel} = store.getState().entities.users;

        const channel = profilesNotInChannel[TestHelper.basicChannel!.id];
        expect(channel.has(user.id)).toBeTruthy();

        // profiles != profiles in channel
        expect(Object.keys(profiles).length).toEqual(channel.size);
    });

    it('getProfilesInGroup', async () => {
        nock(Client4.getBaseRoute()).
            get('/users').
            query(true).
            reply(200, [TestHelper.basicUser]);

        await store.dispatch(Actions.getProfilesInGroup(TestHelper.basicGroup!.id, 0));

        const {profilesInGroup, profiles} = store.getState().entities.users;
        const group = profilesInGroup[TestHelper.basicGroup!.id];

        expect(group).toBeTruthy();
        expect(group.has(TestHelper.basicUser!.id)).toBeTruthy();

        // profiles != profiles in group
        expect(Object.keys(profiles).length).toEqual(group.size);
    });

    it('getUser', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            reply(200, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(TestHelper.fakeUser(), '', '');

        nock(Client4.getBaseRoute()).
            get(`/users/${user.id}`).
            reply(200, user);

        await store.dispatch(Actions.getUser(
            user.id,
        ));

        const state = store.getState();
        const {profiles} = state.entities.users;

        expect(profiles[user.id]).toBeTruthy();
        expect(profiles[user.id].id).toEqual(user.id);
    });

    it('getMe', async () => {
        nock(Client4.getBaseRoute()).
            get('/users/me').
            reply(200, TestHelper.basicUser!);

        await store.dispatch(Actions.getMe());

        const state = store.getState();
        const {profiles, currentUserId} = state.entities.users;

        expect(profiles[currentUserId]).toBeTruthy();
        expect(profiles[currentUserId].id).toEqual(currentUserId);
    });

    it('getUserByUsername', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            reply(200, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(TestHelper.fakeUser(), '', '');

        nock(Client4.getBaseRoute()).
            get(`/users/username/${user.username}`).
            reply(200, user);

        await store.dispatch(Actions.getUserByUsername(
            user.username,
        ));

        const state = store.getState();
        const {profiles} = state.entities.users;

        expect(profiles[user.id]).toBeTruthy();
        expect(profiles[user.id].username).toEqual(user.username);
    });

    it('getUserByEmail', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            reply(200, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(TestHelper.fakeUser(), '', '');

        nock(Client4.getBaseRoute()).
            get(`/users/email/${user.email}`).
            reply(200, user);

        await store.dispatch(Actions.getUserByEmail(
            user.email,
        ));

        const state = store.getState();
        const {profiles} = state.entities.users;

        expect(profiles[user.id]).toBeTruthy();
        expect(profiles[user.id].email).toEqual(user.email);
    });

    it('searchProfiles', async () => {
        const user = TestHelper.basicUser;

        nock(Client4.getBaseRoute()).
            post('/users/search').
            reply(200, [user]);

        await store.dispatch(Actions.searchProfiles(
            user!.username,
        ));

        const state = store.getState();
        const {profiles} = state.entities.users;

        expect(profiles[user!.id]).toBeTruthy();
        expect(profiles[user!.id].id).toEqual(user!.id);
    });

    it('getStatusesByIds', async () => {
        nock(Client4.getBaseRoute()).
            post('/users/status/ids').
            reply(200, [{
                user_id: TestHelper.basicUser!.id,
                status: 'online',
                manual: false,
                last_activity_at: 1507662212199,
                dnd_end_time: 0,
            }]);

        await store.dispatch(Actions.getStatusesByIds(
            [TestHelper.basicUser!.id],
        ));

        const statuses = store.getState().entities.users.statuses;
        const dndEndTimes = store.getState().entities.users.dndEndTimes;
        const lastActivity = store.getState().entities.users.lastActivity;
        const isManualStatus = store.getState().entities.users.isManualStatus;

        expect(statuses[TestHelper.basicUser!.id]).toBe('online');
        expect(dndEndTimes[TestHelper.basicUser!.id]).toBe(0);
        expect(lastActivity[TestHelper.basicUser!.id]).toBe(1507662212199);
        expect(isManualStatus[TestHelper.basicUser!.id]).toBe(false);
    });

    it('getTotalUsersStats', async () => {
        nock(Client4.getBaseRoute()).
            get('/users/stats').
            reply(200, {total_users_count: 2605});
        await store.dispatch(Actions.getTotalUsersStats());

        const {stats} = store.getState().entities.users;

        expect(stats.total_users_count).toEqual(2605);
    });

    it('setStatus', async () => {
        nock(Client4.getBaseRoute()).
            put(`/users/${TestHelper.basicUser!.id}/status`).
            reply(200, {user_id: TestHelper.basicUser!.id, status: 'away'});

        await store.dispatch(Actions.setStatus(
            {user_id: TestHelper.basicUser!.id, status: 'away'},
        ));

        const statuses = store.getState().entities.users.statuses;
        expect(statuses[TestHelper.basicUser!.id] === 'away').toBeTruthy();
    });

    it('getSessions', async () => {
        nock(Client4.getBaseRoute()).
            get(`/users/${TestHelper.basicUser!.id}/sessions`).
            reply(200, [{id: TestHelper.generateId(), create_at: 1507756921338, expires_at: 1510348921338, last_activity_at: 1507821125630, user_id: TestHelper.basicUser!.id, device_id: '', roles: 'system_admin system_user'}]);

        await store.dispatch(Actions.getSessions(TestHelper.basicUser!.id));

        const sessions = store.getState().entities.users.mySessions;

        expect(sessions.length).toBeTruthy();
        expect(sessions[0].user_id).toEqual(TestHelper.basicUser!.id);
    });

    it('revokeSession', async () => {
        nock(Client4.getBaseRoute()).
            get(`/users/${TestHelper.basicUser!.id}/sessions`).
            reply(200, [{id: TestHelper.generateId(), create_at: 1507756921338, expires_at: 1510348921338, last_activity_at: 1507821125630, user_id: TestHelper.basicUser!.id, device_id: '', roles: 'system_admin system_user'}]);

        await store.dispatch(Actions.getSessions(TestHelper.basicUser!.id));

        let sessions = store.getState().entities.users.mySessions;

        const sessionsLength = sessions.length;

        nock(Client4.getBaseRoute()).
            post(`/users/${TestHelper.basicUser!.id}/sessions/revoke`).
            reply(200, OK_RESPONSE);
        await store.dispatch(Actions.revokeSession(TestHelper.basicUser!.id, sessions[0].id));

        sessions = store.getState().entities.users.mySessions;
        expect(sessions.length === sessionsLength - 1).toBeTruthy();

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, TestHelper.basicUser!);
        await TestHelper.basicClient4!.login(TestHelper.basicUser!.email, 'password1');
    });

    it('revokeSession and logout', async () => {
        nock(Client4.getBaseRoute()).
            get(`/users/${TestHelper.basicUser!.id}/sessions`).
            reply(200, [{id: TestHelper.generateId(), create_at: 1507756921338, expires_at: 1510348921338, last_activity_at: 1507821125630, user_id: TestHelper.basicUser!.id, device_id: '', roles: 'system_admin system_user'}]);

        await store.dispatch(Actions.getSessions(TestHelper.basicUser!.id));

        const sessions = store.getState().entities.users.mySessions;

        nock(Client4.getBaseRoute()).
            post(`/users/${TestHelper.basicUser!.id}/sessions/revoke`).
            reply(200, OK_RESPONSE);

        const {data: revokeSessionResponse} = await store.dispatch(Actions.revokeSession(TestHelper.basicUser!.id, sessions[0].id));
        expect(revokeSessionResponse).toBe(true);

        nock(Client4.getBaseRoute()).
            get('/users').
            reply(401, {});

        await store.dispatch(Actions.getProfiles(0));

        const basicUser = TestHelper.basicUser;
        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, basicUser!);
        const response = await TestHelper.basicClient4!.login(TestHelper.basicUser!.email, 'password1');
        expect(response.email).toEqual(basicUser!.email);
    });

    it('revokeAllSessionsForCurrentUser', async () => {
        const user = TestHelper.basicUser;
        nock(Client4.getBaseRoute()).
            post('/users/logout').
            reply(200, OK_RESPONSE);
        await TestHelper.basicClient4!.logout();
        let sessions = store.getState().entities.users.mySessions;

        expect(sessions.length).toBe(0);

        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, TestHelper.basicUser!);
        await TestHelper.basicClient4!.login(TestHelper.basicUser!.email, 'password1');

        // Mock getting sessions with multiple sessions
        nock(Client4.getBaseRoute()).
            get(`/users/${user!.id}/sessions`).
            reply(200, [
                {id: TestHelper.generateId(), create_at: 1507756921338, expires_at: 1510348921338, last_activity_at: 1507821125630, user_id: TestHelper.basicUser!.id, device_id: '', roles: 'system_admin system_user'},
                {id: TestHelper.generateId(), create_at: 1507756921338, expires_at: 1510348921338, last_activity_at: 1507821125630, user_id: TestHelper.basicUser!.id, device_id: '', roles: 'system_admin system_user'},
            ]);

        // Get the sessions to populate the store
        await store.dispatch(Actions.getSessions(user!.id));

        sessions = store.getState().entities.users.mySessions;
        expect(sessions.length).toBeGreaterThan(1);

        nock(Client4.getBaseRoute()).
            post('/users/sessions/revoke/all').
            reply(200, OK_RESPONSE);
        const {data} = await store.dispatch(Actions.revokeSessionsForAllUsers());
        expect(data).toBe(true);

        nock(Client4.getBaseRoute()).
            get('/users').
            query(true).
            reply(401, {});
        await store.dispatch(Actions.getProfiles(0));

        const logoutRequest = store.getState().requests.users.logout;
        if (logoutRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(logoutRequest.error));
        }

        sessions = store.getState().entities.users.mySessions;

        expect(sessions.length).toBe(0);

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, TestHelper.basicUser!);
        await TestHelper.basicClient4!.login(TestHelper.basicUser!.email, 'password1');
    });

    it('revokeSessionsForAllUsers', async () => {
        const user = TestHelper.basicUser;
        nock(Client4.getBaseRoute()).
            post('/users/logout').
            reply(200, OK_RESPONSE);
        await TestHelper.basicClient4!.logout();
        let sessions = store.getState().entities.users.mySessions;

        expect(sessions.length).toBe(0);

        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, TestHelper.basicUser!);
        await TestHelper.basicClient4!.login(TestHelper.basicUser!.email, 'password1');

        // Mock getting sessions with multiple sessions
        nock(Client4.getBaseRoute()).
            get(`/users/${user!.id}/sessions`).
            reply(200, [
                {id: TestHelper.generateId(), create_at: 1507756921338, expires_at: 1510348921338, last_activity_at: 1507821125630, user_id: TestHelper.basicUser!.id, device_id: '', roles: 'system_admin system_user'},
                {id: TestHelper.generateId(), create_at: 1507756921338, expires_at: 1510348921338, last_activity_at: 1507821125630, user_id: TestHelper.basicUser!.id, device_id: '', roles: 'system_admin system_user'},
            ]);

        // Get the sessions to populate the store
        await store.dispatch(Actions.getSessions(user!.id));

        sessions = store.getState().entities.users.mySessions;
        expect(sessions.length).toBeGreaterThan(1);

        nock(Client4.getBaseRoute()).
            post('/users/sessions/revoke/all').
            reply(200, OK_RESPONSE);
        const {data} = await store.dispatch(Actions.revokeSessionsForAllUsers());
        expect(data).toBe(true);

        nock(Client4.getBaseRoute()).
            get('/users').
            query(true).
            reply(401, {});
        await store.dispatch(Actions.getProfiles(0));

        const logoutRequest = store.getState().requests.users.logout;
        if (logoutRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(logoutRequest.error));
        }

        sessions = store.getState().entities.users.mySessions;

        expect(sessions.length).toBe(0);

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, TestHelper.basicUser!);
        await TestHelper.basicClient4!.login(TestHelper.basicUser!.email, 'password1');
    });

    it('getUserAudits', async () => {
        nock(Client4.getBaseRoute()).
            get(`/users/${TestHelper.basicUser!.id}/audits`).
            query(true).
            reply(200, [{id: TestHelper.generateId(), create_at: 1497285546645, user_id: TestHelper.basicUser!.id, action: '/api/v4/users/login', extra_info: 'success', ip_address: '::1', session_id: ''}]);

        await store.dispatch(Actions.getUserAudits(TestHelper.basicUser!.id));

        const audits = store.getState().entities.users.myAudits;

        expect(audits.length).toBeTruthy();
        expect(audits[0].user_id).toEqual(TestHelper.basicUser!.id);
    });

    it('autocompleteUsers', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(200, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            get('/users/autocomplete').
            query(true).
            reply(200, {users: [TestHelper.basicUser], out_of_channel: [user]});

        await store.dispatch(Actions.autocompleteUsers(
            '',
            TestHelper.basicTeam!.id,
            TestHelper.basicChannel!.id,
        ));

        const autocompleteRequest = store.getState().requests.users.autocompleteUsers;
        const {profiles, profilesNotInChannel, profilesInChannel} = store.getState().entities.users;

        if (autocompleteRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(autocompleteRequest.error));
        }

        const notInChannel = profilesNotInChannel[TestHelper.basicChannel!.id];
        const inChannel = profilesInChannel[TestHelper.basicChannel!.id];
        expect(notInChannel.has(user.id)).toBeTruthy();
        expect(inChannel.has(TestHelper.basicUser!.id)).toBeTruthy();
        expect(profiles[user.id]).toBeTruthy();
    });

    it('autocompleteUsers without out_of_channel', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(200, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            get('/users/autocomplete').
            query(true).
            reply(200, {users: [user]});

        await store.dispatch(Actions.autocompleteUsers(
            '',
            TestHelper.basicTeam!.id,
            TestHelper.basicChannel!.id,
        ));

        const autocompleteRequest = store.getState().requests.users.autocompleteUsers;
        const {profiles, profilesNotInChannel, profilesInChannel} = store.getState().entities.users;

        if (autocompleteRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(autocompleteRequest.error));
        }

        const notInChannel = profilesNotInChannel[TestHelper.basicChannel!.id];
        const inChannel = profilesInChannel[TestHelper.basicChannel!.id];
        expect(notInChannel).toBe(undefined);
        expect(inChannel.has(user.id)).toBeTruthy();
        expect(profiles[user.id]).toBeTruthy();
    });

    it('updateMe', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const state = store.getState();
        const currentUser = state.entities.users.profiles[state.entities.users.currentUserId];
        const notifyProps = currentUser.notify_props;

        nock(Client4.getBaseRoute()).
            put('/users/me/patch').
            query(true).
            reply(200, {
                ...currentUser,
                notify_props: {
                    ...notifyProps,
                    comments: 'any',
                    email: 'false',
                    first_name: 'false',
                    mention_keys: '',
                    user_id: currentUser.id,
                },
            });

        await store.dispatch(Actions.updateMe({
            notify_props: {
                ...notifyProps,
                comments: 'any',
                email: 'false',
                first_name: 'false',
                mention_keys: '',
                user_id: currentUser.id,
            },
        } as unknown as UserProfile));

        const updateRequest = store.getState().requests.users.updateMe;
        const {currentUserId, profiles} = store.getState().entities.users;
        const updateNotifyProps = profiles[currentUserId].notify_props;

        if (updateRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(updateRequest.error));
        }

        expect(updateNotifyProps.comments).toBe('any');
        expect(updateNotifyProps.email).toBe('false');
        expect(updateNotifyProps.first_name).toBe('false');
        expect(updateNotifyProps.mention_keys).toBe('');
    });

    it('patchUser', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const state = store.getState();
        const currentUserId = state.entities.users.currentUserId;
        const currentUser = state.entities.users.profiles[currentUserId];
        const notifyProps = currentUser.notify_props;

        nock(Client4.getBaseRoute()).
            put(`/users/${currentUserId}/patch`).
            query(true).
            reply(200, {
                ...currentUser,
                notify_props: {
                    ...notifyProps,
                    comments: 'any',
                    email: 'false',
                    first_name: 'false',
                    mention_keys: '',
                    user_id: currentUser.id,
                },
            });

        await store.dispatch(Actions.patchUser({
            id: currentUserId,
            notify_props: {
                ...notifyProps,
                comments: 'any',
                email: 'false',
                first_name: 'false',
                mention_keys: '',
                user_id: currentUser.id,
            },
        } as unknown as UserProfile));

        const {profiles} = store.getState().entities.users;
        const updateNotifyProps = profiles[currentUserId].notify_props;

        expect(updateNotifyProps.comments).toBe('any');
        expect(updateNotifyProps.email).toBe('false');
        expect(updateNotifyProps.first_name).toBe('false');
        expect(updateNotifyProps.mention_keys).toBe('');
    });

    describe('patchUser email_verified cache handling', () => {
        const userId = 'patch_user_id';

        const setup = (emailVerified: boolean) => {
            store.dispatch({
                type: UserTypes.RECEIVED_PROFILE,
                data: {id: userId, username: 'patchme', email: 'old@example.com', email_verified: emailVerified},
            });
        };

        const mockResponse = (body: Record<string, unknown>) => {
            nock(Client4.getBaseRoute()).
                put(`/users/${userId}/patch`).
                query(true).
                reply(200, {id: userId, username: 'patchme', ...body});
        };

        it('resets cached email_verified when the email changes and the response omits it', async () => {
            setup(true);
            mockResponse({email: 'new@example.com'});

            await store.dispatch(Actions.patchUser({id: userId, email: 'new@example.com'} as UserProfile));

            const profile = store.getState().entities.users.profiles[userId];
            expect(profile.email).toBe('new@example.com');
            expect(profile.email_verified).toBe(false);
        });

        it('preserves cached email_verified when the email is unchanged and the response omits it', async () => {
            setup(true);
            mockResponse({email: 'old@example.com', first_name: 'New'});

            await store.dispatch(Actions.patchUser({id: userId, first_name: 'New'} as UserProfile));

            const profile = store.getState().entities.users.profiles[userId];
            expect(profile.first_name).toBe('New');
            expect(profile.email_verified).toBe(true);
        });

        it('keeps email_verified true when the response explicitly includes it', async () => {
            setup(true);
            mockResponse({email: 'new@example.com', email_verified: true});

            await store.dispatch(Actions.patchUser({id: userId, email: 'new@example.com'} as UserProfile));

            const profile = store.getState().entities.users.profiles[userId];
            expect(profile.email).toBe('new@example.com');
            expect(profile.email_verified).toBe(true);
        });
    });

    it('updateUserRoles', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            put(`/users/${currentUserId}/roles`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.updateUserRoles(currentUserId, 'system_user system_admin'));

        const {profiles} = store.getState().entities.users;
        const currentUserRoles = profiles[currentUserId].roles;

        expect(currentUserRoles).toBe('system_user system_admin');
    });

    it('updateUserMfa', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            put(`/users/${currentUserId}/mfa`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.updateUserMfa(currentUserId, false, ''));

        const {profiles} = store.getState().entities.users;
        const currentUserMfa = profiles[currentUserId].mfa_active;

        expect(currentUserMfa).toBe(false);
    });

    it('updateUserPassword', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const beforeTime = new Date().getTime();
        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            put(`/users/${currentUserId}/password`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.updateUserPassword(currentUserId, 'password1', 'password1'));

        const {profiles} = store.getState().entities.users;
        const currentUser = profiles[currentUserId];

        expect(currentUser).toBeTruthy();
        expect(currentUser.last_password_update > beforeTime).toBeTruthy();
    });

    it('generateMfaSecret', async () => {
        const response = {secret: 'somesecret', qr_code: 'someqrcode'};

        nock(Client4.getBaseRoute()).
            post('/users/me/mfa/generate').
            reply(200, response);

        const {data} = await store.dispatch(Actions.generateMfaSecret('me'));

        expect(data).toEqual(response);
    });

    it('updateUserActive', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            reply(200, TestHelper.fakeUserWithId());

        const response = await store.dispatch(Actions.createUser(TestHelper.fakeUser(), '', '', ''));
        const user = response.data!;

        const beforeTime = new Date().getTime();

        nock(Client4.getBaseRoute()).
            put(`/users/${user.id}/active`).
            reply(200, OK_RESPONSE);
        await store.dispatch(Actions.updateUserActive(user.id, false));

        const {profiles} = store.getState().entities.users;

        expect(profiles[user.id]).toBeTruthy();
        expect(profiles[user.id].delete_at > beforeTime).toBeTruthy();
    });

    it('verifyUserEmail', async () => {
        nock(Client4.getBaseRoute()).
            post('/users/email/verify').
            reply(200, OK_RESPONSE);

        const {data} = await store.dispatch(Actions.verifyUserEmail('sometoken'));

        expect(data).toEqual(OK_RESPONSE);
    });

    it('verifyUserEmailWithoutToken', async () => {
        const user = TestHelper.basicUser!;
        store.dispatch({type: UserTypes.RECEIVED_PROFILE, data: {...user, email_verified: false}});

        nock(Client4.getBaseRoute()).
            post(`/users/${user.id}/email/verify/member`, {email: user.email}).
            reply(200, {...user, email_verified: true});

        const {data} = await store.dispatch(Actions.verifyUserEmailWithoutToken(user.id, user.email));

        expect(data?.email_verified).toBe(true);
        expect(store.getState().entities.users.profiles[user.id].email_verified).toBe(true);
    });

    it('sendVerificationEmail', async () => {
        nock(Client4.getBaseRoute()).
            post('/users/email/verify/send').
            reply(200, OK_RESPONSE);

        const {data} = await store.dispatch(Actions.sendVerificationEmail(TestHelper.basicUser!.email));

        expect(data).toEqual(OK_RESPONSE);
    });

    it('resetUserPassword', async () => {
        nock(Client4.getBaseRoute()).
            post('/users/password/reset').
            reply(200, OK_RESPONSE);

        const {data} = await store.dispatch(Actions.resetUserPassword('sometoken', 'newpassword'));

        expect(data).toEqual(OK_RESPONSE);
    });

    it('sendPasswordResetEmail', async () => {
        nock(Client4.getBaseRoute()).
            post('/users/password/reset/send').
            reply(200, OK_RESPONSE);

        const {data} = await store.dispatch(Actions.sendPasswordResetEmail(TestHelper.basicUser!.email));

        expect(data).toEqual(OK_RESPONSE);
    });

    it('uploadProfileImage', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const testImageData = fs.createReadStream('src/packages/mattermost-redux/test/assets/images/test.png');

        const beforeTime = new Date().getTime();
        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            post(`/users/${TestHelper.basicUser!.id}/image`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.uploadProfileImage(currentUserId, testImageData));

        const {profiles} = store.getState().entities.users;
        const currentUser = profiles[currentUserId];

        expect(currentUser).toBeTruthy();
        expect(currentUser.last_picture_update > beforeTime).toBeTruthy();
    });

    it('setDefaultProfileImage', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            delete(`/users/${TestHelper.basicUser!.id}/image`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.setDefaultProfileImage(currentUserId));

        const {profiles} = store.getState().entities.users;
        const currentUser = profiles[currentUserId];

        expect(currentUser).toBeTruthy();
        expect(currentUser.last_picture_update).toBe(0);
    });

    it('switchEmailToOAuth', async () => {
        nock(Client4.getBaseRoute()).
            post('/users/login/switch').
            reply(200, {follow_link: '/login'});

        const {data} = await store.dispatch(Actions.switchEmailToOAuth('gitlab', TestHelper.basicUser!.email, TestHelper.basicUser!.password));
        expect(data).toEqual({follow_link: '/login'});
    });

    it('switchOAuthToEmail', async () => {
        nock(Client4.getBaseRoute()).
            post('/users/login/switch').
            reply(200, {follow_link: '/login'});

        const {data} = await store.dispatch(Actions.switchOAuthToEmail('gitlab', TestHelper.basicUser!.email, TestHelper.basicUser!.password));

        expect(data).toEqual({follow_link: '/login'});
    });

    it('switchEmailToLdap', async () => {
        nock(Client4.getBaseRoute()).
            post('/users/login/switch').
            reply(200, {follow_link: '/login'});

        const {data} = await store.dispatch(Actions.switchEmailToLdap(TestHelper.basicUser!.email, TestHelper.basicUser!.password, 'someid', 'somepassword'));

        expect(data).toEqual({follow_link: '/login'});
    });

    it('switchLdapToEmail', (done) => {
        async function test() {
            nock(Client4.getBaseRoute()).
                post('/users/login/switch').
                reply(200, {follow_link: '/login'});

            const {data} = await store.dispatch(Actions.switchLdapToEmail('somepassword', TestHelper.basicUser!.email, TestHelper.basicUser!.password));
            expect(data).toEqual({follow_link: '/login'});

            done();
        }

        test();
    });

    it('createUserAccessToken', (done) => {
        async function test() {
            TestHelper.mockLogin();
            store.dispatch({
                type: UserTypes.LOGIN_SUCCESS,
            });
            await store.dispatch(Actions.loadMe());

            const currentUserId = store.getState().entities.users.currentUserId;

            nock(Client4.getBaseRoute()).
                post(`/users/${currentUserId}/tokens`).
                reply(201, {id: 'someid', token: 'sometoken', description: 'test token', user_id: currentUserId});

            const response = await store.dispatch(Actions.createUserAccessToken(currentUserId, 'test token'));
            const data = response.data!;

            const {myUserAccessTokens} = store.getState().entities.users;
            const {userAccessTokensByUser} = store.getState().entities.admin;

            expect(myUserAccessTokens).toBeTruthy();
            expect(myUserAccessTokens[data.id]).toBeTruthy();
            expect(!myUserAccessTokens[data.id].token).toBeTruthy();
            expect(userAccessTokensByUser).toBeTruthy();
            expect(userAccessTokensByUser![currentUserId]).toBeTruthy();
            expect(userAccessTokensByUser![currentUserId][data.id]).toBeTruthy();
            expect(!userAccessTokensByUser![currentUserId][data.id].token).toBeTruthy();
            done();
        }

        test();
    });

    it('getUserAccessToken', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            post(`/users/${currentUserId}/tokens`).
            reply(201, {id: 'someid', token: 'sometoken', description: 'test token', user_id: currentUserId});

        const response = await store.dispatch(Actions.createUserAccessToken(currentUserId, 'test token'));
        const data = response.data!;

        nock(Client4.getBaseRoute()).
            get(`/users/tokens/${data.id}`).
            reply(200, {id: data.id, description: 'test token', user_id: currentUserId});

        await store.dispatch(Actions.getUserAccessToken(data.id));

        const {myUserAccessTokens} = store.getState().entities.users;
        const {userAccessTokensByUser, userAccessTokens} = store.getState().entities.admin;

        expect(myUserAccessTokens).toBeTruthy();
        expect(myUserAccessTokens[data.id]).toBeTruthy();
        expect(!myUserAccessTokens[data.id].token).toBeTruthy();
        expect(userAccessTokensByUser).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId]).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId][data.id]).toBeTruthy();
        expect(!userAccessTokensByUser![currentUserId][data.id].token).toBeTruthy();
        expect(userAccessTokens).toBeTruthy();
        expect(userAccessTokens[data.id]).toBeTruthy();
        expect(!userAccessTokens[data.id].token).toBeTruthy();
    });

    it('getUserAccessTokensForUser', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            post(`/users/${currentUserId}/tokens`).
            reply(201, {id: 'someid', token: 'sometoken', description: 'test token', user_id: currentUserId});

        const response = await store.dispatch(Actions.createUserAccessToken(currentUserId, 'test token'));
        const data = response.data!;

        nock(Client4.getBaseRoute()).
            get(`/users/${currentUserId}/tokens`).
            query(true).
            reply(200, [{id: data.id, description: 'test token', user_id: currentUserId}]);

        await store.dispatch(Actions.getUserAccessTokensForUser(currentUserId));

        const {myUserAccessTokens} = store.getState().entities.users;
        const {userAccessTokensByUser, userAccessTokens} = store.getState().entities.admin;

        expect(myUserAccessTokens).toBeTruthy();
        expect(myUserAccessTokens[data.id]).toBeTruthy();
        expect(!myUserAccessTokens[data.id].token).toBeTruthy();
        expect(userAccessTokensByUser).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId]).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId][data.id]).toBeTruthy();
        expect(!userAccessTokensByUser![currentUserId][data.id].token).toBeTruthy();
        expect(userAccessTokens).toBeTruthy();
        expect(userAccessTokens[data.id]).toBeTruthy();
        expect(!userAccessTokens[data.id].token).toBeTruthy();
    });

    it('revokeUserAccessToken', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            post(`/users/${currentUserId}/tokens`).
            reply(201, {id: 'someid', token: 'sometoken', description: 'test token', user_id: currentUserId});

        const response = await store.dispatch(Actions.createUserAccessToken(currentUserId, 'test token'));
        const data = response.data!;

        let {myUserAccessTokens} = store.getState().entities.users;
        let {userAccessTokensByUser, userAccessTokens} = store.getState().entities.admin;

        expect(myUserAccessTokens).toBeTruthy();
        expect(myUserAccessTokens[data.id]).toBeTruthy();
        expect(!myUserAccessTokens[data.id].token).toBeTruthy();
        expect(userAccessTokensByUser).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId]).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId][data.id]).toBeTruthy();
        expect(!userAccessTokensByUser![currentUserId][data.id].token).toBeTruthy();

        nock(Client4.getBaseRoute()).
            post('/users/tokens/revoke').
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.revokeUserAccessToken(data.id));

        myUserAccessTokens = store.getState().entities.users.myUserAccessTokens;
        userAccessTokensByUser = store.getState().entities.admin.userAccessTokensByUser;
        userAccessTokens = store.getState().entities.admin.userAccessTokens;

        expect(myUserAccessTokens).toBeTruthy();
        expect(!myUserAccessTokens[data.id]).toBeTruthy();
        expect(userAccessTokensByUser).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId]).toBeTruthy();
        expect(!userAccessTokensByUser![currentUserId][data.id]).toBeTruthy();
        expect(userAccessTokens).toBeTruthy();
        expect(!userAccessTokens[data.id]).toBeTruthy();
    });

    it('disableUserAccessToken', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            post(`/users/${currentUserId}/tokens`).
            reply(201, {id: 'someid', token: 'sometoken', description: 'test token', user_id: currentUserId});

        const response = await store.dispatch(Actions.createUserAccessToken(currentUserId, 'test token'));
        const data = response.data!;
        const testId = data.id;

        let {myUserAccessTokens} = store.getState().entities.users;
        let {userAccessTokensByUser, userAccessTokens} = store.getState().entities.admin;

        expect(myUserAccessTokens).toBeTruthy();
        expect(myUserAccessTokens[testId]).toBeTruthy();
        expect(!myUserAccessTokens[testId].token).toBeTruthy();
        expect(userAccessTokensByUser).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId]).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId][testId]).toBeTruthy();
        expect(!userAccessTokensByUser![currentUserId][testId].token).toBeTruthy();
        expect(userAccessTokens).toBeTruthy();
        expect(userAccessTokens[data.id]).toBeTruthy();
        expect(!userAccessTokens[data.id].token).toBeTruthy();

        nock(Client4.getBaseRoute()).
            post('/users/tokens/disable').
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.disableUserAccessToken(testId));

        myUserAccessTokens = store.getState().entities.users.myUserAccessTokens;
        userAccessTokensByUser = store.getState().entities.admin.userAccessTokensByUser;
        userAccessTokens = store.getState().entities.admin.userAccessTokens;

        expect(myUserAccessTokens).toBeTruthy();
        expect(myUserAccessTokens[testId]).toBeTruthy();
        expect(!myUserAccessTokens[testId].is_active).toBeTruthy();
        expect(!myUserAccessTokens[testId].token).toBeTruthy();
        expect(userAccessTokensByUser).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId]).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId][testId]).toBeTruthy();
        expect(!userAccessTokensByUser![currentUserId][testId].is_active).toBeTruthy();
        expect(!userAccessTokensByUser![currentUserId][testId].token).toBeTruthy();
        expect(userAccessTokens).toBeTruthy();
        expect(userAccessTokens[testId]).toBeTruthy();
        expect(!userAccessTokens[testId].is_active).toBeTruthy();
        expect(!userAccessTokens[testId].token).toBeTruthy();
    });

    it('enableUserAccessToken', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            post(`/users/${currentUserId}/tokens`).
            reply(201, {id: 'someid', token: 'sometoken', description: 'test token', user_id: currentUserId});

        const response = await store.dispatch(Actions.createUserAccessToken(currentUserId, 'test token'));
        const data = response.data!;
        const testId = data.id;

        let {myUserAccessTokens} = store.getState().entities.users;
        let {userAccessTokensByUser, userAccessTokens} = store.getState().entities.admin;

        expect(myUserAccessTokens).toBeTruthy();
        expect(myUserAccessTokens[testId]).toBeTruthy();
        expect(!myUserAccessTokens[testId].token).toBeTruthy();
        expect(userAccessTokensByUser).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId]).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId][testId]).toBeTruthy();
        expect(!userAccessTokensByUser![currentUserId][testId].token).toBeTruthy();
        expect(userAccessTokens).toBeTruthy();
        expect(userAccessTokens[testId]).toBeTruthy();
        expect(!userAccessTokens[testId].token).toBeTruthy();

        nock(Client4.getBaseRoute()).
            post('/users/tokens/enable').
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.enableUserAccessToken(testId));

        myUserAccessTokens = store.getState().entities.users.myUserAccessTokens;
        userAccessTokensByUser = store.getState().entities.admin.userAccessTokensByUser;
        userAccessTokens = store.getState().entities.admin.userAccessTokens;

        expect(myUserAccessTokens).toBeTruthy();
        expect(myUserAccessTokens[testId]).toBeTruthy();
        expect(myUserAccessTokens[testId].is_active).toBeTruthy();
        expect(!myUserAccessTokens[testId].token).toBeTruthy();
        expect(userAccessTokensByUser).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId]).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId][testId]).toBeTruthy();
        expect(userAccessTokensByUser![currentUserId][testId].is_active).toBeTruthy();
        expect(!userAccessTokensByUser![currentUserId][testId].token).toBeTruthy();
        expect(userAccessTokens).toBeTruthy();
        expect(userAccessTokens[testId]).toBeTruthy();
        expect(userAccessTokens[testId].is_active).toBeTruthy();
        expect(!userAccessTokens[testId].token).toBeTruthy();
    });

    it('clearUserAccessTokens', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const currentUserId = store.getState().entities.users.currentUserId;

        nock(Client4.getBaseRoute()).
            post(`/users/${currentUserId}/tokens`).
            reply(201, {id: 'someid', token: 'sometoken', description: 'test token', user_id: currentUserId});

        await store.dispatch(Actions.createUserAccessToken(currentUserId, 'test token'));

        await store.dispatch(Actions.clearUserAccessTokens());

        const {myUserAccessTokens} = store.getState().entities.users;

        expect(Object.values(myUserAccessTokens).length === 0).toBeTruthy();
    });

    it('saveCustomProfileAttribute', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(Actions.loadMe());

        const state = store.getState();
        const currentUser = state.entities.users.profiles[state.entities.users.currentUserId];

        nock(Client4.getUserRoute(currentUser.id) + '/custom_profile_attributes').
            patch('').
            query(true).
            reply(200, {
                123: 'NewValue',
            });

        const response = await store.dispatch(Actions.saveCustomProfileAttribute(currentUser.id, '123', 'NewValue'));
        const data = response.data!;
        expect(data).toEqual({123: 'NewValue'});
    });

    describe('checkForModifiedUsers', () => {
        test('should request users by IDs that have changed since the last websocket disconnect', async () => {
            const lastDisconnectAt = 1500;

            const user1 = {id: 'user1', update_at: 1000};
            const user2 = {id: 'user2', update_at: 1000};

            nock(Client4.getBaseRoute()).
                post('/users/ids').
                query({since: lastDisconnectAt}).
                reply(200, [{...user2, update_at: 2000}]);

            store = configureStore({
                entities: {
                    general: {
                        serverVersion: '5.14.0',
                    },
                    users: {
                        profiles: {
                            user1,
                            user2,
                        },
                    },
                },
                websocket: {
                    lastDisconnectAt,
                },
            });

            await store.dispatch(Actions.checkForModifiedUsers());

            const profiles = store.getState().entities.users.profiles;
            expect(profiles.user1).toBe(user1);
            expect(profiles.user2).not.toBe(user2);
            expect(profiles.user2).toEqual({id: 'user2', update_at: 2000});
        });

        test('should do nothing on older servers', async () => {
            const lastDisconnectAt = 1500;
            const originalState = deepFreeze({
                entities: {
                    general: {
                        serverVersion: '5.13.0',
                    },
                    users: {
                        profiles: {},
                    },
                },
                websocket: {
                    lastDisconnectAt,
                },
            });

            store = configureStore(originalState);

            await store.dispatch(Actions.checkForModifiedUsers());

            const profiles = store.getState().entities.users.profiles;
            expect(profiles).toBe(originalState.entities.users.profiles);
        });
    });

    it('getCustomProfileAttributeValues', async () => {
        const userID = 'user1';
        nock(Client4.getUserRoute(userID) + '/custom_profile_attributes').
            get('').
            query(true).
            reply(200, {field1: 'value1', field2: 'value2'});

        const originalState = {
            entities: {
                users: {
                    profiles: {
                        user1: {id: userID},
                    },
                },
            },
        };
        store = configureStore(originalState);

        await store.dispatch(Actions.getCustomProfileAttributeValues(userID));
        const customProfileAttributeValues = store.getState().entities.users.profiles[userID].custom_profile_attributes;

        // Check a few basic fields since they may change over time
        expect(Object.keys(customProfileAttributeValues).length).toEqual(2);
        expect(customProfileAttributeValues.field1).toEqual('value1');
        expect(customProfileAttributeValues.field2).toEqual('value2');
    });

    describe('updateUserCustomProfileAttributeValues', () => {
        const userID = 'bot_user_id';

        test('should send the batch and merge returned values into a loaded profile', async () => {
            const values = {field1: 'new', field3: ['opt1', 'opt2']};
            const scope = nock(Client4.getUserRoute(userID) + '/custom_profile_attributes').
                patch('', values).
                query(true).
                reply(200, values);

            store = configureStore({
                entities: {
                    users: {
                        profiles: {
                            [userID]: {id: userID, custom_profile_attributes: {field1: 'old', field2: 'keep'}},
                        },
                    },
                },
            });

            const result = await store.dispatch(Actions.updateUserCustomProfileAttributeValues(userID, values));

            expect(scope.isDone()).toBe(true);
            expect(result).toEqual({data: values});
            expect(store.getState().entities.users.profiles[userID].custom_profile_attributes).toEqual({
                field1: 'new',
                field2: 'keep',
                field3: ['opt1', 'opt2'],
            });
        });

        test('should store cleared values returned by the server', async () => {
            const values = {field1: '', field3: []};
            nock(Client4.getUserRoute(userID) + '/custom_profile_attributes').
                patch('', values).
                query(true).
                reply(200, values);

            store = configureStore({
                entities: {
                    users: {
                        profiles: {
                            [userID]: {id: userID, custom_profile_attributes: {field1: 'old', field2: 'keep', field3: ['opt1']}},
                        },
                    },
                },
            });

            await store.dispatch(Actions.updateUserCustomProfileAttributeValues(userID, values));

            expect(store.getState().entities.users.profiles[userID].custom_profile_attributes).toEqual({
                field1: '',
                field2: 'keep',
                field3: [],
            });
        });

        test('should return data without adding a profile when the user is not loaded', async () => {
            const values = {field1: 'new'};
            nock(Client4.getUserRoute(userID) + '/custom_profile_attributes').
                patch('', values).
                query(true).
                reply(200, values);

            store = configureStore({
                entities: {
                    users: {
                        profiles: {},
                    },
                },
            });
            const profilesBefore = store.getState().entities.users.profiles;

            const result = await store.dispatch(Actions.updateUserCustomProfileAttributeValues(userID, values));

            expect(result).toEqual({data: values});
            expect(store.getState().entities.users.profiles[userID]).toBeUndefined();
            expect(store.getState().entities.users.profiles).toBe(profilesBefore);
        });

        test('should return and log the error and leave the profile unchanged when the request fails', async () => {
            const scope = nock(Client4.getUserRoute(userID) + '/custom_profile_attributes').
                patch('').
                query(true).
                reply(403, {
                    id: 'api.context.permissions.app_error',
                    message: 'You do not have the appropriate permissions.',
                    status_code: 403,
                });

            const originalAttributes = {field1: 'old'};
            store = configureStore({
                entities: {
                    users: {
                        profiles: {
                            [userID]: {id: userID, custom_profile_attributes: originalAttributes},
                        },
                    },
                },
            });

            const result = await store.dispatch(Actions.updateUserCustomProfileAttributeValues(userID, {field1: 'new'}));

            expect(scope.isDone()).toBe(true);
            expect(result.data).toBeUndefined();
            expect(result.error).toMatchObject({
                server_error_id: 'api.context.permissions.app_error',
                status_code: 403,
                message: 'You do not have the appropriate permissions.',
            });
            expect(store.getState().entities.users.profiles[userID].custom_profile_attributes).toEqual(originalAttributes);
            expect(store.getState().errors).toHaveLength(1);
            expect(store.getState().errors[0].error).toMatchObject({
                server_error_id: 'api.context.permissions.app_error',
                status_code: 403,
            });
        });

        test('should log out the current user when the request is unauthorized', async () => {
            const scope = nock(Client4.getUserRoute(userID) + '/custom_profile_attributes').
                patch('').
                query(true).
                reply(401, {
                    id: 'api.context.session_expired.app_error',
                    message: 'Invalid or expired session, please login again.',
                    status_code: 401,
                });

            store = configureStore({
                entities: {
                    users: {
                        currentUserId: 'current_user_id',
                        profiles: {
                            current_user_id: {id: 'current_user_id'},
                            [userID]: {id: userID, custom_profile_attributes: {field1: 'old'}},
                        },
                    },
                },
            });

            const result = await store.dispatch(Actions.updateUserCustomProfileAttributeValues(userID, {field1: 'new'}));

            expect(scope.isDone()).toBe(true);
            expect(result.error).toMatchObject({status_code: 401});
            expect(store.getState().entities.users.currentUserId).toBe('');
            expect(store.getState().entities.users.profiles).toEqual({});
        });
    });
});
