// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import cloneDeep from 'lodash/cloneDeep';
import nock from 'nock';
import type {IntlShape} from 'react-intl';
import type {AnyAction} from 'redux';

import type {WebSocketMessage, WebSocketMessages} from '@mattermost/client';
import {WebSocketClient, WebSocketEvents} from '@mattermost/client';
import {
    ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS,
    ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS,
    ACCESS_CONTROL_ACTION_CHANNEL_WRITE_ACCESS,
    ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS,
    ACCESS_CONTROL_ACTION_DOWNLOAD_FILE,
    ACCESS_CONTROL_ACTION_UPLOAD_FILE,
} from '@mattermost/types/access_control';
import type {ChannelType} from '@mattermost/types/channels';
import type {Job, JobStatus} from '@mattermost/types/jobs';
import type {Post} from '@mattermost/types/posts';
import type {DeepPartial} from '@mattermost/types/utilities';

import {ChannelTypes, CloudTypes, GeneralTypes, JobTypes, PostTypes, RenderPermissionTypes, TeamTypes} from 'mattermost-redux/action_types';
import {fetchMyCategories} from 'mattermost-redux/actions/channel_categories';
import {fetchAllMyChannelMembers, getChannelMember} from 'mattermost-redux/actions/channels';
import {getClientConfig, getCustomProfileAttributeFields} from 'mattermost-redux/actions/general';
import {getGroup} from 'mattermost-redux/actions/groups';
import {
    getPosts,
    getPostThreads,
    getPostsAround,
    receivedNewPost,
} from 'mattermost-redux/actions/posts';
import {fetchSystemPropertyValues} from 'mattermost-redux/actions/properties';
import {fetchChannelRemotes} from 'mattermost-redux/actions/shared_channels';
import {batchFetchStatusesProfilesGroupsFromPosts} from 'mattermost-redux/actions/status_profile_polling';
import {getCountsAndThreadsSince} from 'mattermost-redux/actions/threads';
import {getUser} from 'mattermost-redux/actions/users';
import {Client4} from 'mattermost-redux/client';
import {getCustomProfileAttributes} from 'mattermost-redux/selectors/entities/general';
import {getStatusForUserId, getUser as stateUser} from 'mattermost-redux/selectors/entities/users';

import {reconcileChannelReadAccess, reconcileChannelReadAccessWithJitter} from 'actions/channel_read_access';
import {fetchDmGmAccess} from 'actions/dm_gm_access';
import {handleNewPost} from 'actions/post_actions';
import {syncPostsInChannel} from 'actions/views/channel';
import {closeRightHandSide} from 'actions/views/rhs';
import realConfigureStore from 'store';
import store from 'stores/redux_store';

import {invalidateAccessControlAttributesCache} from 'components/common/hooks/useAccessControlAttributes';

import webSocketClient from 'client/web_websocket_client';
import mergeObjects from 'packages/mattermost-redux/test/merge_objects';
import {defaultIntl} from 'tests/helpers/intl-test-helper';
import configureStore from 'tests/test_store';
import {getHistory} from 'utils/browser_history';
import Constants, {ActionTypes, ModalIdentifiers, UserStatuses} from 'utils/constants';
import {setIntl} from 'utils/i18n';

import type {GlobalState} from 'types/store';

import {
    close,
    handleChannelUpdatedEvent,
    handleChannelAccessControlUpdatedEvent,
    handleChannelMemberUpdatedEvent,
    handlePermissionPolicyUpdatedEvent,
    handleTeamAccessControlUpdatedEvent,
    handleEvent,
    handleFileUploadRejected,
    handleNewPostEvent,
    handleNewPostEvents,
    handlePluginEnabled,
    handlePluginDisabled,
    handlePostEditEvent,
    handlePostUnreadEvent,
    handleUserAddedEvent,
    handleUserRemovedEvent,
    handleLeaveTeamEvent,
    initialize,
    reconnect,
    handleAppsPluginEnabled,
    handleAppsPluginDisabled,
    handleCloudSubscriptionChanged,
    handleGroupAddedMemberEvent,
    handleStatusChangedEvent,
    handleCustomAttributeValuesUpdated,
    handleCustomAttributesCreated,
    handleCustomAttributesUpdated,
    handleCustomAttributesDeleted,
    handleJobUpdated,
} from './websocket_actions';

// A real client per test, so the connection id a test ends with doesn't leak into the next one.
let mockWebSocketClient = new WebSocketClient();
jest.mock('client/web_websocket_client', () => ({
    __esModule: true,
    get default() {
        return mockWebSocketClient;
    },
}));

jest.mock('mattermost-redux/actions/posts', () => ({
    ...jest.requireActual('mattermost-redux/actions/posts'),
    getPosts: jest.fn(() => ({type: 'GET_POSTS'})),
    getPostThreads: jest.fn(() => ({type: 'GET_THREADS_FOR_POSTS'})),
    getPostsAround: jest.fn(() => ({type: 'GET_POSTS_AROUND'})),
    getMentionsAndStatusesForPosts: jest.fn(),
    resetReloadPostsInChannel: jest.fn((channelId) => ({type: 'MOCK_RESET_POSTS', channelId})),
}));

jest.mock('mattermost-redux/actions/channel_categories', () => ({
    ...jest.requireActual('mattermost-redux/actions/channel_categories'),
    fetchMyCategories: jest.fn(),
}));

jest.mock('mattermost-redux/actions/status_profile_polling', () => ({
    ...jest.requireActual('mattermost-redux/actions/status_profile_polling'),
    batchFetchStatusesProfilesGroupsFromPosts: jest.fn(() => ({type: ''})),
}));

jest.mock('mattermost-redux/actions/properties', () => ({
    ...jest.requireActual('mattermost-redux/actions/properties'),
    fetchSystemPropertyValues: jest.fn(() => ({type: 'MOCK_FETCH_SYSTEM_PROPERTY_VALUES'})),
}));

jest.mock('mattermost-redux/actions/general', () => ({
    ...jest.requireActual('mattermost-redux/actions/general'),
    getClientConfig: jest.fn(() => ({type: 'MOCK_GET_CLIENT_CONFIG'})),
    getCustomProfileAttributeFields: jest.fn(() => ({type: 'CUSTOM_PROFILE_ATTRIBUTE_FIELDS_RECEIVED'})),
}));

jest.mock('mattermost-redux/actions/threads', () => ({
    ...jest.requireActual('mattermost-redux/actions/threads'),
    getCountsAndThreadsSince: jest.fn(() => ({type: 'MOCK_GET_COUNTS_AND_THREADS_SINCE'})),
}));

jest.mock('mattermost-redux/actions/groups', () => ({
    ...jest.requireActual('mattermost-redux/actions/groups'),
    getGroup: jest.fn(() => ({type: 'RECEIVED_GROUP'})),
}));

jest.mock('mattermost-redux/actions/users', () => ({
    getMissingProfilesByIds: jest.fn(() => ({type: 'GET_MISSING_PROFILES_BY_IDS'})),
    getStatusesByIds: jest.fn(() => ({type: 'GET_STATUSES_BY_IDS'})),
    getUser: jest.fn(() => ({type: 'GET_STATUSES_BY_IDS'})),
}));

jest.mock('mattermost-redux/actions/channels', () => ({
    getChannelStats: jest.fn(() => ({type: 'GET_CHANNEL_STATS'})),
    getChannelMember: jest.fn(() => ({type: 'GET_CHANNEL_MEMBER'})),
    fetchAllMyChannelMembers: jest.fn(() => ({type: 'FETCH_ALL_MY_CHANNEL_MEMBERS'})),
}));

// The reconciliation itself is covered by channel_read_access.test.ts; here only the
// delegation matters, so each entry point stands in as a single recognisable action.
jest.mock('actions/channel_read_access', () => ({
    reconcileChannelReadAccess: jest.fn(() => ({type: 'MOCK_RECONCILE_CHANNEL_READ_ACCESS'})),
    reconcileChannelReadAccessWithJitter: jest.fn(() => ({type: 'MOCK_RECONCILE_CHANNEL_READ_ACCESS_WITH_JITTER'})),
}));

jest.mock('actions/dm_gm_access', () => ({
    fetchDmGmAccess: jest.fn(() => ({type: 'MOCK_FETCH_DM_GM_ACCESS'})),
}));

jest.mock('actions/post_actions', () => ({
    ...jest.requireActual('actions/post_actions'),
    handleNewPost: jest.fn(() => ({type: 'HANDLE_NEW_POST'})),
}));

jest.mock('actions/user_actions', () => ({
    ...jest.requireActual('actions/user_actions'),
    loadProfilesForSidebar: jest.fn(),
}));

jest.mock('actions/global_actions', () => ({
    ...jest.requireActual('actions/global_actions'),
    redirectUserToDefaultTeam: jest.fn(),
}));

jest.mock('actions/views/channel', () => ({
    ...jest.requireActual('actions/views/channel'),
    syncPostsInChannel: jest.fn(),
    loadUnreads: jest.fn((channelId) => ({type: 'MOCK_LOAD_UNREADS', channelId})),
}));

jest.mock('plugins', () => ({
    ...jest.requireActual('plugins'),
    loadPluginsIfNecessary: jest.fn(() => Promise.resolve()),
}));

jest.mock('components/common/hooks/useAccessControlAttributes', () => ({
    EntityType: {Channel: 'channel'},
    invalidateAccessControlAttributesCache: jest.fn(),
}));

jest.mock('mattermost-redux/actions/shared_channels', () => ({
    fetchChannelRemotes: jest.fn((channelId, forceRefresh) => ({
        type: 'MOCK_FETCH_CHANNEL_REMOTES',
        channelId,
        forceRefresh,
    })),
}));

let mockState = {
    entities: {
        apps: {
            enablePlugin: false,
        },
        users: {
            currentUserId: 'currentUserId',
            profiles: {
                currentUserId: {
                    id: 'currentUserId',
                    roles: 'system_guest',
                },
                user: {
                    id: 'user',
                    roles: 'system_guest',
                },
            },
            statuses: {
                user: 'away',
            },
        },
        roles: {
            roles: {
                system_guest: {
                    permissions: ['view_members'],
                },
            },
        },
        general: {
            config: {
                PluginsEnabled: 'true',
            },
        },
        groups: {
            syncables: {},
            groups: {
                'group-1': {
                    id: 'group-1',
                    name: 'group1',
                    display_name: 'Group 1',
                    member_count: 1,
                    allow_reference: true,
                },
            },
            stats: {},
            myGroups: {},
        },
        channels: {
            currentChannelId: 'otherChannel',
            channels: {
                otherChannel: {
                    id: 'otherChannel',
                    team_id: 'otherTeam',
                },
            },
            channelsInTeam: {
                team: new Set(['channel1', 'channel2']),
            },
            membersInChannel: {
                otherChannel: {},
            },
        },
        preferences: {
            myPreferences: {},
        },
        properties: {
            values: {byTargetId: {}},
        },
        teams: {
            currentTeamId: 'currentTeamId',
            teams: {
                currentTeamId: {
                    id: 'currentTeamId',
                    name: 'test',
                },
            },
        },
        posts: {
            posts: {
                post1: {id: 'post1', channel_id: 'otherChannel', create_at: '12341'},
                post2: {id: 'post2', channel_id: 'otherChannel', create_at: '12342'},
                post3: {id: 'post3', channel_id: 'channel2', create_at: '12343'},
                post4: {id: 'post4', channel_id: 'channel2', create_at: '12344'},
                post5: {id: 'post5', channel_id: 'otherChannel', create_at: '12345'},
            },
            postsInChannel: {
                otherChannel: [{
                    order: ['post5', 'post2', 'post1'],
                    recent: true,
                }],
                channel2: [{
                    order: ['post4', 'post3'],
                    recent: true,
                }],
            },
        },
    },
    views: {
        rhs: {
            selectedChannelId: 'otherChannel',
        },
    },
    websocket: {},
    plugins: {
        components: {
            RightHandSidebarComponent: [],
        },
    },
} as unknown as GlobalState;

jest.mock('stores/redux_store', () => {
    return {
        dispatch: jest.fn(),
        getState: () => mockState,
    };
});

jest.mock('actions/views/rhs', () => ({
    closeRightHandSide: jest.fn(() => {
        return {type: ''};
    }),
}));

// Field-checks a partial message fixture. Omitted fields stay absent rather than
// being defaulted: several handlers branch on whether broadcast is present.
function wsMessage<T extends WebSocketMessage>(msg: DeepPartial<T>): T {
    return msg as unknown as T;
}

describe('handleEvent', () => {
    test('should dispatch channel updated event properly', () => {
        const msg = wsMessage<WebSocketMessages.ChannelUpdated>({event: WebSocketEvents.ChannelUpdated});

        handleEvent(msg);

        expect(store.dispatch).toHaveBeenCalled();
    });
});

describe('handlePostEditEvent', () => {
    beforeEach(() => {
        jest.mocked(store.dispatch).mockClear();
        jest.mocked(getPostsAround).mockClear();
    });

    const buildMsg = (postOverrides: Partial<Post>): WebSocketMessages.PostEdited => {
        const post = JSON.stringify({
            id: 'test',
            create_at: 123,
            update_at: 123,
            user_id: 'user',
            channel_id: '12345',
            root_id: '',
            message: 'asd',
            pending_post_id: '2345',
            metadata: {},
            ...postOverrides,
        });
        return wsMessage<WebSocketMessages.PostEdited>({
            data: {post},
            broadcast: {channel_id: '1234657'},
        });
    };

    test('post edited', async () => {
        const msg = buildMsg({});
        const expectedAction = {
            type: 'RECEIVED_POST',
            data: JSON.parse(msg.data.post),
            features: {crtEnabled: false},
        };

        handlePostEditEvent(msg);
        expect(store.dispatch).toHaveBeenCalledWith(expectedAction);
        expect(getPostsAround).not.toHaveBeenCalled();
    });

    test('restored post within a loaded block range triggers getPostsAround', () => {
        // mockState's otherChannel block contains post5 (create_at 12345 — newest)
        // through post1 (create_at 12341 — oldest). A restored post not in that
        // order but with create_at inside the range should fetch surrounding posts.
        const msg = buildMsg({id: 'restored', channel_id: 'otherChannel', create_at: 12343});

        handlePostEditEvent(msg);

        expect(getPostsAround).toHaveBeenCalledWith('otherChannel', 'restored');
        expect(store.dispatch).toHaveBeenCalledWith({type: 'GET_POSTS_AROUND'});
    });

    test('restored post newer than every loaded block in the current channel triggers getPostsAround', () => {
        const msg = buildMsg({id: 'restored', channel_id: 'otherChannel', create_at: 99999});
        handlePostEditEvent(msg);
        expect(getPostsAround).toHaveBeenCalledWith('otherChannel', 'restored');
    });

    test('restored post newer than every loaded block in a non-current channel does not trigger getPostsAround', () => {
        const msg = buildMsg({id: 'restored', channel_id: 'channel2', create_at: 99999});
        handlePostEditEvent(msg);
        expect(getPostsAround).not.toHaveBeenCalled();
    });

    test('restored post older than every loaded block does not trigger getPostsAround', () => {
        // create_at well below the block's oldest (12341). Inserting here would
        // produce a disjoint block; let the user load it naturally on scroll.
        const msg = buildMsg({id: 'restored', channel_id: 'otherChannel', create_at: 100});

        handlePostEditEvent(msg);

        expect(getPostsAround).not.toHaveBeenCalled();
    });

    test('post already in a block does not trigger getPostsAround', () => {
        // post5 is in mockState's otherChannel order — receivedPost updates the
        // entity in place; no surrounding fetch is needed.
        const msg = buildMsg({id: 'post5', channel_id: 'otherChannel', create_at: 12345});

        handlePostEditEvent(msg);

        expect(getPostsAround).not.toHaveBeenCalled();
    });

    test('edit for an unloaded channel does not trigger getPostsAround', () => {
        const msg = buildMsg({id: 'restored', channel_id: 'channelNotInState', create_at: 12343});

        handlePostEditEvent(msg);

        expect(getPostsAround).not.toHaveBeenCalled();
    });

    test('thread reply does not trigger getPostsAround', () => {
        // Replies live in postsInThread, not postsInChannel — skip this path.
        const msg = buildMsg({id: 'reply', channel_id: 'otherChannel', create_at: 12343, root_id: 'post5'});

        handlePostEditEvent(msg);

        expect(getPostsAround).not.toHaveBeenCalled();
    });
});

describe('handleGroupAddedMemberEvent', () => {
    test('add to group in state', async () => {
        const testStore = configureStore(mockState);
        const msg = wsMessage<WebSocketMessages.GroupMember>({
            data: {
                group_member: '{"group_id":"group-1","user_id":"currentUserId","create_at":1691178673417,"delete_at":0}',
            },
            broadcast: {
                user_id: 'currentUserId',
            },
        });

        testStore.dispatch(handleGroupAddedMemberEvent(msg));
        expect(store.dispatch).toHaveBeenCalledWith({
            meta: {batch: true},
            payload: [
                {
                    type: 'ADD_MY_GROUP',
                    id: 'group-1',
                },
                {
                    data: {
                        create_at: 1691178673417,
                        delete_at: 0,
                        group_id: 'group-1',
                        user_id: 'currentUserId',
                    },
                    id: 'group-1',
                    type: 'RECEIVED_MEMBER_TO_ADD_TO_GROUP',
                },
                {
                    data: [{
                        create_at: 1691178673417,
                        delete_at: 0,
                        group_id: 'group-1',
                        user_id: 'currentUserId',
                    }],
                    id: 'group-1',
                    type: 'RECEIVED_PROFILES_FOR_GROUP',
                },
            ],
            type: 'BATCHING_REDUCER.BATCH',
        });
    });

    test('add to group not in state', async () => {
        const testStore = configureStore(mockState);
        const msg = wsMessage<WebSocketMessages.GroupMember>({
            data: {
                group_member: '{"group_id":"group-2","user_id":"currentUserId","create_at":1691178673417,"delete_at":0}',
            },
            broadcast: {
                user_id: 'currentUserId',
            },
        });

        testStore.dispatch(handleGroupAddedMemberEvent(msg));
        expect(getGroup).toHaveBeenCalled();
        expect(testStore.getActions()).toEqual([{type: 'RECEIVED_GROUP'}]);
    });
});

describe('handlePostUnreadEvent', () => {
    test('post marked as unred', async () => {
        const msgData = {last_viewed_at: 123, msg_count: 40, mention_count: 1};
        const expectedData = {lastViewedAt: 123, msgCount: 40, mentionCount: 1, channelId: 'channel1'};
        const expectedAction = {type: 'POST_UNREAD_SUCCESS', data: expectedData};
        const msg = wsMessage<WebSocketMessages.PostUnread>({
            data: msgData,
            broadcast: {
                channel_id: 'channel1',
            },
        });

        handlePostUnreadEvent(msg);
        expect(store.dispatch).toHaveBeenCalledWith(expectedAction);
    });
});

describe('handleUserAddedEvent', () => {
    const currentChannelId = mockState.entities.channels.currentChannelId;

    // getLicense() must resolve to an object for handleUserAddedEvent, so add one
    // to a local copy of the state rather than mutating the shared mockState.
    const stateWithLicense = {
        ...mockState,
        entities: {
            ...mockState.entities,
            general: {
                ...mockState.entities.general,
                license: {},
            },
        },
    };

    // A state where the added user already has both a loaded profile and a loaded
    // ChannelMembership in the current channel, so nothing needs to be fetched.
    const stateWithLoadedMember = mergeObjects(stateWithLicense, {
        entities: {
            users: {
                profiles: {
                    loadedMember: {id: 'loadedMember', roles: 'system_user'},
                },
            },
            channels: {
                membersInChannel: {
                    [currentChannelId]: {
                        loadedMember: {channel_id: currentChannelId, user_id: 'loadedMember'},
                    },
                },
            },
        },
    });

    test('should load both the profile and the channel membership for a newly synced remote member', async () => {
        const testStore = configureStore(stateWithLicense);
        const msg = wsMessage<WebSocketMessages.UserAddedToChannel>({
            data: {
                user_id: 'remoteUser',
            },
            broadcast: {
                channel_id: currentChannelId,
            },
        });

        await testStore.dispatch(handleUserAddedEvent(msg));

        // Both the profile and the ChannelMembership are required for the member to
        // render in the participant list.
        expect(getUser).toHaveBeenCalledWith('remoteUser');
        expect(getChannelMember).toHaveBeenCalledWith(currentChannelId, 'remoteUser');
    });

    test('should still load the channel membership when the profile is already loaded but the membership is not', async () => {
        // Regression test for MM-67616: a synced remote member whose profile was
        // already loaded (e.g. because they posted) but who has no ChannelMembership
        // was silently dropped from the participant list, because the member list
        // requires the membership relation. The membership must be fetched even when
        // the profile fetch is skipped.
        const testStore = configureStore(stateWithLicense);
        const msg = wsMessage<WebSocketMessages.UserAddedToChannel>({
            data: {
                user_id: 'user',
            },
            broadcast: {
                channel_id: currentChannelId,
            },
        });

        await testStore.dispatch(handleUserAddedEvent(msg));

        expect(getUser).not.toHaveBeenCalled();
        expect(getChannelMember).toHaveBeenCalledWith(currentChannelId, 'user');
    });

    test('should not load the profile or membership when both are already in the store', async () => {
        const testStore = configureStore(stateWithLoadedMember);
        const msg = wsMessage<WebSocketMessages.UserAddedToChannel>({
            data: {
                user_id: 'loadedMember',
            },
            broadcast: {
                channel_id: currentChannelId,
            },
        });

        await testStore.dispatch(handleUserAddedEvent(msg));

        expect(getUser).not.toHaveBeenCalled();
        expect(getChannelMember).not.toHaveBeenCalled();
    });

    test('should not load the profile or membership when the channel is not the current channel', async () => {
        const testStore = configureStore(stateWithLicense);
        const msg = wsMessage<WebSocketMessages.UserAddedToChannel>({
            data: {
                user_id: 'remoteUser',
            },
            broadcast: {
                channel_id: 'someOtherChannel',
            },
        });

        await testStore.dispatch(handleUserAddedEvent(msg));

        expect(getUser).not.toHaveBeenCalled();
        expect(getChannelMember).not.toHaveBeenCalled();
    });
});

describe('handleUserRemovedEvent', () => {
    const currentChannelId = mockState.entities.channels.currentChannelId;
    const currentUserId = mockState.entities.users.currentUserId;

    const otherChannelId = 'yetAnotherChannel';
    const otherUserId1 = 'otherUser1';
    const otherUserId2 = 'otherUser2';

    let redirectUserToDefaultTeam: jest.Mock;
    beforeEach(async () => {
        const globalActions = require('actions/global_actions');
        redirectUserToDefaultTeam = globalActions.redirectUserToDefaultTeam;
        redirectUserToDefaultTeam.mockReset();
    });

    test('should close RHS', () => {
        const msg = wsMessage<WebSocketMessages.UserRemovedFromChannel>({
            data: {
                channel_id: currentChannelId,
            },
            broadcast: {
                user_id: currentUserId,
            },
        });

        handleUserRemovedEvent(msg);
        expect(closeRightHandSide).toHaveBeenCalled();
    });

    test('shouldn\'t remove the team user if the user have view members permissions', () => {
        const expectedAction = {
            meta: {batch: true},
            payload: [
                {type: 'RECEIVED_PROFILE_NOT_IN_TEAM', data: {id: 'otherTeam', user_id: 'guestId'}},
                {type: 'REMOVE_MEMBER_FROM_TEAM', data: {team_id: 'otherTeam', user_id: 'guestId'}},
            ],
            type: 'BATCHING_REDUCER.BATCH',
        };
        const msg = wsMessage<WebSocketMessages.UserRemovedFromChannel>({
            data: {
                channel_id: currentChannelId,
            },
            broadcast: {
                user_id: 'guestId',
            },
        });

        handleUserRemovedEvent(msg);
        expect(store.dispatch).not.toHaveBeenCalledWith(expectedAction);
    });

    test('should remove the team user if the user doesn\'t have view members permissions', () => {
        const expectedAction = {
            meta: {batch: true},
            payload: [
                {type: 'RECEIVED_PROFILE_NOT_IN_TEAM', data: {id: 'otherTeam', user_id: 'guestId'}},
                {type: 'REMOVE_MEMBER_FROM_TEAM', data: {team_id: 'otherTeam', user_id: 'guestId'}},
            ],
            type: 'BATCHING_REDUCER.BATCH',
        };
        const msg = wsMessage<WebSocketMessages.UserRemovedFromChannel>({
            data: {
                channel_id: currentChannelId,
            },
            broadcast: {
                user_id: 'guestId',
            },
        });

        mockState = mergeObjects(
            mockState,
            {
                entities: {
                    roles: {
                        roles: {
                            system_guest: {
                                permissions: [],
                            },
                        },
                    },
                },
            },
        );

        handleUserRemovedEvent(msg);

        mockState = mergeObjects(
            mockState,
            {
                entities: {
                    roles: {
                        roles: {
                            system_guest: {
                                permissions: ['view_members'],
                            },
                        },
                    },
                },
            },
        );

        expect(store.dispatch).toHaveBeenCalledWith(expectedAction);
    });

    test('should load the remover_id user if is not available in the store', () => {
        const msg = wsMessage<WebSocketMessages.UserRemovedFromChannel>({
            data: {
                channel_id: currentChannelId,
                remover_id: 'otherUser',
            },
            broadcast: {
                user_id: currentUserId,
            },
        });

        handleUserRemovedEvent(msg);
        expect(getUser).toHaveBeenCalledWith('otherUser');
    });

    test('should not load the remover_id user if is available in the store', () => {
        const msg = wsMessage<WebSocketMessages.UserRemovedFromChannel>({
            data: {
                channel_id: currentChannelId,
                remover_id: 'user',
            },
            broadcast: {
                user_id: currentUserId,
            },
        });

        handleUserRemovedEvent(msg);
        expect(getUser).not.toHaveBeenCalled();
    });

    test('should redirect if the user removed is the current user from the current channel', () => {
        const msg = wsMessage<WebSocketMessages.UserRemovedFromChannel>({
            data: {
                channel_id: currentChannelId,
                remover_id: 'user',
            },
            broadcast: {
                user_id: currentUserId,
            },
        });
        handleUserRemovedEvent(msg);
        expect(redirectUserToDefaultTeam).toHaveBeenCalled();
    });

    test('should redirect if the user removed themselves from the current channel', () => {
        const msg = wsMessage<WebSocketMessages.UserRemovedFromChannel>({
            data: {
                channel_id: currentChannelId,
                remover_id: currentUserId,
            },
            broadcast: {
                user_id: currentUserId,
            },
        });
        handleUserRemovedEvent(msg);
        expect(redirectUserToDefaultTeam).toHaveBeenCalled();
    });

    test('should not redirect if the user removed is not the current user or the channel is not the current channel', () => {
        // Same channel, different user removed
        let msg = wsMessage<WebSocketMessages.UserRemovedFromChannel>({
            data: {
                channel_id: currentChannelId,
                remover_id: otherUserId1,
            },
            broadcast: {
                user_id: otherUserId2,
            },
        });

        handleUserRemovedEvent(msg);
        expect(redirectUserToDefaultTeam).not.toHaveBeenCalled();

        // Different channel, current user removed
        msg = wsMessage<WebSocketMessages.UserRemovedFromChannel>({
            data: {
                channel_id: otherChannelId,
                remover_id: otherUserId1,
            },
            broadcast: {
                user_id: currentUserId,
            },
        });

        handleUserRemovedEvent(msg);
        expect(redirectUserToDefaultTeam).not.toHaveBeenCalled();
    });
});

describe('handleNewPostEvent', () => {
    const initialState = {
        entities: {
            users: {
                currentUserId: 'user1',
                isManualStatus: {},
            },
        },
    };

    const otherUserId = 'user2';

    test('should receive post correctly', () => {
        const testStore = configureStore(initialState);

        const post = {id: 'post1', channel_id: 'channel1', user_id: 'user1'};
        const msg = wsMessage<WebSocketMessages.Posted>({
            data: {
                post: JSON.stringify(post),
                set_online: true,
            },
        });

        testStore.dispatch(handleNewPostEvent(msg));
        expect(handleNewPost).toHaveBeenCalledWith(post, msg);
        expect(batchFetchStatusesProfilesGroupsFromPosts).toHaveBeenCalledWith([post]);
    });

    test('should set other user to online', () => {
        const testStore = realConfigureStore(initialState);

        const post = {id: 'post1', channel_id: 'channel1', user_id: otherUserId};
        const msg = wsMessage<WebSocketMessages.Posted>({
            data: {
                post: JSON.stringify(post),
                set_online: true,
            },
        });

        expect(testStore.getState().entities.users.statuses[otherUserId]).toBe(undefined);

        testStore.dispatch(handleNewPostEvent(msg));

        expect(testStore.getState().entities.users.statuses[otherUserId]).toBe(UserStatuses.ONLINE);
    });

    test('should not set other user to online if post was from autoresponder', () => {
        const testStore = realConfigureStore(initialState);

        const post = {id: 'post1', channel_id: 'channel1', user_id: otherUserId, type: Constants.AUTO_RESPONDER};
        const msg = wsMessage<WebSocketMessages.Posted>({
            data: {
                post: JSON.stringify(post),
                set_online: false,
            },
        });

        expect(testStore.getState().entities.users.statuses[otherUserId]).toBe(undefined);

        testStore.dispatch(handleNewPostEvent(msg));

        expect(testStore.getState().entities.users.statuses[otherUserId]).toBe(undefined);
    });

    test('should not set other user to online if status was manually set', () => {
        const testStore = realConfigureStore({
            ...initialState,
            entities: {
                ...initialState.entities,
                users: {
                    ...initialState.entities.users,
                    statuses: {
                        [otherUserId]: UserStatuses.AWAY,
                    },
                    isManualStatus: {
                        user2: true,
                    },
                },
            },
        });

        const post = {id: 'post1', channel_id: 'channel1', user_id: otherUserId};
        const msg = wsMessage<WebSocketMessages.Posted>({
            data: {
                post: JSON.stringify(post),
                set_online: true,
            },
        });

        expect(testStore.getState().entities.users.statuses[otherUserId]).toBe(UserStatuses.AWAY);

        testStore.dispatch(handleNewPostEvent(msg));

        expect(testStore.getState().entities.users.statuses[otherUserId]).toBe(UserStatuses.AWAY);
    });

    test('should not set other user to online based on data from the server', () => {
        const testStore = realConfigureStore(initialState);

        expect(testStore.getState().entities.users.statuses[otherUserId]).toBe(undefined);

        const post = {id: 'post1', channel_id: 'channel1', user_id: otherUserId};
        const msg = wsMessage<WebSocketMessages.Posted>({
            data: {
                post: JSON.stringify(post),
                set_online: false,
            },
        });

        testStore.dispatch(handleNewPostEvent(msg));

        expect(testStore.getState().entities.users.statuses[otherUserId]).toBe(undefined);
    });
});

describe('handleNewPostEvents', () => {
    const initialState = {
        entities: {
            general: {},
            preferences: {
                myPreferences: {},
            },
        },
    };

    test('should receive multiple posts correctly', () => {
        const testStore = configureStore(initialState);

        const posts = [
            {id: 'post1', channel_id: 'channel1'},
            {id: 'post2', channel_id: 'channel1'},
            {id: 'post3', channel_id: 'channel2'},
            {id: 'post4', channel_id: 'channel2'},
            {id: 'post5', channel_id: 'channel1'},
        ] as unknown as Post[];

        const queue = posts.map((post) => {
            return wsMessage<WebSocketMessages.Posted>({
                data: {post: JSON.stringify(post)},
            });
        });

        testStore.dispatch(handleNewPostEvents(queue));

        expect(testStore.getActions()[0]).toEqual({
            type: 'BATCHING_REDUCER.BATCH',
            meta: {batch: true},
            payload: posts.map((post) => receivedNewPost(post, false)),
        });
        expect(testStore.getActions()[1]).toEqual({
            type: 'GET_THREADS_FOR_POSTS',
        });

        expect(getPostThreads).toHaveBeenCalledWith(posts);
        expect(batchFetchStatusesProfilesGroupsFromPosts).toHaveBeenCalledWith(posts);
    });
});

describe('reconnect', () => {
    test('should call syncPostsInChannel when socket reconnects', () => {
        reconnect();
        expect(syncPostsInChannel).toHaveBeenCalledWith('otherChannel', '12345');
    });

    test('should call fetchMyCategories when socket reconnects', () => {
        reconnect();
        expect(fetchMyCategories).toHaveBeenCalledWith('currentTeamId');
    });

    test('should reconcile channel read access without delay when socket reconnects', () => {
        reconnect();
        expect(reconcileChannelReadAccess).toHaveBeenCalled();
        expect(reconcileChannelReadAccessWithJitter).not.toHaveBeenCalled();
    });

    test('should refetch the DM/GM decisions when socket reconnects', () => {
        jest.mocked(fetchDmGmAccess).mockClear();

        reconnect();

        expect(fetchDmGmAccess).toHaveBeenCalledWith();
    });

    test('should reload custom profile attribute fields on reconnect', () => {
        const clonedMockState = cloneDeep(mockState);

        mockState = mergeObjects(
            mockState,
            {
                entities: {
                    general: {
                        license: {
                            SkuShortName: 'enterprise',
                        },
                    },
                },
            },
        );

        reconnect();
        expect(getCustomProfileAttributeFields).toHaveBeenCalled();

        // Restore mock state
        mockState = clonedMockState;
    });

    test.each([
        {SkuShortName: 'starter'},
        {SkuShortName: 'professional'},
    ])('should not reload custom profile attribute fields on reconnect without an Enterprise license', ({SkuShortName}) => {
        const clonedMockState = cloneDeep(mockState);

        mockState = mergeObjects(
            mockState,
            {
                entities: {
                    general: {
                        license: {
                            SkuShortName,
                        },
                    },
                },
            },
        );

        reconnect();
        expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();

        // Restore mock state
        mockState = clonedMockState;
    });

    describe('system property values', () => {
        const cachedSystemValues = {entities: {properties: {values: {byTargetId: {system: {field1: {field_id: 'field1', value: 'opt_mid'}}}}}}};
        const classificationMarkingsOn = {entities: {general: {config: {FeatureFlagClassificationMarkings: 'true'}}}};
        let originalState: GlobalState;

        beforeEach(() => {
            originalState = mockState;
            jest.mocked(fetchSystemPropertyValues).mockClear();
        });

        afterEach(() => {
            mockState = originalState;
        });

        test('refetches cached system values with Classification Markings off', () => {
            mockState = mergeObjects(mockState, cachedSystemValues);

            reconnect();

            expect(fetchSystemPropertyValues).toHaveBeenCalledTimes(1);
            expect(fetchSystemPropertyValues).toHaveBeenCalledWith('access_control');
        });

        test('fetches them once with Classification Markings on', () => {
            mockState = mergeObjects(mergeObjects(mockState, cachedSystemValues), classificationMarkingsOn);

            reconnect();

            expect(fetchSystemPropertyValues).toHaveBeenCalledTimes(1);
        });

        test('fetches nothing when no system values are cached', () => {
            reconnect();

            expect(fetchSystemPropertyValues).not.toHaveBeenCalled();
        });
    });
});

describe('reconnect resync gating via hello and missed-message listeners', () => {
    let originalState: GlobalState;
    let originalWebSocket: typeof window.WebSocket;
    let firstConnectListener: () => void;
    let reconnectListener: () => void;
    let missedMessageListener: () => void;
    let messageListener: (msg: WebSocketMessage) => void;

    const helloMessage = (connectionId: string, seq: number): WebSocketMessages.Hello => wsMessage<WebSocketMessages.Hello>({
        event: WebSocketEvents.Hello,
        seq,
        data: {
            server_version: '10.0.0',
            connection_id: connectionId,
            server_hostname: 'pod-1',
        },
    });

    beforeEach(() => {
        originalState = mockState;
        originalWebSocket = window.WebSocket;
        if (!window.WebSocket) {
            window.WebSocket = jest.fn() as unknown as typeof WebSocket;
        }

        mockWebSocketClient = new WebSocketClient();

        jest.mocked(store.dispatch).mockClear();
        jest.mocked(getPosts).mockClear();
        jest.mocked(syncPostsInChannel).mockClear();
        jest.mocked(fetchMyCategories).mockClear();
        jest.mocked(reconcileChannelReadAccess).mockClear();
        jest.mocked(fetchAllMyChannelMembers).mockClear();
        jest.mocked(getClientConfig).mockClear();

        jest.spyOn(webSocketClient, 'initialize').mockImplementation(() => {});
        jest.spyOn(webSocketClient, 'close').mockImplementation(() => {});
        jest.spyOn(webSocketClient, 'addFirstConnectListener').mockImplementation((listener) => {
            firstConnectListener = listener;
        });
        jest.spyOn(webSocketClient, 'addReconnectListener').mockImplementation((listener) => {
            reconnectListener = listener;
        });
        jest.spyOn(webSocketClient, 'addMissedMessageListener').mockImplementation((listener) => {
            missedMessageListener = listener;
        });
        jest.spyOn(webSocketClient, 'addMessageListener').mockImplementation((listener) => {
            messageListener = listener;
        });

        initialize();
    });

    afterEach(() => {
        close();
        mockState = originalState;
        window.WebSocket = originalWebSocket;
        jest.restoreAllMocks();
    });

    test('does not run heavy REST resync on initial connect hello', () => {
        mockState = mergeObjects(mockState, {websocket: {connectionId: ''}});

        firstConnectListener();
        messageListener(helloMessage('conn-1', 0));

        expect(syncPostsInChannel).not.toHaveBeenCalled();
        expect(fetchMyCategories).not.toHaveBeenCalled();
        expect(reconcileChannelReadAccess).not.toHaveBeenCalled();
        expect(fetchAllMyChannelMembers).not.toHaveBeenCalled();
        expect(getClientConfig).not.toHaveBeenCalled();
        expect(store.dispatch).toHaveBeenCalledWith({
            type: GeneralTypes.SET_CONNECTION_ID,
            payload: {connectionId: 'conn-1'},
        });
    });

    test('skips heavy REST resync on reconnect when hello returns the same connection_id and continuous sequence', () => {
        mockState = mergeObjects(mockState, {websocket: {connectionId: 'conn-1'}});

        reconnectListener();
        messageListener(helloMessage('conn-1', 12));

        expect(syncPostsInChannel).not.toHaveBeenCalled();
        expect(fetchMyCategories).not.toHaveBeenCalled();
        expect(reconcileChannelReadAccess).not.toHaveBeenCalled();
        expect(fetchAllMyChannelMembers).not.toHaveBeenCalled();
        expect(getClientConfig).not.toHaveBeenCalled();

        // Still marks the socket connected and clears error state
        expect(store.dispatch).toHaveBeenCalledWith(expect.objectContaining({
            type: 'BATCHING_REDUCER.BATCH',
            payload: expect.arrayContaining([
                expect.objectContaining({type: GeneralTypes.WEBSOCKET_SUCCESS}),
                {type: ActionTypes.RESET_WS_ERROR_COUNT},
            ]),
        }));
    });

    test('runs heavy REST resync once (no double-fire) when connection_id changes on server restart', () => {
        mockState = mergeObjects(mockState, {websocket: {connectionId: 'conn-1'}});

        // Matches WebSocketClient order: onopen -> reconnectListener, then onmessage(hello) -> missedMessageListener -> messageListener
        reconnectListener();
        expect(syncPostsInChannel).not.toHaveBeenCalled();

        missedMessageListener();
        expect(getClientConfig).toHaveBeenCalledTimes(1);
        expect(syncPostsInChannel).not.toHaveBeenCalled();

        messageListener(helloMessage('conn-2', 0));

        expect(syncPostsInChannel).toHaveBeenCalledTimes(1);
        expect(fetchMyCategories).toHaveBeenCalledTimes(1);
        expect(reconcileChannelReadAccess).toHaveBeenCalledTimes(1);
        expect(fetchAllMyChannelMembers).toHaveBeenCalledTimes(1);
        expect(getClientConfig).toHaveBeenCalledTimes(1);
        expect(store.dispatch).toHaveBeenCalledWith({
            type: GeneralTypes.SET_CONNECTION_ID,
            payload: {connectionId: 'conn-2'},
        });
    });

    test('runs heavy REST resync once when sequence resets to 0 on the same connection_id', () => {
        mockState = mergeObjects(mockState, {websocket: {connectionId: 'conn-1'}});

        reconnectListener();
        messageListener(helloMessage('conn-1', 0));

        expect(syncPostsInChannel).toHaveBeenCalledTimes(1);
        expect(fetchMyCategories).toHaveBeenCalledTimes(1);
        expect(reconcileChannelReadAccess).toHaveBeenCalledTimes(1);
        expect(fetchAllMyChannelMembers).toHaveBeenCalledTimes(1);
    });

    test('runs heavy REST resync once when initial connect failed before hello and reconnect establishes a new connection', () => {
        mockState = mergeObjects(mockState, {websocket: {connectionId: ''}});

        reconnectListener();
        messageListener(helloMessage('conn-1', 0));

        expect(syncPostsInChannel).toHaveBeenCalledTimes(1);
        expect(fetchMyCategories).toHaveBeenCalledTimes(1);
        expect(reconcileChannelReadAccess).toHaveBeenCalledTimes(1);
        expect(fetchAllMyChannelMembers).toHaveBeenCalledTimes(1);
    });

    test('runs heavy REST resync once on reconnect when hello omits connection_id', () => {
        mockState = mergeObjects(mockState, {websocket: {connectionId: ''}});

        reconnectListener();
        messageListener(helloMessage('', 0));

        expect(syncPostsInChannel).toHaveBeenCalledTimes(1);
        expect(fetchMyCategories).toHaveBeenCalledTimes(1);
        expect(reconcileChannelReadAccess).toHaveBeenCalledTimes(1);
        expect(fetchAllMyChannelMembers).toHaveBeenCalledTimes(1);
    });

    test('retries getPosts on lossless reconnect when current channel has no cached posts without running full resync', () => {
        mockState = {
            ...mockState,
            entities: {
                ...mockState.entities,
                posts: {
                    ...mockState.entities.posts,
                    postsInChannel: {},
                },
            },
            websocket: {
                ...mockState.websocket,
                connectionId: 'conn-1',
            },
        };

        reconnectListener();

        expect(getPosts).toHaveBeenCalledTimes(1);
        expect(getPosts).toHaveBeenCalledWith('otherChannel');
        expect(syncPostsInChannel).not.toHaveBeenCalled();
        expect(fetchMyCategories).not.toHaveBeenCalled();
        expect(reconcileChannelReadAccess).not.toHaveBeenCalled();
        expect(fetchAllMyChannelMembers).not.toHaveBeenCalled();
    });

    test('does not double-fire getPosts when current channel has no cached posts and connection_id changes on restart', () => {
        mockState = {
            ...mockState,
            entities: {
                ...mockState.entities,
                posts: {
                    ...mockState.entities.posts,
                    postsInChannel: {},
                },
            },
            websocket: {
                ...mockState.websocket,
                connectionId: 'conn-1',
            },
        };

        reconnectListener();
        missedMessageListener();
        messageListener(helloMessage('conn-2', 0));

        expect(getPosts).toHaveBeenCalledTimes(1);
        expect(getPosts).toHaveBeenCalledWith('otherChannel');
        expect(fetchMyCategories).toHaveBeenCalledTimes(1);
        expect(reconcileChannelReadAccess).toHaveBeenCalledTimes(1);
    });

    test('clears getPosts suppression once the reconnect fetch settles so a later reconnect can retry', async () => {
        mockState = {
            ...mockState,
            entities: {
                ...mockState.entities,
                posts: {
                    ...mockState.entities.posts,
                    postsInChannel: {},
                },
            },
            websocket: {
                ...mockState.websocket,
                connectionId: 'conn-1',
            },
        };

        reconnectListener();
        expect(getPosts).toHaveBeenCalledTimes(1);

        // Allow the dispatched getPosts promise to settle
        await Promise.resolve();

        reconnect();
        expect(getPosts).toHaveBeenCalledTimes(2);
    });
});

describe('resync when the websocket reconnects', () => {
    class FakeSocket {
        static instances: FakeSocket[] = [];

        readyState: number = WebSocket.CONNECTING;
        onopen: (() => void) | null = null;
        onclose: ((event: CloseEvent) => void) | null = null;
        onmessage: ((event: {data: string}) => void) | null = null;

        constructor(public url: string) {
            FakeSocket.instances.push(this);
        }

        send() {}

        close() {
            this.readyState = WebSocket.CLOSED;
        }

        open() {
            this.readyState = WebSocket.OPEN;
            this.onopen?.();
        }

        drop() {
            this.readyState = WebSocket.CLOSED;
            this.onclose?.(new CloseEvent('close', {code: 1006}));
        }

        hello(connectionId: string) {
            this.onmessage?.({data: JSON.stringify({event: WebSocketEvents.Hello, seq: 0, data: {connection_id: connectionId}})});
        }
    }

    const crtWithThreadsInTwoTeams = {
        entities: {
            general: {config: {CollapsedThreads: 'always_on'}},
            teams: {
                teams: {otherTeam: {id: 'otherTeam', name: 'other', delete_at: 0}},
                myMembers: {currentTeamId: {team_id: 'currentTeamId'}, otherTeam: {team_id: 'otherTeam'}},
            },
            threads: {
                threads: {
                    thread1: {id: 'thread1', is_following: true, last_reply_at: 100},
                    thread2: {id: 'thread2', is_following: true, last_reply_at: 200},
                },
                threadsInTeam: {currentTeamId: ['thread1'], otherTeam: ['thread2']},
                unreadThreadsInTeam: {},
                counts: {},
                countsIncludingDirect: {},
            },
        },
    };

    let originalState: GlobalState;

    function latestSocket() {
        return FakeSocket.instances[FakeSocket.instances.length - 1];
    }

    function syncedThreadTeams() {
        return jest.mocked(getCountsAndThreadsSince).mock.calls.map(([, teamId]) => teamId);
    }

    // Connects, then drops the socket and waits for the client to open a new one. Without a
    // connection id, the first socket drops before its hello.
    function connectThenReopen(firstConnectionId?: string) {
        initialize();
        latestSocket().open();
        if (firstConnectionId) {
            latestSocket().hello(firstConnectionId);
        }

        latestSocket().drop();
        jest.advanceTimersByTime(10000);
        latestSocket().open();
    }

    beforeEach(() => {
        jest.useFakeTimers();
        FakeSocket.instances = [];
        mockWebSocketClient = new WebSocketClient({newWebSocketFn: (url) => new FakeSocket(url) as unknown as WebSocket});
        originalState = mockState;
        mockState = mergeObjects(mockState, crtWithThreadsInTwoTeams);
    });

    afterEach(() => {
        close();
        jest.useRealTimers();
        mockState = originalState;
    });

    test('should skip the heavy REST resync when the server resumes the connection', () => {
        connectThenReopen('connection1');

        expect(fetchMyCategories).not.toHaveBeenCalled();
        expect(syncPostsInChannel).not.toHaveBeenCalled();
        expect(getCountsAndThreadsSince).not.toHaveBeenCalled();
        expect(getClientConfig).not.toHaveBeenCalled();
    });

    test('should resync once after the hello when the server restarted', () => {
        connectThenReopen('connection1');
        latestSocket().hello('connection2');

        expect(fetchMyCategories).toHaveBeenCalledTimes(1);
        expect(syncPostsInChannel).toHaveBeenCalledTimes(1);
        expect(syncedThreadTeams()).toEqual(['currentTeamId', 'otherTeam']);
        expect(getClientConfig).toHaveBeenCalledTimes(1);
    });

    test('should run the full resync on a reconnect when the first socket dropped before its hello', () => {
        connectThenReopen();
        latestSocket().hello('connection1');

        expect(fetchMyCategories).toHaveBeenCalledTimes(1);
        expect(syncedThreadTeams()).toEqual(['currentTeamId', 'otherTeam']);
        expect(getClientConfig).not.toHaveBeenCalled();
    });

    test('should run the whole resync when a socket opened after close gets a new connection id', () => {
        initialize();
        latestSocket().open();
        latestSocket().hello('connection1');
        close();

        initialize();
        latestSocket().open();
        expect(fetchMyCategories).not.toHaveBeenCalled();

        latestSocket().hello('connection2');

        expect(fetchMyCategories).toHaveBeenCalledTimes(1);
        expect(syncedThreadTeams()).toEqual(['currentTeamId', 'otherTeam']);
        expect(getClientConfig).toHaveBeenCalledTimes(1);
    });

    test('should sync threads when reconnect is called directly', () => {
        reconnect();

        expect(syncedThreadTeams()).toEqual(['currentTeamId', 'otherTeam']);
    });
});

describe('handleChannelUpdatedEvent', () => {
    const initialState = {
        entities: {
            general: {
                config: {},
            },
            channels: {
                currentChannelId: 'channel',
                channels: {
                    channel: {
                        id: 'channel',
                    },
                },
                myMembers: {},
            },
            teams: {
                currentTeamId: 'team',
                teams: {
                    team: {id: 'team', name: 'team'},
                },
            },
        },
    } as unknown as GlobalState;

    test('when a channel is updated', () => {
        const testStore = configureStore(initialState);

        const channel = {
            id: 'channel',
            team_id: 'team',
        };
        const msg = wsMessage<WebSocketMessages.ChannelUpdated>({data: {channel: JSON.stringify(channel)}});

        testStore.dispatch(handleChannelUpdatedEvent(msg));
        expect(testStore.getActions()).toEqual([{
            type: 'BATCHING_REDUCER.BATCH',
            meta: {batch: true},
            payload: [
                {
                    type: 'RECEIVED_CHANNEL',
                    data: {
                        id: 'channel',
                        team_id: 'team',
                    },
                },
            ],
        }]);
    });

    test('when GM is converted to private channel', () => {
        const state = initialState;
        state.entities.channels.channels.channel.type = Constants.GM_CHANNEL as ChannelType;

        const testStore = configureStore(state);
        const channel = {
            id: 'channel',
            team_id: 'team',
            type: Constants.PRIVATE_CHANNEL,
        };

        const msg = wsMessage<WebSocketMessages.ChannelUpdated>({data: {channel: JSON.stringify(channel)}});
        testStore.dispatch(handleChannelUpdatedEvent(msg));
        expect(testStore.getActions()).toEqual([{
            type: 'BATCHING_REDUCER.BATCH',
            meta: {batch: true},
            payload: [
                {
                    type: 'RECEIVED_CHANNEL',
                    data: {
                        id: 'channel',
                        team_id: 'team',
                        type: 'P',
                    },
                },
                {
                    type: 'GM_CONVERTED_TO_CHANNEL',
                    data: {
                        id: 'channel',
                        team_id: 'team',
                        type: 'P',
                    },
                },
            ],
        }]);
    });

    test('should not change URL when current channel is updated', () => {
        const testStore = configureStore(initialState);

        const channel = {
            id: 'channel',
            team_id: 'team',
        };
        const msg = wsMessage<WebSocketMessages.ChannelUpdated>({data: {channel: JSON.stringify(channel)}});

        testStore.dispatch(handleChannelUpdatedEvent(msg));

        expect(getHistory().replace).toHaveBeenCalled();
    });

    test('should not change URL when another channel is updated', () => {
        const testStore = configureStore(initialState);

        const channel = {id: 'otherchannel'};
        const msg = wsMessage<WebSocketMessages.ChannelUpdated>({data: {channel: JSON.stringify(channel)}});

        testStore.dispatch(handleChannelUpdatedEvent(msg));

        expect(getHistory().replace).not.toHaveBeenCalled();
    });
});

describe('handleChannelAccessControlUpdatedEvent', () => {
    const withPermissionPolicies = (entities = {}) => ({
        entities: {
            general: {config: {FeatureFlagPermissionPolicies: 'true'}},
            ...entities,
        },
    });

    beforeEach(() => {
        jest.mocked(invalidateAccessControlAttributesCache).mockClear();
    });

    test('dispatches RECEIVED_CHANNEL with parsed channel and invalidates attribute cache', () => {
        const channel = {
            id: 'channel-ac-1',
            team_id: 'team-1',
            policy_enforced: true,
        };

        // Current channel differs from the updated channel, so no post reconciliation.
        const testStore = configureStore(withPermissionPolicies({channels: {
            currentChannelId: 'other-channel',
            channels: {[channel.id]: {...channel, policy_enforced: false}},
        }}));
        const msg = wsMessage<WebSocketMessages.ChannelAccessControlUpdated>({
            data: {
                channel: JSON.stringify(channel),
            },
        });

        testStore.dispatch(handleChannelAccessControlUpdatedEvent(msg));

        // Scoped to the one channel: no broad channel/member/team refetch.
        expect(testStore.getActions()).toEqual([
            {
                type: ChannelTypes.RECEIVED_CHANNEL,
                data: channel,
            },
            {
                type: RenderPermissionTypes.INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL,
                data: {channelId: 'channel-ac-1', generation: expect.any(Number)},
            },
            {
                type: PostTypes.RESET_POSTS_IN_CHANNEL,
                channelId: 'channel-ac-1',
            },
            {
                type: 'MOCK_RECONCILE_CHANNEL_READ_ACCESS_WITH_JITTER',
            },
        ]);
        expect(invalidateAccessControlAttributesCache).toHaveBeenCalledTimes(1);
        expect(invalidateAccessControlAttributesCache).toHaveBeenCalledWith('channel', 'channel-ac-1');
    });

    test('refetches the posts when the updated channel is the one being viewed', () => {
        const channel = {id: 'channel-ac-1', team_id: 'team-1', policy_enforced: true};
        const testStore = configureStore(withPermissionPolicies({channels: {currentChannelId: channel.id, channels: {[channel.id]: channel}}}));

        testStore.dispatch(handleChannelAccessControlUpdatedEvent(wsMessage<WebSocketMessages.ChannelAccessControlUpdated>({data: {channel: JSON.stringify(channel)}})));

        // Dropping the chunks alone would leave the channel in view empty until it remounts.
        expect(testStore.getActions()).toContainEqual({type: PostTypes.RESET_POSTS_IN_CHANNEL, channelId: 'channel-ac-1'});
        expect(testStore.getActions()).toContainEqual({type: 'MOCK_LOAD_UNREADS', channelId: 'channel-ac-1'});
    });

    test('updates the channel but drops no render state when permission policies are disabled', () => {
        const channel = {id: 'channel-ac-1', team_id: 'team-1', policy_enforced: true};
        const testStore = configureStore({
            entities: {
                general: {config: {FeatureFlagPermissionPolicies: 'false'}},
                channels: {currentChannelId: channel.id, channels: {[channel.id]: channel}},
            },
        });

        testStore.dispatch(handleChannelAccessControlUpdatedEvent(wsMessage<WebSocketMessages.ChannelAccessControlUpdated>({data: {channel: JSON.stringify(channel)}})));

        const types = testStore.getActions().map((a) => a.type);
        expect(types).toEqual([ChannelTypes.RECEIVED_CHANNEL]);
    });

    // The channel was dropped when read access went. Re-adding it here would bring back
    // the record without the membership, so the reconcile restores both together.
    test('does not re-add a channel the client dropped, and leaves it to the reconcile', () => {
        const testStore = configureStore(withPermissionPolicies({channels: {currentChannelId: 'other-channel', channels: {}}}));
        const channel = {id: 'channel-ac-1', team_id: 'team-1', policy_enforced: true};

        testStore.dispatch(handleChannelAccessControlUpdatedEvent(wsMessage<WebSocketMessages.ChannelAccessControlUpdated>({data: {channel: JSON.stringify(channel)}})));

        const types = testStore.getActions().map((a) => a.type);
        expect(types).not.toContain(ChannelTypes.RECEIVED_CHANNEL);
        expect(types).toContain('MOCK_RECONCILE_CHANNEL_READ_ACCESS_WITH_JITTER');
    });

    test('does nothing without the channel when permission policies are disabled', () => {
        const testStore = configureStore({entities: {general: {config: {FeatureFlagPermissionPolicies: 'false'}}}});
        const msg = wsMessage<WebSocketMessages.ChannelAccessControlUpdated>({data: {}});

        testStore.dispatch(handleChannelAccessControlUpdatedEvent(msg));

        expect(testStore.getActions()).toEqual([]);
        expect(invalidateAccessControlAttributesCache).not.toHaveBeenCalled();
    });

    test('refetches posts and reconciles when the server left the channel out for a denied member', () => {
        const testStore = configureStore(withPermissionPolicies({channels: {currentChannelId: 'channel-in-view'}}));
        const msg = wsMessage<WebSocketMessages.ChannelAccessControlUpdated>({
            broadcast: {channel_id: 'channel-ac-1'},
            data: {channel: ''},
        });

        testStore.dispatch(handleChannelAccessControlUpdatedEvent(msg));

        // No channel record to store; the reconcile drops the channel. Posts in every channel
        // are dropped and the one in view refetched, because a ~mention of the denied channel
        // anywhere still shows the name and link it resolved to before.
        expect(testStore.getActions()).toEqual([
            {type: PostTypes.RESET_POSTS_IN_CHANNEL},
            {type: 'MOCK_LOAD_UNREADS', channelId: 'channel-in-view'},
            {type: 'MOCK_RECONCILE_CHANNEL_READ_ACCESS_WITH_JITTER'},
        ]);
        expect(invalidateAccessControlAttributesCache).not.toHaveBeenCalled();
    });
});

describe('handleTeamAccessControlUpdatedEvent', () => {
    test('dispatches RECEIVED_TEAM with parsed team', () => {
        const testStore = configureStore({});
        const team = {
            id: 'team-ac-1',
            policy_enforced: true,
        };
        const msg = wsMessage<WebSocketMessages.TeamAccessControlUpdated>({
            data: {
                team: JSON.stringify(team),
            },
        });

        testStore.dispatch(handleTeamAccessControlUpdatedEvent(msg));

        expect(testStore.getActions()).toEqual([
            {
                type: TeamTypes.RECEIVED_TEAM,
                data: team,
            },
        ]);
    });

    test('returns early when msg.data.team is missing', () => {
        const testStore = configureStore({});
        const msg = wsMessage<WebSocketMessages.TeamAccessControlUpdated>({data: {}});

        testStore.dispatch(handleTeamAccessControlUpdatedEvent(msg));

        expect(testStore.getActions()).toEqual([]);
    });
});

describe('handleCloudSubscriptionChanged', () => {
    const baseSubscription = {
        id: 'basesub',
        customer_id: '',
        product_id: '',
        add_ons: [],
        start_at: 0,
        end_at: 0,
        create_at: 0,
        seats: 0,
        trial_end_at: 0,
        is_free_trial: '',
    };

    test('when not cloud, does nothing', () => {
        const initialState = {
            entities: {
                cloud: {
                    subscription: {...baseSubscription},
                },
                general: {
                    license: {
                        Cloud: 'false',
                    },
                },
            },
        } as unknown as GlobalState;

        const newSubscription = {
            ...baseSubscription,
            id: 'newsub',
        };
        const msg = wsMessage<WebSocketMessages.CloudSubscriptionChanged>({
            event: WebSocketEvents.CloudSubscriptionChanged,
            data: {
                subscription: newSubscription,
            },
        });

        const testStore = configureStore(initialState);
        testStore.dispatch(handleCloudSubscriptionChanged(msg));

        expect(testStore.getActions()).toEqual([]);
    });

    test('when on cloud, replaces cloud subscription in store', () => {
        const initialState = {
            entities: {
                cloud: {
                    subscription: {...baseSubscription},
                },
                general: {
                    license: {
                        Cloud: 'true',
                    },
                },
            },
        };
        const newSubscription = {
            ...baseSubscription,
            id: 'newsub',
        };

        const msg = wsMessage<WebSocketMessages.CloudSubscriptionChanged>({
            event: WebSocketEvents.CloudSubscriptionChanged,
            data: {
                subscription: newSubscription,
            },
        });

        const testStore = configureStore(initialState);
        testStore.dispatch(handleCloudSubscriptionChanged(msg));

        expect(testStore.getActions()).toContainEqual({
            type: CloudTypes.RECEIVED_CLOUD_SUBSCRIPTION,
            data: newSubscription,
        });
    });
});

describe('handlePluginEnabled/handlePluginDisabled', () => {
    // The load status bookkeeping is covered with the plugin loader, not by these tests.
    const pluginDispatchCalls = () => jest.mocked(store.dispatch).mock.calls.filter(([action]) => {
        const type = (action as unknown as AnyAction)?.type;
        return type !== ActionTypes.PLUGIN_LOADS_STARTED && type !== ActionTypes.PLUGIN_LOADS_FINISHED;
    });

    const windowWithPlugins = window as unknown as {plugins: Record<string, {initialize: jest.Mock}>};

    const origError = console.error;
    const origCreateElement = document.createElement;
    const origGetElementsByTagName = document.getElementsByTagName;
    const origWindowPlugins = windowWithPlugins.plugins;

    afterEach(() => {
        console.error = origError;
        document.createElement = origCreateElement;
        document.getElementsByTagName = origGetElementsByTagName;
        windowWithPlugins.plugins = origWindowPlugins;
    });

    describe('handlePluginEnabled', () => {
        const baseManifest = {
            name: 'Demo Plugin',
            description: 'This plugin demonstrates the capabilities of a Mattermost plugin.',
            version: '0.2.0',
            min_server_version: '5.12.0',
            server: {
                executables: {
                    'linux-amd64': 'server/dist/plugin-linux-amd64',
                    'darwin-amd64': 'server/dist/plugin-darwin-amd64',
                    'windows-amd64': 'server/dist/plugin-windows-amd64.exe',
                },
            },
            webapp: {
                bundle_path: 'webapp/dist/main.js',
            },
        };

        beforeEach(async () => {
            console.error = jest.fn((...args) => origError(...args));

            document.createElement = jest.fn();
            document.getElementsByTagName = jest.fn();
            jest.mocked(document.getElementsByTagName).mockReturnValue([{
                appendChild: jest.fn(),
            }] as unknown as HTMLCollectionOf<Element>);
        });

        test('when a plugin is enabled', async () => {
            const manifest = {
                ...baseManifest,
                id: 'com.mattermost.demo-plugin',
            };

            const mockScript = origCreateElement.call(document, 'script') as HTMLScriptElement;
            jest.mocked(document.createElement).mockReturnValue(mockScript);

            handlePluginEnabled(wsMessage<WebSocketMessages.Plugin>({data: {manifest}}));

            expect(document.createElement).toHaveBeenCalledWith('script');
            expect(document.getElementsByTagName).toHaveBeenCalledTimes(1);
            expect((document.getElementsByTagName as jest.Mock)()[0].appendChild).toHaveBeenCalledTimes(1);
            expect(mockScript.dataset.pluginVersion).toBe(manifest.version);

            expect(pluginDispatchCalls()).toHaveLength(1);

            let dispatchArg = pluginDispatchCalls()[0][0] as unknown as AnyAction;
            expect(dispatchArg.type).toBe(ActionTypes.RECEIVED_WEBAPP_PLUGIN);
            expect(dispatchArg.data).toBe(manifest);

            // Assert handlePluginEnabled is idempotent
            handlePluginEnabled(wsMessage<WebSocketMessages.Plugin>({data: {manifest}}));

            expect(pluginDispatchCalls()).toHaveLength(2);

            dispatchArg = pluginDispatchCalls()[1][0] as unknown as AnyAction;
            expect(dispatchArg.type).toBe(ActionTypes.RECEIVED_WEBAPP_PLUGIN);
            expect(dispatchArg.data).toBe(manifest);

            expect(console.error).toHaveBeenCalledTimes(0);
        });

        test('when a plugin is upgraded', () => {
            const manifest = {
                ...baseManifest,
                id: 'com.mattermost.demo-2-plugin',
            };

            const manifestv2 = {
                ...manifest,
                version: '0.2.1',
                webapp: {
                    bundle_path: 'webapp/dist/main2.0.js',
                },
            };

            const mockScript = origCreateElement.call(document, 'script') as HTMLScriptElement;
            jest.mocked(document.createElement).mockReturnValue(mockScript);

            handlePluginEnabled(wsMessage<WebSocketMessages.Plugin>({data: {manifest}}));

            expect(document.createElement).toHaveBeenCalledWith('script');
            expect(document.getElementsByTagName).toHaveBeenCalledTimes(1);
            expect((document.getElementsByTagName as jest.Mock)()[0].appendChild).toHaveBeenCalledTimes(1);

            let dispatchArg = pluginDispatchCalls()[0][0] as unknown as AnyAction;
            expect(dispatchArg.type).toBe(ActionTypes.RECEIVED_WEBAPP_PLUGIN);
            expect(dispatchArg.data).toBe(manifest);

            // Upgrade plugin
            handlePluginEnabled(wsMessage<WebSocketMessages.Plugin>({data: {manifest: manifestv2}}));

            expect(mockScript.dataset.pluginVersion).toBe(manifestv2.version);

            // Assert upgrade is idempotent
            handlePluginEnabled(wsMessage<WebSocketMessages.Plugin>({data: {manifest: manifestv2}}));

            expect(document.createElement).toHaveBeenCalledTimes(2);

            dispatchArg = pluginDispatchCalls()[1][0] as unknown as AnyAction;
            expect(dispatchArg.type).toBe(ActionTypes.RECEIVED_WEBAPP_PLUGIN);
            expect(dispatchArg.data).toBe(manifestv2);

            expect(pluginDispatchCalls()).toHaveLength(4);
            const dispatchRemovedArg = pluginDispatchCalls()[2][0] as unknown as (dispatch: typeof store.dispatch) => void;
            expect(typeof dispatchRemovedArg).toBe('function');
            dispatchRemovedArg(store.dispatch);

            dispatchArg = pluginDispatchCalls()[3][0] as unknown as AnyAction;
            expect(dispatchArg.type).toBe(ActionTypes.RECEIVED_WEBAPP_PLUGIN);
            expect(dispatchArg.data).toBe(manifestv2);

            expect(pluginDispatchCalls()).toHaveLength(6);
            const dispatchReceivedArg4 = pluginDispatchCalls()[5][0] as unknown as AnyAction;

            expect(dispatchReceivedArg4.type).toBe(ActionTypes.REMOVED_WEBAPP_PLUGIN);
            expect(dispatchReceivedArg4.data).toBe(manifestv2);

            expect(console.error).toHaveBeenCalledTimes(0);
        });
    });

    describe('handlePluginDisabled', () => {
        const baseManifest = {
            name: 'Demo Plugin',
            description: 'This plugin demonstrates the capabilities of a Mattermost plugin.',
            version: '0.2.0',
            min_server_version: '5.12.0',
            server: {
                executables: {
                    'linux-amd64': 'server/dist/plugin-linux-amd64',
                    'darwin-amd64': 'server/dist/plugin-darwin-amd64',
                    'windows-amd64': 'server/dist/plugin-windows-amd64.exe',
                },
            },
            webapp: {
                bundle_path: 'webapp/dist/main.js',
            },
        };

        beforeEach(async () => {
            console.error = jest.fn();

            document.createElement = jest.fn();
            document.getElementsByTagName = jest.fn();
            jest.mocked(document.getElementsByTagName).mockReturnValue([{
                appendChild: jest.fn(),
            }] as unknown as HTMLCollectionOf<Element>);
        });

        test('when a plugin is disabled', () => {
            const manifest = {
                ...baseManifest,
                id: 'com.mattermost.demo-3-plugin',
            };
            const initialize = jest.fn();
            windowWithPlugins.plugins = {
                [manifest.id]: {
                    initialize,
                },
            };

            const mockScript = origCreateElement.call(document, 'script') as HTMLScriptElement;
            jest.mocked(document.createElement).mockReturnValue(mockScript);

            expect(mockScript.onload).toBeNull();

            // Enable plugin
            handlePluginEnabled(wsMessage<WebSocketMessages.Plugin>({data: {manifest}}));

            expect(document.createElement).toHaveBeenCalledWith('script');
            expect(document.createElement).toHaveBeenCalledTimes(1);

            // Disable plugin
            handlePluginDisabled(wsMessage<WebSocketMessages.Plugin>({data: {manifest}}));

            // Assert handlePluginDisabled is idempotent
            handlePluginDisabled(wsMessage<WebSocketMessages.Plugin>({data: {manifest}}));

            expect(pluginDispatchCalls()).toHaveLength(3);

            const dispatchArg = pluginDispatchCalls()[0][0] as unknown as AnyAction;
            expect(dispatchArg.type).toBe(ActionTypes.RECEIVED_WEBAPP_PLUGIN);
            expect(dispatchArg.data).toBe(manifest);

            const dispatchRemovedArg = pluginDispatchCalls()[1][0] as unknown as (dispatch: typeof store.dispatch) => void;

            expect(typeof dispatchRemovedArg).toBe('function');
            dispatchRemovedArg(store.dispatch);

            expect(pluginDispatchCalls()).toHaveLength(5);
            const dispatchReceivedArg3 = pluginDispatchCalls()[4][0] as unknown as AnyAction;
            expect(dispatchReceivedArg3.type).toBe(ActionTypes.REMOVED_WEBAPP_PLUGIN);
            expect(dispatchReceivedArg3.data).toBe(manifest);

            expect(console.error).toHaveBeenCalledTimes(0);
        });
    });
});

describe('handleAppsPluginEnabled', () => {
    test('plugin enabled action is dispatched', async () => {
        const enableAction = handleAppsPluginEnabled();
        expect(enableAction).toEqual({type: 'APPS_PLUGIN_ENABLED'});
    });
});

describe('handleAppsPluginDisabled', () => {
    test('plugin disabled action is dispatched', async () => {
        const disableAction = handleAppsPluginDisabled();
        expect(disableAction).toEqual({type: 'APPS_PLUGIN_DISABLED'});
    });
});

describe('handleLeaveTeam', () => {
    test('when a user leave a team', () => {
        const msg = wsMessage<WebSocketMessages.UserRemovedFromTeam>({data: {team_id: 'team', user_id: 'member1'}});

        handleLeaveTeamEvent(msg);

        const expectedAction = {
            meta: {
                batch: true,
            },
            payload: [
                {
                    data: {id: 'team', user_id: 'member1'},
                    type: 'RECEIVED_PROFILE_NOT_IN_TEAM',
                },
                {
                    data: {team_id: 'team', user_id: 'member1'},
                    type: 'REMOVE_MEMBER_FROM_TEAM',
                },
                {
                    data: {id: 'channel1', user_id: 'member1'},
                    type: 'REMOVE_MEMBER_FROM_CHANNEL',
                },
                {
                    data: {id: 'channel2', user_id: 'member1'},
                    type: 'REMOVE_MEMBER_FROM_CHANNEL',
                },
            ],
            type: 'BATCHING_REDUCER.BATCH',
        };
        expect(store.dispatch).toHaveBeenCalledWith(expectedAction);
    });
});

describe('handleStatusChangedEvent', () => {
    const currentUserId = 'user1';

    function makeInitialState() {
        return {
            entities: {
                users: {
                    currentUserId,
                    statuses: {
                        [currentUserId]: 'online',
                    },
                },
            },
        };
    }

    test('should modify the status of the current user', () => {
        const testStore = realConfigureStore(makeInitialState());

        expect(getStatusForUserId(testStore.getState(), currentUserId)).toBe(UserStatuses.ONLINE);

        testStore.dispatch(handleStatusChangedEvent(wsMessage<WebSocketMessages.StatusChanged>({
            event: WebSocketEvents.StatusChange,
            data: {
                user_id: currentUserId,
                status: UserStatuses.AWAY,
            },
        })));

        expect(getStatusForUserId(testStore.getState(), currentUserId)).toBe(UserStatuses.AWAY);

        testStore.dispatch(handleStatusChangedEvent(wsMessage<WebSocketMessages.StatusChanged>({
            event: WebSocketEvents.StatusChange,
            data: {
                user_id: currentUserId,
                status: UserStatuses.ONLINE,
            },
        })));

        expect(getStatusForUserId(testStore.getState(), currentUserId)).toBe(UserStatuses.ONLINE);

        testStore.dispatch(handleStatusChangedEvent(wsMessage<WebSocketMessages.StatusChanged>({
            event: WebSocketEvents.StatusChange,
            data: {
                user_id: currentUserId,
                status: UserStatuses.OFFLINE,
            },
        })));

        expect(getStatusForUserId(testStore.getState(), currentUserId)).toBe(UserStatuses.OFFLINE);
    });
});

describe('handleCustomAttributeValuesUpdated', () => {
    const currentUserId = 'user1';

    function makeInitialState() {
        return {
            entities: {
                users: {
                    profiles: {
                        user1: {id: currentUserId},
                    },
                },
            },
        };
    }

    test('should add the CustomAttributeValues to the user', () => {
        const testStore = realConfigureStore(makeInitialState());

        expect(stateUser(testStore.getState(), currentUserId)).toEqual({id: currentUserId});

        testStore.dispatch(handleCustomAttributeValuesUpdated({
            event: WebSocketEvents.CPAValuesUpdated,
            data: {
                user_id: currentUserId,
                values: {field1: 'value1', field2: 'value2'},
            },
        } as unknown as WebSocketMessages.CPAValuesUpdated));

        expect(stateUser(testStore.getState(), currentUserId).custom_profile_attributes).toBeTruthy();
        expect(stateUser(testStore.getState(), currentUserId).custom_profile_attributes!.field1).toEqual('value1');
        expect(stateUser(testStore.getState(), currentUserId).custom_profile_attributes!.field2).toEqual('value2');

        // update one field, add new field
        testStore.dispatch(handleCustomAttributeValuesUpdated({
            event: WebSocketEvents.CPAValuesUpdated,
            data: {
                user_id: currentUserId,
                values: {field1: 'valueChanged', field3: 'new field'},
            },
        } as unknown as WebSocketMessages.CPAValuesUpdated));

        expect(stateUser(testStore.getState(), currentUserId).custom_profile_attributes).toBeTruthy();
        expect(stateUser(testStore.getState(), currentUserId).custom_profile_attributes!.field1).toEqual('valueChanged');
        expect(stateUser(testStore.getState(), currentUserId).custom_profile_attributes!.field2).toEqual('value2');
        expect(stateUser(testStore.getState(), currentUserId).custom_profile_attributes!.field3).toEqual('new field');
    });

    test('should ignore the CustomAttributeValues if no user', () => {
        const testStore = realConfigureStore(makeInitialState());

        expect(stateUser(testStore.getState(), currentUserId)).toEqual({id: currentUserId});

        testStore.dispatch(handleCustomAttributeValuesUpdated({
            event: WebSocketEvents.CPAValuesUpdated,
            data: {
                user_id: 'nonExistantUser',
                values: {field1: 'value1', field2: 'value2'},
            },
        } as unknown as WebSocketMessages.CPAValuesUpdated));

        expect(stateUser(testStore.getState(), 'nonExistintUser')).toBeFalsy();
        expect(stateUser(testStore.getState(), currentUserId)).toBeTruthy();
        expect(stateUser(testStore.getState(), currentUserId).custom_profile_attributes).toBeFalsy();
    });
});

describe('render permission invalidation via existing events', () => {
    const currentUserId = 'user1';

    function stateWithCurrentUser(currentChannelId = '') {
        return {
            entities: {
                users: {
                    currentUserId,
                    profiles: {user1: {id: currentUserId, roles: 'system_user'}},
                },
                channels: {currentChannelId},
                general: {config: {FeatureFlagPermissionPolicies: 'true'}},
                posts: {postsInChannel: {}},
            },
        };
    }

    test('CPA value update for the current user clears render decisions, resets every channel and refetches the visible one', () => {
        const testStore = configureStore(stateWithCurrentUser('visible-channel'));

        testStore.dispatch(handleCustomAttributeValuesUpdated({data: {user_id: currentUserId, values: {field1: 'v'}}} as unknown as WebSocketMessages.CPAValuesUpdated));

        const actions = testStore.getActions();
        expect(actions.map((a) => a.type)).toContain(RenderPermissionTypes.CLEAR_RENDER_DECISIONS);

        // One bulk reset (no channel id) rather than one dispatch per loaded channel.
        expect(actions).toContainEqual({type: PostTypes.RESET_POSTS_IN_CHANNEL, channelId: undefined});
        expect(actions).toContainEqual({type: 'MOCK_LOAD_UNREADS', channelId: 'visible-channel'});

        // The clear keeps the DM/GM decisions only until this refetch replaces them.
        expect(fetchDmGmAccess).toHaveBeenCalledWith();
        expect(actions.map((a) => a.type).indexOf('MOCK_FETCH_DM_GM_ACCESS')).toBeGreaterThan(actions.map((a) => a.type).indexOf(RenderPermissionTypes.CLEAR_RENDER_DECISIONS));
    });

    test('CPA value update with no channel in view resets without refetching', () => {
        const testStore = configureStore(stateWithCurrentUser());

        testStore.dispatch(handleCustomAttributeValuesUpdated({data: {user_id: currentUserId, values: {field1: 'v'}}} as unknown as WebSocketMessages.CPAValuesUpdated));

        const types = testStore.getActions().map((a) => a.type);
        expect(types).toContain(PostTypes.RESET_POSTS_IN_CHANNEL);
        expect(types).not.toContain('MOCK_LOAD_UNREADS');
    });

    test('CPA value update for another user does NOT invalidate current-user render decisions', () => {
        const testStore = configureStore(stateWithCurrentUser());

        testStore.dispatch(handleCustomAttributeValuesUpdated({data: {user_id: 'someoneElse', values: {field1: 'v'}}} as unknown as WebSocketMessages.CPAValuesUpdated));

        const types = testStore.getActions().map((a) => a.type);
        expect(types).not.toContain(RenderPermissionTypes.CLEAR_RENDER_DECISIONS);
        expect(types).not.toContain(PostTypes.RESET_POSTS_IN_CHANNEL);
        expect(types).not.toContain('MOCK_FETCH_DM_GM_ACCESS');
    });

    test('CPA value update for another user drops only the decisions cached for conversations with them', () => {
        const state = stateWithCurrentUser();
        const testStore = configureStore({
            entities: {
                ...state.entities,
                users: {
                    ...state.entities.users,
                    profilesInChannel: {gm1: new Set(['user1', 'someoneElse', 'third']), gm2: new Set(['user1', 'other', 'third'])},
                },
                channels: {
                    ...state.entities.channels,
                    channels: {
                        dm1: {id: 'dm1', type: 'D', name: 'someoneElse__user1'},
                        dm2: {id: 'dm2', type: 'D', name: 'other__user1'},
                        gm1: {id: 'gm1', type: 'G', name: 'gm1'},
                        gm2: {id: 'gm2', type: 'G', name: 'gm2'},
                    },
                },
                renderPermissions: {byResource: {permission: {
                    '': {dm_gm_start: {allowed: true, evaluated: true, depends_on_other_users: true, generation: 1}},
                    'users:someoneElse': {dm_gm_start: {allowed: false, evaluated: true, generation: 2}},
                    'users:other,someoneElse': {dm_gm_start: {allowed: false, evaluated: true, generation: 2}},
                    'users:other': {dm_gm_start: {allowed: false, evaluated: true, generation: 2}},
                    dm1: {dm_gm_write_access: {allowed: false, evaluated: true, generation: 2}},
                    dm2: {dm_gm_write_access: {allowed: false, evaluated: true, generation: 2}},
                    gm1: {dm_gm_write_access: {allowed: false, evaluated: true, generation: 2}},
                    gm2: {dm_gm_write_access: {allowed: false, evaluated: true, generation: 2}},
                    gmUnloaded: {dm_gm_write_access: {allowed: false, evaluated: true, generation: 2}},
                }}},
            },
        });

        testStore.dispatch(handleCustomAttributeValuesUpdated({data: {user_id: 'someoneElse', values: {field1: 'v'}}} as unknown as WebSocketMessages.CPAValuesUpdated));

        const invalidations = testStore.getActions().filter((a) => a.type === RenderPermissionTypes.INVALIDATE_DM_GM_CONTEXT_DECISIONS);
        expect(invalidations).toHaveLength(1);
        expect([...invalidations[0].data.resourceIds].sort()).toEqual(['dm1', 'gm1', 'gmUnloaded', 'users:other,someoneElse', 'users:someoneElse']);
        expect(fetchDmGmAccess).not.toHaveBeenCalled();
    });
});

describe('handlePermissionPolicyUpdatedEvent', () => {
    function stateWith(currentChannelId: string, channelIds: string[] = [], permissionPoliciesEnabled = true) {
        return {
            entities: {
                channels: {currentChannelId},
                general: {config: {FeatureFlagPermissionPolicies: permissionPoliciesEnabled ? 'true' : 'false'}},
                posts: {postsInChannel: channelIds.reduce((acc, id) => ({...acc, [id]: []}), {})},
            },
        };
    }

    function policyUpdated(actions?: string[]) {
        return wsMessage<WebSocketMessages.PermissionPolicyUpdated>({data: actions ? {actions} : {}});
    }

    test('clears render decisions and resets every loaded channel in a single action', () => {
        const testStore = configureStore(stateWith('visible-channel', ['visible-channel', 'other-channel']));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated([ACCESS_CONTROL_ACTION_DOWNLOAD_FILE])));

        const actions = testStore.getActions();
        expect(actions.map((a) => a.type)).toContain(RenderPermissionTypes.CLEAR_RENDER_DECISIONS);

        const resets = actions.filter((a) => a.type === PostTypes.RESET_POSTS_IN_CHANNEL);
        expect(resets).toEqual([{type: PostTypes.RESET_POSTS_IN_CHANNEL, channelId: undefined}]);
        expect(actions).toContainEqual({type: 'MOCK_LOAD_UNREADS', channelId: 'visible-channel'});
    });

    test('reconciles the channel list when channel_read_access changed', () => {
        const testStore = configureStore(stateWith('visible-channel', ['visible-channel']));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated([ACCESS_CONTROL_ACTION_UPLOAD_FILE, ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS])));

        expect(testStore.getActions()).toContainEqual({type: 'MOCK_RECONCILE_CHANNEL_READ_ACCESS_WITH_JITTER'});
    });

    // A Read rule about a conversation's members hides that conversation alone.
    test('reconciles the channel list when dm_gm_read_access changed', () => {
        const testStore = configureStore(stateWith('visible-channel', ['visible-channel']));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated([ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS])));

        expect(testStore.getActions()).toContainEqual({type: 'MOCK_RECONCILE_CHANNEL_READ_ACCESS_WITH_JITTER'});
    });

    // An older server sends no list, and then any action may have changed.
    test('reconciles the channel list when the event names no actions', () => {
        const testStore = configureStore(stateWith('visible-channel', ['visible-channel']));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated()));

        expect(testStore.getActions()).toContainEqual({type: 'MOCK_RECONCILE_CHANNEL_READ_ACCESS_WITH_JITTER'});
    });

    // Only channel_read_access hides or reveals a channel, and neither changes a loaded post.
    test.each([
        [ACCESS_CONTROL_ACTION_CHANNEL_WRITE_ACCESS],
        [ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS],
    ])('only clears render decisions when %s changed', (action) => {
        const testStore = configureStore(stateWith('visible-channel', ['visible-channel']));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated([action])));

        const types = testStore.getActions().map((a) => a.type);
        expect(types).toEqual([RenderPermissionTypes.CLEAR_RENDER_DECISIONS]);
        expect(reconcileChannelReadAccess).not.toHaveBeenCalled();
    });

    // An auto-add toggle changes no rule.
    test('does nothing when the change touched no action', () => {
        const testStore = configureStore(stateWith('visible-channel', ['visible-channel']));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated([])));

        expect(testStore.getActions()).toEqual([]);
    });

    test('refetches the DM/GM decisions after a jitter when a DM/GM action changed', () => {
        jest.mocked(fetchDmGmAccess).mockClear();
        const testStore = configureStore(stateWith('visible-channel'));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated([ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS])));

        expect(fetchDmGmAccess).toHaveBeenCalledWith({jitter: true});
        const types = testStore.getActions().map((a) => a.type);
        expect(types.indexOf('MOCK_FETCH_DM_GM_ACCESS')).toBeGreaterThan(types.indexOf(RenderPermissionTypes.CLEAR_RENDER_DECISIONS));
    });

    // The event sent to one session when its own attributes flip a DM/GM decision names no actions.
    test('refetches the DM/GM decisions when the event names no actions', () => {
        jest.mocked(fetchDmGmAccess).mockClear();
        const testStore = configureStore(stateWith('visible-channel'));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated()));

        expect(fetchDmGmAccess).toHaveBeenCalledWith({jitter: true});
    });

    test('does not refetch the DM/GM decisions when only a channel action changed', () => {
        jest.mocked(fetchDmGmAccess).mockClear();
        const testStore = configureStore(stateWith('visible-channel'));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated([ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS])));

        expect(fetchDmGmAccess).not.toHaveBeenCalled();
    });

    test('does nothing when permission policies are disabled', () => {
        const testStore = configureStore(stateWith('visible-channel', ['visible-channel'], false));

        testStore.dispatch(handlePermissionPolicyUpdatedEvent(policyUpdated([ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS])));

        expect(testStore.getActions()).toEqual([]);
    });
});

describe('handleCustomAttributeCRUD', () => {
    const field1 = {id: 'field1', groupid: 'group1', name: 'FIELD ONE', type: 'text'};
    const field2 = {id: 'field2', groupid: 'group1', name: 'FIELD TWO', type: 'text'};

    function makeInitialState() {
        return {
            entities: {
                general: {
                },
            },
        };
    }

    test('should add the CustomAttributeField to the state', () => {
        const testStore = realConfigureStore(makeInitialState());

        testStore.dispatch(handleCustomAttributesCreated({
            event: WebSocketEvents.CPAFieldCreated,
            data: {
                field: field1,
            },
        } as unknown as WebSocketMessages.CPAFieldCreated));

        let cpaFields = getCustomProfileAttributes(testStore.getState());
        expect(cpaFields).toBeTruthy();
        expect(cpaFields.length).toEqual(1);
        expect(cpaFields.filter(({id}) => id === field1.id)[0].type).toEqual(field1.type);
        expect(cpaFields.filter(({id}) => id === field1.id)[0].name).toEqual(field1.name);

        // create second field
        testStore.dispatch(handleCustomAttributesCreated({
            event: WebSocketEvents.CPAFieldCreated,
            data: {
                field: field2,
            },
        } as unknown as WebSocketMessages.CPAFieldCreated));

        cpaFields = getCustomProfileAttributes(testStore.getState());
        expect(cpaFields).toBeTruthy();
        expect(cpaFields.length).toEqual(2);
        expect(cpaFields.filter(({id}) => id === field2.id)[0].type).toEqual(field2.type);
        expect(cpaFields.filter(({id}) => id === field2.id)[0].name).toEqual(field2.name);

        // update field
        testStore.dispatch(handleCustomAttributesUpdated({
            event: WebSocketEvents.CPAFieldUpdated,
            data: {
                field: {...field1, name: 'Updated Name'},
            },
        } as unknown as WebSocketMessages.CPAFieldUpdated));

        cpaFields = getCustomProfileAttributes(testStore.getState());
        expect(cpaFields).toBeTruthy();
        expect(cpaFields.length).toEqual(2);
        expect(cpaFields.filter(({id}) => id === field1.id)[0].name).toEqual('Updated Name');
        expect(cpaFields.filter(({id}) => id === field2.id)[0].name).toEqual(field2.name);

        // delete field
        testStore.dispatch(handleCustomAttributesDeleted(wsMessage<WebSocketMessages.CPAFieldDeleted>({
            event: WebSocketEvents.CPAFieldDeleted,
            data: {
                field_id: field1.id,
            },
        })));

        cpaFields = getCustomProfileAttributes(testStore.getState());
        expect(cpaFields).toBeTruthy();
        expect(cpaFields.length).toEqual(1);
        expect(cpaFields.filter(({id}) => id === field2.id)[0]).toBeTruthy();
    });

    describe('handleCustomAttributesUpdated', () => {
        test('should update the CustomAttributeField in the state', () => {
            const testStore = realConfigureStore(makeInitialState());

            // First create a field
            testStore.dispatch(handleCustomAttributesCreated({
                event: WebSocketEvents.CPAFieldCreated,
                data: {
                    field: field1,
                },
            } as unknown as WebSocketMessages.CPAFieldCreated));

            let cpaFields = getCustomProfileAttributes(testStore.getState());
            expect(cpaFields).toBeTruthy();
            expect(cpaFields.length).toEqual(1);
            expect(cpaFields.filter(({id}) => id === field1.id)[0].name).toEqual(field1.name);

            // Update the field
            const updatedField = {...field1, name: 'Updated Field Name'};
            testStore.dispatch(handleCustomAttributesUpdated({
                event: WebSocketEvents.CPAFieldUpdated,
                data: {
                    field: updatedField,
                },
            } as unknown as WebSocketMessages.CPAFieldUpdated));

            cpaFields = getCustomProfileAttributes(testStore.getState());
            expect(cpaFields).toBeTruthy();
            expect(cpaFields.length).toEqual(1);
            expect(cpaFields.filter(({id}) => id === field1.id)[0].name).toEqual('Updated Field Name');
        });

        test('should clear values when delete_values is true', () => {
            // Set up a state with a user that has a custom profile attribute value
            const testStore = realConfigureStore({
                entities: {
                    general: {},
                    users: {
                        profiles: {
                            user1: {
                                id: 'user1',
                                custom_profile_attributes: {
                                    [field1.id]: 'some value',
                                },
                            },
                        },
                    },
                },
            });

            // First create a field
            testStore.dispatch(handleCustomAttributesCreated({
                event: WebSocketEvents.CPAFieldCreated,
                data: {
                    field: field1,
                },
            } as unknown as WebSocketMessages.CPAFieldCreated));

            // Update the field with delete_values flag
            const updatedField = {...field1, type: 'select'};
            testStore.dispatch(handleCustomAttributesUpdated({
                event: WebSocketEvents.CPAFieldUpdated,
                data: {
                    field: updatedField,
                    delete_values: true,
                },
            } as unknown as WebSocketMessages.CPAFieldUpdated));

            // Check that the field was updated
            const cpaFields = getCustomProfileAttributes(testStore.getState());
            expect(cpaFields).toBeTruthy();
            expect(cpaFields.length).toEqual(1);
            expect(cpaFields.filter(({id}) => id === field1.id)[0].type).toEqual('select');

            // Check that the user's values for this field were cleared
            const user = testStore.getState().entities.users.profiles.user1;
            expect(user.custom_profile_attributes?.[field1.id]).toBeFalsy();
        });

        test('should not clear values when delete_values is false', () => {
            // Set up a state with a user that has a custom profile attribute value
            const testStore = realConfigureStore({
                entities: {
                    general: {},
                    users: {
                        profiles: {
                            user1: {
                                id: 'user1',
                                custom_profile_attributes: {
                                    [field1.id]: 'some value',
                                },
                            },
                        },
                    },
                },
            });

            // First create a field
            testStore.dispatch(handleCustomAttributesCreated({
                event: WebSocketEvents.CPAFieldCreated,
                data: {
                    field: field1,
                },
            } as unknown as WebSocketMessages.CPAFieldCreated));

            // Update the field but with delete_values flag set to false
            const updatedField = {...field1, name: 'Updated Field Name', type: 'text'};
            testStore.dispatch(handleCustomAttributesUpdated({
                event: WebSocketEvents.CPAFieldUpdated,
                data: {
                    field: updatedField,
                    delete_values: false,
                },
            } as unknown as WebSocketMessages.CPAFieldUpdated));

            // Check that the field was updated
            const cpaFields = getCustomProfileAttributes(testStore.getState());
            expect(cpaFields).toBeTruthy();
            expect(cpaFields.length).toEqual(1);
            expect(cpaFields.filter(({id}) => id === field1.id)[0].name).toEqual('Updated Field Name');

            // Check that the user's values for this field were NOT cleared
            const user = testStore.getState().entities.users.profiles.user1;
            expect(user.custom_profile_attributes).toBeTruthy();
            expect(user.custom_profile_attributes![field1.id]).toEqual('some value');
        });

        test('should not clear values when delete_values is not specified', () => {
            // Set up a state with a user that has a custom profile attribute value
            const testStore = realConfigureStore({
                entities: {
                    general: {},
                    users: {
                        profiles: {
                            user1: {
                                id: 'user1',
                                custom_profile_attributes: {
                                    [field1.id]: 'some value',
                                },
                            },
                        },
                    },
                },
            });

            // First create a field
            testStore.dispatch(handleCustomAttributesCreated({
                event: WebSocketEvents.CPAFieldCreated,
                data: {
                    field: field1,
                },
            } as unknown as WebSocketMessages.CPAFieldCreated));

            // Update the field without specifying delete_values
            const updatedField = {...field1, type: 'number'};
            testStore.dispatch(handleCustomAttributesUpdated({
                event: WebSocketEvents.CPAFieldUpdated,
                data: {
                    field: updatedField,

                    // delete_values not specified
                },
            } as unknown as WebSocketMessages.CPAFieldUpdated));

            // Check that the field was updated
            const cpaFields = getCustomProfileAttributes(testStore.getState());
            expect(cpaFields).toBeTruthy();
            expect(cpaFields.length).toEqual(1);
            expect(cpaFields.filter(({id}) => id === field1.id)[0].type).toEqual('number');

            // Check that the user's values for this field were NOT cleared
            const user = testStore.getState().entities.users.profiles.user1;
            expect(user.custom_profile_attributes).toBeTruthy();
            expect(user.custom_profile_attributes![field1.id]).toEqual('some value');
        });
    });

    describe('events that withhold the option list', () => {
        const options = [{id: 'opt1', name: 'One'}, {id: 'opt2', name: 'Two'}];
        const cached = {...field1, type: 'select', attrs: {options, options_count: 2}};
        const withheld = (event: object) => ({
            ...field1,
            type: 'select',
            name: 'Renamed',
            attrs: {options: [], options_omitted: true},
            ...event,
        });

        // The refetch waits out a random delay. Flushing it after every test
        // keeps one still pending from swallowing the next test's refetch.
        beforeEach(() => {
            jest.useFakeTimers();
            jest.mocked(getCustomProfileAttributeFields).mockClear();
        });

        afterEach(() => {
            jest.runOnlyPendingTimers();
            jest.useRealTimers();
        });

        function seeded() {
            return realConfigureStore({
                entities: {general: {customProfileAttributes: {[field1.id]: cached}}},
            } as unknown as DeepPartial<GlobalState>);
        }

        test.each([
            ['created', () => handleCustomAttributesCreated({data: {field: withheld({})}} as unknown as WebSocketMessages.CPAFieldCreated)],
            ['updated', () => handleCustomAttributesUpdated({data: {field: withheld({})}} as unknown as WebSocketMessages.CPAFieldUpdated)],
        ])('%s event keeps the cached options, takes the new name and refetches', (_, action) => {
            const testStore = seeded();

            // The default mock's payload-less action would crash the real reducer.
            jest.mocked(getCustomProfileAttributeFields).mockReturnValueOnce({type: 'NOOP'} as unknown as ReturnType<typeof getCustomProfileAttributeFields>);
            testStore.dispatch(action());

            const stored = getCustomProfileAttributes(testStore.getState())[0];
            expect(stored.name).toEqual('Renamed');
            expect(stored.attrs?.options).toEqual(options);
            expect(stored.attrs?.options_count).toEqual(2);

            // The seeded store has no roles, so this is a non-admin client. It
            // refetches anyway: the cached list may lack an option added since.
            jest.runAllTimers();
            expect(getCustomProfileAttributeFields).toHaveBeenCalledTimes(1);
        });

        test.each([
            ['created', () => handleCustomAttributesCreated({data: {field: withheld({})}} as unknown as WebSocketMessages.CPAFieldCreated)],
            ['updated', () => handleCustomAttributesUpdated({data: {field: withheld({})}} as unknown as WebSocketMessages.CPAFieldUpdated)],
        ])('%s event with no cached copy stores the field and refetches', (_, action) => {
            const testStore = realConfigureStore(makeInitialState());

            // The default mock's payload-less action would crash the real reducer.
            jest.mocked(getCustomProfileAttributeFields).mockReturnValueOnce({type: 'NOOP'} as unknown as ReturnType<typeof getCustomProfileAttributeFields>);
            testStore.dispatch(action());

            expect(getCustomProfileAttributes(testStore.getState())[0].name).toEqual('Renamed');
            jest.runAllTimers();
            expect(getCustomProfileAttributeFields).toHaveBeenCalledTimes(1);
        });

        test('an event without the flag replaces the options', () => {
            const testStore = seeded();

            testStore.dispatch(handleCustomAttributesUpdated({
                data: {field: {...cached, attrs: {options: [options[0]], options_count: 1}}},
            } as unknown as WebSocketMessages.CPAFieldUpdated));

            expect(getCustomProfileAttributes(testStore.getState())[0].attrs?.options).toEqual([options[0]]);
            jest.runAllTimers();
            expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();
        });
    });
});

describe('handleChannelConvertedEvent', () => {
    const channelId = 'converted-channel';

    beforeEach(() => {
        jest.mocked(store.dispatch).mockClear();
        mockState = {
            ...mockState,
            entities: {
                ...mockState.entities,
                channels: {
                    ...mockState.entities.channels,
                    channels: {
                        ...mockState.entities.channels.channels,
                        [channelId]: {
                            id: channelId,
                            team_id: 'currentTeamId',
                            type: Constants.PRIVATE_CHANNEL,
                            name: 'test-channel',
                        },
                    },
                },
            },
        } as unknown as GlobalState;
    });

    test('should update channel type from private to public when channel_type is O', () => {
        const msg = {
            event: 'channel_converted',
            data: {
                channel_id: channelId,
                channel_type: Constants.OPEN_CHANNEL,
            },
        } as unknown as WebSocketMessage;

        handleEvent(msg);

        expect(store.dispatch).toHaveBeenCalledWith({
            type: 'RECEIVED_CHANNEL',
            data: expect.objectContaining({
                id: channelId,
                type: Constants.OPEN_CHANNEL,
            }),
        });
    });

    test('should update channel type from public to private when channel_type is P', () => {
        mockState.entities.channels.channels[channelId].type = Constants.OPEN_CHANNEL as ChannelType;

        const msg = {
            event: 'channel_converted',
            data: {
                channel_id: channelId,
                channel_type: Constants.PRIVATE_CHANNEL,
            },
        } as unknown as WebSocketMessage;

        handleEvent(msg);

        expect(store.dispatch).toHaveBeenCalledWith({
            type: 'RECEIVED_CHANNEL',
            data: expect.objectContaining({
                id: channelId,
                type: Constants.PRIVATE_CHANNEL,
            }),
        });
    });

    test('should fall back to private when channel_type is not present (backwards compat)', () => {
        mockState.entities.channels.channels[channelId].type = Constants.OPEN_CHANNEL as ChannelType;

        const msg = {
            event: 'channel_converted',
            data: {
                channel_id: channelId,
            },
        } as unknown as WebSocketMessage;

        handleEvent(msg);

        expect(store.dispatch).toHaveBeenCalledWith({
            type: 'RECEIVED_CHANNEL',
            data: expect.objectContaining({
                id: channelId,
                type: Constants.PRIVATE_CHANNEL,
            }),
        });
    });

    test('should not dispatch when channel is not in state', () => {
        const msg = {
            event: 'channel_converted',
            data: {
                channel_id: 'nonexistent-channel',
                channel_type: Constants.OPEN_CHANNEL,
            },
        } as unknown as WebSocketMessage;

        handleEvent(msg);

        expect(store.dispatch).not.toHaveBeenCalledWith(
            expect.objectContaining({type: 'RECEIVED_CHANNEL'}),
        );
    });

    test('should not dispatch when channel_id is missing', () => {
        const msg = {
            event: 'channel_converted',
            data: {},
        } as unknown as WebSocketMessage;

        handleEvent(msg);

        expect(store.dispatch).not.toHaveBeenCalledWith(
            expect.objectContaining({type: 'RECEIVED_CHANNEL'}),
        );
    });

    test('should preserve other channel properties when updating type', () => {
        const msg = {
            event: 'channel_converted',
            data: {
                channel_id: channelId,
                channel_type: Constants.OPEN_CHANNEL,
            },
        } as unknown as WebSocketMessage;

        handleEvent(msg);

        expect(store.dispatch).toHaveBeenCalledWith({
            type: 'RECEIVED_CHANNEL',
            data: {
                id: channelId,
                team_id: 'currentTeamId',
                type: Constants.OPEN_CHANNEL,
                name: 'test-channel',
            },
        });
    });
});

describe('handleSharedChannelRemoteUpdatedEvent', () => {
    const channelId = 'shared-remote-channel';

    beforeEach(() => {
        jest.mocked(store.dispatch).mockClear();
        jest.mocked(fetchChannelRemotes).mockClear();
        mockState = {
            ...mockState,
            entities: {
                ...mockState.entities,
                channels: {
                    ...mockState.entities.channels,
                    channels: {
                        ...mockState.entities.channels.channels,
                        [channelId]: {
                            id: channelId,
                            team_id: 'currentTeamId',
                            type: Constants.OPEN_CHANNEL,
                            name: 'shared-channel',
                            shared: true,
                        },
                    },
                },
            },
        } as unknown as GlobalState;
    });

    test('dispatches fetchChannelRemotes when local channel is shared', () => {
        const msg = wsMessage<WebSocketMessages.SharedChannelRemoteUpdated>({
            event: WebSocketEvents.SharedChannelRemoteUpdated,
            data: {channel_id: channelId},
            broadcast: {channel_id: channelId},
        });

        handleEvent(msg);

        expect(fetchChannelRemotes).toHaveBeenCalledWith(channelId, true);
        expect(store.dispatch).toHaveBeenCalledWith({
            type: 'MOCK_FETCH_CHANNEL_REMOTES',
            channelId,
            forceRefresh: true,
        });
    });

    test('skips fetch when local channel is not shared (regression: MM-66162)', () => {
        mockState.entities.channels.channels[channelId].shared = false;

        const msg = wsMessage<WebSocketMessages.SharedChannelRemoteUpdated>({
            event: WebSocketEvents.SharedChannelRemoteUpdated,
            data: {channel_id: channelId},
            broadcast: {channel_id: channelId},
        });

        handleEvent(msg);

        expect(fetchChannelRemotes).not.toHaveBeenCalled();
    });

    test('skips fetch when channel is absent from local state', () => {
        const msg = wsMessage<WebSocketMessages.SharedChannelRemoteUpdated>({
            event: WebSocketEvents.SharedChannelRemoteUpdated,
            data: {channel_id: 'unknown-channel'},
            broadcast: {channel_id: 'unknown-channel'},
        });

        handleEvent(msg);

        expect(fetchChannelRemotes).not.toHaveBeenCalled();
    });

    test('skips fetch when channel_id is missing from both data and broadcast', () => {
        const msg = wsMessage<WebSocketMessages.SharedChannelRemoteUpdated>({
            event: WebSocketEvents.SharedChannelRemoteUpdated,
            data: {},
            broadcast: {},
        });

        handleEvent(msg);

        expect(fetchChannelRemotes).not.toHaveBeenCalled();
    });
});

describe('handleFileUploadRejected', () => {
    beforeAll(() => {
        setIntl(defaultIntl);
    });

    afterAll(() => {
        setIntl(null as unknown as IntlShape);
    });

    const msg = wsMessage<WebSocketMessages.FileUploadRejected>({
        event: WebSocketEvents.FileUploadRejected,
        data: {
            file_name: 'secret.tdf',
            rejection_reason: 'blocked by policy',
            channel_id: 'channel1',
        },
        broadcast: {},
    });

    test('opens an info toast with the rejection reason', () => {
        const testStore = configureStore();

        testStore.dispatch(handleFileUploadRejected(msg));

        const openModalAction = testStore.getActions().find((action) => action.type === ActionTypes.MODAL_OPEN);
        expect(openModalAction).toBeDefined();
        expect(openModalAction.modalId).toBe(ModalIdentifiers.INFO_TOAST);
        expect(openModalAction.dialogProps.position).toBe('bottom-center');
        expect(openModalAction.dialogProps.content.message).toContain('blocked by policy');
        expect(typeof openModalAction.dialogProps.onExited).toBe('function');
    });

    test('onExited closes the info toast', () => {
        const testStore = configureStore();

        testStore.dispatch(handleFileUploadRejected(msg));

        const openModalAction = testStore.getActions().find((action) => action.type === ActionTypes.MODAL_OPEN);
        openModalAction.dialogProps.onExited();

        const closeModalAction = testStore.getActions().find((action) => action.type === ActionTypes.MODAL_CLOSE);
        expect(closeModalAction).toBeDefined();
        expect(closeModalAction.modalId).toBe(ModalIdentifiers.INFO_TOAST);
    });
});

describe('handleJobUpdated', () => {
    const runningJob: Job = {
        id: 'job1',
        type: 'ldap_sync',
        status: 'in_progress',
        priority: 0,
        progress: 0,
        create_at: 1000,
        start_at: 2000,
        last_activity_at: 2000,
        data: {},
    };

    const makeStore = () => realConfigureStore({
        entities: {
            jobs: {
                jobs: {[runningJob.id]: runningJob},
                jobsByTypeList: {ldap_sync: [runningJob]},
            },
        },
    });

    beforeAll(() => {
        Client4.setUrl('http://localhost:8065');
    });

    afterEach(() => {
        nock.cleanAll();
    });

    test.each<[JobStatus, Job['data']]>([
        ['success', {}],
        ['warning', {}],
        ['canceled', {}],
        ['error', {error: 'Unable to connect to AD/LDAP server.'}],
    ])('applies a finished "%s" job from the event alone, without re-fetching it', async (status, data) => {
        const staleJobsRequest = nock(Client4.getBaseRoute()).
            get(/\/jobs(\/|$)/).
            query(true).
            reply(200, [runningJob]);

        const finishedJob = {...runningJob, status, last_activity_at: 5000, data};
        const msg = wsMessage<WebSocketMessages.JobUpdated>({data: {job: JSON.stringify(finishedJob)}});

        const testStore = makeStore();
        testStore.dispatch(handleJobUpdated(msg));
        await new Promise((resolve) => setTimeout(resolve, 0));

        const {jobs, jobsByTypeList} = testStore.getState().entities.jobs;
        expect(jobs.job1).toEqual(finishedJob);
        expect(jobsByTypeList.ldap_sync).toEqual([finishedJob]);
        expect(staleJobsRequest.isDone()).toBe(false);
    });

    test('dispatches RECEIVED_JOB with the parsed job on valid JSON', () => {
        const job = {id: 'job1', type: 'ldap_sync', status: 'success'};
        const msg = wsMessage<WebSocketMessages.JobUpdated>({data: {job: JSON.stringify(job)}});

        const testStore = configureStore(mockState);
        testStore.dispatch(handleJobUpdated(msg));

        expect(testStore.getActions()).toContainEqual({
            type: JobTypes.RECEIVED_JOB,
            data: job,
        });
    });

    test('does not dispatch when msg.data.job is malformed JSON', () => {
        const msg = wsMessage<WebSocketMessages.JobUpdated>({data: {job: '{not-valid-json'}});

        const testStore = configureStore(mockState);
        testStore.dispatch(handleJobUpdated(msg));

        expect(testStore.getActions()).toHaveLength(0);
    });
});

// A read rule can target a system role or a channel role, so a change to the current
// user's role can hide or reveal channels, and the channel list is reconciled at once.
describe('channel read access on role changes', () => {
    const channelPermissionActions = (enabled: boolean) => ({
        entities: {general: {config: {FeatureFlagChannelPermissionActions: String(enabled)}}},
    });

    describe('system role', () => {
        let originalState: typeof mockState;
        beforeEach(() => {
            originalState = mockState;
        });
        afterEach(() => {
            mockState = originalState;
        });

        const roleUpdated = (userId: string) => ({
            event: WebSocketEvents.UserRoleUpdated,
            data: {user_id: userId, roles: 'system_user'},
        } as unknown as WebSocketMessage);

        test('reconciles when the role of the current user changes', () => {
            mockState = mergeObjects(mockState, channelPermissionActions(true));

            handleEvent(roleUpdated('currentUserId'));

            expect(reconcileChannelReadAccess).toHaveBeenCalled();
            expect(store.dispatch).toHaveBeenCalledWith({type: 'MOCK_RECONCILE_CHANNEL_READ_ACCESS'});
        });

        test('does not reconcile when the role of another user changes', () => {
            mockState = mergeObjects(mockState, channelPermissionActions(true));

            handleEvent(roleUpdated('user'));

            expect(reconcileChannelReadAccess).not.toHaveBeenCalled();
        });

        test('does not reconcile while channel permission actions are off', () => {
            mockState = mergeObjects(mockState, channelPermissionActions(false));

            handleEvent(roleUpdated('currentUserId'));

            expect(reconcileChannelReadAccess).not.toHaveBeenCalled();
        });
    });

    describe('channel role', () => {
        const channelId = 'role-channel';
        const member = {
            channel_id: channelId,
            user_id: 'currentUserId',
            roles: 'channel_user',
            scheme_user: true,
            scheme_admin: false,
            notify_props: {},
        };
        const stateWithMember = (enabled: boolean) => mergeObjects(mockState, mergeObjects(channelPermissionActions(enabled), {
            entities: {channels: {myMembers: {[channelId]: member}}},
        }));
        const memberUpdated = (changes: Record<string, unknown>) => wsMessage<WebSocketMessages.ChannelMemberUpdated>({
            data: {channelMember: JSON.stringify({...member, ...changes})},
        });

        test.each([
            ['promoted through the scheme', {scheme_admin: true}],
            ['given an explicit role', {roles: 'channel_user custom_role'}],
        ])('reconciles when the current user is %s', (_, changes) => {
            const testStore = configureStore(stateWithMember(true));

            testStore.dispatch(handleChannelMemberUpdatedEvent(memberUpdated(changes)));

            expect(testStore.getActions()).toContainEqual({type: 'MOCK_RECONCILE_CHANNEL_READ_ACCESS'});
        });

        test('invalidates the cached decisions for the channel when the role changes', () => {
            const testStore = configureStore(stateWithMember(true));

            testStore.dispatch(handleChannelMemberUpdatedEvent(memberUpdated({scheme_admin: true})));

            expect(testStore.getActions()).toContainEqual({
                type: RenderPermissionTypes.INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL,
                data: {channelId, generation: expect.any(Number)},
            });
        });

        test('keeps the cached decisions when only notification preferences change', () => {
            const testStore = configureStore(stateWithMember(true));

            testStore.dispatch(handleChannelMemberUpdatedEvent(memberUpdated({notify_props: {desktop: 'none'}})));

            expect(testStore.getActions()).not.toContainEqual(expect.objectContaining({
                type: RenderPermissionTypes.INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL,
            }));
        });

        test('does not reconcile when only notification preferences change', () => {
            const testStore = configureStore(stateWithMember(true));

            testStore.dispatch(handleChannelMemberUpdatedEvent(memberUpdated({notify_props: {desktop: 'none'}})));

            expect(reconcileChannelReadAccess).not.toHaveBeenCalled();
        });

        test('does not reconcile while channel permission actions are off', () => {
            const testStore = configureStore(stateWithMember(false));

            testStore.dispatch(handleChannelMemberUpdatedEvent(memberUpdated({scheme_admin: true})));

            expect(reconcileChannelReadAccess).not.toHaveBeenCalled();
        });
    });
});

describe('DM/GM decision refetches', () => {
    const permissionPoliciesOn = {FeatureFlagPermissionPolicies: 'true'};
    let savedState: GlobalState;

    beforeEach(() => {
        savedState = cloneDeep(mockState);
        jest.mocked(store.dispatch).mockClear();
        jest.mocked(fetchDmGmAccess).mockClear();
    });

    afterEach(() => {
        mockState = savedState;
    });

    function withState(diff: DeepPartial<GlobalState>) {
        mockState = mergeObjects(mockState, diff);
    }

    const readDenied = {renderPermissions: {byResource: {permission: {'': {dm_gm_read_access: {allowed: false, evaluated: true, generation: 1}}}}}};

    function dispatchedTypes() {
        return jest.mocked(store.dispatch).mock.calls.map(([action]) => (action as unknown as AnyAction).type);
    }

    test('a role change for the current user clears decisions, then refetches them', () => {
        withState({entities: {general: {config: permissionPoliciesOn}}});

        handleEvent(wsMessage<WebSocketMessages.UserRoleUpdated>({event: WebSocketEvents.UserRoleUpdated, data: {user_id: 'currentUserId', roles: 'system_user'}}));

        expect(fetchDmGmAccess).toHaveBeenCalledWith();
        const types = dispatchedTypes();
        expect(types.indexOf('MOCK_FETCH_DM_GM_ACCESS')).toBeGreaterThan(types.indexOf(RenderPermissionTypes.CLEAR_RENDER_DECISIONS));
    });

    test('a license change clears decisions, then refetches them after a jitter', () => {
        handleEvent(wsMessage<WebSocketMessages.LicenseChanged>({event: WebSocketEvents.LicenseChanged, data: {license: {}}}));

        expect(fetchDmGmAccess).toHaveBeenCalledWith({jitter: true});
        const types = dispatchedTypes();
        expect(types.indexOf('MOCK_FETCH_DM_GM_ACCESS')).toBeGreaterThan(types.indexOf(RenderPermissionTypes.CLEAR_RENDER_DECISIONS));
    });

    test('flipping the PermissionPolicies flag drops the session decisions too', () => {
        handleEvent(wsMessage<WebSocketMessages.ConfigChanged>({event: WebSocketEvents.ConfigChanged, data: {config: permissionPoliciesOn}}));

        expect(store.dispatch).toHaveBeenCalledWith({
            type: RenderPermissionTypes.CLEAR_RENDER_DECISIONS,
            data: expect.objectContaining({includeSessionDecisions: true}),
        });
    });

    test('another config change refetches only while a DM/GM action is denied', () => {
        withState({entities: {general: {config: permissionPoliciesOn}}});
        handleEvent(wsMessage<WebSocketMessages.ConfigChanged>({event: WebSocketEvents.ConfigChanged, data: {config: permissionPoliciesOn}}));
        expect(fetchDmGmAccess).not.toHaveBeenCalled();

        withState({entities: readDenied});
        handleEvent(wsMessage<WebSocketMessages.ConfigChanged>({event: WebSocketEvents.ConfigChanged, data: {config: permissionPoliciesOn}}));
        expect(fetchDmGmAccess).toHaveBeenCalledWith({jitter: true});
        expect(dispatchedTypes()).not.toContain(RenderPermissionTypes.CLEAR_RENDER_DECISIONS);
    });

    test('another config change refetches while only a decision about particular people denies', () => {
        withState({entities: {
            general: {config: permissionPoliciesOn},
            renderPermissions: {byResource: {permission: {
                '': {dm_gm_start: {allowed: true, evaluated: true, depends_on_other_users: true, generation: 1}},
                'users:other': {dm_gm_start: {allowed: false, evaluated: true, generation: 2}},
            }}},
        }});

        handleEvent(wsMessage<WebSocketMessages.ConfigChanged>({event: WebSocketEvents.ConfigChanged, data: {config: permissionPoliciesOn}}));

        expect(fetchDmGmAccess).toHaveBeenCalledWith({jitter: true});
    });

    test.each([
        WebSocketEvents.DirectAdded,
        WebSocketEvents.GroupAdded,
    ])('%s adds the conversation only while Read is allowed', (event) => {
        const msg = {event, broadcast: {channel_id: 'dm1'}} as unknown as WebSocketMessage;

        const runThunk = () => {
            const thunk = jest.mocked(store.dispatch).mock.calls[0][0] as unknown as (dispatch: jest.Mock, getState: () => GlobalState) => void;
            const doDispatch = jest.fn();
            thunk(doDispatch, () => mockState);
            return doDispatch;
        };

        withState({entities: {general: {config: permissionPoliciesOn}}});
        handleEvent(msg);
        expect(runThunk()).toHaveBeenCalledWith(expect.any(Function));

        jest.mocked(store.dispatch).mockClear();
        withState({entities: readDenied});
        handleEvent(msg);
        expect(runThunk()).not.toHaveBeenCalled();
    });
});
