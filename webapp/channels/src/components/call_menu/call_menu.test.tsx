// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import * as channelActions from 'mattermost-redux/actions/channels';

import ChannelHeaderCallMenuWrapper from 'components/channel_header/channel_header_call_menu_wrapper';
import ProfilePopoverCallMenuWrapper from 'components/profile_popover/profile_popover_call_menu_wrapper';

import {act, fireEvent, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {CallButtonAction} from 'types/store/plugins';

import {getDialablePhones} from './use_phone_call_options';

const currentUserId = 'current_user';
const userId = 'user1';
const dmChannel = TestHelper.getChannelMock({
    id: 'dm_channel_id',
    name: `${currentUserId}__${userId}`,
    display_name: `${currentUserId}__${userId}`,
    type: 'D',
    delete_at: 0,
});
const openChannel = TestHelper.getChannelMock({id: 'open_channel_id', name: 'town-square', type: 'O', delete_at: 0});
const privateChannel = TestHelper.getChannelMock({id: 'private_channel_id', name: 'private', type: 'P', delete_at: 0});
const groupChannel = TestHelper.getChannelMock({id: 'group_channel_id', name: 'group', type: 'G', delete_at: 0});
const channelMember = TestHelper.getChannelMembershipMock({channel_id: dmChannel.id});

const phoneField = (id: string, name: string, attrs: Partial<UserPropertyField['attrs']> = {}) => ({
    id,
    name,
    type: 'text',
    attrs: {sort_order: 0, visibility: 'when_set', value_type: 'phone', ...attrs},
} as UserPropertyField);

const dsnField = phoneField('dsn', 'DSN');

const makeCallButton = (withPhoneAction = true, extra: Partial<CallButtonAction> = {}) => ({
    id: 'call_button',
    pluginId: 'com.mattermost.calls',
    button: <button>{'Plugin call button'}</button>,
    dropdownButton: <span>{'Plugin dropdown button'}</span>,
    startCallAction: jest.fn(),
    startPhoneCallAction: withPhoneAction ? jest.fn() : undefined,
    ...extra,
} as unknown as CallButtonAction);

const makeStartMenuCallButton = (withPhoneAction = true, extra: Partial<CallButtonAction> = {}) => makeCallButton(withPhoneAction, {
    callSettingsAction: jest.fn(),
    ...extra,
});

type StateOptions = {
    callButtons: CallButtonAction[];
    callsInstalled?: boolean;
    dialing?: boolean;
    groupCallsAllowed?: boolean;
    defaultEnabled?: boolean;
    calls?: object;
    sessions?: object;
    channels?: object;
    otherUserDeleteAt?: number;
};

const makeState = (opts: StateOptions) => ({
    'plugins-com.mattermost.calls': {
        callsConfig: {
            DefaultEnabled: opts.defaultEnabled ?? true,
            EnableSIPOutbound: opts.dialing ?? true,
            GroupCallsAllowed: opts.groupCallsAllowed ?? true,
        },
        calls: opts.calls ?? {},
        sessions: opts.sessions ?? {},
        channels: opts.channels ?? {},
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

describe('getDialablePhones', () => {
    test('returns the phone attributes that have a value', () => {
        const fields = [
            dsnField,
            phoneField('mobile', 'mobile_phone', {display_name: 'Mobile'}),
            phoneField('empty', 'Empty'),
            {...phoneField('email', 'Email'), attrs: {...dsnField.attrs, value_type: 'email'}} as UserPropertyField,
        ];

        expect(getDialablePhones(fields, {dsn: ' 312-555-0174 ', mobile: '+1 555 0100', empty: '', email: 'a@b.c'})).toEqual([
            {fieldId: 'dsn', label: 'DSN', number: '312-555-0174'},
            {fieldId: 'mobile', label: 'Mobile', number: '+1 555 0100'},
        ]);
    });

    test('skips attributes the profile popover hides', () => {
        const fields = [
            phoneField('hidden', 'Hidden', {visibility: 'hidden'}),
            phoneField('source_only', 'Source only', {access_mode: 'source_only'}),
        ];

        expect(getDialablePhones(fields, {hidden: '1', source_only: '2'})).toEqual([]);
    });

    test('is empty until the values load', () => {
        expect(getDialablePhones([dsnField], undefined)).toEqual([]);
    });
});

const renderPopoverButton = (state: ReturnType<typeof makeState>, hide = jest.fn()) => renderWithContext(
    <ProfilePopoverCallMenuWrapper
        userId={userId}
        currentUserId={currentUserId}
        hide={hide}
    />,
    state,
    {pluginReducers: ['plugins-com.mattermost.calls']},
);

describe('profile popover call button', () => {
    test('opens the menu instead of starting a call', async () => {
        const callButton = makeCallButton();
        renderPopoverButton(makeState({callButtons: [callButton]}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        expect(screen.getByRole('menuitem', {name: 'Start call'})).toBeInTheDocument();
        expect(screen.getByText('Call DSN')).toBeInTheDocument();
        expect(screen.getByText('312-555-0174')).toBeInTheDocument();
        expect(callButton.startCallAction).not.toHaveBeenCalled();
    });

    test('dials a number through the plugin and closes the popover', async () => {
        const callButton = makeCallButton();
        const hide = jest.fn();
        renderPopoverButton(makeState({callButtons: [callButton]}), hide);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByText('Call DSN'));

        await waitFor(() => expect(callButton.startPhoneCallAction).toHaveBeenCalledWith({number: '312-555-0174', userId, label: 'DSN', fieldId: 'dsn'}));
        expect(hide).toHaveBeenCalled();
        expect(callButton.startCallAction).not.toHaveBeenCalled();
    });

    test('starts a call in the DM from the menu', async () => {
        const callButton = makeCallButton();
        renderPopoverButton(makeState({callButtons: [callButton]}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
    });

    test.each([
        ['the plugin has no phone action', {callButtons: [makeCallButton(false)]}],
        ['outbound dialing is off', {callButtons: [makeCallButton()], dialing: false}],
    ])('opens the new menu when %s', async (_label, opts) => {
        renderPopoverButton(makeState(opts));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));
        await waitFor(() => expect(opts.callButtons[0].startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
    });

    test('offers Join call when the other person is already in the direct message call', async () => {
        const callButton = makeCallButton();
        renderPopoverButton(makeState({
            callButtons: [callButton],
            sessions: {[dmChannel.id]: {session1: {user_id: userId}}},
        }));

        await userEvent.click(screen.getByRole('button', {name: 'Join call'}));
        expect(screen.queryByRole('menuitem', {name: 'Start call'})).not.toBeInTheDocument();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Join call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledTimes(1));
    });
});

describe('profile popover call button availability', () => {
    test('renders nothing when only a third-party provider is installed', () => {
        const zoom = makeCallButton(false, {pluginId: 'provider.zoom', dropdownText: 'Zoom meeting'});
        renderPopoverButton(makeState({callButtons: [zoom], callsInstalled: false}));

        expect(screen.queryByRole('button')).not.toBeInTheDocument();
    });

    test('leaves Start call out of the menu for a deactivated user, and keeps the reason on the button', async () => {
        const callButton = makeStartMenuCallButton();
        renderPopoverButton(makeState({callButtons: [callButton], otherUserDeleteAt: 1}));

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAccessibleDescription('Calls are not available with a deactivated user.');
        await userEvent.click(button);
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
    });

    test('ignores clicks for a moment after the right-hand sidebar closes', async () => {
        jest.useFakeTimers();
        try {
            const callButton = makeCallButton();
            const state = makeState({callButtons: [callButton]});
            state.views.rhs.isSidebarOpen = true;
            const {updateStoreState} = renderPopoverButton(state);
            expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();

            updateStoreState({...state, views: {rhs: {isSidebarOpen: false}}});
            expect(screen.getByRole('button', {name: 'Start call'})).toBeDisabled();

            act(() => {
                jest.runOnlyPendingTimers();
            });
            expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();
        } finally {
            jest.useRealTimers();
        }
    });
});

// The header reads its channel, membership and calling plugins from the store, so put them there.
const inHeader = (state: ReturnType<typeof makeState>, callButtons: CallButtonAction[], channel: Channel) => ({
    ...state,
    plugins: {...state.plugins, components: {...state.plugins.components, CallButton: callButtons}},
    entities: {
        ...state.entities,
        channels: {
            ...state.entities.channels,
            currentChannelId: channel.id,
            channels: {...state.entities.channels.channels, [channel.id]: channel},
            myMembers: {...state.entities.channels.myMembers, [channel.id]: {...channelMember, channel_id: channel.id}},
        },
    },
});

const renderHeaderButton = (callButtons: CallButtonAction[], channel = dmChannel, state = makeState({callButtons})) => renderWithContext(
    <ChannelHeaderCallMenuWrapper/>,
    inHeader(state, callButtons, channel),
    {pluginReducers: ['plugins-com.mattermost.calls']},
);

// In the channel header, Start call (or the call's state) acts, and the chevron beside it opens the menu.
const openHeaderMenu = () => userEvent.click(screen.getByRole('button', {name: 'Call options'}));

describe('channel header call button', () => {
    test('in a DM, the chevron opens the menu without starting a call', async () => {
        const callButton = makeCallButton();
        renderHeaderButton([callButton]);

        expect(screen.getByRole('group')).toContainElement(screen.getByRole('button', {name: 'Start call'}));
        await openHeaderMenu();

        expect(screen.getByRole('menuitem', {name: 'Start call'})).toBeInTheDocument();
        expect(screen.getByText('Call DSN')).toBeInTheDocument();
        expect(callButton.startCallAction).not.toHaveBeenCalled();
    });

    test('dials a number or starts a call from the menu', async () => {
        const callButton = makeCallButton();
        renderHeaderButton([callButton]);

        await openHeaderMenu();
        await userEvent.click(screen.getByText('Call DSN'));
        await waitFor(() => expect(callButton.startPhoneCallAction).toHaveBeenCalledWith({number: '312-555-0174', userId, label: 'DSN', fieldId: 'dsn'}));

        await openHeaderMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(expect.objectContaining({id: dmChannel.id}), channelMember));
    });

    test('with only a third-party provider, lists its own row without a Mattermost call heading', async () => {
        const callButton = makeCallButton(false, {pluginId: 'provider.zoom', dropdownText: 'Zoom meeting', icon: <svg data-testid='zoomIcon'/>});
        renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], callsInstalled: false}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Zoom meeting']);
        expect(screen.getByRole('menuitem', {name: 'Zoom meeting'})).toContainElement(screen.getByTestId('zoomIcon'));
        expect(screen.queryByText('Mattermost call')).not.toBeInTheDocument();
        expect(screen.queryByText('Others')).not.toBeInTheDocument();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Zoom meeting'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalled());
    });

    test('lists a third-party plugin that registered only a button, using that button as its row', async () => {
        const callButton = makeCallButton(false, {
            pluginId: 'provider.old',
            button: <span>{'Old meeting'}</span>,
            dropdownButton: undefined,
        });
        renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], callsInstalled: false}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Old meeting'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalled());
    });

    test.each([
        ['a text row', {dropdownText: 'Zoom meeting'}, 'Zoom meeting'],
        ['a button-only row with a start action', {button: <span>{'Old meeting'}</span>, dropdownButton: undefined}, 'Old meeting'],
    ])('starts a third-party call from %s with the keyboard', async (_label, overrides, rowName) => {
        for (const key of ['{Enter}', ' ']) {
            const callButton = makeCallButton(false, {pluginId: 'provider.zoom', ...overrides});
            const {unmount} = renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], callsInstalled: false}));

            // eslint-disable-next-line no-await-in-loop
            await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
            screen.getByRole('menuitem', {name: rowName}).focus();
            // eslint-disable-next-line no-await-in-loop
            await userEvent.keyboard(key);
            // eslint-disable-next-line no-await-in-loop
            await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledTimes(1));
            unmount();
        }
    });

    test.each(['{Enter}', ' '])('runs a button-only plugin\'s own handler when its row is activated with %j', async (key) => {
        const onClick = jest.fn();
        const callButton = makeCallButton(false, {
            pluginId: 'provider.old',
            button: <button onClick={onClick}>{'Old meeting'}</button>,
            dropdownButton: undefined,
            startCallAction: undefined,
        });
        renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], callsInstalled: false}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        screen.getByRole('menuitem', {name: 'Old meeting'}).focus();
        await userEvent.keyboard(key);

        expect(onClick).toHaveBeenCalledTimes(1);
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    });

    test('outside a DM, uses the new menu for an older plugin', async () => {
        const callButton = makeCallButton();
        renderHeaderButton([callButton], openChannel);

        await openHeaderMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalled());
    });

    test('in a group message, offers a link but no phone numbers and starts the call in the group', async () => {
        const callButton = makeStartMenuCallButton(true, {getCallLink: jest.fn()});
        renderHeaderButton([callButton], groupChannel);

        await openHeaderMenu();
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Start call', 'Copy call link', 'Call settings']);
        expect(screen.getAllByRole('separator')).toHaveLength(1);

        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(groupChannel, {...channelMember, channel_id: groupChannel.id}));
    });

    test('hides the button outside DMs when the license only allows DM calls', () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], groupCallsAllowed: false}));

        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();
    });

    test('keeps the button in DMs when the license only allows DM calls', () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], dmChannel, makeState({callButtons: [callButton], groupCallsAllowed: false}));

        expect(screen.getByRole('button', {name: 'Start call'})).toBeInTheDocument();
    });

    test('hides the button when calls are disabled in the channel, but keeps other providers', async () => {
        const callButton = makeStartMenuCallButton();
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', dropdownText: 'Meet elsewhere'});
        const {unmount} = renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], channels: {[openChannel.id]: {enabled: false}}}));
        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();
        unmount();

        renderHeaderButton([callButton, other], openChannel, makeState({callButtons: [callButton, other], channels: {[openChannel.id]: {enabled: false}}}));
        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Meet elsewhere']);
    });

    test('in test mode, lets a non-admin click Start call so the plugin can explain test mode', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], defaultEnabled: false}));

        await openHeaderMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalled());
    });

    test('offers Join call when a channel call can be joined', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], calls: {[openChannel.id]: {id: 'call'}}}));

        expect(screen.getByRole('button', {name: 'Join call'})).toBeEnabled();
        await openHeaderMenu();
        expect(screen.queryByRole('menuitem', {name: 'Start call'})).not.toBeInTheDocument();
        expect(screen.getByRole('menuitem', {name: 'Join call'})).toBeEnabled();
    });

    test('disables Start call in an archived channel, says why in its tooltip, and leaves it out of the menu', async () => {
        const callButton = makeStartMenuCallButton();
        const archived = {...privateChannel, delete_at: 1};
        renderHeaderButton([callButton], archived, makeState({callButtons: [callButton]}));

        // Start call is disabled, and its tooltip and description give the reason. Clicking it does nothing.
        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toBeDisabled();
        expect(button).toHaveAccessibleDescription('Calls are not available in archived channels.');
        await userEvent.hover(button.parentElement!);
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Calls are not available in archived channels.');
        await userEvent.click(button);
        expect(callButton.startCallAction).not.toHaveBeenCalled();
        expect(screen.getByRole('button', {name: 'Call options'})).not.toHaveAccessibleDescription();

        // The menu offers only what still works here, and focuses its first row.
        await openHeaderMenu();
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus());
    });

    test('disables the chevron when Start call is unavailable and the menu has nothing else to offer', () => {
        const callButton = makeCallButton(false);
        renderHeaderButton([callButton], dmChannel, makeState({callButtons: [callButton], otherUserDeleteAt: 1}));

        expect(screen.getByRole('button', {name: 'Start call'})).toBeDisabled();
        expect(screen.getByRole('button', {name: 'Call options'})).toBeDisabled();
    });

    test('gives the button no description while Start call is available', () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], privateChannel, makeState({callButtons: [callButton]}));

        expect(screen.getByRole('button', {name: 'Start call'})).not.toHaveAccessibleDescription();
    });

    test('disables Start call in a DM with a deactivated user, and leaves it out of the menu', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], dmChannel, makeState({callButtons: [callButton], otherUserDeleteAt: 1}));

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAccessibleDescription('Calls are not available with a deactivated user.');
        expect(button).toBeDisabled();

        await openHeaderMenu();
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
        expect(screen.queryByText('Call DSN')).not.toBeInTheDocument();
    });

    test('offers Join call while someone else is in the direct-message call', async () => {
        const callButton = makeCallButton();
        renderHeaderButton([callButton], dmChannel, makeState({
            callButtons: [callButton],
            sessions: {[dmChannel.id]: {session1: {user_id: userId}}},
        }));

        expect(screen.getByRole('button', {name: 'Join call'})).toBeInTheDocument();
        expect(screen.queryByText('Plugin call button')).not.toBeInTheDocument();
    });

    test('with only third-party providers, uses the new menu without a blank first group', async () => {
        const first = makeCallButton(false, {id: 'first', pluginId: 'provider.one', dropdownText: 'First service'});
        const second = makeCallButton(false, {id: 'second', pluginId: 'provider.two', dropdownButton: <span>{'Second service'}</span>});
        const callButtons = [first, second];
        renderHeaderButton(callButtons, openChannel, makeState({callButtons, callsInstalled: false}));

        const trigger = screen.getByRole('button', {name: 'Start call'});
        trigger.focus();
        await userEvent.keyboard('{Enter}');
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['First service', 'Second service']);
        expect(screen.queryByText('Others')).not.toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'First service'})).toHaveFocus());
        await userEvent.keyboard('{ArrowDown}{Enter}');
        await waitFor(() => expect(second.startCallAction).toHaveBeenCalledWith(openChannel, {...channelMember, channel_id: openChannel.id}));
        expect(first.startCallAction).not.toHaveBeenCalled();
    });

    test('offers Join call when a channel call is ongoing and this user has not joined', async () => {
        const calls = makeStartMenuCallButton(false, {dropdownText: 'Start call', dropdownButton: <span>{'Join call'}</span>});
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', dropdownText: 'Meet elsewhere'});
        const callButtons = [other, calls];
        renderHeaderButton(callButtons, openChannel, makeState({callButtons, calls: {[openChannel.id]: {id: 'call'}}}));

        expect(screen.getByRole('button', {name: 'Join call'})).toBeEnabled();
        await openHeaderMenu();
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Join call', 'Call settings', 'Meet elsewhere']);
        expect(screen.getByRole('menuitem', {name: 'Meet elsewhere'})).toHaveAccessibleDescription('Others');
        expect(screen.queryByRole('menuitem', {name: 'Start call'})).not.toBeInTheDocument();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Join call'}));
        await waitFor(() => expect(calls.startCallAction).toHaveBeenCalledTimes(1));
    });

    test('starts or joins the call from the left half without opening the menu', async () => {
        const callButton = makeStartMenuCallButton();
        const {unmount} = renderHeaderButton([callButton], openChannel);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(openChannel, {...channelMember, channel_id: openChannel.id}));
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
        unmount();

        const joinButton = makeStartMenuCallButton();
        renderHeaderButton([joinButton], openChannel, makeState({callButtons: [joinButton], calls: {[openChannel.id]: {id: 'call'}}}));
        await userEvent.click(screen.getByRole('button', {name: 'Join call'}));
        await waitFor(() => expect(joinButton.startCallAction).toHaveBeenCalledTimes(1));
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('reaches each half separately from the keyboard, and the chevron opens the menu', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], openChannel);
        const start = screen.getByRole('button', {name: 'Start call'});
        const options = screen.getByRole('button', {name: 'Call options'});
        expect(start).not.toHaveAttribute('aria-haspopup');
        expect(options).toHaveAttribute('aria-haspopup', 'true');
        expect(options).toHaveAttribute('aria-expanded', 'false');

        start.focus();
        await userEvent.tab();
        expect(options).toHaveFocus();
        await userEvent.keyboard('{Enter}');
        expect(options).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByRole('menu', {name: 'Call options'})).toBeInTheDocument();
        expect(callButton.startCallAction).not.toHaveBeenCalled();
    });

    test('during a call, disables In call on the left half and keeps the chevron opening the menu', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], dmChannel, makeState({callButtons: [callButton], ...inCall}));

        const button = screen.getByRole('button', {name: 'In call'});
        expect(button).toBeDisabled();
        await userEvent.click(button);
        expect(callButton.startCallAction).not.toHaveBeenCalled();
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();

        const options = screen.getByRole('button', {name: 'Call options'});
        expect(options).toBeEnabled();
        await userEvent.click(options);
        expect(screen.getByRole('menuitem', {name: 'In call'})).toBeInTheDocument();
    });

    test('while connecting, shows the spinner on the left half and disables both halves', () => {
        const callButton = makeStartMenuCallButton(false, {isInCall: () => true, isConnecting: () => true});
        renderHeaderButton([callButton], dmChannel, makeState({callButtons: [callButton]}));

        const start = screen.getByRole('button', {name: 'Starting call…'});
        expect(start).toBeDisabled();
        expect(start.querySelector('[class*="spinner"]')).not.toBeNull();

        const options = screen.getByRole('button', {name: 'Call options'});
        expect(options).toBeDisabled();
        expect(options.querySelector('[class*="spinner"]')).toBeNull();
        fireEvent.click(options);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('without Mattermost Calls, falls back to one button that opens the menu', async () => {
        const zoom = makeCallButton(false, {pluginId: 'provider.zoom', dropdownText: 'Zoom meeting'});
        renderHeaderButton([zoom], openChannel, makeState({callButtons: [zoom], callsInstalled: false}));

        expect(screen.queryByRole('group')).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();
        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        expect(screen.getByRole('menuitem', {name: 'Zoom meeting'})).toBeInTheDocument();
    });
});

const inCall = {sessions: {[dmChannel.id]: {session1: {user_id: currentUserId}}}};

const renderOptions = {pluginReducers: ['plugins-com.mattermost.calls']};

describe.each(['header', 'profile'])('call providers in the %s', (surface) => {
    function renderProviders(callButtons: CallButtonAction[], extra: Partial<StateOptions> = {}) {
        const state = makeState({callButtons, ...extra});
        const hide = jest.fn();
        if (surface === 'header') {
            renderHeaderButton(callButtons, dmChannel, state);
        } else {
            state.entities.channels.currentChannelId = openChannel.id;
            renderPopoverButton(state, hide);
        }
        return hide;
    }

    // The header opens the menu from the chevron beside Start call; the popover's one button opens it.
    const menuButton = (name: string) => screen.getByRole('button', {name: surface === 'header' ? 'Call options' : name});

    test('prefers the registered label and icon, then the phone icon, then the custom row without an extra icon', async () => {
        const calls = makeStartMenuCallButton(true, {getCallLink: () => 'link'});
        const branded = makeCallButton(false, {
            id: 'branded', pluginId: 'provider.branded', dropdownText: <strong>{'Video meeting'}</strong>, icon: <svg data-testid='brandIcon'/>,
        });
        const plain = makeCallButton(false, {id: 'plain', pluginId: 'provider.plain', dropdownText: 'Audio meeting'});
        const legacy = makeCallButton(false, {
            id: 'legacy',
            pluginId: 'provider.legacy',
            icon: <svg data-testid='unusedIcon'/>,
            dropdownButton: (
                <button className='style--none call-button-dropdown'>
                    <svg data-testid='customIcon'/>
                    <span>{'Custom meeting'}</span>
                </button>
            ),
        });
        const hide = renderProviders([branded, calls, plain, legacy]);

        await userEvent.click(menuButton('Start call'));
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual([
            'Start call', 'Copy call link', 'Call DSN312-555-0174', 'Call settings', 'Video meeting', 'Audio meeting', 'Custom meeting',
        ]);
        expect(screen.getByRole('menuitem', {name: 'Video meeting'})).toContainElement(screen.getByTestId('brandIcon'));
        const defaultPhone = screen.getByRole('menuitem', {name: 'Start call'}).querySelector('svg');
        expect(defaultPhone).not.toBeNull();
        expect(screen.getByRole('menuitem', {name: 'Audio meeting'}).querySelector('svg')?.innerHTML).toBe(defaultPhone?.innerHTML);
        const customRow = screen.getByRole('menuitem', {name: 'Custom meeting'});
        expect(customRow).toContainElement(screen.getByTestId('customIcon'));
        expect(customRow.querySelectorAll('svg')).toHaveLength(1);
        expect(screen.queryByText('Plugin dropdown button')).not.toBeInTheDocument();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Audio meeting'}));
        await waitFor(() => expect(plain.startCallAction).toHaveBeenCalledWith(expect.objectContaining({id: dmChannel.id}), channelMember));
        expect(branded.startCallAction).not.toHaveBeenCalled();
        expect(calls.startCallAction).not.toHaveBeenCalled();
        if (surface === 'profile') {
            expect(hide).toHaveBeenCalledTimes(1);
        }
        await userEvent.click(menuButton('Start call'));
        await userEvent.click(screen.getByRole('button', {name: 'Custom meeting'}));
        await waitFor(() => expect(legacy.startCallAction).toHaveBeenCalledTimes(1));
    });

    test('keeps other providers reachable when already in a Mattermost call', async () => {
        const calls = makeStartMenuCallButton();
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', dropdownText: 'Other service'});
        renderProviders([calls, other], inCall);

        await userEvent.click(menuButton('In call'));
        expect(screen.getByRole('menuitem', {name: 'In call'})).toHaveAttribute('aria-disabled', 'true');
        await userEvent.click(screen.getByRole('menuitem', {name: 'Other service'}));
        await waitFor(() => expect(other.startCallAction).toHaveBeenCalledTimes(1));
        expect(calls.startCallAction).not.toHaveBeenCalled();
    });
});

describe.each([
    ['channel header', (callButton: CallButtonAction, state: ReturnType<typeof makeState>, hide = jest.fn()) => ({
        hide,
        ...renderWithContext(
            <ChannelHeaderCallMenuWrapper/>,
            inHeader(state, [callButton], dmChannel),
            renderOptions,
        ),
    })],
    ['profile popover', (_callButton: CallButtonAction, state: ReturnType<typeof makeState>, hide = jest.fn()) => ({
        hide,
        ...renderWithContext(
            <ProfilePopoverCallMenuWrapper
                userId={userId}
                currentUserId={currentUserId}
                hide={hide}
            />,
            state,
            renderOptions,
        ),
    })],
])('Start call menu in the %s', (surface, renderButton) => {
    // The header opens the menu from the chevron beside Start call; the popover's one button opens it.
    const menuButton = (name: string) => screen.getByRole('button', {name: surface === 'channel header' ? 'Call options' : name});
    const openMenu = () => userEvent.click(menuButton('Start call'));
    const menuItemNames = () => screen.getAllByRole('menuitem').map((item) => item.textContent);

    test('without phone numbers, offers a call and call settings, split by a separator', async () => {
        const callButton = makeStartMenuCallButton(false);
        renderButton(callButton, makeState({callButtons: [callButton]}));

        await openMenu();

        expect(menuItemNames()).toEqual(['Start call', 'Call settings']);
        expect(screen.getByText('Mattermost call')).toBeInTheDocument();
        expect(screen.getAllByRole('separator')).toHaveLength(1);
        expect(callButton.startCallAction).not.toHaveBeenCalled();
    });

    test('with phone numbers, puts them between separators and titles each section', async () => {
        const callButton = makeStartMenuCallButton();
        renderButton(callButton, makeState({callButtons: [callButton]}));

        await openMenu();

        expect(menuItemNames()).toEqual(['Start call', 'Call DSN312-555-0174', 'Call settings']);
        expect(screen.getAllByRole('separator')).toHaveLength(2);
        expect(screen.getByText('Mattermost call')).toBeInTheDocument();
        expect(screen.getByText('Phone call')).toBeInTheDocument();
    });

    test('runs each action through the plugin', async () => {
        const callButton = makeStartMenuCallButton();
        const {hide} = renderButton(callButton, makeState({callButtons: [callButton]}));

        await openMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Call settings'}));
        await waitFor(() => expect(callButton.callSettingsAction).toHaveBeenCalled());

        await openMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: /Call DSN/}));
        await waitFor(() => expect(callButton.startPhoneCallAction).toHaveBeenCalledWith({number: '312-555-0174', userId, label: 'DSN', fieldId: 'dsn'}));

        await openMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(expect.objectContaining({id: dmChannel.id}), channelMember));

        if (surface === 'profile popover') {
            expect(hide).toHaveBeenCalledTimes(3);
        }
    });

    test('leaves out call settings when the plugin only passes isInCall', async () => {
        const callButton = makeStartMenuCallButton(false, {callSettingsAction: undefined, isInCall: () => false});
        renderButton(callButton, makeState({callButtons: [callButton]}));

        await openMenu();

        expect(menuItemNames()).toEqual(['Start call']);
        expect(screen.getByText('Mattermost call')).toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
    });

    test('works from the keyboard and returns focus to the button on Escape', async () => {
        const callButton = makeStartMenuCallButton();
        renderButton(callButton, makeState({callButtons: [callButton]}));
        const button = menuButton('Start call');
        expect(button).toHaveAttribute('aria-haspopup', 'true');
        expect(button).toHaveAttribute('aria-expanded', 'false');

        button.focus();
        await userEvent.keyboard('{Enter}');

        expect(button).toHaveAttribute('aria-expanded', 'true');
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Start call'})).toHaveFocus());
        await userEvent.keyboard('{ArrowDown}');
        expect(screen.getByRole('menuitem', {name: /Call DSN/})).toHaveFocus();
        await userEvent.keyboard('{End}');
        expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus();
        await userEvent.keyboard('{Home}');
        expect(screen.getByRole('menuitem', {name: 'Start call'})).toHaveFocus();

        await userEvent.keyboard('{Escape}');
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
        expect(button).toHaveFocus();
    });

    test('keeps the menu during a call, offering Copy call link and Call settings', async () => {
        const callButton = makeStartMenuCallButton(true, {getCallLink: () => 'link'});
        renderButton(callButton, makeState({callButtons: [callButton], ...inCall}));

        expect(screen.getByRole('button', {name: 'In call'})).toBeInTheDocument();
        const button = menuButton('In call');
        expect(button).toHaveAttribute('aria-haspopup', 'true');
        expect(button).not.toHaveAttribute('aria-pressed');
        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();

        button.focus();
        await userEvent.keyboard('{Enter}');

        // No phone numbers or Start call while in a call. The In call row takes focus, so it is read first.
        expect(menuItemNames()).toEqual(['In call', 'Copy call link', 'Call settings']);
        const inCallItem = screen.getByRole('menuitem', {name: 'In call'});
        expect(inCallItem).toHaveAttribute('aria-disabled', 'true');
        await waitFor(() => expect(inCallItem).toHaveFocus());
        await userEvent.keyboard('{ArrowDown}');
        expect(screen.getByRole('menuitem', {name: 'Copy call link'})).toHaveFocus();

        await userEvent.click(screen.getByRole('menuitem', {name: 'Call settings'}));
        await waitFor(() => expect(callButton.callSettingsAction).toHaveBeenCalled());
        expect(callButton.startCallAction).not.toHaveBeenCalled();
    });

    test('with an older Calls plugin, focuses In call when it is the menu\'s only row', async () => {
        const callButton = makeCallButton(false);
        renderButton(callButton, makeState({callButtons: [callButton], ...inCall}));

        menuButton('In call').focus();
        await userEvent.keyboard('{Enter}');

        expect(menuItemNames()).toEqual(['In call']);
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'In call'})).toHaveFocus());
    });

    test('prefers the plugin\'s own in-call state over sessions', () => {
        const ringing = makeStartMenuCallButton(false, {isInCall: () => true});
        const {unmount} = renderButton(ringing, makeState({callButtons: [ringing]}));
        expect(screen.getByRole('button', {name: 'In call'})).toBeInTheDocument();
        unmount();

        const notInCall = makeStartMenuCallButton(false, {isInCall: () => false});
        renderButton(notInCall, makeState({callButtons: [notInCall], ...inCall}));
        expect(screen.getByRole('button', {name: 'Start call'})).toBeInTheDocument();
    });

    test('shows a spinner and Starting call while the plugin says the call is connecting, then In call', () => {
        const connecting = makeStartMenuCallButton(false, {isInCall: () => true, isConnecting: () => true});
        const {unmount} = renderButton(connecting, makeState({callButtons: [connecting]}));
        const button = screen.getByRole('button', {name: 'Starting call…'});
        expect(button).toBeDisabled();
        fireEvent.click(button);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
        expect(button.querySelector('[class*="spinner"]')).not.toBeNull();
        expect(button.querySelector('.CallMenu__chevron')).toBeNull();
        unmount();

        const connected = makeStartMenuCallButton(false, {isInCall: () => true, isConnecting: () => false});
        renderButton(connected, makeState({callButtons: [connected]}));
        expect(screen.getByRole('button', {name: 'In call'})).toBeInTheDocument();
    });

    test('says Joining call while the plugin joins a call already going', async () => {
        let connecting = false;
        const callButton = makeStartMenuCallButton(false, {isInCall: () => connecting, isConnecting: () => connecting});
        const state = makeState({callButtons: [callButton], calls: {[dmChannel.id]: {id: 'call'}}});
        const {updateStoreState} = renderButton(callButton, state);

        await userEvent.click(menuButton('Join call'));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Join call'}));
        connecting = true;
        updateStoreState({...state});

        expect(await screen.findByRole('button', {name: 'Joining call…'})).toBeDisabled();
    });

    test('says Joining call when the call is joined from outside this menu, such as the call post', () => {
        let connecting = false;
        const callButton = makeStartMenuCallButton(false, {isInCall: () => connecting, isConnecting: () => connecting});
        const state = makeState({callButtons: [callButton], calls: {[dmChannel.id]: {id: 'call'}}});
        const {updateStoreState} = renderButton(callButton, state);
        expect(screen.getByRole('button', {name: 'Join call'})).toBeInTheDocument();

        connecting = true;
        updateStoreState({...state});

        expect(screen.getByRole('button', {name: 'Joining call…'})).toBeDisabled();
    });

    test('keeps saying Starting call when the new call appears while it connects', () => {
        let connecting = false;
        const callButton = makeStartMenuCallButton(false, {isInCall: () => connecting, isConnecting: () => connecting});
        const state = makeState({callButtons: [callButton]});
        const {updateStoreState} = renderButton(callButton, state);
        expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();

        connecting = true;
        updateStoreState({...state});
        expect(screen.getByRole('button', {name: 'Starting call…'})).toBeDisabled();

        updateStoreState({'plugins-com.mattermost.calls': {calls: {[dmChannel.id]: {id: 'call'}}}} as Partial<typeof state>);
        expect(screen.getByRole('button', {name: 'Starting call…'})).toBeDisabled();
    });

    test('shows no connecting state without isConnecting', () => {
        const callButton = makeStartMenuCallButton(false);
        renderButton(callButton, makeState({callButtons: [callButton]}));

        expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();
    });

    test('keeps the call button in place when a call starts', async () => {
        const callButton = makeStartMenuCallButton(false);
        const {updateStoreState} = renderButton(callButton, makeState({callButtons: [callButton]}));
        const button = screen.getByRole('button', {name: 'Start call'});
        button.focus();

        updateStoreState(makeState({callButtons: [callButton], ...inCall}));

        expect(await screen.findByRole('button', {name: 'In call'})).toBe(button);

        // The header's left half is disabled in a call, which drops focus in a browser; the chevron stays usable.
        if (surface === 'channel header') {
            expect(button).toBeDisabled();
            expect(screen.getByRole('button', {name: 'Call options'})).toBeEnabled();
        } else {
            expect(button).toHaveFocus();
        }
    });

    test('keeps focus in the open menu when a call starts elsewhere', async () => {
        const callButton = makeStartMenuCallButton(false);
        const {updateStoreState} = renderButton(callButton, makeState({callButtons: [callButton]}));
        menuButton('Start call').focus();
        await userEvent.keyboard('{Enter}');
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Start call'})).toHaveFocus());

        updateStoreState(makeState({callButtons: [callButton], ...inCall}));

        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'In call'})).toHaveFocus());
        await userEvent.keyboard('{ArrowDown}');
        expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus();
    });
});

describe('Copy call link', () => {
    const callLink = 'https://example.com/team/channels/town-square?join_call=true';
    const mockClipboard = (writeText: jest.Mock) => Object.defineProperty(navigator, 'clipboard', {value: {writeText}, configurable: true});

    afterEach(() => {
        jest.restoreAllMocks();
        Object.defineProperty(navigator, 'clipboard', {value: undefined, configurable: true});
    });

    test.each([
        ['public channel', openChannel],
        ['private channel', privateChannel],
        ['DM', dmChannel],
        ['group message', groupChannel],
    ])('is offered in a %s, copies the plugin\'s link, and confirms with a toast', async (_label, channel) => {
        const writeText = jest.fn().mockResolvedValue(undefined);
        mockClipboard(writeText);
        const callButton = makeStartMenuCallButton(false, {getCallLink: jest.fn(() => callLink)});
        renderHeaderButton([callButton], channel);

        await openHeaderMenu();
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Start call', 'Copy call link', 'Call settings']);

        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));

        expect(await screen.findByRole('status')).toHaveTextContent('Call link copied');
        expect(callButton.getCallLink).toHaveBeenCalledWith(expect.objectContaining({id: channel.id}));
        expect(writeText).toHaveBeenCalledWith(callLink);
        expect(callButton.startCallAction).not.toHaveBeenCalled();
    });

    test('says so when the browser blocks the copy', async () => {
        mockClipboard(jest.fn().mockRejectedValue(new Error('blocked')));
        const callButton = makeStartMenuCallButton(false, {getCallLink: () => callLink});
        renderHeaderButton([callButton], openChannel);

        await openHeaderMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));

        expect(await screen.findByRole('status')).toHaveTextContent('Couldn\'t copy call link');
    });

    test('hides the toast after a few seconds', async () => {
        jest.useFakeTimers();
        try {
            const user = userEvent.setup({advanceTimers: jest.advanceTimersByTime});
            mockClipboard(jest.fn().mockResolvedValue(undefined));
            const callButton = makeStartMenuCallButton(false, {getCallLink: () => callLink});
            renderHeaderButton([callButton], openChannel);

            await user.click(screen.getByRole('button', {name: 'Call options'}));
            await user.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
            await act(() => jest.runOnlyPendingTimersAsync());
            expect(screen.getByRole('status')).toBeInTheDocument();

            act(() => {
                jest.advanceTimersByTime(3000);
            });
            expect(screen.queryByRole('status')).not.toBeInTheDocument();
        } finally {
            jest.useRealTimers();
        }
    });

    test('copying again while the toast shows gives it its full time again', async () => {
        jest.useFakeTimers();
        try {
            const user = userEvent.setup({advanceTimers: jest.advanceTimersByTime});
            mockClipboard(jest.fn().mockResolvedValue(undefined));
            const callButton = makeStartMenuCallButton(false, {getCallLink: () => callLink});
            renderHeaderButton([callButton], openChannel);

            await user.click(screen.getByRole('button', {name: 'Call options'}));
            await user.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
            await act(() => jest.runOnlyPendingTimersAsync());
            await act(() => jest.advanceTimersByTimeAsync(1000));

            // The menu copies once its close animation ends, about 1.1s into the first toast.
            await user.click(screen.getByRole('button', {name: 'Call options'}));
            await user.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
            await act(() => jest.advanceTimersByTimeAsync(500));

            // Past the first toast's 3s, but not the second's.
            await act(() => jest.advanceTimersByTimeAsync(2000));
            expect(screen.getByRole('status')).toHaveTextContent('Call link copied');

            await act(() => jest.advanceTimersByTimeAsync(1000));
            expect(screen.queryByRole('status')).not.toBeInTheDocument();
        } finally {
            jest.useRealTimers();
        }
    });

    test('holds the toast while the pointer is over it, then hides it after the time it had left', async () => {
        jest.useFakeTimers();
        try {
            const user = userEvent.setup({advanceTimers: jest.advanceTimersByTime});
            mockClipboard(jest.fn().mockResolvedValue(undefined));
            const callButton = makeStartMenuCallButton(false, {getCallLink: () => callLink});
            renderHeaderButton([callButton], openChannel);

            await user.click(screen.getByRole('button', {name: 'Call options'}));
            await user.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
            await act(() => jest.runOnlyPendingTimersAsync());
            const toast = screen.getByRole('status');

            act(() => {
                jest.advanceTimersByTime(1000);
            });
            fireEvent.mouseEnter(toast.closest('.CallLinkCopyToast')!);
            act(() => {
                jest.advanceTimersByTime(10000);
            });
            expect(screen.getByRole('status')).toBeInTheDocument();

            fireEvent.mouseLeave(toast.closest('.CallLinkCopyToast')!);
            act(() => {
                jest.advanceTimersByTime(1999);
            });
            expect(screen.getByRole('status')).toBeInTheDocument();
            act(() => {
                jest.advanceTimersByTime(1);
            });
            expect(screen.queryByRole('status')).not.toBeInTheDocument();
        } finally {
            jest.useRealTimers();
        }
    });

    test('from a profile, resolves a missing DM on demand and keeps copy feedback visible', async () => {
        const createDM = jest.spyOn(channelActions, 'createDirectChannel').
            mockReturnValueOnce(async () => ({error: new Error('Unavailable')})).
            mockReturnValueOnce(async () => ({data: dmChannel}));
        const writeText = jest.fn().mockResolvedValue(undefined);
        mockClipboard(writeText);
        const callButton = makeStartMenuCallButton(false, {getCallLink: jest.fn(() => callLink)});
        const state = makeState({callButtons: [callButton]});
        delete state.entities.channels.channels[dmChannel.id];
        const hide = jest.fn();
        renderPopoverButton(state, hide);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        expect(createDM).not.toHaveBeenCalled();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
        expect(await screen.findByRole('status')).toHaveTextContent('Couldn\'t copy call link');
        expect(callButton.getCallLink).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
        await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Call link copied'));
        expect(createDM).toHaveBeenCalledWith(currentUserId, userId);
        expect(callButton.getCallLink).toHaveBeenCalledWith(dmChannel);
        expect(writeText).toHaveBeenCalledWith(callLink);
        expect(callButton.startCallAction).not.toHaveBeenCalled();
        expect(hide).not.toHaveBeenCalled();
    });

    test('is not offered when the plugin does not pass getCallLink', async () => {
        const callButton = makeStartMenuCallButton(false);
        renderHeaderButton([callButton], openChannel);

        await openHeaderMenu();

        expect(screen.queryByRole('menuitem', {name: 'Copy call link'})).not.toBeInTheDocument();
    });
});
