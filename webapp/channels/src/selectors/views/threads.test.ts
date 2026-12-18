// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {DATE_LINE} from 'mattermost-redux/utils/post_list';

import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import * as selectors from './threads';

describe('selectors/views/threads', () => {
    const makeState = (selectedThreadId: string | null, selectedPostId: string, isSidebarOpen = true) => ({
        entities: {
            teams: {
                currentTeamId: 'current_team_id',
                teams: {
                    current_team_id: TestHelper.getTeamMock({id: 'current_team_id', name: 'current-team'}),
                },
            },
            threads: {
                selected_thread_id: {
                    id: 'selected_thread_id',
                },
                selected_post_id: {
                    id: 'selected_post_id',
                },
                post_id: {
                    id: 'post_id',
                },
            },
        },
        views: {
            threads: {
                selectedThreadIdInTeam: {
                    current_team_id: selectedThreadId,
                },
            },
            rhs: {
                selectedPostId,
                isSidebarOpen,
            },
            rhsSuppressed: false,
        },
    }) as unknown as GlobalState;

    describe('isThreadOpen', () => {
        test('should return true when a specific thread is open', () => {
            const state = makeState('selected_thread_id', '');
            expect(selectors.isThreadOpen(state, 'selected_thread_id')).toBe(true);
        });

        test('should return false when another thread is open', () => {
            const state = makeState(null, 'selected_post_id');
            expect(selectors.isThreadOpen(state, 'selected_thread_id')).toBe(false);
        });

        test('should return false when no threads are open', () => {
            const state = makeState(null, '');
            expect(selectors.isThreadOpen(state, 'post_id')).toBe(false);
        });

        test('should return true for either thread with both threads are open', () => {
            const state = makeState('selected_thread_id', 'selected_post_id');
            expect(selectors.isThreadOpen(state, 'selected_thread_id')).toBe(true);
            expect(selectors.isThreadOpen(state, 'selected_post_id')).toBe(true);
        });
    });

    describe('makeFilterRepliesAndAddSeparators', () => {
        const makeThreadState = (manualTimezone: string, posts: Array<{id: string; create_at: number}>) => ({
            entities: {
                users: {
                    currentUserId: 'user_id',
                    profiles: {
                        user_id: TestHelper.getUserMock({
                            id: 'user_id',
                            timezone: {useAutomaticTimezone: 'false', automaticTimezone: '', manualTimezone},
                        }),
                    },
                },
                posts: {
                    posts: Object.fromEntries(posts.map((post) => [post.id, TestHelper.getPostMock({...post, user_id: 'other_user'})])),
                    postsInThread: {},
                    reactions: {},
                    openGraph: {},
                },
            },
        }) as unknown as GlobalState;

        // The tests run with the browser in UTC, so a user in another time zone is where the two differ.
        test('keeps the original post time in the separator so it is converted to the user\'s zone only once', () => {
            // 05:30 UTC on 2 January is 00:30 on 2 January in New York
            const createAt = Date.UTC(2024, 0, 2, 5, 30);
            const state = makeThreadState('America/New_York', [{id: 'post1', create_at: createAt}]);

            const selector = selectors.makeFilterRepliesAndAddSeparators();
            const result = selector(state, {postIds: ['post1'], showDate: true});

            expect(result).toEqual(['post1', DATE_LINE + createAt]);
        });

        test('starts a new day by the user\'s time zone', () => {
            // Both are on 2 January in UTC, but on 1 and 2 January in New York
            const first = Date.UTC(2024, 0, 2, 4, 0);
            const second = Date.UTC(2024, 0, 2, 6, 0);
            const state = makeThreadState('America/New_York', [
                {id: 'post2', create_at: second},
                {id: 'post1', create_at: first},
            ]);

            const selector = selectors.makeFilterRepliesAndAddSeparators();
            const result = selector(state, {postIds: ['post2', 'post1'], showDate: true});

            expect(result).toEqual(['post2', DATE_LINE + second, 'post1', DATE_LINE + first]);
        });
    });
});
