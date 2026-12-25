// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Fixtures shared by the call menu's tests and the tests of the wrappers that place it in the channel header and the
// profile popover.

import React from 'react';

import type {UserPropertyField} from '@mattermost/types/properties_user';

import {TestHelper} from 'utils/test_helper';

import type {CallButtonAction} from 'types/store/plugins';

import type {CallMenuRows} from './call_menu_items';
import type {DialablePhone} from './use_phone_call';

export const currentUserId = 'current_user';
export const userId = 'user1';

export const dmChannel = TestHelper.getChannelMock({
    id: 'dm_channel_id',
    name: `${currentUserId}__${userId}`,
    display_name: `${currentUserId}__${userId}`,
    type: 'D',
    delete_at: 0,
});
export const openChannel = TestHelper.getChannelMock({id: 'open_channel_id', name: 'town-square', type: 'O', delete_at: 0});
export const privateChannel = TestHelper.getChannelMock({id: 'private_channel_id', name: 'private', type: 'P', delete_at: 0});
export const groupChannel = TestHelper.getChannelMock({id: 'group_channel_id', name: 'group', type: 'G', delete_at: 0});
export const channelMember = TestHelper.getChannelMembershipMock({channel_id: dmChannel.id});

export const phoneField = (id: string, name: string, attrs: Partial<UserPropertyField['attrs']> = {}) => ({
    id,
    name,
    type: 'text',
    attrs: {sort_order: 0, visibility: 'when_set', value_type: 'phone', ...attrs},
} as UserPropertyField);

export const dsnField = phoneField('dsn', 'DSN');

// A Mattermost Calls registration, as an older plugin made it: a start action, and a phone action unless left out.
export const makeCallButton = (withPhoneAction = true, extra: Partial<CallButtonAction> = {}) => ({
    id: 'call_button',
    pluginId: 'com.mattermost.calls',
    icon: <button>{'Plugin call button'}</button>,
    labels: <span>{'Plugin dropdown button'}</span>,
    startCallAction: jest.fn(),
    startPhoneCallAction: withPhoneAction ? jest.fn() : undefined,
    ...extra,
} as unknown as CallButtonAction);

// A Mattermost Calls registration that also opens call settings, as plugins with the call menu make it.
export const makeStartMenuCallButton = (withPhoneAction = true, extra: Partial<CallButtonAction> = {}) => makeCallButton(withPhoneAction, {
    callSettingsAction: jest.fn(),
    ...extra,
});

export type StateOptions = {
    callButtons: CallButtonAction[];
    callsInstalled?: boolean;
    dialing?: boolean;
    groupCallsAllowed?: boolean;
    defaultEnabled?: boolean;
    calls?: object;
    sessions?: object;
    channels?: object;
    otherUserDeleteAt?: number;

    // This client's own call, as Calls keeps it: the channel it is in or connecting to, and whether it connects.
    currentCallChannelId?: string;
    clientConnecting?: boolean;

    // The channel this client is starting or joining a call in, as newer Calls keeps it; left out as older Calls does.
    connectingChannelId?: string;
    maxCallParticipants?: number;
};

// makeState is a store with the DM between the current user and the other user, who has a DSN phone number.
export const makeState = (opts: StateOptions) => ({
    'plugins-com.mattermost.calls': {
        callsConfig: {
            DefaultEnabled: opts.defaultEnabled ?? true,
            EnableSIPOutbound: opts.dialing ?? true,
            GroupCallsAllowed: opts.groupCallsAllowed ?? true,
            MaxCallParticipants: opts.maxCallParticipants ?? 0,
        },
        calls: opts.calls ?? {},
        sessions: opts.sessions ?? {},
        channels: opts.channels ?? {},
        clientStateReducer: opts.currentCallChannelId ? {channelID: opts.currentCallChannelId} : null,
        clientConnecting: opts.clientConnecting ?? false,
        ...(opts.connectingChannelId === undefined ? {} : {connectingChannelID: opts.connectingChannelId}),
    },
    plugins: {
        plugins: opts.callsInstalled === false ? {} : {'com.mattermost.calls': {id: 'com.mattermost.calls', version: '1.0.0'}},
        components: {CallButton: opts.callButtons},
    },
    entities: {
        general: {customProfileAttributes: {[dsnField.id]: dsnField}},
        channels: {
            currentChannelId: dmChannel.id,
            channels: {[dmChannel.id]: dmChannel},
            myMembers: {[dmChannel.id]: channelMember},
        },
        users: {
            currentUserId,
            profiles: {
                [currentUserId]: TestHelper.getUserMock({id: currentUserId, roles: 'system_user'}),
                [userId]: TestHelper.getUserMock({
                    id: userId,
                    username: 'leonard',
                    delete_at: opts.otherUserDeleteAt ?? 0,
                    custom_profile_attributes: {[dsnField.id]: '312-555-0174'},
                }),
            },
        },
    },
    views: {rhs: {isSidebarOpen: false}},
});

export const callsV2PluginId = 'com.mattermost.calls_v2';

// asCallsV2 is the state with Calls v2 installed in place of v1: its plugin entry and state under v2's id. Render it
// with callsV2RenderOptions, and register Calls' call button with pluginId callsV2PluginId.
export const asCallsV2 = (state: ReturnType<typeof makeState>) => {
    const {'plugins-com.mattermost.calls': callsState, ...rest} = state;
    return {
        ...rest,
        [`plugins-${callsV2PluginId}`]: callsState,
        plugins: {...state.plugins, plugins: {[callsV2PluginId]: {id: callsV2PluginId, version: '2.0.0'}}},
    };
};

export const callsV2RenderOptions = {pluginReducers: [`plugins-${callsV2PluginId}`]};

// This client is in the DM's call.
export const inCall = {sessions: {[dmChannel.id]: {session1: {user_id: currentUserId}}}, currentCallChannelId: dmChannel.id};

export const renderOptions = {pluginReducers: ['plugins-com.mattermost.calls']};

export const mockClipboard = (writeText: jest.Mock) => Object.defineProperty(navigator, 'clipboard', {value: {writeText}, configurable: true});

export const resetClipboard = () => Object.defineProperty(navigator, 'clipboard', {value: undefined, configurable: true});

export const callLink = 'https://example.com/team/channels/town-square?join_call=true';

export const dsnPhone: DialablePhone = {fieldId: 'dsn', label: 'DSN', number: '312-555-0174'};

// makeRows is what the call button's menu offers: nothing unless the test passes rows to show and what they do.
export const makeRows = (rows: Partial<CallMenuRows> = {}): CallMenuRows => ({
    phones: [],
    pluginItems: [],
    onPhoneCall: jest.fn(),
    ...rows,
});
