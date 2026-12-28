// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {PostMetadata} from '@mattermost/types/posts';

import * as Actions from 'mattermost-redux/actions/status_profile_polling';
import {Client4} from 'mattermost-redux/client';

import {waitFor} from 'tests/react_testing_utils';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

describe('Actions.StatusProfilePolling', () => {
    let store = configureStore();

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    beforeEach(() => {
        store = configureStore({
            entities: {
                general: {
                    config: {
                        EnableUserStatuses: 'true',
                    },
                    license: {
                        IsLicensed: 'true',
                    },
                },
                users: {
                    currentUserId: 'current_user_id',
                    profiles: {
                        current_user_id: {
                            id: 'current_user_id',
                            username: 'current_user',
                        },
                    },
                },
            },
        });
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    it('batchFetchStatusesProfilesGroupsFromPosts with empty posts', async () => {
        const {data} = await store.dispatch(Actions.batchFetchStatusesProfilesGroupsFromPosts([]));
        expect(data).toBe(false);
    });

    it('batchFetchStatusesProfilesGroupsFromPosts with posts', async () => {
        const post1 = TestHelper.getPostMock({
            id: 'post1',
            user_id: 'user1',
            message: 'test',
        });
        const post2 = TestHelper.getPostMock({
            id: 'post2',
            user_id: 'user2',
            message: '@user3 test',
        });
        const posts = [post1, post2];

        const usernameMock = nock(Client4.getBaseRoute()).
            post('/users/usernames').
            reply(200, [{id: 'user3', username: 'user3'}]);

        const {data} = await store.dispatch(Actions.batchFetchStatusesProfilesGroupsFromPosts(posts));
        expect(data).toBe(true);
        await waitFor(() => expect(usernameMock.isDone()).toBe(true));
    });

    it('batchFetchStatusesProfilesGroupsFromPosts with post metadata', async () => {
        const post = TestHelper.getPostMock({
            id: 'post1',
            user_id: 'user1',
            message: 'test',
            metadata: {
                embeds: [{
                    type: 'opengraph',
                    url: 'https://example.com/image.png',
                }],
            } as PostMetadata,
        });
        const posts = [post];

        const {data} = await store.dispatch(Actions.batchFetchStatusesProfilesGroupsFromPosts(posts));
        expect(data).toBe(true);
    });

    describe('batchFetchStatusesProfilesGroupsFromPosts with immediate', () => {
        function makeStore(config: Record<string, string>) {
            return configureStore({
                entities: {
                    general: {config},
                    users: {
                        currentUserId: 'current_user_id',
                        profiles: {
                            current_user_id: {id: 'current_user_id', username: 'current_user'},
                            known_user: {id: 'known_user', username: 'known_user'},
                        },
                    },
                },
            });
        }

        function makePosts() {
            return [
                TestHelper.getPostMock({id: 'post1', user_id: 'author'}),
                TestHelper.getPostMock({
                    id: 'post2',
                    user_id: 'known_user',
                    metadata: {
                        embeds: [{type: 'permalink', data: {post: TestHelper.getPostMock({user_id: 'embed_author'})}}],
                        acknowledgements: [{post_id: 'post2', user_id: 'acknowledger', acknowledged_at: 1}],
                    } as PostMetadata,
                }),
            ];
        }

        const missingUserIds = ['acknowledger', 'author', 'embed_author'];

        // Only match this block's users so that requests left over from earlier tests don't get recorded
        const userIdsInPosts = new Set([...missingUserIds, 'known_user']);

        function recordRequestedIds(path: string, response: unknown[]) {
            const requestedIds: string[][] = [];
            nock(Client4.getBaseRoute()).
                post(path, (userIds: string[]) => userIds.every((id) => userIdsInPosts.has(id))).
                times(5).
                reply(200, response).
                on('request', (req, interceptor, body: string) => {
                    requestedIds.push(JSON.parse(body).sort());
                });
            return requestedIds;
        }

        const mockProfilesByIds = () => recordRequestedIds('/users/ids', missingUserIds.map((id) => ({id, username: id})));
        const mockStatusesByIds = () => recordRequestedIds('/users/status/ids', []);

        afterEach(() => {
            store.dispatch(Actions.cleanUpStatusAndProfileFetchingPoll());
            nock.cleanAll();
        });

        it('fetches missing profiles without waiting for the profile poll', async () => {
            store = makeStore({EnableUserStatuses: 'true', UsersStatusAndProfileFetchingPollIntervalMilliseconds: '60000'});
            const profileRequests = mockProfilesByIds();
            const statusRequests = mockStatusesByIds();

            store.dispatch(Actions.batchFetchStatusesProfilesGroupsFromPosts(makePosts(), {immediate: true}));

            await waitFor(() => {
                for (const userId of missingUserIds) {
                    expect(store.getState().entities.users.profiles[userId]).toBeDefined();
                }
            });
            expect(profileRequests).toEqual([missingUserIds]);
            await waitFor(() => expect(statusRequests).toEqual([missingUserIds]));
        });

        it('leaves missing profiles to the profile poll without immediate', async () => {
            store = makeStore({EnableUserStatuses: 'true', UsersStatusAndProfileFetchingPollIntervalMilliseconds: '600'});
            const profileRequests = mockProfilesByIds();

            store.dispatch(Actions.batchFetchStatusesProfilesGroupsFromPosts(makePosts()));

            await new Promise((resolve) => setTimeout(resolve, 300));
            expect(profileRequests).toEqual([]);

            await waitFor(() => {
                expect(profileRequests).toEqual([missingUserIds]);
                expect(store.getState().entities.users.profiles.author).toBeDefined();
            });
        });

        it('requests the status of each user once, polling only users whose profile is already loaded', async () => {
            // Without a poll interval, the status poll fetches right away
            store = makeStore({EnableUserStatuses: 'true'});
            mockProfilesByIds();
            const statusRequests = mockStatusesByIds();

            store.dispatch(Actions.batchFetchStatusesProfilesGroupsFromPosts(makePosts(), {immediate: true}));

            await waitFor(() => expect(statusRequests).toHaveLength(2));
            expect(statusRequests).toEqual(expect.arrayContaining([
                missingUserIds,
                ['known_user'],
            ]));
        });

        it('fetches missing profiles without statuses when user statuses are disabled', async () => {
            store = makeStore({EnableUserStatuses: 'false', UsersStatusAndProfileFetchingPollIntervalMilliseconds: '60000'});
            const profileRequests = mockProfilesByIds();
            const statusRequests = mockStatusesByIds();

            store.dispatch(Actions.batchFetchStatusesProfilesGroupsFromPosts(makePosts(), {immediate: true}));

            await waitFor(() => expect(profileRequests).toEqual([missingUserIds]));
            await new Promise((resolve) => setTimeout(resolve, 200));
            expect(statusRequests).toEqual([]);
        });
    });

    it('getUsersFromMentionedUsernamesAndGroups', async () => {
        const usernamesAndGroups = ['user1', 'group1'];

        const usernameMock = nock(Client4.getBaseRoute()).
            post('/users/usernames').
            reply(200, [{id: 'user1', username: 'user1'}]);

        const groupMock = nock(Client4.getBaseRoute()).
            post('/groups/names', ['group1']).
            reply(200, [{id: 'group1', name: 'group1'}]);

        const {data} = await store.dispatch(Actions.getUsersFromMentionedUsernamesAndGroups(usernamesAndGroups, true));
        await waitFor(() => expect(usernameMock.isDone()).toBe(true));
        await waitFor(() => expect(groupMock.isDone()).toBe(true));
        expect(data).toEqual(['group1']);
    });

    it('getUsersFromMentionedUsernamesAndGroups without license', async () => {
        const usernamesAndGroups = ['user1', 'group1'];

        const usernameMock = nock(Client4.getBaseRoute()).
            post('/users/usernames').
            reply(200, [{id: 'user1', username: 'user1'}]);

        const groupMock = nock(Client4.getBaseRoute()).
            post('/groups/names', ['group1']).
            reply(200, [{id: 'group1', name: 'group1'}]);

        const {data} = await store.dispatch(Actions.getUsersFromMentionedUsernamesAndGroups(usernamesAndGroups, false));
        await waitFor(() => expect(usernameMock.isDone()).toBe(true));
        await waitFor(() => expect(groupMock.isDone()).toBe(false));
        expect(data).toEqual(['group1']);
    });
});
