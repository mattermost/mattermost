// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import * as channelActions from 'mattermost-redux/actions/channels';

import {
    asCallsV2,
    callLink,
    callsV2PluginId,
    callsV2RenderOptions,
    channelMember,
    currentUserId as currentUser,
    dmChannel,
    inCall,
    makeCallButton,
    makeStartMenuCallButton,
    makeState,
    mockClipboard,
    openChannel,
    renderOptions,
    resetClipboard,
    userId as otherUser,
} from 'components/call_menu/call_menu_test_helpers';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import ProfilePopoverCallMenuWrapper from './profile_popover_call_menu_wrapper';

describe('ProfilePopoverCallMenuWrapper', () => {
    const baseProps = {userId: otherUser, currentUserId: currentUser};
    const callButtons = [makeStartMenuCallButton()];

    const renderWrapper = (state: ReturnType<typeof makeState>) => renderWithContext(<ProfilePopoverCallMenuWrapper {...baseProps}/>, state, renderOptions);

    // asAdmin makes the current user a system admin, whom only a channel's explicit disabling keeps from calling.
    const asAdmin = (state: ReturnType<typeof makeState>) => {
        state.entities.users.profiles[currentUser].roles = 'system_admin';
        return state;
    };

    test('should not render when calls are disabled', () => {
        // Mattermost Calls' call button is registered, but the plugin isn't running.
        renderWrapper(makeState({callButtons, callsInstalled: false}));

        expect(screen.queryByRole('button')).not.toBeInTheDocument();
    });

    test('should render for admin even in test mode', () => {
        renderWrapper(asAdmin(makeState({callButtons, defaultEnabled: false})));

        expect(screen.getByRole('button', {name: 'Start call'})).toBeInTheDocument();
    });

    test('should not render for a user in test mode, whose click would create the DM before Calls explains test mode', () => {
        renderWrapper(makeState({callButtons, defaultEnabled: false}));

        expect(screen.queryByRole('button')).not.toBeInTheDocument();
    });

    test('should render Join call for a user in test mode when a call is going in the DM, which anyone can join', () => {
        renderWrapper(makeState({callButtons, defaultEnabled: false, calls: {[dmChannel.id]: {id: 'call'}}}));

        expect(screen.getByRole('button', {name: 'Join call'})).toBeInTheDocument();
    });

    test('should render for a user when calls are enabled and not in test mode', () => {
        renderWrapper(makeState({callButtons, defaultEnabled: true}));

        expect(screen.getByRole('button', {name: 'Start call'})).toBeInTheDocument();
    });

    test('should render for a user when the channel is explicitly enabled, regardless of test mode', () => {
        renderWrapper(makeState({callButtons, defaultEnabled: false, channels: {[dmChannel.id]: {enabled: true}}}));

        expect(screen.getByRole('button', {name: 'Start call'})).toBeInTheDocument();
    });

    test('should not render when the channel is explicitly disabled, even for an admin out of test mode', () => {
        renderWrapper(asAdmin(makeState({callButtons, defaultEnabled: true, channels: {[dmChannel.id]: {enabled: false}}})));

        expect(screen.queryByRole('button')).not.toBeInTheDocument();
    });

    test('should render with Calls v2 installed in place of v1', () => {
        const callsV2 = makeStartMenuCallButton(true, {pluginId: callsV2PluginId});
        renderWithContext(<ProfilePopoverCallMenuWrapper {...baseProps}/>, asCallsV2(makeState({callButtons: [callsV2]})), callsV2RenderOptions);

        expect(screen.getByRole('button', {name: 'Start call'})).toBeInTheDocument();
    });

    test('shows In call while this user is in the direct-message call', () => {
        renderWrapper(makeState({callButtons, ...inCall}));

        // As in the channel header, the phone shows the call pressed and ignores clicks.
        const button = screen.getByRole('button', {name: 'In call'});
        expect(button).not.toHaveAttribute('aria-pressed');
        expect(button).toHaveAttribute('aria-disabled', 'true');
    });
});

describe('ProfilePopoverCallMenuWrapper with calling plugins', () => {
    const renderPopoverButton = (state: ReturnType<typeof makeState>, hide = jest.fn()) => renderWithContext(
        <ProfilePopoverCallMenuWrapper
            userId={otherUser}
            currentUserId={currentUser}
            hide={hide}
        />,
        state,
        renderOptions,
    );

    // The phone starts or joins the call, and the chevron beside it opens the menu of other ways to call.
    const openPopoverMenu = () => userEvent.click(screen.getByRole('button', {name: 'Call options'}));

    afterEach(() => {
        jest.restoreAllMocks();
        resetClipboard();
    });

    test('offers a third-party provider without the Calls plugin, as the channel header does', async () => {
        const zoom = makeCallButton(false, {pluginId: 'provider.zoom', labels: <span>{'Zoom meeting'}</span>});
        renderPopoverButton(makeState({callButtons: [zoom], callsInstalled: false}));

        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();
        await userEvent.click(screen.getByRole('button', {name: 'Call options'}));
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Zoom meeting']);
    });

    test('offers other calling plugins in the DM from a menu button when the Calls plugin is on but registered no call button', async () => {
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', labels: <span>{'Zoom meeting'}</span>});
        renderPopoverButton(makeState({callButtons: [zoom]}));

        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Call options'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Zoom meeting'}));
        await waitFor(() => expect(zoom.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
    });

    test('renders nothing when the Calls plugin is on but only a plugin that can\'t call the DM registered', () => {
        const buttonOnly = makeCallButton(false, {
            id: 'old',
            pluginId: 'provider.old',
            icon: <button>{'Old meeting'}</button>,
            labels: undefined,
            startCallAction: undefined,
        });
        renderPopoverButton(makeState({callButtons: [buttonOnly]}));

        expect(screen.queryByRole('button')).not.toBeInTheDocument();
    });

    test('offers the other person\'s numbers behind the chevron, without starting a call', async () => {
        const callButton = makeCallButton();
        renderPopoverButton(makeState({callButtons: [callButton]}));

        await openPopoverMenu();

        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call DSN312-555-0174']);
        expect(callButton.startCallAction).not.toHaveBeenCalled();
    });

    test('dials a number through the plugin and closes the popover', async () => {
        const callButton = makeCallButton();
        const hide = jest.fn();
        renderPopoverButton(makeState({callButtons: [callButton]}), hide);

        await openPopoverMenu();
        await userEvent.click(screen.getByText('Call DSN'));

        await waitFor(() => expect(callButton.startPhoneCallAction).toHaveBeenCalledWith({number: '312-555-0174', userId: otherUser, label: 'DSN', fieldId: 'dsn'}));
        expect(hide).toHaveBeenCalled();
    });

    test('starts the call in the DM with its membership, even from another channel, and closes the popover', async () => {
        const callButton = makeCallButton();
        const hide = jest.fn();
        const state = makeState({callButtons: [callButton]});
        state.entities.channels.currentChannelId = openChannel.id;
        renderPopoverButton(state, hide);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        expect(hide).toHaveBeenCalledTimes(1);
    });

    test('starts other calling plugins in the DM too', async () => {
        const calls = makeStartMenuCallButton();
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', labels: <span>{'Audio meeting'}</span>});
        renderPopoverButton(makeState({callButtons: [calls, other]}));

        await openPopoverMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Audio meeting'}));

        await waitFor(() => expect(other.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        expect(calls.startCallAction).not.toHaveBeenCalled();
    });

    test('leaves out a calling plugin that starts its call from its own button, which would call the channel being viewed', async () => {
        const calls = makeStartMenuCallButton();
        const old = makeCallButton(false, {
            id: 'old',
            pluginId: 'provider.old',
            icon: <button>{'Old meeting'}</button>,
            labels: undefined,
            startCallAction: undefined,
        });
        renderPopoverButton(makeState({callButtons: [calls, old]}));

        await openPopoverMenu();

        expect(screen.getByRole('menuitem', {name: 'Call settings'})).toBeInTheDocument();
        expect(screen.queryByText('Old meeting')).not.toBeInTheDocument();
    });

    test('joins from the phone when the other person is already in the DM call', async () => {
        const callButton = makeCallButton();
        renderPopoverButton(makeState({callButtons: [callButton], sessions: {[dmChannel.id]: {session1: {user_id: otherUser}}}}));

        await userEvent.click(screen.getByRole('button', {name: 'Join call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
    });

    test('makes Start call ignore clicks for a deactivated user, and shows the reason as the button\'s tooltip', async () => {
        const callButton = makeStartMenuCallButton();
        renderPopoverButton(makeState({callButtons: [callButton], otherUserDeleteAt: 1}));

        const button = screen.getByRole('button', {name: 'Start call'});
        await userEvent.hover(button);
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Calls are not available with a deactivated user.');
        await userEvent.click(button);
        expect(callButton.startCallAction).not.toHaveBeenCalled();

        await openPopoverMenu();
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
    });

    test('copies the call link of a DM it creates on demand, keeping the popover open', async () => {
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

        await openPopoverMenu();
        expect(createDM).not.toHaveBeenCalled();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
        expect(await screen.findByRole('status')).toHaveTextContent('Couldn\'t copy call link');
        expect(callButton.getCallLink).not.toHaveBeenCalled();

        await openPopoverMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
        await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Call link copied'));
        expect(createDM).toHaveBeenCalledWith(currentUser, otherUser);
        expect(callButton.getCallLink).toHaveBeenCalledWith(dmChannel);
        expect(writeText).toHaveBeenCalledWith(callLink);
        expect(hide).not.toHaveBeenCalled();
    });

    test('starts a call in a DM it creates, with the membership creating it stored', async () => {
        const createDM = jest.spyOn(channelActions, 'createDirectChannel').
            mockReturnValueOnce(async () => ({data: dmChannel}));
        const fetchMember = jest.spyOn(channelActions, 'getMyChannelMember');
        const callButton = makeStartMenuCallButton(false);
        const state = makeState({callButtons: [callButton]});
        delete state.entities.channels.channels[dmChannel.id];
        renderPopoverButton(state);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        expect(createDM).toHaveBeenCalledWith(currentUser, otherUser);
        expect(fetchMember).not.toHaveBeenCalled();
    });

    test('fetches the membership of a loaded DM that lacks one before starting a call', async () => {
        const createDM = jest.spyOn(channelActions, 'createDirectChannel');
        const fetchMember = jest.spyOn(channelActions, 'getMyChannelMember').
            mockReturnValueOnce(async () => ({data: channelMember}));
        const callButton = makeStartMenuCallButton(false);
        const state = makeState({callButtons: [callButton]});
        delete state.entities.channels.myMembers[dmChannel.id];
        renderPopoverButton(state);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        expect(fetchMember).toHaveBeenCalledWith(dmChannel.id);
        expect(createDM).not.toHaveBeenCalled();
    });
});

describe('ProfilePopoverCallMenuWrapper under DM/GM permission policies', () => {
    type Entry = {allowed: boolean; evaluated: boolean; generation: number; depends_on_other_users?: boolean};

    // withDecisions is the state with permission policies on and these decisions cached, under the session's own id or
    // under the other person's, with or without the DM.
    const withDecisions = (callButtons: Array<ReturnType<typeof makeCallButton>>, hasDM: boolean, byResource: Record<string, Record<string, Entry>>) => {
        const state = makeState({callButtons});
        if (!hasDM) {
            delete state.entities.channels.channels[dmChannel.id];
            delete state.entities.channels.myMembers[dmChannel.id];
        }
        return {
            ...state,
            entities: {
                ...state.entities,
                general: {...state.entities.general, config: {FeatureFlagPermissionPolicies: 'true'}},
                renderPermissions: {byResource: {permission: byResource}},
            },
        };
    };
    const decision = (allowed: boolean, extra: Partial<Entry> = {}): Entry => ({allowed, evaluated: true, generation: 1, ...extra});

    const renderWrapper = (state: ReturnType<typeof withDecisions>) => renderWithContext(
        <ProfilePopoverCallMenuWrapper
            userId={otherUser}
            currentUserId={currentUser}
        />,
        state,
        renderOptions,
    );

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('renders nothing while Read is denied', () => {
        renderWrapper(withDecisions([makeStartMenuCallButton()], true, {'': {dm_gm_read_access: decision(false)}}));

        expect(screen.queryByRole('button')).not.toBeInTheDocument();
    });

    test('makes Start call ignore clicks and explains why when there is no DM and Start is denied, keeping phone calls', async () => {
        const createDM = jest.spyOn(channelActions, 'createDirectChannel');
        const callButton = makeStartMenuCallButton(true, {getCallLink: jest.fn(() => callLink)});
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', labels: <span>{'Zoom meeting'}</span>});
        renderWrapper(withDecisions([callButton, zoom], false, {'': {dm_gm_start: decision(false)}}));

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAttribute('aria-disabled', 'true');
        await userEvent.hover(button);
        expect(await screen.findByRole('tooltip')).toHaveTextContent('You can\'t start new direct messages');
        await userEvent.click(button);
        expect(callButton.startCallAction).not.toHaveBeenCalled();

        // Copy call link and other plugins would create the DM; a phone call doesn't need it.
        await userEvent.click(screen.getByRole('button', {name: 'Call options'}));
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings', 'Call DSN312-555-0174']);
        expect(createDM).not.toHaveBeenCalled();
    });

    test('explains that a rule about this person refuses the conversation', async () => {
        renderWrapper(withDecisions([makeStartMenuCallButton(false)], false, {
            '': {dm_gm_start: decision(true, {depends_on_other_users: true})},
            [`users:${otherUser}`]: {dm_gm_start: decision(false)},
        }));

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAttribute('aria-disabled', 'true');
        await userEvent.hover(button);
        expect(await screen.findByRole('tooltip')).toHaveTextContent('You can\'t start a conversation with this person');
    });

    test('still starts a call into an existing DM while Start is denied', async () => {
        const createDM = jest.spyOn(channelActions, 'createDirectChannel');
        const callButton = makeStartMenuCallButton(false);
        renderWrapper(withDecisions([callButton], true, {'': {dm_gm_start: decision(false)}}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        expect(createDM).not.toHaveBeenCalled();
    });
});
