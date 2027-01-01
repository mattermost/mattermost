// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import cloneDeep from 'lodash/cloneDeep';
import set from 'lodash/set';
import type {Dispatch} from 'redux';
import {batchActions} from 'redux-batched-actions';
import type {MockStoreEnhanced} from 'redux-mock-store';

import type {Post} from '@mattermost/types/posts';
import type {UserProfile} from '@mattermost/types/users';
import type {IDMappedObjects} from '@mattermost/types/utilities';

import {ChannelTypes, PostTypes, SearchTypes} from 'mattermost-redux/action_types';
import * as SearchActions from 'mattermost-redux/actions/search';
import {getCurrentTimezone} from 'mattermost-redux/selectors/entities/timezone';

import {
    updateRhsState,
    selectPostFromRightHandSideSearch,
    selectPostAndHighlight,
    updateSearchTerms,
    performSearch,
    showSearchResults,
    showFlaggedPosts,
    showPinnedPosts,
    showMentions,
    showEntity,
    closeEntity,
    closeRightHandSide,
    showRHSPlugin,
    hideRHSPlugin,
    toggleRHSPlugin,
    toggleMenu,
    openMenu,
    closeMenu,
    openAtPrevious,
    updateSearchType,
    suppressRHS,
    unsuppressRHS,
    goBack,
    showChannelMembers,
    openShowEditHistory,
    updateSearchTeam,
    updateMentionFilters,
    replyToLatestPostInChannel,
    selectPost,
    measureRhsOpened,
} from 'actions/views/rhs';
import {getSelectedPostId} from 'selectors/rhs';
import configureStore from 'store';

import {waitForNextPaint} from 'tests/performance_mock';
import mockStore from 'tests/test_store';
import {ActionTypes, RHSStates, Constants} from 'utils/constants';
import {defaultMentionFilters} from 'utils/mention_search';
import {Mark, Measure} from 'utils/performance_telemetry';
import {TestHelper} from 'utils/test_helper';
import {getUtcOffsetForTimeZone} from 'utils/timezone';

import type {GlobalState} from 'types/store';
import type {EntitySelection, MentionFilters, RhsState} from 'types/store/rhs';
import type {ViewsState} from 'types/store/views';

const currentChannelId = '123';
const currentTeamId = '321';
const currentUserId = 'user123';
const currentUsername = 'user-name';
const currentUserFirstName = 'first-name';
const pluggableId = 'pluggableId';
const previousSelectedPost = {
    id: 'post123',
    channel_id: 'channel123',
    root_id: 'root123',
} as Post;

const GroupSelectors = require('mattermost-redux/selectors/entities/groups');
GroupSelectors.getMyGroupMentionKeys = jest.fn(() => []);
const UserSelectors = require('mattermost-redux/selectors/entities/users');
UserSelectors.getCurrentUserMentionKeys = jest.fn(() => [{key: '@here'}, {key: '@mattermost'}, {key: '@channel'}, {key: '@all'}]);

// Mock Date.now() to return a constant value.
const POST_CREATED_TIME = Date.now();
global.Date.now = jest.fn(() => POST_CREATED_TIME);

jest.mock('mattermost-redux/actions/posts', () => ({
    getPostThread: (...args: any) => ({type: 'MOCK_GET_POST_THREAD', args}),
    getMentionsAndStatusesForPosts: (...args: any) => ({type: 'MOCK_GET_MENTIONS_AND_STATUSES_FOR_POSTS', args}),
}));

jest.mock('mattermost-redux/actions/search', () => ({
    searchPostsWithParams: (...args: any) => ({type: 'MOCK_SEARCH_POSTS', args}),
    searchFilesWithParams: (...args: any) => ({type: 'MOCK_SEARCH_FILES', args}),
    clearSearch: (...args: any) => ({type: 'MOCK_CLEAR_SEARCH', args}),
    getFlaggedPosts: jest.fn(),
    getPinnedPosts: jest.fn(),
}));

describe('rhs view actions', () => {
    const initialState = {
        entities: {
            general: {
                config: {
                    EnableFileAttachments: 'true',
                    EnableFileSearch: 'true',
                },
            },
            channels: {
                currentChannelId,
            },
            teams: {
                currentTeamId,
            },
            users: {
                currentUserId,
                profiles: {
                    user123: {
                        username: currentUsername,
                        first_name: currentUserFirstName,
                        timezone: {
                            useAutomaticTimezone: true,
                            automaticTimezone: 'UTC+3', // set an arbitrary timezone
                            manualTimezone: '',
                        },
                    } as UserProfile,
                } as IDMappedObjects<UserProfile>,
            },
            posts: {
                posts: {
                    [previousSelectedPost.id]: previousSelectedPost,
                } as IDMappedObjects<Post>,
            },
            preferences: {myPreferences: {}},
        },
        views: {
            rhs: {
                rhsState: null,
                filesSearchExtFilter: [] as string[],
                searchType: '',
                mentionFilters: defaultMentionFilters,
            },
            posts: {
                editingPost: {
                    show: true,
                    postId: '818f3dprzb8mtmyoobmzcgnb8y',
                    isRHS: false,
                },
            },
        },
    } as GlobalState;

    let store: MockStoreEnhanced<GlobalState>;

    beforeEach(() => {
        store = mockStore(initialState);
    });

    describe('updateRhsState', () => {
        test(`it dispatches ${ActionTypes.UPDATE_RHS_STATE} correctly with defaults`, () => {
            store.dispatch(updateRhsState(RHSStates.PIN));

            const action = {
                type: ActionTypes.UPDATE_RHS_STATE,
                state: RHSStates.PIN,
                channelId: currentChannelId,
            };

            expect(store.getActions()).toEqual([action]);
        });

        test(`it dispatches ${ActionTypes.UPDATE_RHS_STATE} correctly`, () => {
            store.dispatch(updateRhsState(RHSStates.PIN, 'channelId', RHSStates.CHANNEL_INFO as RhsState));
            const action = {
                type: ActionTypes.UPDATE_RHS_STATE,
                state: RHSStates.PIN,
                channelId: 'channelId',
                previousRhsState: RHSStates.CHANNEL_INFO,
            };

            expect(store.getActions()).toEqual([action]);
        });
    });

    describe('selectPostFromRightHandSideSearch', () => {
        const post = {
            id: 'post123',
            channel_id: 'channel123',
            root_id: 'root123',
        } as Post;

        describe(`it dispatches ${ActionTypes.SELECT_POST} correctly`, () => {
            it('with mocked date', async () => {
                store = mockStore({
                    ...initialState,
                    views: {
                        rhs: {
                            rhsState: RHSStates.FLAG,
                            filesSearchExtFilter: [] as string[],
                        },
                    } as ViewsState,
                });

                await store.dispatch(selectPostFromRightHandSideSearch(post));

                const action = {
                    type: ActionTypes.SELECT_POST,
                    postId: post.root_id,
                    channelId: post.channel_id,
                    previousRhsState: RHSStates.FLAG,
                    timestamp: POST_CREATED_TIME,
                };

                expect(store.getActions()[0]).toEqual(action);
            });
        });
    });

    describe('replyToLatestPostInChannel', () => {
        const channelId = 'channel1';
        const olderRoot = TestHelper.getPostMock({id: 'older_root', type: '', channel_id: channelId, user_id: currentUserId, create_at: 1000});
        const pendingPostId = `${currentUserId}:2000`;
        const pendingRoot = TestHelper.getPostMock({id: pendingPostId, pending_post_id: pendingPostId, type: '', channel_id: channelId, user_id: currentUserId, create_at: 2000});
        const confirmedRoot = {...pendingRoot, id: 'confirmed_root'};

        function setupStore() {
            const realStore = configureStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    posts: {
                        posts: {[olderRoot.id]: olderRoot},
                        postsInChannel: {[channelId]: [{order: [olderRoot.id], recent: true}]},
                        postsInThread: {},
                    },
                },
            });
            realStore.dispatch({type: PostTypes.RECEIVED_NEW_POST, data: pendingRoot, features: {crtEnabled: false}});
            return realStore;
        }

        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            jest.useRealTimers();
        });

        test('opens a confirmed newest root from another user immediately', async () => {
            const receivedRoot = TestHelper.getPostMock({id: 'received_root', type: '', channel_id: channelId, user_id: 'other_user', create_at: 3000});
            const realStore = configureStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    posts: {
                        posts: {[olderRoot.id]: olderRoot, [receivedRoot.id]: receivedRoot},
                        postsInChannel: {[channelId]: [{order: [receivedRoot.id, olderRoot.id], recent: true}]},
                        postsInThread: {},
                    },
                },
            });

            const result = await realStore.dispatch(replyToLatestPostInChannel(channelId));

            expect(result).toEqual({data: true});
            expect(getSelectedPostId(realStore.getState())).toBe(receivedRoot.id);
        });

        test('waits for a pending newest root to be confirmed instead of opening the previous root', async () => {
            const realStore = setupStore();

            const promise = realStore.dispatch(replyToLatestPostInChannel(channelId));
            await jest.advanceTimersByTimeAsync(1000);

            expect(getSelectedPostId(realStore.getState())).toBe('');

            realStore.dispatch({type: PostTypes.RECEIVED_POST, data: confirmedRoot, features: {crtEnabled: false}});
            await jest.advanceTimersByTimeAsync(100);

            expect(await promise).toEqual({data: true});
            expect(getSelectedPostId(realStore.getState())).toBe(confirmedRoot.id);
        });

        test('opens nothing when the pending newest root fails', async () => {
            const realStore = setupStore();

            const promise = realStore.dispatch(replyToLatestPostInChannel(channelId));
            realStore.dispatch({type: PostTypes.RECEIVED_POST, data: {...pendingRoot, failed: true}, features: {crtEnabled: false}});
            await jest.advanceTimersByTimeAsync(100);

            expect(await promise).toEqual({data: false});
            expect(getSelectedPostId(realStore.getState())).toBe('');
        });

        test('keeps the thread the user opened while waiting for the pending newest root', async () => {
            const realStore = setupStore();

            const promise = realStore.dispatch(replyToLatestPostInChannel(channelId));
            realStore.dispatch({type: ActionTypes.SELECT_POST, postId: olderRoot.id, channelId, timestamp: 1});

            realStore.dispatch({type: PostTypes.RECEIVED_POST, data: confirmedRoot, features: {crtEnabled: false}});
            await jest.advanceTimersByTimeAsync(100);

            expect(await promise).toEqual({data: false});
            expect(getSelectedPostId(realStore.getState())).toBe(olderRoot.id);
        });

        test('opens nothing when the user switches channels while waiting for the pending newest root', async () => {
            const realStore = setupStore();

            const promise = realStore.dispatch(replyToLatestPostInChannel(channelId));
            realStore.dispatch({type: ChannelTypes.SELECT_CHANNEL, data: 'other_channel'});

            realStore.dispatch({type: PostTypes.RECEIVED_POST, data: confirmedRoot, features: {crtEnabled: false}});
            await jest.advanceTimersByTimeAsync(100);

            expect(await promise).toEqual({data: false});
            expect(getSelectedPostId(realStore.getState())).toBe('');
        });

        test('keeps another RHS view the user opened while waiting for the pending newest root', async () => {
            const realStore = setupStore();

            const promise = realStore.dispatch(replyToLatestPostInChannel(channelId));
            realStore.dispatch({type: ActionTypes.UPDATE_RHS_STATE, state: RHSStates.FLAG});

            realStore.dispatch({type: PostTypes.RECEIVED_POST, data: confirmedRoot, features: {crtEnabled: false}});
            await jest.advanceTimersByTimeAsync(100);

            expect(await promise).toEqual({data: false});
            expect(getSelectedPostId(realStore.getState())).toBe('');
            expect(realStore.getState().views.rhs.rhsState).toBe(RHSStates.FLAG);
        });

        test('waits for a retried root that still carries the failed flag', async () => {
            const realStore = setupStore();
            realStore.dispatch({type: PostTypes.RECEIVED_POST, data: {...pendingRoot, failed: true}, features: {crtEnabled: false}});

            // Retry re-sends the failed post with the same pending id and failed still set
            realStore.dispatch({type: PostTypes.RECEIVED_NEW_POST, data: {...pendingRoot, failed: true}, features: {crtEnabled: false}});

            const promise = realStore.dispatch(replyToLatestPostInChannel(channelId));
            await jest.advanceTimersByTimeAsync(1000);

            expect(getSelectedPostId(realStore.getState())).toBe('');

            realStore.dispatch({type: PostTypes.RECEIVED_POST, data: confirmedRoot, features: {crtEnabled: false}});
            await jest.advanceTimersByTimeAsync(100);

            expect(await promise).toEqual({data: true});
            expect(getSelectedPostId(realStore.getState())).toBe(confirmedRoot.id);
        });

        test('opens nothing when the pending newest root is cancelled while waiting', async () => {
            const realStore = setupStore();

            const promise = realStore.dispatch(replyToLatestPostInChannel(channelId));
            realStore.dispatch({type: PostTypes.POST_REMOVED, data: pendingRoot});
            await jest.advanceTimersByTimeAsync(100);

            expect(await promise).toEqual({data: false});
            expect(getSelectedPostId(realStore.getState())).toBe('');
        });

        test('opens nothing when the pending newest root is not confirmed before the timeout', async () => {
            const realStore = setupStore();

            const promise = realStore.dispatch(replyToLatestPostInChannel(channelId));
            await jest.advanceTimersByTimeAsync(5000);

            expect(await promise).toEqual({data: false});

            realStore.dispatch({type: PostTypes.RECEIVED_POST, data: confirmedRoot, features: {crtEnabled: false}});
            await jest.advanceTimersByTimeAsync(1000);

            expect(getSelectedPostId(realStore.getState())).toBe('');
        });
    });

    describe('updateSearchTerms', () => {
        test(`it dispatches ${ActionTypes.UPDATE_RHS_SEARCH_TERMS} correctly`, () => {
            const terms = '@here test terms';

            store.dispatch(updateSearchTerms(terms));

            const action = {
                type: ActionTypes.UPDATE_RHS_SEARCH_TERMS,
                terms,
            };

            expect(store.getActions()).toEqual([action]);
        });
    });

    describe('performSearch', () => {
        // timezone offset in seconds
        let timeZoneOffset = getUtcOffsetForTimeZone(getCurrentTimezone(initialState)) * 60;

        // Avoid problems with negative cero
        if (timeZoneOffset === 0) {
            timeZoneOffset = 0;
        }

        test('it dispatches searchPosts correctly', () => {
            const terms = '@here test search';
            store.dispatch(performSearch(terms, currentTeamId, false));

            const compareStore = mockStore(initialState);
            compareStore.dispatch(SearchActions.searchPostsWithParams(currentTeamId, {include_deleted_channels: true, terms, is_or_search: false, time_zone_offset: timeZoneOffset, page: 0, per_page: 20}));
            compareStore.dispatch(SearchActions.searchFilesWithParams(currentTeamId, {include_deleted_channels: true, terms, is_or_search: false, time_zone_offset: timeZoneOffset, page: 0, per_page: 20}));

            expect(store.getActions()).toEqual(compareStore.getActions());
        });

        test('it dispatches searchFiles correctly', () => {
            store = mockStore({
                ...initialState,
                views: {
                    ...initialState.views,
                    rhs: {
                        ...initialState.views.rhs,
                        filesSearchExtFilter: ['txt', 'jpeg'],
                    },
                } as ViewsState,
            });

            const terms = '@here test search';
            store.dispatch(performSearch(terms, currentTeamId, false));

            const filesExtTerms = '@here test search ext:txt ext:jpeg';
            const compareStore = mockStore(initialState);
            compareStore.dispatch(SearchActions.searchPostsWithParams(currentTeamId, {include_deleted_channels: true, terms, is_or_search: false, time_zone_offset: timeZoneOffset, page: 0, per_page: 20}));
            compareStore.dispatch(SearchActions.searchFilesWithParams(currentTeamId, {include_deleted_channels: true, terms: filesExtTerms, is_or_search: false, time_zone_offset: timeZoneOffset, page: 0, per_page: 20}));

            expect(store.getActions()).toEqual(compareStore.getActions());
        });

        test.each([
            ['file search is disabled', {EnableFileAttachments: 'true', EnableFileSearch: 'false'}],
            ['file attachments are disabled', {EnableFileAttachments: 'false', EnableFileSearch: 'true'}],
        ])('it does not dispatch searchFiles when %s', (_, config) => {
            store = mockStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    general: {
                        ...initialState.entities.general,
                        config,
                    },
                },
            });

            const terms = '@here test search';
            store.dispatch(performSearch(terms, currentTeamId, false));

            const compareStore = mockStore(initialState);
            compareStore.dispatch(SearchActions.searchPostsWithParams(currentTeamId, {include_deleted_channels: true, terms, is_or_search: false, time_zone_offset: timeZoneOffset, page: 0, per_page: 20}));

            expect(store.getActions()).toEqual(compareStore.getActions());
        });

        test('it dispatches searchPosts correctly for Recent Mentions', () => {
            // The keys arrive already quoted: buildMentionSearchQuery quotes them before it adds
            // the in: and date modifiers, which is the last point at which a key that looks like a
            // modifier can still be told from a real one.
            const terms = `"@here" "custom-hyphenated-term" "@${currentUsername}" in:channel_id on:2026-03-12`;
            store.dispatch(performSearch(terms, '', true));

            const compareStore = mockStore(initialState);
            compareStore.dispatch(SearchActions.searchPostsWithParams('', {include_deleted_channels: true, terms, is_or_search: true, time_zone_offset: timeZoneOffset, page: 0, per_page: 20}));
            compareStore.dispatch(SearchActions.searchFilesWithParams('', {include_deleted_channels: true, terms, is_or_search: true, time_zone_offset: timeZoneOffset, page: 0, per_page: 20}));

            expect(store.getActions()).toEqual(compareStore.getActions());
        });
    });

    describe('showSearchResults', () => {
        const terms = '@here test search';

        const testInitialState = {
            ...initialState,
            views: {
                rhs: {
                    searchTerms: terms,
                    searchTeam: null,
                    searchType: 'messages',
                    filesSearchExtFilter: [] as string[],
                },
            },
        } as GlobalState;

        test('it dispatches the right actions', () => {
            store = mockStore(testInitialState);

            store.dispatch(showSearchResults());

            const compareStore = mockStore(testInitialState);
            compareStore.dispatch(updateRhsState(RHSStates.SEARCH));
            compareStore.dispatch({
                type: ActionTypes.UPDATE_RHS_SEARCH_RESULTS_TERMS,
                terms,
            });
            compareStore.dispatch({
                type: ActionTypes.UPDATE_RHS_SEARCH_RESULTS_TYPE,
                searchType: 'messages',
            });
            compareStore.dispatch(performSearch(terms, currentTeamId));

            expect(store.getActions()).toEqual(compareStore.getActions());
        });
    });

    describe('showFlaggedPosts', () => {
        test('it dispatches the right actions', async () => {
            (SearchActions.getFlaggedPosts as jest.Mock).mockReturnValue((dispatch: Dispatch) => {
                dispatch({type: 'MOCK_GET_FLAGGED_POSTS'});

                return {data: 'data'};
            });

            await store.dispatch(showFlaggedPosts());

            expect(SearchActions.getFlaggedPosts).toHaveBeenCalled();

            expect(store.getActions()).toEqual([
                {
                    type: ActionTypes.UPDATE_RHS_STATE,
                    state: RHSStates.FLAG,
                },
                {
                    type: 'MOCK_GET_FLAGGED_POSTS',
                },
                {
                    type: 'BATCHING_REDUCER.BATCH',
                    meta: {
                        batch: true,
                    },
                    payload: [
                        {
                            type: SearchTypes.RECEIVED_SEARCH_POSTS,
                            data: 'data',
                        },
                        {
                            type: SearchTypes.RECEIVED_SEARCH_TERM,
                            data: {
                                teamId: currentTeamId,
                                terms: null,
                                isOrSearch: false,
                            },
                        },
                    ],
                },
            ]);
        });
    });

    describe('showPinnedPosts', () => {
        test('it dispatches the right actions for the current channel', async () => {
            (SearchActions.getPinnedPosts as jest.Mock).mockReturnValue((dispatch: Dispatch) => {
                dispatch({type: 'MOCK_GET_PINNED_POSTS'});

                return {data: 'data'};
            });

            await store.dispatch(showPinnedPosts());

            expect(SearchActions.getPinnedPosts).toHaveBeenCalledWith(currentChannelId);

            expect(store.getActions()).toEqual([
                {
                    type: ActionTypes.UPDATE_RHS_STATE,
                    channelId: currentChannelId,
                    state: RHSStates.PIN,
                    previousRhsState: null,
                },
                {
                    type: 'MOCK_GET_PINNED_POSTS',
                },
                {
                    type: 'BATCHING_REDUCER.BATCH',
                    meta: {
                        batch: true,
                    },
                    payload: [
                        {
                            type: SearchTypes.RECEIVED_SEARCH_POSTS,
                            data: 'data',
                        },
                        {
                            type: SearchTypes.RECEIVED_SEARCH_TERM,
                            data: {
                                teamId: currentTeamId,
                                terms: null,
                                isOrSearch: false,
                            },
                        },
                    ],
                },
            ]);
        });

        test('it dispatches the right actions for a specific channel', async () => {
            const channelId = 'channel1';

            (SearchActions.getPinnedPosts as jest.Mock).mockReturnValue((dispatch: Dispatch) => {
                dispatch({type: 'MOCK_GET_PINNED_POSTS'});

                return {data: 'data'};
            });

            await store.dispatch(showPinnedPosts(channelId));

            expect(SearchActions.getPinnedPosts).toHaveBeenCalledWith(channelId);

            expect(store.getActions()).toEqual([
                {
                    type: ActionTypes.UPDATE_RHS_STATE,
                    channelId,
                    state: RHSStates.PIN,
                    previousRhsState: null,
                },
                {
                    type: 'MOCK_GET_PINNED_POSTS',
                },
                {
                    type: 'BATCHING_REDUCER.BATCH',
                    meta: {
                        batch: true,
                    },
                    payload: [
                        {
                            type: SearchTypes.RECEIVED_SEARCH_POSTS,
                            data: 'data',
                        },
                        {
                            type: SearchTypes.RECEIVED_SEARCH_TERM,
                            data: {
                                teamId: currentTeamId,
                                terms: null,
                                isOrSearch: false,
                            },
                        },
                    ],
                },
            ]);
        });
    });

    describe('showChannelMembers', () => {
        test('it dispatches the right actions', async () => {
            await store.dispatch(showChannelMembers(currentChannelId));

            expect(store.getActions()).toEqual([
                {
                    type: ActionTypes.UPDATE_RHS_STATE,
                    channelId: currentChannelId,
                    state: RHSStates.CHANNEL_MEMBERS,
                    previousRhsState: null,
                },
            ]);
        });
    });

    describe('openShowEditHistory', () => {
        test('it dispatches the right actions', async () => {
            const post = TestHelper.getPostMock();
            await store.dispatch(openShowEditHistory(post));

            expect(store.getActions()).toEqual([
                {
                    type: ActionTypes.UPDATE_RHS_STATE,
                    state: RHSStates.EDIT_HISTORY,
                    postId: post.root_id || post.id,
                    channelId: post.channel_id,
                    timestamp: POST_CREATED_TIME,
                },
            ]);
        });
    });

    describe('showMentions', () => {
        test('it dispatches the right actions', () => {
            store.dispatch(showMentions());

            const compareStore = mockStore(initialState);

            compareStore.dispatch(performSearch('"@mattermost"', '', true));
            compareStore.dispatch(batchActions([
                {
                    type: ActionTypes.UPDATE_RHS_SEARCH_TERMS,
                    terms: '@mattermost ',
                },
                {
                    type: ActionTypes.UPDATE_RHS_STATE,
                    state: RHSStates.MENTION,
                },
                {
                    type: ActionTypes.UPDATE_RHS_SEARCH_TEAM,
                    teamId: null,
                },
                {
                    type: ActionTypes.UPDATE_RHS_MENTION_FILTERS,
                    filters: defaultMentionFilters,
                },
            ]));

            expect(store.getActions()).toEqual(compareStore.getActions());
        });

        test('it clears any filters left over from an earlier mention search', () => {
            const filtered = cloneDeep(initialState);
            set(filtered, 'views.rhs.mentionFilters', {channelIds: [currentChannelId], mentionTypes: ['direct'], date: 'today'});
            set(filtered, 'views.rhs.searchTeam', currentTeamId);

            store = mockStore(filtered);
            store.dispatch(showMentions());

            const searchAction = store.getActions().find(({type}) => type === 'MOCK_SEARCH_POSTS');
            expect(searchAction.args[0]).toEqual('');
            expect(searchAction.args[1].terms).toEqual('"@mattermost"');

            const batch = store.getActions().find(({type}) => type === 'BATCHING_REDUCER.BATCH');
            expect(batch.payload).toContainEqual({type: ActionTypes.UPDATE_RHS_MENTION_FILTERS, filters: defaultMentionFilters});
            expect(batch.payload).toContainEqual({type: ActionTypes.UPDATE_RHS_SEARCH_TEAM, teamId: null});
        });
    });

    describe('updateMentionFilters', () => {
        function searchFor(filters: Partial<MentionFilters>, teamId: string | null, state = initialState) {
            store = mockStore(state);
            store.dispatch(updateMentionFilters({...defaultMentionFilters, ...filters}, teamId));

            const search = store.getActions().find(({type}) => type === 'MOCK_SEARCH_POSTS');
            const batch = store.getActions().find(({type}) => type === 'BATCHING_REDUCER.BATCH');

            return {search, batch};
        }

        test('it composes the whole query, with the keys quoted and the modifiers left to filter', () => {
            jest.useFakeTimers().setSystemTime(new Date('2026-03-12T09:00:00Z'));

            const {search} = searchFor({channelIds: ['channel1', 'channel2'], date: 'today'}, currentTeamId);

            expect(search.args[0]).toEqual(currentTeamId);
            expect(search.args[1].terms).toEqual('"@mattermost" in:channel1 in:channel2 on:2026-03-12');
            expect(search.args[1].is_or_search).toBe(true);

            jest.useRealTimers();
        });

        test('it keeps the channels picked after the team was changed in the same popover session', () => {
            // The popover clears the selection when the team changes, so channels arriving beside a
            // new team were picked on that team and have to survive the apply.
            const {search, batch} = searchFor({channelIds: ['channel1']}, currentTeamId);

            expect(search.args[1].terms).toEqual('"@mattermost" in:channel1');
            expect(batch.payload).toContainEqual({
                type: ActionTypes.UPDATE_RHS_MENTION_FILTERS,
                filters: {...defaultMentionFilters, channelIds: ['channel1']},
            });
            expect(batch.payload).toContainEqual({type: ActionTypes.UPDATE_RHS_SEARCH_TEAM, teamId: currentTeamId});
        });

        test('it searches every team when no team is picked', () => {
            const {search, batch} = searchFor({channelIds: ['channel1']}, null);

            expect(search.args[0]).toEqual('');
            expect(batch.payload).toContainEqual({type: ActionTypes.UPDATE_RHS_SEARCH_TEAM, teamId: null});
        });

        test('it clears the results rather than searching when no mention key is left to match', () => {
            UserSelectors.getCurrentUserMentionKeys.mockReturnValueOnce([{key: '@mattermost'}]);

            // There are no group mention keys in this store, so filtering to groups leaves nothing
            // to match, and an in: or date filter on its own would return every post it allows.
            const {search} = searchFor({mentionTypes: ['group']}, null);

            expect(search).toBeUndefined();
            expect(store.getActions().some(({type}) => type === 'MOCK_CLEAR_SEARCH')).toBe(true);
        });
    });

    describe('showSearchResults for a mention search', () => {
        const filtered = () => {
            const state = cloneDeep(initialState);
            set(state, 'views.rhs.rhsState', RHSStates.MENTION);
            set(state, 'views.rhs.searchTerms', '@mattermost ');
            set(state, 'views.rhs.mentionFilters', {...defaultMentionFilters, channelIds: ['channel1']});
            return state;
        };

        test('it re-runs the search with the filters it was showing', () => {
            const state = filtered();
            set(state, 'views.rhs.searchTeam', currentTeamId);

            store = mockStore(state);
            store.dispatch(showSearchResults(true));

            const search = store.getActions().find(({type}) => type === 'MOCK_SEARCH_POSTS');
            expect(search.args[0]).toEqual(currentTeamId);
            expect(search.args[1].terms).toEqual('"@mattermost" in:channel1');
        });

        test('it stays across every team when the search was never scoped to one', () => {
            const state = filtered();
            set(state, 'views.rhs.searchTeam', null);

            store = mockStore(state);
            store.dispatch(showSearchResults(true));

            const search = store.getActions().find(({type}) => type === 'MOCK_SEARCH_POSTS');
            expect(search.args[0]).toEqual('');
            expect(search.args[1].is_or_search).toBe(true);
        });
    });

    describe('closeRightHandSide', () => {
        test('it dispatches the right actions without editingPost', () => {
            const state = cloneDeep(initialState);
            set(state, 'views.posts.editingPost', {});

            store = mockStore(state);
            store.dispatch(closeRightHandSide());

            const expectedActions = [{
                type: 'BATCHING_REDUCER.BATCH',
                meta: {
                    batch: true,
                },
                payload: [
                    {
                        type: 'UPDATE_RHS_STATE',
                        state: null,
                    },
                    {
                        type: 'SELECT_POST',
                        postId: '',
                        channelId: '',
                        timestamp: 0,
                    },
                ],
            }];

            expect(store.getActions()).toEqual(expectedActions);
        });

        test('it dispatches the right actions with editingPost in center channel', () => {
            const state = cloneDeep(initialState);
            set(state, 'views.posts.editingPost.isRHS', false);

            store = mockStore(state);
            store.dispatch(closeRightHandSide());

            const expectedActions = [{
                type: 'BATCHING_REDUCER.BATCH',
                meta: {
                    batch: true,
                },
                payload: [
                    {
                        type: 'UPDATE_RHS_STATE',
                        state: null,
                    },
                    {
                        type: 'SELECT_POST',
                        postId: '',
                        channelId: '',
                        timestamp: 0,
                    },
                ],
            }];

            expect(store.getActions()).toEqual(expectedActions);
        });

        test('it dispatches the right actions with editingPost in RHS', () => {
            const state = cloneDeep(initialState);
            set(state, 'views.posts.editingPost.isRHS', true);

            store = mockStore(state);
            store.dispatch(closeRightHandSide());

            const expectedActions = [{
                type: 'BATCHING_REDUCER.BATCH',
                meta: {
                    batch: true,
                },
                payload: [
                    {
                        type: 'UPDATE_RHS_STATE',
                        state: null,
                    },
                    {
                        type: 'SELECT_POST',
                        postId: '',
                        channelId: '',
                        timestamp: 0,
                    },
                ],
            }];

            expect(store.getActions()).toEqual(expectedActions);
        });
    });

    it('toggleMenu dispatches the right action', () => {
        store.dispatch(toggleMenu());

        const compareStore = mockStore(initialState);
        compareStore.dispatch({
            type: ActionTypes.TOGGLE_RHS_MENU,
        });

        expect(store.getActions()).toEqual(compareStore.getActions());
    });

    it('openMenu dispatches the right action', () => {
        store.dispatch(openMenu());

        const compareStore = mockStore(initialState);
        compareStore.dispatch({
            type: ActionTypes.OPEN_RHS_MENU,
        });

        expect(store.getActions()).toEqual(compareStore.getActions());
    });

    it('closeMenu dispatches the right action', () => {
        store.dispatch(closeMenu());

        const compareStore = mockStore(initialState);
        compareStore.dispatch({
            type: ActionTypes.CLOSE_RHS_MENU,
        });

        expect(store.getActions()).toEqual(compareStore.getActions());
    });

    describe('Plugin actions', () => {
        const stateWithPluginRhs = cloneDeep(initialState);
        set(stateWithPluginRhs, `views.rhs.${pluggableId}`, pluggableId);
        set(stateWithPluginRhs, 'views.rhs.rhsState', RHSStates.PLUGIN);

        const stateWithoutPluginRhs = cloneDeep(initialState);
        set(stateWithoutPluginRhs, 'views.rhs.rhsState', RHSStates.PIN);

        describe('showRHSPlugin', () => {
            it('dispatches the right action', () => {
                store.dispatch(showRHSPlugin(pluggableId));

                const compareStore = mockStore(initialState);
                compareStore.dispatch({
                    type: ActionTypes.UPDATE_RHS_STATE,
                    state: RHSStates.PLUGIN,
                    pluggableId,
                });

                expect(store.getActions()).toEqual(compareStore.getActions());
            });
        });

        describe('hideRHSPlugin', () => {
            it('it dispatches the right action when plugin rhs is opened', () => {
                store = mockStore(stateWithPluginRhs);

                store.dispatch(hideRHSPlugin(pluggableId));

                const compareStore = mockStore(stateWithPluginRhs);
                compareStore.dispatch(closeRightHandSide());

                expect(store.getActions()).toEqual(compareStore.getActions());
            });

            it('it doesn\'t dispatch the action when plugin rhs is closed', () => {
                store = mockStore(stateWithoutPluginRhs);

                store.dispatch(hideRHSPlugin(pluggableId));

                const compareStore = mockStore(initialState);

                expect(store.getActions()).toEqual(compareStore.getActions());
            });

            it('it doesn\'t dispatch the action when other plugin rhs is opened', () => {
                store = mockStore(stateWithPluginRhs);

                store.dispatch(hideRHSPlugin('pluggableId2'));

                const compareStore = mockStore(initialState);

                expect(store.getActions()).toEqual(compareStore.getActions());
            });
        });

        describe('toggleRHSPlugin', () => {
            it('it dispatches hide action when rhs is open', () => {
                store = mockStore(stateWithPluginRhs);

                store.dispatch(toggleRHSPlugin(pluggableId));

                const compareStore = mockStore(initialState);
                compareStore.dispatch(closeRightHandSide());

                expect(store.getActions()).toEqual(compareStore.getActions());
            });

            it('it dispatches hide action when rhs is closed', () => {
                store = mockStore(stateWithoutPluginRhs);

                store.dispatch(toggleRHSPlugin(pluggableId));

                const compareStore = mockStore(initialState);
                compareStore.dispatch(showRHSPlugin(pluggableId));

                expect(store.getActions()).toEqual(compareStore.getActions());
            });
        });
    });

    describe('openAtPrevious', () => {
        const batchingReducerBatch = {
            type: 'BATCHING_REDUCER.BATCH',
            meta: {
                batch: true,
            },
            payload: [
                {
                    type: SearchTypes.RECEIVED_SEARCH_POSTS,
                    data: 'data',
                },
                {
                    type: SearchTypes.RECEIVED_SEARCH_TERM,
                    data: {
                        teamId: currentTeamId,
                        terms: null,
                        isOrSearch: false,
                    },
                },
            ],
        };

        function actionsForEmptySearch() {
            const compareStore = mockStore(initialState);

            compareStore.dispatch(SearchActions.clearSearch());
            compareStore.dispatch(updateSearchTerms(''));
            compareStore.dispatch(updateSearchTeam(null));
            compareStore.dispatch({
                type: ActionTypes.UPDATE_RHS_SEARCH_RESULTS_TERMS,
                terms: '',
            });
            compareStore.dispatch(updateRhsState(RHSStates.SEARCH));

            return compareStore.getActions();
        }

        it('opens to empty search when not previously opened', () => {
            store.dispatch(openAtPrevious(null));

            expect(store.getActions()).toEqual(actionsForEmptySearch());
        });

        it('opens a mention search', () => {
            store.dispatch(openAtPrevious({isRecentMentions: true}));
            const compareStore = mockStore(initialState);

            compareStore.dispatch(performSearch('"@mattermost"', '', true));
            compareStore.dispatch(batchActions([
                {
                    type: ActionTypes.UPDATE_RHS_SEARCH_TERMS,
                    terms: '@mattermost ',
                },
                {
                    type: ActionTypes.UPDATE_RHS_STATE,
                    state: RHSStates.MENTION,
                },
                {
                    type: ActionTypes.UPDATE_RHS_SEARCH_TEAM,
                    teamId: null,
                },
                {
                    type: ActionTypes.UPDATE_RHS_MENTION_FILTERS,
                    filters: defaultMentionFilters,
                },
            ]));

            expect(store.getActions()).toEqual(compareStore.getActions());
        });

        it('opens pinned posts', async () => {
            (SearchActions.getPinnedPosts as jest.Mock).mockReturnValue((dispatch: Dispatch) => {
                dispatch({type: 'MOCK_GET_PINNED_POSTS'});
                return {data: 'data'};
            });

            await store.dispatch(openAtPrevious({isPinnedPosts: true}));

            expect(SearchActions.getPinnedPosts).toHaveBeenCalledWith(currentChannelId);

            expect(store.getActions()).toEqual([
                {
                    type: ActionTypes.UPDATE_RHS_STATE,
                    channelId: currentChannelId,
                    state: RHSStates.PIN,
                    previousRhsState: null,
                },
                {
                    type: 'MOCK_GET_PINNED_POSTS',
                },
                batchingReducerBatch,
            ]);
        });

        it('opens flagged posts', async () => {
            (SearchActions.getFlaggedPosts as jest.Mock).mockReturnValue((dispatch: Dispatch) => {
                dispatch({type: 'MOCK_GET_FLAGGED_POSTS'});

                return {data: 'data'};
            });

            await store.dispatch(openAtPrevious({isSavedPosts: true}));

            expect(SearchActions.getFlaggedPosts).toHaveBeenCalled();

            expect(store.getActions()).toEqual([
                {
                    type: ActionTypes.UPDATE_RHS_STATE,
                    state: RHSStates.FLAG,
                },
                {
                    type: 'MOCK_GET_FLAGGED_POSTS',
                },
                batchingReducerBatch,
            ]);
        });

        it('opens selected post', async () => {
            const previousState = 'flag';
            await store.dispatch(openAtPrevious({selectedPostId: previousSelectedPost.id, previousRhsState: previousState}));

            const compareStore = mockStore(initialState);
            compareStore.dispatch({
                type: ActionTypes.SELECT_POST,
                postId: previousSelectedPost.root_id,
                channelId: previousSelectedPost.channel_id,
                previousRhsState: previousState,
                timestamp: POST_CREATED_TIME,
            });

            expect(store.getActions()).toEqual(compareStore.getActions());
        });

        it('opens empty search when selected post does not exist', async () => {
            await store.dispatch(openAtPrevious({selectedPostId: 'postxyz'}));

            expect(store.getActions()).toEqual(actionsForEmptySearch());
        });

        it('opens selected post card', async () => {
            const previousState = 'flag';
            await store.dispatch(openAtPrevious({selectedPostCardId: previousSelectedPost.id, previousRhsState: previousState}));

            const compareStore = mockStore(initialState);
            compareStore.dispatch({
                type: ActionTypes.SELECT_POST_CARD,
                postId: previousSelectedPost.id,
                channelId: previousSelectedPost.channel_id,
                previousRhsState: previousState,
            });

            expect(store.getActions()).toEqual(compareStore.getActions());
        });

        it('opens empty search when selected post card does not exist', async () => {
            await store.dispatch(openAtPrevious({selectedPostCardId: 'postxyz'}));

            expect(store.getActions()).toEqual(actionsForEmptySearch());
        });

        it('opens search results', async () => {
            const terms = '@here test search';

            const searchInitialState = {
                ...initialState,
                views: {
                    rhs: {
                        searchTerms: terms,
                        searchTeam: null,
                        searchType: 'messages',
                        filesSearchExtFilter: [] as string[],
                    },
                },
            } as GlobalState;

            store = mockStore(searchInitialState);
            await store.dispatch(openAtPrevious({searchVisible: true}));

            const compareStore = mockStore(searchInitialState);
            compareStore.dispatch(updateRhsState(RHSStates.SEARCH));
            compareStore.dispatch({
                type: ActionTypes.UPDATE_RHS_SEARCH_RESULTS_TERMS,
                terms,
            });
            compareStore.dispatch({
                type: ActionTypes.UPDATE_RHS_SEARCH_RESULTS_TYPE,
                searchType: 'messages',
            });

            compareStore.dispatch(performSearch(terms, currentTeamId));

            expect(store.getActions()).toEqual(compareStore.getActions());
        });

        it('opens empty search when no other options set', () => {
            store.dispatch(openAtPrevious({}));

            expect(store.getActions()).toEqual(actionsForEmptySearch());
        });
    });

    describe('searchType', () => {
        test('updateSearchType', () => {
            const store = mockStore(initialState);
            store.dispatch(updateSearchType('files'));
            expect(store.getActions()).toEqual([{
                type: ActionTypes.UPDATE_RHS_SEARCH_TYPE,
                searchType: 'files',
            }]);
        });
    });

    describe('selectPostAndHighlight', () => {
        const post1 = {id: '42'} as Post;
        const post2 = {id: '43'} as Post;
        const post3 = {id: '44'} as Post;

        beforeEach(() => {
            jest.useFakeTimers();
            jest.setSystemTime(POST_CREATED_TIME);
        });

        const batchedActions = (postId: string, delay = 0) => [{
            meta: {batch: true},
            payload: [{
                postId,
                timestamp: POST_CREATED_TIME + delay,
                type: ActionTypes.SELECT_POST,
            }, {
                postId,
                type: ActionTypes.HIGHLIGHT_REPLY,
            }],
            type: 'BATCHING_REDUCER.BATCH',
        }];

        it('should select, and highlight a post, and after a delay clear the highlight', () => {
            const store = mockStore(initialState);
            store.dispatch(selectPostAndHighlight(post1));

            expect(store.getActions()).toEqual([
                ...batchedActions('42'),
            ]);

            expect(jest.getTimerCount()).toBe(1);

            jest.advanceTimersByTime(Constants.PERMALINK_FADEOUT);

            expect(jest.getTimerCount()).toBe(0);

            expect(store.getActions()).toEqual([
                ...batchedActions('42'),
                {type: ActionTypes.CLEAR_HIGHLIGHT_REPLY},
            ]);
        });

        it('should clear highlight only once after last call no matter how many times called', () => {
            const store = mockStore(initialState);
            store.dispatch(selectPostAndHighlight(post1));
            jest.advanceTimersByTime(1000);
            store.dispatch(selectPostAndHighlight(post2));
            jest.advanceTimersByTime(1000);
            store.dispatch(selectPostAndHighlight(post3));

            expect(jest.getTimerCount()).toBe(1);

            jest.advanceTimersByTime(Constants.PERMALINK_FADEOUT - 2000);

            expect(jest.getTimerCount()).toBe(1);

            jest.advanceTimersByTime(2000);

            expect(jest.getTimerCount()).toBe(0);

            expect(store.getActions()).toEqual([
                ...batchedActions('42'),
                ...batchedActions('43', 1000),
                ...batchedActions('44', 2000),
                {type: ActionTypes.CLEAR_HIGHLIGHT_REPLY},
            ]);
        });
    });

    describe('measureRhsOpened', () => {
        beforeEach(() => {
            jest.useRealTimers();
            performance.clearMarks();
        });

        afterEach(() => {
            performance.clearMarks();
            performance.clearMeasures();
        });

        test('should end rhs_load after the next paint, measured from selecting the post', async () => {
            store.dispatch(selectPost(previousSelectedPost));
            const selected = performance.getEntriesByName(Mark.PostSelected, 'mark')[0];

            store.dispatch(measureRhsOpened());
            const openedAt = performance.now();

            expect(performance.getEntriesByName(Measure.RhsLoad, 'measure')).toHaveLength(0);
            expect(performance.getEntriesByName(Mark.PostSelected, 'mark')).toHaveLength(0);

            await waitForNextPaint();

            const measures = performance.getEntriesByName(Measure.RhsLoad, 'measure');
            expect(measures).toHaveLength(1);
            expect(measures[0].startTime).toBe(selected.startTime);
            expect(measures[0].startTime + measures[0].duration).toBeGreaterThan(openedAt);
        });
    });

    describe('rhs suppress actions', () => {
        it('should suppress rhs', () => {
            const store = mockStore(initialState);
            store.dispatch(suppressRHS);

            expect(store.getActions()).toEqual([{
                type: ActionTypes.SUPPRESS_RHS,
            }]);
        });

        it('should unsuppresses rhs', () => {
            store.dispatch(unsuppressRHS);
            expect(store.getActions()).toEqual([{
                type: ActionTypes.UNSUPPRESS_RHS,
            }]);
        });
    });

    describe('showEntity', () => {
        it('opens the entity sidebar with the selection', () => {
            const entity: EntitySelection = {
                typeId: 'mm:time',
                value: '16:30',
                label: 'Time',
                postId: 'post1',
                occurrence: '0:5',
            };
            store.dispatch(showEntity(entity));

            expect(store.getActions()).toEqual([{
                type: ActionTypes.UPDATE_RHS_STATE,
                state: RHSStates.ENTITY,
                entity,
                previousSelectedPostId: '',
                previousPluggableId: '',
            }]);
        });

        it('remembers the open thread so Back can restore it', () => {
            const entity: EntitySelection = {
                typeId: 'mm:time',
                value: '16:30',
                label: 'Time',
            };
            const testState = {...initialState};
            testState.views.rhs.selectedPostId = 'post1';
            testState.views.rhs.previousRhsStates = [RHSStates.SEARCH as RhsState];
            const threadStore = mockStore(testState);

            threadStore.dispatch(showEntity(entity));

            expect(threadStore.getActions()).toEqual([{
                type: ActionTypes.UPDATE_RHS_STATE,
                state: RHSStates.ENTITY,
                entity,
                previousSelectedPostId: 'post1',
                previousPluggableId: '',
                preservePreviousRhsStates: true,
            }]);
        });

        it('remembers the covered plugin panel id', () => {
            const entity: EntitySelection = {
                typeId: 'mm:time',
                value: '16:30',
                label: 'Time',
            };
            const testState = cloneDeep(initialState);
            testState.views.rhs.rhsState = RHSStates.PLUGIN as RhsState;
            testState.views.rhs.pluggableId = pluggableId;
            testState.views.rhs.selectedPostId = '';
            const pluginStore = mockStore(testState);

            pluginStore.dispatch(showEntity(entity));

            expect(pluginStore.getActions()).toEqual([{
                type: ActionTypes.UPDATE_RHS_STATE,
                state: RHSStates.ENTITY,
                entity,
                previousSelectedPostId: '',
                previousPluggableId: pluggableId,
                previousRhsState: RHSStates.PLUGIN,
            }]);
        });
    });

    describe('closeEntity', () => {
        it('restores the covered thread without duplicating previousRhsStates', async () => {
            const testState = cloneDeep(initialState);
            testState.views.rhs.rhsState = RHSStates.ENTITY as RhsState;
            testState.views.rhs.previousSelectedPostId = previousSelectedPost.id;
            testState.views.rhs.previousRhsStates = [RHSStates.SEARCH as RhsState];
            const entityStore = mockStore(testState);

            await entityStore.dispatch(closeEntity());

            const actions = entityStore.getActions();
            expect(actions[0]).toMatchObject({
                type: ActionTypes.SELECT_POST,
                postId: previousSelectedPost.root_id,
                channelId: previousSelectedPost.channel_id,
                preservePreviousRhsStates: true,
            });
            expect(actions[0].previousRhsState).toBeUndefined();
        });

        it('emits preservePreviousRhsStates so search → thread → entity → X keeps search under the thread', async () => {
            const testState = cloneDeep(initialState);
            testState.views.rhs.rhsState = RHSStates.ENTITY as RhsState;
            testState.views.rhs.previousSelectedPostId = previousSelectedPost.id;
            testState.views.rhs.previousRhsStates = [RHSStates.SEARCH as RhsState];
            const entityStore = mockStore(testState);

            await entityStore.dispatch(closeEntity());

            expect(entityStore.getActions()[0]).toMatchObject({
                type: ActionTypes.SELECT_POST,
                preservePreviousRhsStates: true,
            });
            expect(entityStore.getActions()[0].previousRhsState).toBeUndefined();
        });

        it('closes the RHS when nothing was underneath', async () => {
            const testState = cloneDeep(initialState);
            testState.views.rhs.rhsState = RHSStates.ENTITY as RhsState;
            testState.views.rhs.previousSelectedPostId = '';
            testState.views.rhs.previousRhsStates = [];
            const entityStore = mockStore(testState);

            await entityStore.dispatch(closeEntity());

            expect(entityStore.getActions()).toEqual([{
                type: 'BATCHING_REDUCER.BATCH',
                meta: {batch: true},
                payload: [
                    {
                        type: ActionTypes.UPDATE_RHS_STATE,
                        state: null,
                    },
                    {
                        type: ActionTypes.SELECT_POST,
                        postId: '',
                        channelId: '',
                        timestamp: 0,
                    },
                ],
            }]);
        });

        it('restores the covered plugin panel with its pluggableId', async () => {
            const testState = cloneDeep(initialState);
            testState.views.rhs.rhsState = RHSStates.ENTITY as RhsState;
            testState.views.rhs.previousSelectedPostId = '';
            testState.views.rhs.previousRhsStates = [RHSStates.PLUGIN as RhsState];
            testState.views.rhs.previousPluggableId = pluggableId;
            const entityStore = mockStore(testState);

            await entityStore.dispatch(closeEntity());

            expect(entityStore.getActions()).toEqual([{
                type: ActionTypes.UPDATE_RHS_STATE,
                state: RHSStates.PLUGIN,
                pluggableId,
            }]);
        });
    });

    describe('rhs go back', () => {
        it('should be able to go back', () => {
            const testState = {...initialState};
            testState.views.rhs.previousRhsStates = [RHSStates.CHANNEL_FILES as RhsState];
            const store = mockStore(testState);
            store.dispatch(goBack());
            expect(store.getActions()).toEqual([{
                type: ActionTypes.RHS_GO_BACK,
                state: RHSStates.CHANNEL_FILES as RhsState,
            }]);
        });
    });
});
