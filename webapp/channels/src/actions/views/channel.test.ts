// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserAutocomplete} from '@mattermost/types/autocomplete';
import type {Channel} from '@mattermost/types/channels';
import type {PostList} from '@mattermost/types/posts';
import type {DeepPartial} from '@mattermost/types/utilities';

import {leaveChannel, markChannelAsRead, getChannel} from 'mattermost-redux/actions/channels';
import * as PostActions from 'mattermost-redux/actions/posts';
import {ensureDmGmDecisionsWith} from 'mattermost-redux/actions/render_permissions';
import * as UserActions from 'mattermost-redux/actions/users';
import {General, Posts, RequestStatus} from 'mattermost-redux/constants';

import {openDirectChannelToUserId, START_DENIED_ERROR, START_DENIED_FOR_USERS_ERROR} from 'actions/channel_actions';
import * as Actions from 'actions/views/channel';
import {closeRightHandSide} from 'actions/views/rhs';
import {markThreadAsRead} from 'actions/views/threads';

import mergeObjects from 'packages/mattermost-redux/test/merge_objects';
import mockStore from 'tests/test_store';
import {getHistory} from 'utils/browser_history';
import {ActionTypes, PostRequestTypes} from 'utils/constants';

import type {GlobalState} from 'types/store';

jest.mock('utils/channel_utils.tsx', () => {
    const original = jest.requireActual('utils/channel_utils.tsx');

    return {
        ...original,
        getRedirectChannelNameForTeam: () => 'town-square',
    };
});

jest.mock('mattermost-redux/actions/users');

jest.mock('mattermost-redux/actions/channels', () => ({
    ...jest.requireActual('mattermost-redux/actions/channels'),
    markChannelAsRead: jest.fn(() => ({type: ''})),
    leaveChannel: jest.fn(() => ({type: ''})),
    getChannel: jest.fn(() => ({
        type: 'RECEIVED_CHANNEL',
        data: {team_id: 'teamid1', id: 'non-existing-channelid', name: 'non-existing-channel', display_name: 'Channel 1', type: 'O'},
    })),
}));

jest.mock('actions/views/rhs', () => ({
    ...jest.requireActual('actions/views/rhs'),
    closeRightHandSide: jest.fn(() => ({type: ''})),
}));

jest.mock('actions/views/threads', () => ({
    ...jest.requireActual('actions/views/threads'),
    markThreadAsRead: jest.fn(() => ({type: ''})),
}));

jest.mock('mattermost-redux/actions/posts');

jest.mock('mattermost-redux/actions/render_permissions', () => ({
    ...jest.requireActual('mattermost-redux/actions/render_permissions'),
    ensureDmGmDecisionsWith: jest.fn(() => ({type: ''})),
}));

jest.mock('actions/channel_actions', () => ({
    ...jest.requireActual('actions/channel_actions'),
    openDirectChannelToUserId: jest.fn(() => ({type: '', data: {}})),
}));

jest.mock('selectors/local_storage', () => ({
    getLastViewedChannelName: () => 'channel1',
}));

jest.mock('mattermost-redux/selectors/entities/utils', () => ({
    makeAddLastViewAtToProfiles: () => jest.fn().mockReturnValue([]),
}));

function makePostList(postList: DeepPartial<PostList>): PostList {
    return postList as PostList;
}

describe('channel view actions', () => {
    const channel1 = {id: 'channelid1', name: 'channel1', display_name: 'Channel 1', type: 'O', team_id: 'teamid1'} as Channel;
    const townsquare = {id: 'channelid2', name: General.DEFAULT_CHANNEL, display_name: 'Town Square', type: 'O', team_id: 'teamid1'} as Channel;
    const gmChannel = {id: 'gmchannelid', name: 'gmchannel', display_name: 'GM Channel 1', type: 'G'} as Channel;
    const team1 = {id: 'teamid1', name: 'team1'};

    const initialState = {
        entities: {
            users: {
                currentUserId: 'userid1',
                profiles: {userid1: {id: 'userid1', username: 'username1', roles: 'system_user'}, userid2: {id: 'userid2', username: 'username2', roles: 'system_user'}},
                profilesInChannel: {},
            },
            teams: {
                currentTeamId: 'teamid1',
                myMembers: {teamId1: {}},
                teams: {teamid1: team1},
            },
            channels: {
                currentChannelId: 'channelid1',
                channels: {channelid1: channel1, channelid2: townsquare, gmchannelid: gmChannel},
                manuallyUnread: {},
                myMembers: {
                    gmchannelid: {channel_id: 'gmchannelid', user_id: 'userid1'},
                    channelid1: {channel_id: 'channelid1', user_id: 'userid1'},
                    townsquare: {channel_id: 'townsquare', user_id: 'userid1'},
                },
                channelsInTeam: {
                    [team1.id]: [channel1.id, townsquare.id],
                },
            },
            general: {
                config: {
                    EnableJoinLeaveMessageByDefault: 'true',
                },
                serverVersion: '5.12.0',
            },
            roles: {
                roles: {
                    system_user: {permissions: ['join_public_channels']},
                },
            },
            preferences: {
                myPreferences: {},
            },
            posts: {
                postsInChannel: {},
                posts: {},
            },
            channelCategories: {
                byId: {},
            },
        },
        views: {
            channel: {
                loadingPosts: {},
                postVisibility: {current_channel_id: 60},
            },
            rhs: {
                selectedPostId: '',
            },
            threads: {},
        },
    } as unknown as GlobalState;

    let store = mockStore(initialState);

    beforeEach(() => {
        store = mockStore(initialState);
    });

    describe('switchToChannel', () => {
        test('switch to public channel', () => {
            store.dispatch(Actions.switchToChannel(channel1));
            expect(getHistory().push).toHaveBeenCalledWith(`/${team1.name}/channels/${channel1.name}`);
        });

        test('switch to gm channel', async () => {
            await store.dispatch(Actions.switchToChannel(gmChannel));
            expect(getHistory().push).toHaveBeenCalledWith(`/${team1.name}/channels/${gmChannel.name}`);
        });

        describe('for a person', () => {
            const dm = {id: 'dmchannelid', name: 'userid1__userid2', type: General.DM_CHANNEL, team_id: ''} as Channel;
            const person = {id: 'userid2', name: 'username2', userId: 'userid2', type: General.DM_CHANNEL} as Channel & {userId: string};
            const bot = {id: 'botid', name: 'botname', userId: 'botid', type: General.DM_CHANNEL} as Channel & {userId: string};

            const decision = (allowed: boolean) => ({allowed, evaluated: true, generation: 1});
            type StoreOptions = {flag?: boolean; startAllowed?: boolean; readAllowed?: boolean; hasDm?: boolean; dependsOnOthers?: boolean; allowedWithPerson?: boolean; readableWithPerson?: boolean};
            const makeStore = ({flag = true, startAllowed = true, readAllowed = true, hasDm = false, dependsOnOthers = false, allowedWithPerson, readableWithPerson}: StoreOptions = {}) => mockStore(mergeObjects(initialState, {
                entities: {
                    users: {profiles: {botid: {id: 'botid', username: 'botname', is_bot: true, roles: 'system_user'}}},
                    channels: {
                        channels: hasDm ? {[dm.id]: dm} : {},
                        channelsInTeam: {'': new Set(hasDm ? [dm.id] : [])},
                    },
                    general: {config: {FeatureFlagPermissionPolicies: String(flag)}},
                    renderPermissions: {byResource: {permission: {
                        '': {
                            dm_gm_start: {...decision(startAllowed), depends_on_other_users: dependsOnOthers},
                            dm_gm_read_access: {...decision(readAllowed), depends_on_other_users: dependsOnOthers},
                        },
                        'users:userid2': {
                            ...(allowedWithPerson === undefined ? {} : {dm_gm_start: decision(allowedWithPerson)}),
                            ...(readableWithPerson === undefined ? {} : {dm_gm_read_access: decision(readableWithPerson)}),
                        },
                    }}},
                },
            }));

            beforeEach(() => {
                jest.mocked(openDirectChannelToUserId).mockClear();
                jest.mocked(ensureDmGmDecisionsWith).mockClear();
                jest.mocked(getHistory().push).mockClear();
            });

            test.each([
                ['person', person],
                ['bot', bot],
            ])('should refuse a %s without a DM while starting is denied', async (_, row) => {
                const result = await makeStore({startAllowed: false}).dispatch(Actions.switchToChannel(row));

                expect(result).toEqual({error: START_DENIED_ERROR});
                expect(openDirectChannelToUserId).not.toHaveBeenCalled();
                expect(getHistory().push).not.toHaveBeenCalled();
            });

            test('should open an existing DM the user can read while starting is denied', async () => {
                const result = await makeStore({startAllowed: false, hasDm: true}).dispatch(Actions.switchToChannel(person));

                expect(result).toEqual({data: true});
                expect(openDirectChannelToUserId).toHaveBeenCalledWith('userid2');
                expect(getHistory().push).toHaveBeenCalledWith(`/${team1.name}/messages/@username2`);
            });

            test('should refuse an existing DM while Read is denied', async () => {
                const result = await makeStore({readAllowed: false, hasDm: true}).dispatch(Actions.switchToChannel(person));

                expect(result).toEqual({error: START_DENIED_ERROR});
                expect(openDirectChannelToUserId).not.toHaveBeenCalled();
            });

            test('should ask whether rules about the person allow starting and reading', async () => {
                await makeStore({dependsOnOthers: true}).dispatch(Actions.switchToChannel(person));

                expect(ensureDmGmDecisionsWith).toHaveBeenCalledWith(['dm_gm_start', 'dm_gm_read_access'], {other_user_ids: ['userid2']});
            });

            test('should refuse a person a rule about them denies, saying it is about them', async () => {
                const result = await makeStore({dependsOnOthers: true, allowedWithPerson: false}).dispatch(Actions.switchToChannel(person));

                expect(result).toEqual({error: START_DENIED_FOR_USERS_ERROR});
                expect(openDirectChannelToUserId).not.toHaveBeenCalled();
                expect(getHistory().push).not.toHaveBeenCalled();
            });

            test('should ask only about reading for an existing DM', async () => {
                const result = await makeStore({dependsOnOthers: true, hasDm: true}).dispatch(Actions.switchToChannel(person));

                expect(result).toEqual({data: true});
                expect(ensureDmGmDecisionsWith).toHaveBeenCalledWith(['dm_gm_read_access'], {other_user_ids: ['userid2']});
            });

            test('should refuse an existing DM a Read rule about the person denies', async () => {
                const result = await makeStore({dependsOnOthers: true, hasDm: true, readableWithPerson: false}).dispatch(Actions.switchToChannel(person));

                expect(result).toEqual({error: START_DENIED_FOR_USERS_ERROR});
                expect(openDirectChannelToUserId).not.toHaveBeenCalled();
            });

            test('should refuse starting a DM a Read rule about the person denies', async () => {
                const result = await makeStore({dependsOnOthers: true, readableWithPerson: false}).dispatch(Actions.switchToChannel(person));

                expect(result).toEqual({error: START_DENIED_FOR_USERS_ERROR});
                expect(openDirectChannelToUserId).not.toHaveBeenCalled();
            });

            test.each([
                ['the flag is off', {flag: false, startAllowed: false}],
                ['starting is allowed', {}],
            ])('should open the DM as before when %s', async (_, options) => {
                const result = await makeStore(options).dispatch(Actions.switchToChannel(person));

                expect(result).toEqual({data: true});
                expect(openDirectChannelToUserId).toHaveBeenCalledWith('userid2');
                expect(getHistory().push).toHaveBeenCalledWith(`/${team1.name}/messages/@username2`);
            });
        });
    });

    describe('loadIfNecessaryAndSwitchToChannelById', () => {
        test('existing channel', () => {
            store.dispatch(Actions.loadIfNecessaryAndSwitchToChannelById(channel1.id));
            expect(getHistory().push).toHaveBeenCalledWith(`/${team1.name}/channels/${channel1.name}`);
        });

        test('non-existing channel', async () => {
            await store.dispatch(Actions.loadIfNecessaryAndSwitchToChannelById('non-existing-channelid'));
            expect(getChannel).toHaveBeenCalledWith('non-existing-channelid');
            expect(getHistory().push).toHaveBeenCalledWith(`/${team1.name}/channels/non-existing-channel`);
        });
    });

    describe('leaveChannel', () => {
        test('leave a channel successfully', async () => {
            await store.dispatch(Actions.leaveChannel('channelid1'));
            expect(getHistory().push).toHaveBeenCalledWith(`/${team1.name}`);
            expect(leaveChannel).toHaveBeenCalledWith('channelid1');
            expect(closeRightHandSide).not.toHaveBeenCalled();
        });
        test('leave a channel successfully with a thread open', async () => {
            store = mockStore({
                ...initialState,
                views: {
                    ...initialState.views,
                    rhs: {
                        selectedPostId: '1',
                    },
                },
            });
            await store.dispatch(Actions.leaveChannel('channelid1'));
            expect(getHistory().push).toHaveBeenCalledWith(`/${team1.name}`);
            expect(leaveChannel).toHaveBeenCalledWith('channelid1');
            expect(closeRightHandSide).toHaveBeenCalled();
        });
        test('leave the last channel successfully', async () => {
            store = mockStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    channels: {
                        ...initialState.entities,
                        myMembers: {
                            channelid1: {channel_id: 'channelid1', user_id: 'userid1'},
                        },
                    },
                },
            } as unknown as GlobalState);

            await store.dispatch(Actions.leaveChannel('channelid1'));
            expect(getHistory().push).toHaveBeenCalledWith('/');
            expect(leaveChannel).toHaveBeenCalledWith('channelid1');
        });
    });

    describe('goToLastViewedChannel', () => {
        test('should switch to town square if last viewed channel is current channel', async () => {
            await store.dispatch(Actions.goToLastViewedChannel());
            expect(getHistory().push).toHaveBeenCalledWith(`/${team1.name}/channels/${General.DEFAULT_CHANNEL}`);
        });
    });

    describe('loadLatestPosts', () => {
        test('should call getPosts and return the results', async () => {
            const posts = makePostList({posts: {}, order: []});

            jest.mocked(PostActions.getPosts).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadLatestPosts('channel')) as {data: PostList; atLatestMessage: boolean; atOldestmessage: boolean};

            expect(result.data).toBe(posts);

            expect(PostActions.getPosts).toHaveBeenCalledWith('channel', 0, Posts.POST_CHUNK_SIZE / 2);
        });

        test('when oldest posts are recived', async () => {
            const posts = makePostList({posts: {}, order: new Array(Posts.POST_CHUNK_SIZE), next_post_id: 'test', prev_post_id: ''});

            jest.mocked(PostActions.getPosts).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadLatestPosts('channel')) as {data: PostList; atLatestMessage: boolean; atOldestmessage: boolean};

            expect(result.atLatestMessage).toBe(false);
            expect(result.atOldestmessage).toBe(true);
        });

        test('when latest posts are received', async () => {
            Date.now = jest.fn().mockReturnValue(12344);

            const posts = makePostList({posts: {}, order: new Array((Posts.POST_CHUNK_SIZE / 2) - 1), next_post_id: '', prev_post_id: 'test'});

            jest.mocked(PostActions.getPosts).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadLatestPosts('channel')) as {data: PostList; atLatestMessage: boolean; atOldestmessage: boolean};

            expect(result.atLatestMessage).toBe(true);
            expect(result.atOldestmessage).toBe(false);

            expect(store.getActions()).toEqual([
                {
                    channelId: 'channel',
                    time: 12344,
                    type: ActionTypes.RECEIVED_POSTS_FOR_CHANNEL_AT_TIME,
                },
            ]);
        });
    });

    describe('loadUnreads', () => {
        test('when there are no posts after and before the response', async () => {
            const posts = makePostList({posts: {}, order: [], next_post_id: '', prev_post_id: ''});

            jest.mocked(PostActions.getPostsUnread).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadUnreads('channel'));

            expect(result).toEqual({atLatestMessage: true, atOldestmessage: true});
            expect(PostActions.getPostsUnread).toHaveBeenCalledWith('channel', true, false, false);
        });

        test('when there are posts before and after the response', async () => {
            const posts = makePostList({
                posts: {},
                order: [
                    ...new Array(Posts.POST_CHUNK_SIZE / 2), // after
                    'post',
                    ...new Array(Posts.POST_CHUNK_SIZE / 2), // before
                ],
                next_post_id: 'test',
                prev_post_id: 'test',
            });

            jest.mocked(PostActions.getPostsUnread).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadUnreads('channel'));
            expect(result).toEqual({atLatestMessage: false, atOldestmessage: false});
            expect(PostActions.getPostsUnread).toHaveBeenCalledWith('channel', true, false, false);
        });

        test('when there are no posts after RECEIVED_POSTS_FOR_CHANNEL_AT_TIME should be dispatched', async () => {
            const posts = makePostList({posts: {}, order: [], next_post_id: '', prev_post_id: ''});
            Date.now = jest.fn().mockReturnValue(12344);

            jest.mocked(PostActions.getPostsUnread).mockReturnValue(async () => ({data: posts}));

            await store.dispatch(Actions.loadUnreads('channel'));

            expect(store.getActions()).toEqual([
                {
                    meta: {batch: true},
                    payload: [
                        {amount: 0, data: 'channel', type: 'INCREASE_POST_VISIBILITY'},
                        {
                            channelId: 'channel',
                            time: 12344,
                            type: 'RECEIVED_POSTS_FOR_CHANNEL_AT_TIME',
                        }],
                    type: 'BATCHING_REDUCER.BATCH',
                },
            ]);
        });

        test('should disptach PREFETCH_POSTS_FOR_CHANNEL status when called with prefetch argument and loadUnreads sucess', async () => {
            const posts = makePostList({posts: {}, order: [], next_post_id: '', prev_post_id: ''});

            jest.mocked(PostActions.getPostsUnread).mockReturnValue(async () => ({data: posts}));

            await store.dispatch(Actions.loadUnreads('channel', true));

            expect(store.getActions()).toEqual([{
                channelId: 'channel',
                status: RequestStatus.STARTED,
                type: 'PREFETCH_POSTS_FOR_CHANNEL',
            },
            {
                meta: {batch: true},
                payload: [
                    {amount: 0, data: 'channel', type: 'INCREASE_POST_VISIBILITY'},
                    {
                        channelId: 'channel',
                        status: RequestStatus.SUCCESS,
                        type: 'PREFETCH_POSTS_FOR_CHANNEL',
                    },
                    {
                        channelId: 'channel',
                        time: 12344,
                        type: 'RECEIVED_POSTS_FOR_CHANNEL_AT_TIME',
                    }],
                type: 'BATCHING_REDUCER.BATCH',
            },
            ]);
        });

        test('should disptach PREFETCH_POSTS_FOR_CHANNEL status when called with prefetch argument and loadUnreads error', async () => {
            jest.mocked(PostActions.getPostsUnread).mockReturnValue(async () => ({error: {}}));

            await store.dispatch(Actions.loadUnreads('channel', true));

            expect(store.getActions()).toEqual([{
                channelId: 'channel',
                status: RequestStatus.STARTED,
                type: 'PREFETCH_POSTS_FOR_CHANNEL',
            },
            {
                channelId: 'channel',
                status: RequestStatus.FAILURE,
                type: 'PREFETCH_POSTS_FOR_CHANNEL',
            },
            ]);
        });
    });

    describe('loadPostsAround', () => {
        test('should call getPostsAround and return the results', async () => {
            const posts = makePostList({posts: {}, order: [], next_post_id: '', prev_post_id: ''});

            jest.mocked(PostActions.getPostsAround).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadPostsAround('channel', 'post'));

            expect(result).toEqual({atLatestMessage: true, atOldestmessage: true});

            expect(PostActions.getPostsAround).toHaveBeenCalledWith('channel', 'post', Posts.POST_CHUNK_SIZE / 2);
        });

        test('when there are posts before and after reponse posts chunk', async () => {
            const posts = makePostList({
                posts: {},
                order: [
                    ...new Array(Posts.POST_CHUNK_SIZE / 2), // after
                    'post',
                    ...new Array(Posts.POST_CHUNK_SIZE / 2), // before
                ],
                next_post_id: 'test',
                prev_post_id: 'test',
            });

            jest.mocked(PostActions.getPostsAround).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadPostsAround('channel', 'post'));

            expect(result).toEqual({atLatestMessage: false, atOldestmessage: false});
        });

        test('when there are posts before the reponse posts chunk', async () => {
            const posts = makePostList({
                posts: {},
                order: [
                    ...new Array(Posts.POST_CHUNK_SIZE / 2), // after
                    'post',
                    ...new Array((Posts.POST_CHUNK_SIZE / 2) - 1), // before
                ],
                next_post_id: '',
                prev_post_id: 'test',
            });

            jest.mocked(PostActions.getPostsAround).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadPostsAround('channel', 'post'));

            expect(result).toEqual({atLatestMessage: true, atOldestmessage: false});
        });

        test('when there are posts before the reponse posts chunk', async () => {
            const posts = makePostList({
                posts: {},
                order: [
                    ...new Array((Posts.POST_CHUNK_SIZE / 2) - 1), // after
                    'post',
                    ...new Array(Posts.POST_CHUNK_SIZE / 2), // before
                ],
                next_post_id: 'test',
                prev_post_id: '',
            });

            jest.mocked(PostActions.getPostsAround).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadPostsAround('channel', 'post'));

            expect(result).toEqual({atLatestMessage: false, atOldestmessage: true});
        });

        test('when there are no posts before and after the posts chunk', async () => {
            const posts = makePostList({
                posts: {},
                order: [
                    ...new Array((Posts.POST_CHUNK_SIZE / 2) - 1), // after
                    'post',
                    ...new Array((Posts.POST_CHUNK_SIZE / 2) - 1), // before
                ],
                next_post_id: '',
                prev_post_id: '',
            });

            jest.mocked(PostActions.getPostsAround).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadPostsAround('channel', 'post'));

            expect(result).toEqual({atLatestMessage: true, atOldestmessage: true});
        });
    });

    describe('increasePostVisibility', () => {
        test('should dispatch the correct actions', async () => {
            const posts = makePostList({
                posts: {},
                order: new Array(7),
                prev_post_id: '',
                next_post_id: '',
            });

            jest.mocked(PostActions.getPostsBefore).mockReturnValue(async () => ({data: posts}));

            await store.dispatch(Actions.loadPosts({channelId: 'current_channel_id', postId: 'oldest_post_id', type: PostRequestTypes.BEFORE_ID} as Actions.LoadPostsParameters));

            expect(store.getActions()).toEqual([
                {channelId: 'current_channel_id', data: true, type: 'LOADING_POSTS'},
                {
                    meta: {batch: true},
                    payload: [
                        {channelId: 'current_channel_id', data: false, type: 'LOADING_POSTS'},
                        {amount: 7, data: 'current_channel_id', type: 'INCREASE_POST_VISIBILITY'},
                    ],
                    type: 'BATCHING_REDUCER.BATCH',
                },
            ]);
        });

        test('should increase post visibility when receiving posts', async () => {
            Date.now = jest.fn().mockReturnValue(12344);

            const channelId = 'channel1';
            const posts = makePostList({
                posts: {},
                order: new Array(7),
            });

            jest.mocked(PostActions.getPostsBefore).mockReturnValue(async () => ({data: posts}));

            await store.dispatch(Actions.loadPosts({channelId, postId: 'oldest_post_id', type: PostRequestTypes.BEFORE_ID} as Actions.LoadPostsParameters));

            expect(store.getActions()).toContainEqual({
                meta: {batch: true},
                payload: [
                    {
                        type: ActionTypes.LOADING_POSTS,
                        channelId,
                        data: false,
                    },
                    {
                        type: ActionTypes.INCREASE_POST_VISIBILITY,
                        amount: posts.order.length,
                        data: channelId,
                    },
                ],
                type: 'BATCHING_REDUCER.BATCH',
            });
        });

        test('should return more to load when enough posts are received', async () => {
            const channelId = 'channel1';
            const posts = makePostList({
                posts: {},
                order: new Array(Posts.POST_CHUNK_SIZE / 2),
                prev_post_id: 'saasdsd',
            });

            jest.mocked(PostActions.getPostsBefore).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadPosts({channelId, postId: 'oldest_post_id', type: PostRequestTypes.BEFORE_ID} as Actions.LoadPostsParameters));

            expect(result).toEqual({
                moreToLoad: true,
            });
        });

        test('should not return more to load when not enough posts are received', async () => {
            const channelId = 'channel1';
            const posts = makePostList({
                posts: {},
                order: new Array((Posts.POST_CHUNK_SIZE / 2) - 1),
                prev_post_id: '',
            });

            jest.mocked(PostActions.getPostsBefore).mockReturnValue(async () => ({data: posts}));

            const result = await store.dispatch(Actions.loadPosts({channelId, postId: 'oldest_post_id', type: PostRequestTypes.BEFORE_ID} as Actions.LoadPostsParameters));

            expect(result).toEqual({
                moreToLoad: false,
            });
        });

        test('should return error from getPostsBefore', async () => {
            const channelId = 'channel1';
            const error = {message: 'something went wrong'};

            jest.mocked(PostActions.getPostsBefore).mockReturnValue(async () => ({error}));

            const result = await store.dispatch(Actions.loadPosts({channelId, postId: 'oldest_post_id', type: PostRequestTypes.BEFORE_ID} as Actions.LoadPostsParameters));

            expect(result).toEqual({
                error,
                moreToLoad: true,
            });
        });
    });

    describe('syncPostsInChannel', () => {
        test('should call getPostsSince with since argument time as last discconet was earlier than lastGetPosts', async () => {
            const channelId = 'channel1';
            jest.mocked(PostActions.getPostsSince).mockReturnValue(async () => ({data: [] as unknown as PostList}));

            store = mockStore({
                ...initialState,
                views: {
                    ...initialState.views,
                    channel: {
                        ...initialState.views.channel,
                        lastGetPosts: {
                            [channelId]: 12345,
                        },
                    },
                },
                websocket: {
                    lastDisconnectAt: 12344,
                },
            });

            await store.dispatch(Actions.syncPostsInChannel(channelId, 12350));
            expect(PostActions.getPostsSince).toHaveBeenCalledWith(channelId, 12350, true, false, false);
        });

        test('should call getPostsSince with lastDisconnect time as last discconet was later than lastGetPosts', async () => {
            const channelId = 'channel1';
            jest.mocked(PostActions.getPostsSince).mockReturnValue(async () => ({data: [] as unknown as PostList}));

            store = mockStore({
                ...initialState,
                views: {
                    ...initialState.views,
                    channel: {
                        ...initialState.views.channel,
                        lastGetPosts: {
                            [channelId]: 12343,
                        },
                    },
                },
                websocket: {
                    lastDisconnectAt: 12344,
                },
            });

            await store.dispatch(Actions.syncPostsInChannel(channelId, 12355));
            expect(PostActions.getPostsSince).toHaveBeenCalledWith(channelId, 12343, true, false, false);
        });
    });

    describe('markAsReadOnFocus', () => {
        test('should mark channel as read when channel is not manually unread', async () => {
            store = mockStore(initialState);

            await store.dispatch(Actions.markAsReadOnFocus());

            expect(markChannelAsRead).toHaveBeenCalledWith(channel1.id);
        });

        test('should not mark channel as read when channel is manually unread', async () => {
            store = mockStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    channels: {
                        ...initialState.entities.channels,
                        manuallyUnread: {
                            [channel1.id]: true,
                        },
                    },
                },
            });

            await store.dispatch(Actions.markAsReadOnFocus());

            expect(markChannelAsRead).not.toHaveBeenCalled();
        });

        test('should dispatch markThreadAsRead when threads are selected', async () => {
            store = mockStore({
                ...initialState,
                views: {
                    ...initialState.views,
                    rhs: {
                        ...initialState.views.rhs,
                        selectedPostId: 'post_id',
                    },
                    threads: {
                        ...initialState.views.threads,
                        selectedThreadIdInTeam: {
                            teamid1: 'thread_id',
                        },
                    },
                },
            });

            await store.dispatch(Actions.markAsReadOnFocus());

            expect(markThreadAsRead).toHaveBeenCalledTimes(2);
            expect(markThreadAsRead).toHaveBeenCalledWith('thread_id');
            expect(markThreadAsRead).toHaveBeenCalledWith('post_id');
        });

        test('should match actions for PREFETCH_POSTS_FOR_CHANNEL when prefetch argument and getPostsSince sucess', async () => {
            const channelId = 'channel1';
            jest.mocked(PostActions.getPostsSince).mockReturnValue(async () => ({data: [] as unknown as PostList}));

            store = mockStore({
                ...initialState,
                views: {
                    ...initialState.views,
                    channel: {
                        ...initialState.views.channel,
                        lastGetPosts: {
                            [channelId]: 12345,
                        },
                    },
                },
                websocket: {
                    lastDisconnectAt: 12344,
                },
            });

            await store.dispatch(Actions.syncPostsInChannel(channelId, 12350, true));

            expect(store.getActions()).toEqual([{
                channelId: 'channel1',
                status: RequestStatus.STARTED,
                type: 'PREFETCH_POSTS_FOR_CHANNEL',
            },
            {
                meta: {batch: true},
                payload: [{
                    channelId: 'channel1',
                    time: 12344,
                    type: 'RECEIVED_POSTS_FOR_CHANNEL_AT_TIME',
                }, {
                    channelId: 'channel1',
                    status: RequestStatus.SUCCESS,
                    type: 'PREFETCH_POSTS_FOR_CHANNEL',
                }],
                type: 'BATCHING_REDUCER.BATCH',
            },
            ]);
        });

        test('should match actions for PREFETCH_POSTS_FOR_CHANNEL when prefetch argument and getPostsSince failure', async () => {
            const channelId = 'channel1';
            jest.mocked(PostActions.getPostsSince).mockReturnValue(async () => ({error: {}}));

            store = mockStore({
                ...initialState,
                views: {
                    ...initialState.views,
                    channel: {
                        ...initialState.views.channel,
                        lastGetPosts: {
                            [channelId]: 12345,
                        },
                    },
                },
                websocket: {
                    lastDisconnectAt: 12344,
                },
            });

            await store.dispatch(Actions.syncPostsInChannel(channelId, 12350, true));

            expect(store.getActions()).toEqual([{
                channelId: 'channel1',
                status: RequestStatus.STARTED,
                type: 'PREFETCH_POSTS_FOR_CHANNEL',
            },
            {
                meta: {batch: true},
                payload: [{
                    channelId: 'channel1',
                    status: RequestStatus.FAILURE,
                    type: 'PREFETCH_POSTS_FOR_CHANNEL',
                }],
                type: 'BATCHING_REDUCER.BATCH',
            },
            ]);
        });
    });

    describe('updateToastStatus', () => {
        test('should disptach updateToastStatus action with the true as argument', async () => {
            await store.dispatch(Actions.updateToastStatus(true));

            expect(store.getActions()).toEqual([{
                data: true,
                type: 'UPDATE_TOAST_STATUS',
            }]);
        });
    });

    describe('prefetchChannelPosts', () => {
        test('should call for loadUnreads if there are no posts in channel', async () => {
            await store.dispatch(Actions.prefetchChannelPosts('channelid1'));
            expect(PostActions.getPostsUnread).toHaveBeenCalledWith('channelid1', true, false, true);
        });

        test('should call for syncPostsInChannel if there are posts in channel', async () => {
            store = mockStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    posts: {
                        ...initialState.entities.posts,
                        postsInChannel: {
                            channelid1: [{order: ['postId'], recent: true}],
                        },
                        posts: {
                            postId: {create_at: 1234},
                        },
                    },
                },
                views: {
                    ...initialState.views,
                    channel: {
                        ...initialState.views.channel,
                        lastGetPosts: {
                            channelid1: 12345,
                        },
                    },
                },
                websocket: {
                    lastDisconnectAt: 12344,
                },
            });

            await store.dispatch(Actions.prefetchChannelPosts('channelid1'));
            expect(PostActions.getPostsSince).toHaveBeenCalledWith('channelid1', 1234, true, false, true);
        });

        test('should not call for getPostsUnread and not syncPostsInChannel if there are posts but not recent chunk', async () => {
            store = mockStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    posts: {
                        ...initialState.entities.posts,
                        postsInChannel: {
                            channelid1: [{order: ['postId'], recent: false}],
                        },
                        posts: {
                            postId: {create_at: 1234},
                        },
                    },
                },
                views: {
                    ...initialState.views,
                    channel: {
                        ...initialState.views.channel,
                        lastGetPosts: {
                            channelid1: 12345,
                        },
                    },
                },
                websocket: {
                    lastDisconnectAt: 12344,
                },
            });

            await store.dispatch(Actions.prefetchChannelPosts('channelid1'));
            expect(PostActions.getPostsUnread).toHaveBeenCalledWith('channelid1', true, false, true);
            expect(PostActions.getPostsSince).not.toHaveBeenCalled();
        });

        test('should call for loadUnreads after a delay', async () => {
            jest.useFakeTimers();
            const posts = makePostList({posts: {}, order: [], next_post_id: '', prev_post_id: ''});
            jest.mocked(PostActions.getPostsUnread).mockReturnValue(async () => ({data: posts}));
            store.dispatch(Actions.prefetchChannelPosts('channelid1', 500));
            expect(PostActions.getPostsUnread).not.toHaveBeenCalled();
            jest.runOnlyPendingTimers();
            await Promise.resolve();
            expect(PostActions.getPostsUnread).toHaveBeenCalledWith('channelid1', true, false, true);
        });
    });

    describe('autocompleteUsersInChannel', () => {
        test('should return empty arrays if the key is missing in reponse', async () => {
            jest.mocked(UserActions.autocompleteUsers).mockReturnValue(async () => ({data: {} as UserAutocomplete}));
            const response = await store.dispatch(Actions.autocompleteUsersInChannel('test', 'channelid1'));
            expect(response).toStrictEqual({data: {out_of_channel: [], users: []}});
        });
    });
});
