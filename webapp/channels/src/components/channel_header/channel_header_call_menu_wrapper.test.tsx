// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';

import {
    callLink,
    channelMember,
    dmChannel,
    groupChannel,
    makeCallButton,
    makeStartMenuCallButton,
    makeState,
    mockClipboard,
    openChannel,
    privateChannel,
    renderOptions,
    resetClipboard,
    userId,
} from 'components/call_menu/call_menu_test_helpers';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {CallButtonAction} from 'types/store/plugins';

import ChannelHeaderCallMenuWrapper from './channel_header_call_menu_wrapper';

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
    renderOptions,
);

// The phone starts or joins the call, or shows its state, and the chevron beside it opens the menu of other ways to call.
const openHeaderMenu = () => userEvent.click(screen.getByRole('button', {name: 'Call options'}));

const menuItemNames = () => screen.getAllByRole('menuitem').map((item) => item.textContent);

describe('ChannelHeaderCallMenuWrapper', () => {
    test('renders nothing without a calling plugin', () => {
        const {container} = renderHeaderButton([]);

        expect(container).toBeEmptyDOMElement();
    });

    test('renders nothing before the current channel is loaded', () => {
        const callButton = makeStartMenuCallButton();
        const state = makeState({callButtons: [callButton]});
        const {container} = renderWithContext(
            <ChannelHeaderCallMenuWrapper/>,
            {...state, entities: {...state.entities, channels: {...state.entities.channels, currentChannelId: ''}}},
            renderOptions,
        );

        expect(container).toBeEmptyDOMElement();
    });

    test('in a DM, offers the other person\'s numbers and starts the call with the channel and membership', async () => {
        const callButton = makeCallButton();
        renderHeaderButton([callButton]);

        await openHeaderMenu();
        await userEvent.click(screen.getByText('Call DSN'));
        await waitFor(() => expect(callButton.startPhoneCallAction).toHaveBeenCalledWith({number: '312-555-0174', userId, label: 'DSN', fieldId: 'dsn'}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(expect.objectContaining({id: dmChannel.id}), channelMember));
    });

    test('outside a DM, starts the call from the phone with the channel and membership', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], openChannel);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(openChannel, {...channelMember, channel_id: openChannel.id}));
    });

    test('in a group message, offers a link but no phone numbers and starts the call in the group', async () => {
        const callButton = makeStartMenuCallButton(true, {getCallLink: jest.fn()});
        renderHeaderButton([callButton], groupChannel);

        await openHeaderMenu();
        expect(menuItemNames()).toEqual(['Copy call link', 'Call settings']);
        await userEvent.keyboard('{Escape}');

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(groupChannel, {...channelMember, channel_id: groupChannel.id}));
    });

    test('renders nothing outside DMs when the license only allows DM calls', () => {
        const callButton = makeStartMenuCallButton();
        const {container} = renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], groupCallsAllowed: false}));

        expect(container).toBeEmptyDOMElement();
    });

    test('keeps the button in DMs when the license only allows DM calls', () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], dmChannel, makeState({callButtons: [callButton], groupCallsAllowed: false}));

        expect(screen.getByRole('button', {name: 'Start call'})).toBeInTheDocument();
    });

    test('hides the button when calls are disabled in the channel, but keeps other providers behind a phone that says why', async () => {
        const callButton = makeStartMenuCallButton();
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', dropdownButton: <span>{'Meet elsewhere'}</span>});
        const disabledHere = {channels: {[openChannel.id]: {enabled: false}}};
        const {container, unmount} = renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], ...disabledHere}));

        // Nothing at all, not an empty item that the header's gap would space out.
        expect(container).toBeEmptyDOMElement();
        unmount();

        renderHeaderButton([callButton, other], openChannel, makeState({callButtons: [callButton, other], ...disabledHere}));
        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAttribute('aria-disabled', 'true');
        expect(button).toHaveAccessibleDescription('Mattermost calls are not available here.');
        await openHeaderMenu();
        expect(menuItemNames()).toEqual(['Meet elsewhere']);
    });

    test('hides Mattermost Calls when the plugin is not installed, but keeps other providers', async () => {
        const zoom = makeCallButton(false, {pluginId: 'provider.zoom', dropdownButton: <span>{'Zoom meeting'}</span>});
        renderHeaderButton([zoom], openChannel, makeState({callButtons: [zoom], callsInstalled: false}));

        expect(screen.getByRole('button', {name: 'Start call'})).toHaveAttribute('aria-disabled', 'true');
        await openHeaderMenu();
        expect(menuItemNames()).toEqual(['Zoom meeting']);

        await userEvent.click(screen.getByRole('menuitem', {name: 'Zoom meeting'}));
        await waitFor(() => expect(zoom.startCallAction).toHaveBeenCalledWith(openChannel, {...channelMember, channel_id: openChannel.id}));
    });

    test('in test mode, lets a non-admin click Start call so the plugin can explain test mode', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], defaultEnabled: false}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalled());
    });

    test('joins a channel call from the phone when one can be joined', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], openChannel, makeState({callButtons: [callButton], calls: {[openChannel.id]: {id: 'call'}}}));

        await openHeaderMenu();
        expect(menuItemNames()).toEqual(['Call settings']);
        await userEvent.keyboard('{Escape}');

        await userEvent.click(screen.getByRole('button', {name: 'Join call'}));
        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(openChannel, {...channelMember, channel_id: openChannel.id}));
    });

    test('makes Start call ignore clicks in an archived channel, and says why to keyboard and screen reader users', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], {...privateChannel, delete_at: 1});

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAttribute('aria-disabled', 'true');
        expect(button).toHaveAccessibleDescription('Calls are not available in archived channels.');
        await userEvent.tab();
        expect(button).toHaveFocus();
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Calls are not available in archived channels.');

        await openHeaderMenu();
        expect(menuItemNames()).toEqual(['Call settings']);
    });

    test('makes Start call ignore clicks in a DM with a deactivated user, and says why to keyboard and screen reader users', async () => {
        const callButton = makeStartMenuCallButton();
        renderHeaderButton([callButton], dmChannel, makeState({callButtons: [callButton], otherUserDeleteAt: 1}));

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAttribute('aria-disabled', 'true');
        expect(button).toHaveAccessibleDescription('Calls are not available with a deactivated user.');
        await userEvent.tab();
        expect(button).toHaveFocus();
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Calls are not available with a deactivated user.');

        await openHeaderMenu();
        expect(menuItemNames()).toEqual(['Call settings']);
    });

    describe('Copy call link', () => {
        afterEach(() => {
            resetClipboard();
        });

        test.each([
            ['public channel', openChannel],
            ['private channel', privateChannel],
            ['DM', dmChannel],
            ['group message', groupChannel],
        ])('is offered in a %s and copies the plugin\'s link for it', async (_label, channel) => {
            const writeText = jest.fn().mockResolvedValue(undefined);
            mockClipboard(writeText);
            const callButton = makeStartMenuCallButton(false, {getCallLink: jest.fn(() => callLink)});
            renderHeaderButton([callButton], channel);

            await openHeaderMenu();
            await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));

            expect(await screen.findByRole('status')).toHaveTextContent('Call link copied');
            expect(callButton.getCallLink).toHaveBeenCalledWith(expect.objectContaining({id: channel.id}));
            expect(writeText).toHaveBeenCalledWith(callLink);
        });
    });
});
