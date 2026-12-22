// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel, ChannelMembership} from '@mattermost/types/channels';

import {ChannelTypes, TeamTypes, UserTypes} from 'mattermost-redux/action_types';
import {fetchMyCategories} from 'mattermost-redux/actions/channel_categories';
import {fetchAllMyTeamsChannels, fetchChannelsAndMembers} from 'mattermost-redux/actions/channels';
import {getChannelNameToDisplayNameMap, getMyChannelMemberships} from 'mattermost-redux/selectors/entities/channels';

import {hideDirectAndGroupChannels} from 'actions/dm_gm_access';
import {openModal} from 'actions/views/modals';
import configureStore from 'store';

import {ModalIdentifiers} from 'utils/constants';

import type {DispatchFunc} from 'types/store';

import {reconcileChannelReadAccess, reconcileChannelReadAccessWithJitter} from './channel_read_access';

jest.mock('mattermost-redux/actions/channels', () => ({
    fetchAllMyTeamsChannels: jest.fn(),
    fetchChannelsAndMembers: jest.fn(),
}));
jest.mock('mattermost-redux/actions/channel_categories', () => ({
    fetchMyCategories: jest.fn(() => async () => ({data: []})),
}));
jest.mock('actions/views/modals', () => ({
    openModal: jest.fn(() => ({type: 'MOCK_OPEN_MODAL'})),
}));
jest.mock('actions/views/rhs', () => ({
    closeRightHandSide: jest.fn(() => ({type: 'MOCK_CLOSE_RHS'})),
}));
jest.mock('actions/global_actions', () => ({
    redirectUserToDefaultTeam: jest.fn(),
}));
jest.mock('actions/dm_gm_access', () => ({
    hideDirectAndGroupChannels: jest.fn(() => ({type: 'MOCK_HIDE_DIRECT_AND_GROUP_CHANNELS'})),
}));

const openChannel = {id: 'open1', team_id: 'team1', type: 'O', display_name: 'Open One', delete_at: 0};
const deniedChannel = {id: 'denied1', team_id: 'team1', type: 'P', display_name: 'Secret', delete_at: 0};
const dm = {id: 'dm1', team_id: '', type: 'D', display_name: 'A DM', delete_at: 0};
const archived = {id: 'arch1', team_id: 'team1', type: 'O', display_name: 'Archived', delete_at: 12345};

function makeState(overrides: {currentChannelId?: string; dmGmReadDenied?: boolean; permissionPolicies?: boolean} = {}) {
    const {currentChannelId = '', dmGmReadDenied = false, permissionPolicies = true} = overrides;
    return () => ({
        entities: {
            general: {
                config: {
                    FeatureFlagPermissionPolicies: String(permissionPolicies),
                },
                license: {},
            },
            users: {currentUserId: 'user1'},
            channels: {
                currentChannelId,
                channels: {
                    [openChannel.id]: openChannel,
                    [deniedChannel.id]: deniedChannel,
                    [dm.id]: dm,
                    [archived.id]: archived,
                },
                myMembers: {
                    [openChannel.id]: {channel_id: openChannel.id, user_id: 'user1'},
                    [deniedChannel.id]: {channel_id: deniedChannel.id, user_id: 'user1'},
                    [dm.id]: {channel_id: dm.id, user_id: 'user1'},
                    [archived.id]: {channel_id: archived.id, user_id: 'user1'},
                },
            },
            renderPermissions: {
                byResource: dmGmReadDenied ? {permission: {'': {dm_gm_read_access: {allowed: false, evaluated: true, generation: 1}}}} : {},
            },
        },
        views: {rhs: {selectedChannelId: ''}},
    }) as any;
}

// Across every LEAVE_CHANNEL the action dispatched, batched or not.
function droppedIds(dispatch: jest.Mock): string[] {
    return dispatch.mock.calls.flatMap(([action]) => {
        const candidates = Array.isArray(action?.payload) ? action.payload : [action];
        return candidates.
            filter((a: any) => a?.type === ChannelTypes.LEAVE_CHANNEL).
            map((a: any) => a.data.id);
    });
}

describe('reconcileChannelReadAccess', () => {
    let dispatch: jest.Mock;

    beforeEach(() => {
        jest.clearAllMocks();
    });

    // Nested thunks see the same state as the reconcile itself.
    function reconcile(getState: ReturnType<typeof makeState>) {
        dispatch = jest.fn((action) => (typeof action === 'function' ? action(dispatch, getState) : action));
        return reconcileChannelReadAccess()(dispatch, getState, undefined);
    }

    it('drops the local copy of a channel the server stopped returning', async () => {
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({data: [openChannel, dm]}));

        await reconcile(makeState());

        expect(droppedIds(dispatch)).toEqual([deniedChannel.id]);
    });

    it('drops nothing when every channel is still returned', async () => {
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({data: [openChannel, deniedChannel, dm, archived]}));

        await reconcile(makeState());

        expect(droppedIds(dispatch)).toEqual([]);
    });

    // The server leaves out a conversation only when a Read rule about its members denies it.
    it('drops a DM the server stopped returning, as a conversation', async () => {
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({data: [openChannel, deniedChannel]}));

        await reconcile(makeState({currentChannelId: dm.id}));

        expect(droppedIds(dispatch)).toEqual([dm.id]);
        expect(hideDirectAndGroupChannels).not.toHaveBeenCalled();
        expect(openModal).toHaveBeenCalledWith(expect.objectContaining({dialogProps: {isConversation: true}}));
    });

    it('keeps a DM missing from the response while permission policies are off', async () => {
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({data: [openChannel, deniedChannel]}));

        await reconcile(makeState({permissionPolicies: false}));

        expect(droppedIds(dispatch)).toEqual([]);
    });

    it('hides conversations when Read is denied', async () => {
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({data: [openChannel, deniedChannel]}));

        await reconcile(makeState({dmGmReadDenied: true}));

        expect(droppedIds(dispatch)).toEqual([]);
        expect(dispatch).toHaveBeenCalledWith({type: 'MOCK_HIDE_DIRECT_AND_GROUP_CHANNELS'});
    });

    it('drops nothing when the refresh fails', async () => {
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({error: new Error('offline')}));

        await reconcile(makeState());

        expect(droppedIds(dispatch)).toEqual([]);
    });

    it('tells the user when the channel they are looking at is the one denied', async () => {
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({data: [openChannel, dm]}));

        await reconcile(makeState({currentChannelId: deniedChannel.id}));

        expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
            modalId: ModalIdentifiers.CHANNEL_ACCESS_DENIED,
            dialogProps: {channelName: deniedChannel.display_name},
        }));
    });

    it('stays silent when the denied channel is not the one in view', async () => {
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({data: [openChannel, dm]}));

        await reconcile(makeState({currentChannelId: openChannel.id}));

        expect(openModal).not.toHaveBeenCalled();
    });

    // The channel list omits archived channels regardless of policy, so their absence
    // is not a denial.
    it('never drops an archived channel', async () => {
        // Every fixture channel except `archived`; no other test leaves out only that one.
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({data: [openChannel, deniedChannel, dm]}));

        await reconcile(makeState());

        expect(droppedIds(dispatch)).toEqual([]);
    });

    // The response to a run already in flight can predate the change behind a later
    // request, so that request gets a run of its own, shared by any others made meanwhile.
    it('runs one reconcile at a time and reruns once for the requests made meanwhile', async () => {
        let respond: (result: {data: unknown[]}) => void = () => {};
        (fetchAllMyTeamsChannels as jest.Mock).
            mockReturnValueOnce(() => new Promise((resolve) => {
                respond = resolve;
            })).
            mockReturnValue(async () => ({data: [openChannel, dm]}));

        const requests = [
            reconcileChannelReadAccess()(dispatch, makeState(), undefined),
            reconcileChannelReadAccess()(dispatch, makeState(), undefined),
            reconcileChannelReadAccess()(dispatch, makeState(), undefined),
        ];
        expect(fetchAllMyTeamsChannels).toHaveBeenCalledTimes(1);

        // The first response still lists the channel; only the rerun's leaves it out.
        respond({data: [openChannel, deniedChannel, dm, archived]});
        await Promise.all(requests);

        expect(fetchAllMyTeamsChannels).toHaveBeenCalledTimes(2);
        expect(droppedIds(dispatch)).toEqual([deniedChannel.id]);
    });
});

// Runs against the real reducers, with the server's answers stubbed, because what goes
// wrong is what the local state is left holding between runs.
describe('reconcileChannelReadAccess when read access comes back', () => {
    const teamId = 'team1';
    const channelA = {id: 'channel-a', name: 'channel-a', display_name: 'Channel A', team_id: teamId, type: 'O', delete_at: 0} as Channel;
    const channelB = {id: 'channel-b', name: 'channel-b', display_name: 'Channel B', team_id: teamId, type: 'O', delete_at: 0} as Channel;
    const memberOf = (channel: Channel) => ({channel_id: channel.id, user_id: 'user1', roles: 'channel_user'}) as ChannelMembership;

    // The channels the server lets the user read. It leaves the others out of both the
    // channel list and the memberships, without removing the user from them.
    let readable: Channel[];

    const respondWithChannels = (channels: Channel[]) => async (dispatch: DispatchFunc) => {
        dispatch({type: ChannelTypes.RECEIVED_CHANNELS, data: channels});
        return {data: channels};
    };

    beforeEach(() => {
        jest.clearAllMocks();
        (fetchAllMyTeamsChannels as jest.Mock).mockImplementation(() => respondWithChannels([...readable]));
        (fetchChannelsAndMembers as jest.Mock).mockImplementation((id: string) => async (dispatch: DispatchFunc) => {
            const channels = readable.filter((channel) => channel.team_id === id);
            dispatch({type: ChannelTypes.RECEIVED_CHANNELS, teamId: id, data: channels});
            dispatch({type: ChannelTypes.RECEIVED_MY_CHANNEL_MEMBERS, data: channels.map(memberOf)});
            return {data: {channels, channelMembers: channels.map(memberOf)}};
        });
    });

    // A member of both channels, looking at B, where a post ~mentions A.
    function setup() {
        readable = [channelA, channelB];
        const store = configureStore();
        store.dispatch({type: UserTypes.RECEIVED_ME, data: {id: 'user1'}});
        store.dispatch({type: TeamTypes.SELECT_TEAM, data: teamId});
        store.dispatch({type: ChannelTypes.RECEIVED_CHANNELS, teamId, data: readable});
        store.dispatch({type: ChannelTypes.RECEIVED_MY_CHANNEL_MEMBERS, data: readable.map(memberOf)});
        store.dispatch({type: ChannelTypes.SELECT_CHANNEL, data: channelB.id});
        return store;
    }

    const reconcile = (store: ReturnType<typeof setup>) => (store.dispatch as DispatchFunc)(reconcileChannelReadAccess());

    // What a ~channel-a mention in a post renders as.
    const mentionOfA = (store: ReturnType<typeof setup>) => getChannelNameToDisplayNameMap(store.getState())[channelA.name];
    const membershipOfA = (store: ReturnType<typeof setup>) => getMyChannelMemberships(store.getState())[channelA.id];

    it('drops the channel again when access goes, comes back and goes again', async () => {
        const store = setup();

        readable = [channelB];
        await reconcile(store);
        expect(mentionOfA(store)).toBeUndefined();
        expect(fetchChannelsAndMembers).not.toHaveBeenCalled();

        readable = [channelA, channelB];
        await reconcile(store);
        expect(mentionOfA(store)).toBe(channelA.display_name);
        expect(membershipOfA(store)).toBeDefined();
        expect(fetchMyCategories).toHaveBeenCalledWith(teamId);

        readable = [channelB];
        await reconcile(store);
        expect(mentionOfA(store)).toBeUndefined();
        expect(membershipOfA(store)).toBeUndefined();
    });

    // The channel list still had it, but by the membership reload access had gone again.
    it('drops a channel whose access goes again before its membership is back', async () => {
        const store = setup();

        readable = [channelB];
        await reconcile(store);

        (fetchAllMyTeamsChannels as jest.Mock).mockImplementationOnce(() => async (dispatch: DispatchFunc) => {
            const response = await respondWithChannels([channelA, channelB])(dispatch);
            readable = [channelB];
            return response;
        });
        await reconcile(store);

        expect(mentionOfA(store)).toBeUndefined();
        expect(membershipOfA(store)).toBeUndefined();
    });

    // Kept without its membership, the channel would go on resolving in ~mentions after
    // access went again, since only channels with a membership are checked.
    it('retries the restore on the next run when the membership fails to load', async () => {
        const store = setup();

        readable = [channelB];
        await reconcile(store);

        readable = [channelA, channelB];
        (fetchChannelsAndMembers as jest.Mock).mockImplementationOnce(() => async () => ({error: new Error('network')}));
        await reconcile(store);
        expect(mentionOfA(store)).toBeUndefined();
        expect(membershipOfA(store)).toBeUndefined();

        await reconcile(store);
        expect(mentionOfA(store)).toBe(channelA.display_name);
        expect(membershipOfA(store)).toBeDefined();
    });

    // The sidebar shows only the channels in a category, and a channel with its membership
    // back would not be restored again.
    it('retries the restore on the next run when the categories fail to load', async () => {
        const store = setup();

        readable = [channelB];
        await reconcile(store);

        readable = [channelA, channelB];
        (fetchMyCategories as jest.Mock).mockImplementationOnce(() => async () => ({error: new Error('network')}));
        await reconcile(store);
        expect(membershipOfA(store)).toBeUndefined();

        await reconcile(store);
        expect(fetchMyCategories).toHaveBeenCalledTimes(2);
        expect(mentionOfA(store)).toBe(channelA.display_name);
        expect(membershipOfA(store)).toBeDefined();
    });
});

describe('reconcileChannelReadAccessWithJitter', () => {
    let dispatch: jest.Mock;
    let random: jest.SpyInstance;

    beforeEach(() => {
        jest.clearAllMocks();
        jest.useFakeTimers();
        random = jest.spyOn(Math, 'random').mockReturnValue(0.5);
        (fetchAllMyTeamsChannels as jest.Mock).mockReturnValue(async () => ({data: [openChannel, dm]}));
        dispatch = jest.fn((action) => (typeof action === 'function' ? action(dispatch, makeState()) : action));
    });

    afterEach(() => {
        random.mockRestore();
        jest.useRealTimers();
    });

    it('waits a random share of 30 seconds before reconciling', async () => {
        reconcileChannelReadAccessWithJitter()(dispatch, makeState(), undefined);

        await jest.advanceTimersByTimeAsync(14999);
        expect(fetchAllMyTeamsChannels).not.toHaveBeenCalled();

        await jest.advanceTimersByTimeAsync(1);
        expect(fetchAllMyTeamsChannels).toHaveBeenCalledTimes(1);
        expect(droppedIds(dispatch)).toEqual([deniedChannel.id]);
    });

    // The waiting reconcile has yet to fetch, so it covers every event before it does.
    it('folds the events that arrive while one waits into it', async () => {
        reconcileChannelReadAccessWithJitter()(dispatch, makeState(), undefined);
        await jest.advanceTimersByTimeAsync(10000);
        reconcileChannelReadAccessWithJitter()(dispatch, makeState(), undefined);

        await jest.runAllTimersAsync();

        expect(fetchAllMyTeamsChannels).toHaveBeenCalledTimes(1);
    });
});
