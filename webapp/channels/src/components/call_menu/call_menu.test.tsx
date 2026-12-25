// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {CallButtonAction} from 'types/store/plugins';

import {CallMenu} from './call_menu';
import {
    asCallsV2,
    callLink,
    callsV2PluginId,
    callsV2RenderOptions,
    dmChannel,
    groupChannel,
    inCall,
    makeCallButton,
    makeStartMenuCallButton,
    makeState,
    mockClipboard,
    renderOptions,
    resetClipboard,
    userId,
} from './call_menu_test_helpers';

const mockReadAloud = jest.fn();
jest.mock('hooks/useReadout', () => ({
    useReadout: () => mockReadAloud,
}));

type CallMenuProps = React.ComponentProps<typeof CallMenu>;
type State = ReturnType<typeof makeState>;

// A call going in the DM, as the plugin's state lists it.
const callGoing = {[dmChannel.id]: {id: 'call'}};

// Another user's session in the DM's call.
const otherUserInCall = {[dmChannel.id]: {session2: {user_id: userId}}};

const renderCallMenu = (state: State, props: Partial<CallMenuProps> = {}) => {
    const onStartCall = jest.fn();
    const closeContainer = jest.fn();
    const result = renderWithContext(
        <CallMenu
            menuId='callMenu'
            buttonId='callMenuButton'
            channel={dmChannel}
            dmUserId={userId}
            onStartCall={onStartCall}
            closeContainer={closeContainer}
            {...props}
        />,
        state,
        renderOptions,
    );
    return {...result, onStartCall, closeContainer};
};

// The phone starts or joins the call, and the chevron beside it opens the menu of other ways to call.
const phone = (name: string) => screen.getByRole('button', {name});
const openMenu = () => userEvent.click(screen.getByRole('button', {name: 'Call options'}));

const menuItemNames = () => screen.getAllByRole('menuitem').map((item) => item.textContent);

describe('CallMenu', () => {
    test('renders nothing without Mattermost Calls or another calling plugin', () => {
        const {container} = renderCallMenu(makeState({callButtons: []}));

        expect(container).toBeEmptyDOMElement();
    });

    test('treats Calls v2 as Mattermost Calls, not as another plugin', async () => {
        const callsV2 = makeStartMenuCallButton(false, {pluginId: callsV2PluginId, getCallLink: () => callLink});
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', labels: <span>{'Zoom meeting'}</span>});
        const onStartCall = jest.fn();
        renderWithContext(
            <CallMenu
                menuId='callMenu'
                buttonId='callMenuButton'
                channel={dmChannel}
                dmUserId={userId}
                onStartCall={onStartCall}
            />,
            asCallsV2(makeState({callButtons: [zoom, callsV2]})),
            callsV2RenderOptions,
        );

        await openMenu();
        expect(menuItemNames()).toEqual(['Copy call link', 'Call settings', 'Zoom meeting']);
        expect(screen.getByText('Others')).toBeInTheDocument();
        await userEvent.keyboard('{Escape}');

        await userEvent.click(phone('Start call'));
        expect(onStartCall).toHaveBeenCalledWith(callsV2);
    });

    test('offers the other person\'s phone numbers in a DM', async () => {
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton()]}));

        await openMenu();

        expect(menuItemNames()).toEqual(['Call settings', 'Call DSN312-555-0174']);
    });

    test.each([
        ['outside a DM', {}, {dmUserId: undefined}],
        ['when outbound dialing is off', {dialing: false}, {}],
        ['when the plugin has no phone action', {withPhoneAction: false}, {}],
    ])('offers no phone numbers %s', async (_case, opts: {dialing?: boolean; withPhoneAction?: boolean}, props) => {
        const calls = makeStartMenuCallButton(opts.withPhoneAction ?? true);
        renderCallMenu(makeState({callButtons: [calls], dialing: opts.dialing}), {...props});

        await openMenu();

        expect(menuItemNames()).toEqual(['Call settings']);
    });

    test('runs each action through the plugin, closing the container first', async () => {
        const calls = makeStartMenuCallButton();
        const {onStartCall, closeContainer} = renderCallMenu(makeState({callButtons: [calls]}));

        await openMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Call settings'}));
        await waitFor(() => expect(calls.callSettingsAction).toHaveBeenCalled());

        await openMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: /Call DSN/}));
        await waitFor(() => expect(calls.startPhoneCallAction).toHaveBeenCalledWith({number: '312-555-0174', userId, label: 'DSN', fieldId: 'dsn'}));

        await userEvent.click(phone('Start call'));
        expect(onStartCall).toHaveBeenCalledWith(calls);

        expect(closeContainer).toHaveBeenCalledTimes(3);
    });

    test('lists Mattermost Calls\' rows first, then starts another plugin through onStartCall', async () => {
        const calls = makeStartMenuCallButton(true, {getCallLink: () => 'link'});
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', labels: <span>{'Audio meeting'}</span>});
        const {onStartCall, closeContainer} = renderCallMenu(makeState({callButtons: [other, calls]}));

        await openMenu();
        expect(menuItemNames()).toEqual(['Copy call link', 'Call settings', 'Call DSN312-555-0174', 'Audio meeting']);

        await userEvent.click(screen.getByRole('menuitem', {name: 'Audio meeting'}));
        await waitFor(() => expect(onStartCall).toHaveBeenCalledWith(other));
        expect(closeContainer).toHaveBeenCalledTimes(1);
    });

    test('keeps other plugins reachable during a Mattermost call', async () => {
        const calls = makeStartMenuCallButton();
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', labels: <span>{'Other service'}</span>});
        const {onStartCall} = renderCallMenu(makeState({callButtons: [calls, other], ...inCall}));

        expect(phone('In call')).not.toHaveAttribute('aria-pressed');
        await openMenu();
        expect(menuItemNames()).toEqual(['Call settings', 'Other service']);
        await userEvent.click(screen.getByRole('menuitem', {name: 'Other service'}));
        await waitFor(() => expect(onStartCall).toHaveBeenCalledWith(other));
    });

    test.each([
        ['in an archived channel', 'Calls are not available in archived channels.', {}, {channel: {...dmChannel, delete_at: 1}}],
        ['with a deactivated user', 'Calls are not available with a deactivated user.', {otherUserDeleteAt: 1}, {}],
        ['in an archived DM with a deactivated user, giving the archived channel', 'Calls are not available in archived channels.', {otherUserDeleteAt: 1}, {channel: {...dmChannel, delete_at: 1}}],
    ])('makes Start call ignore clicks and leaves out phone numbers and Copy call link %s, saying why in the button\'s tooltip', async (_label, reason, stateOptions, props) => {
        const calls = makeStartMenuCallButton(true, {getCallLink: () => callLink});
        const {onStartCall} = renderCallMenu(makeState({callButtons: [calls], ...stateOptions}), props);

        const button = phone('Start call');
        expect(button).toHaveAttribute('aria-disabled', 'true');
        await userEvent.hover(button);
        expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);
        await userEvent.click(button);
        expect(onStartCall).not.toHaveBeenCalled();

        await openMenu();
        expect(menuItemNames()).toEqual(['Call settings']);
    });

    test('still joins a call where one can\'t be started', async () => {
        const calls = makeStartMenuCallButton();
        const state = makeState({callButtons: [calls], calls: {[dmChannel.id]: {id: 'call'}}, otherUserDeleteAt: 1});
        const {onStartCall} = renderCallMenu(state);

        await userEvent.click(phone('Join call'));
        expect(onStartCall).toHaveBeenCalledWith(calls);

        await openMenu();
        expect(menuItemNames()).toEqual(['Call settings']);
    });

    test('doesn\'t join a call in an archived channel whose call is still listed, and says why', async () => {
        const archived = {...dmChannel, delete_at: 1};
        const {onStartCall} = renderCallMenu(makeState({callButtons: [makeCallButton()], calls: {[dmChannel.id]: {id: 'call'}}}), {channel: archived});

        const button = phone('Join call');
        expect(button).toHaveAttribute('aria-disabled', 'true');
        expect(button).toHaveAccessibleDescription('Calls are not available in archived channels.');
        await userEvent.click(button);
        expect(onStartCall).not.toHaveBeenCalled();
    });

    test('doesn\'t join or start a call when an older Calls version\'s call is full, offers no phone numbers, and says why', async () => {
        const full = {sessions: {[dmChannel.id]: {session1: {user_id: userId}}}, maxCallParticipants: 1};
        const {onStartCall} = renderCallMenu(makeState({callButtons: [makeStartMenuCallButton()], ...full}));

        const button = phone('Join call');
        expect(button).toHaveAccessibleDescription('This call is full.');
        await userEvent.click(button);
        expect(onStartCall).not.toHaveBeenCalled();

        await openMenu();
        expect(menuItemNames()).toEqual(['Call settings']);
    });

    test('offers no phone numbers while there is a call to join', async () => {
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton()], calls: {[dmChannel.id]: {id: 'call'}}}));

        expect(phone('Join call')).not.toHaveAttribute('aria-disabled');
        await openMenu();

        expect(menuItemNames()).toEqual(['Call settings']);
    });

    test('joins from the phone, with no chevron, while the other person is in the DM call and there is nothing else to offer', async () => {
        const calls = makeCallButton();
        const {onStartCall} = renderCallMenu(makeState({callButtons: [calls], sessions: {[dmChannel.id]: {session1: {user_id: userId}}}}));

        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();
        await userEvent.click(phone('Join call'));

        expect(onStartCall).toHaveBeenCalledWith(calls);
    });

    test('starts the call from the phone, with no chevron, when there is nothing else to offer', async () => {
        const calls = makeCallButton(false);
        const {onStartCall} = renderCallMenu(makeState({callButtons: [calls]}));

        expect(screen.getAllByRole('button')).toHaveLength(1);
        await userEvent.click(phone('Start call'));

        expect(onStartCall).toHaveBeenCalledWith(calls);
    });

    test('keeps the chevron during a call, offering Copy call link and Call settings but no phone numbers', async () => {
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton(true, {getCallLink: () => 'link'})], ...inCall}));

        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();
        await openMenu();

        expect(menuItemNames()).toEqual(['Copy call link', 'Call settings']);
    });

    test('shows no chevron, rather than an "Others" heading with nothing under it, when the only other plugin drew no label', () => {
        const iconOnly = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', icon: <svg/>, labels: undefined});
        renderCallMenu(makeState({callButtons: [makeCallButton(false), iconOnly]}));

        expect(screen.getAllByRole('button')).toHaveLength(1);
        expect(phone('Start call')).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();
    });

    test('shows no chevron during a call with nothing else to offer, rather than a menu with nothing to do', () => {
        renderCallMenu(makeState({callButtons: [makeCallButton()], ...inCall}));

        expect(phone('In call')).not.toHaveAttribute('aria-pressed');
        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();
    });

    test('counts only this client\'s own call, not the user\'s session on another device', () => {
        const calls = makeStartMenuCallButton(false);
        const {unmount} = renderCallMenu(makeState({callButtons: [calls], ...inCall}));
        expect(phone('In call')).toBeInTheDocument();
        unmount();

        renderCallMenu(makeState({callButtons: [calls], calls: callGoing, sessions: inCall.sessions}));
        expect(phone('Join call')).toBeInTheDocument();
    });

    test('says Starting call while this client starts the call, then In call', () => {
        const calls = makeStartMenuCallButton(false);
        const {unmount} = renderCallMenu(makeState({callButtons: [calls], clientConnecting: true, currentCallChannelId: dmChannel.id}));
        expect(phone('Starting call…')).toHaveAttribute('aria-disabled', 'true');
        unmount();

        renderCallMenu(makeState({callButtons: [calls], ...inCall}));
        expect(phone('In call')).toBeInTheDocument();
    });

    test('says Joining call while this client joins a call already going', async () => {
        const calls = makeStartMenuCallButton(false);
        const going = {callButtons: [calls], calls: callGoing, sessions: otherUserInCall};
        const {updateStoreState} = renderCallMenu(makeState(going));

        await userEvent.click(phone('Join call'));
        updateStoreState(makeState({...going, clientConnecting: true, currentCallChannelId: dmChannel.id}));

        expect(await screen.findByRole('button', {name: 'Joining call…'})).toHaveAttribute('aria-disabled', 'true');
    });

    test('says Joining call when the call is joined from outside this menu, such as the call post', () => {
        const calls = makeStartMenuCallButton(false);
        const going = {callButtons: [calls], calls: callGoing, sessions: otherUserInCall};
        const {updateStoreState} = renderCallMenu(makeState(going));
        expect(phone('Join call')).toBeInTheDocument();

        updateStoreState(makeState({...going, clientConnecting: true, currentCallChannelId: dmChannel.id}));

        expect(phone('Joining call…')).toHaveAttribute('aria-disabled', 'true');
    });

    test('keeps saying Starting call when the new call appears with only this user in it', () => {
        const calls = makeStartMenuCallButton(false);
        const starting = {callButtons: [calls], clientConnecting: true, currentCallChannelId: dmChannel.id};
        const {updateStoreState} = renderCallMenu(makeState({callButtons: [calls]}));
        expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
        expect(phone('Start call')).toBeEnabled();

        updateStoreState(makeState(starting));
        expect(phone('Starting call…')).toHaveAttribute('aria-disabled', 'true');

        updateStoreState(makeState({...starting, calls: callGoing, sessions: inCall.sessions}));
        expect(phone('Starting call…')).toHaveAttribute('aria-disabled', 'true');
    });

    test('shows no connecting state while this client connects to a call in another channel', () => {
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton(false)], clientConnecting: true, currentCallChannelId: 'other_channel'}));

        expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
        expect(phone('Start call')).toBeEnabled();
    });

    test('keeps the call button in place, with its focus, when a call starts', async () => {
        const calls = makeStartMenuCallButton(false);
        const {updateStoreState} = renderCallMenu(makeState({callButtons: [calls]}));
        const button = phone('Start call');
        button.focus();

        updateStoreState(makeState({callButtons: [calls], ...inCall}));

        // It ignores clicks in a call, but isn't disabled, which would drop its focus in a browser. The chevron stays
        // usable.
        expect(await screen.findByRole('button', {name: 'In call'})).toBe(button);
        expect(button).toHaveFocus();
        expect(button).not.toBeDisabled();
        expect(button).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('button', {name: 'Call options'})).toBeEnabled();
    });

    test('keeps the open menu and its focus when a call starts elsewhere', async () => {
        const calls = makeStartMenuCallButton(false);
        const {updateStoreState} = renderCallMenu(makeState({callButtons: [calls]}));
        screen.getByRole('button', {name: 'Call options'}).focus();
        await userEvent.keyboard('{Enter}');
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus());

        updateStoreState(makeState({callButtons: [calls], ...inCall}));

        // The open menu hides the page behind it from screen readers.
        expect(await screen.findByRole('button', {name: 'In call', hidden: true})).toBeInTheDocument();
        expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus();
    });

    test('starts the call from the phone without opening the menu, and names it in a tooltip', async () => {
        const calls = makeStartMenuCallButton(false);
        const {onStartCall} = renderCallMenu(makeState({callButtons: [calls]}));

        const start = phone('Start call');
        expect(screen.getByRole('group')).toContainElement(start);
        expect(start).not.toHaveAttribute('aria-pressed');
        expect(start).not.toHaveAttribute('aria-haspopup');

        await userEvent.hover(start);
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Start call');

        await userEvent.click(start);
        expect(onStartCall).toHaveBeenCalledWith(calls);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('reaches each half of the split button separately from the keyboard, and the chevron opens the menu', async () => {
        const {onStartCall} = renderCallMenu(makeState({callButtons: [makeStartMenuCallButton(false)]}));
        const start = phone('Start call');
        const options = phone('Call options');
        expect(options).toHaveAttribute('aria-haspopup', 'true');
        expect(options).toHaveAttribute('aria-expanded', 'false');

        act(() => start.focus());
        await userEvent.tab();
        expect(options).toHaveFocus();
        await userEvent.keyboard('{Enter}');

        expect(options).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByRole('menu', {name: 'Call options'})).toBeInTheDocument();
        expect(onStartCall).not.toHaveBeenCalled();
    });

    test('while connecting, shows a spinner on the phone, which ignores clicks but stays reachable, and leaves the chevron usable', async () => {
        const {onStartCall} = renderCallMenu(makeState({callButtons: [makeStartMenuCallButton(false)], clientConnecting: true, currentCallChannelId: dmChannel.id}));

        const start = phone('Starting call…');
        expect(start).toHaveAttribute('aria-disabled', 'true');
        expect(start).toHaveAttribute('aria-busy', 'true');
        expect(start.querySelector('[class*="spinner"]')).not.toBeNull();

        await userEvent.tab();
        expect(start).toHaveFocus();
        await userEvent.keyboard('{Enter}');
        expect(onStartCall).not.toHaveBeenCalled();

        const options = phone('Call options');
        expect(options).not.toHaveAttribute('aria-disabled');
        expect(options.querySelector('[class*="spinner"]')).toBeNull();
        await userEvent.click(options);
        expect(screen.getByRole('menu', {name: 'Call options'})).toBeInTheDocument();
    });

    test('keeps focus on the phone when it starts connecting', () => {
        const calls = makeStartMenuCallButton(false);
        const {updateStoreState} = renderCallMenu(makeState({callButtons: [calls]}));
        const button = phone('Start call');
        act(() => button.focus());

        updateStoreState(makeState({callButtons: [calls], clientConnecting: true, currentCallChannelId: dmChannel.id}));

        expect(button).toHaveFocus();
        expect(button).toHaveAttribute('aria-disabled', 'true');
    });

    test('keeps focus on the phone when the chevron comes or goes', () => {
        const withSettings = makeStartMenuCallButton(false);
        const withoutSettings = makeCallButton(false);
        const {updateStoreState} = renderCallMenu(makeState({callButtons: [withSettings]}));
        act(() => phone('Start call').focus());

        // With no chevron, the phone is a plain icon button, outside the split button's group.
        updateStoreState(makeState({callButtons: [withoutSettings]}));
        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();
        expect(screen.queryByRole('group')).not.toBeInTheDocument();
        expect(phone('Start call')).toHaveFocus();

        updateStoreState(makeState({callButtons: [withSettings]}));
        expect(phone('Call options')).toBeInTheDocument();
        expect(screen.getByRole('group')).toContainElement(phone('Start call'));
        expect(phone('Start call')).toHaveFocus();
    });

    test('moves focus between the phone and the one button shown without Mattermost Calls as Calls goes and returns', () => {
        const calls = makeCallButton(false);
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', labels: <span>{'Zoom meeting'}</span>});
        const {updateStoreState} = renderCallMenu(makeState({callButtons: [calls, zoom]}));
        act(() => phone('Start call').focus());

        // Calls turned off in the DM, then back on.
        updateStoreState(makeState({callButtons: [calls, zoom], channels: {[dmChannel.id]: {enabled: false}}}));
        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();
        expect(phone('Call options')).toHaveFocus();

        updateStoreState(makeState({callButtons: [calls, zoom], channels: {[dmChannel.id]: {enabled: true}}}));
        expect(phone('Start call')).toHaveFocus();
    });

    test('leaves focus on the control the user moved to while every call option was gone', () => {
        const calls = makeStartMenuCallButton(false);
        const {updateStoreState} = renderCallMenu(makeState({callButtons: [calls]}));
        act(() => phone('Start call').focus());

        updateStoreState(makeState({callButtons: []}));
        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();

        const other = document.createElement('button');
        document.body.appendChild(other);
        act(() => other.focus());

        updateStoreState(makeState({callButtons: [calls]}));
        expect(other).toHaveFocus();
        other.remove();
    });

    test('leaves focus where it is when the chevron comes or goes while the phone is not focused', () => {
        const {updateStoreState} = renderCallMenu(makeState({callButtons: [makeStartMenuCallButton(false)]}));
        expect(document.body).toHaveFocus();

        updateStoreState(makeState({callButtons: [makeCallButton(false)]}));
        expect(phone('Start call')).not.toHaveFocus();
    });

    test('keeps focus on the phone when the reason a call can\'t be started comes or goes', () => {
        const calls = makeStartMenuCallButton(false);
        const {updateStoreState} = renderCallMenu(makeState({callButtons: [calls]}));
        const button = phone('Start call');
        act(() => button.focus());

        updateStoreState(makeState({callButtons: [calls], otherUserDeleteAt: 1}));
        expect(button).toHaveFocus();
        expect(button).toHaveAccessibleDescription('Calls are not available with a deactivated user.');

        updateStoreState(makeState({callButtons: [calls], otherUserDeleteAt: 0}));
        expect(button).toHaveFocus();
        expect(button).not.toHaveAttribute('aria-describedby');
    });

    test('explains why a call can\'t be started in the phone\'s tooltip on keyboard focus, and leaves the chevron opening the menu', async () => {
        const reason = 'Calls are not available in archived channels.';
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton(false)]}), {channel: {...dmChannel, delete_at: 1}});

        const button = phone('Start call');
        expect(button).toHaveAttribute('aria-disabled', 'true');
        expect(button).toHaveAccessibleDescription(reason);

        await userEvent.tab();
        expect(button).toHaveFocus();
        expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);

        await openMenu();
        expect(menuItemNames()).toEqual(['Call settings']);
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus());
    });

    describe.each([
        ['the plugin is not installed', {callsInstalled: false}, {}],
        ['calls are turned off in the channel', {channels: {[dmChannel.id]: {enabled: false}}}, {}],
        ['the license only allows DM calls and the channel is a group message', {groupCallsAllowed: false}, {channel: groupChannel, dmUserId: undefined}],
    ])('where Mattermost Calls can\'t run because %s', (_label, stateOptions, props) => {
        test('shows one menu button, with a chevron, that opens the other plugins', async () => {
            const calls = makeStartMenuCallButton();
            const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', labels: <span>{'Zoom meeting'}</span>});
            const {onStartCall} = renderCallMenu(makeState({callButtons: [calls, zoom], ...stateOptions}), props);

            expect(screen.getAllByRole('button')).toHaveLength(1);
            const button = screen.getByRole('button', {name: 'Call options'});
            expect(button).toHaveAttribute('id', 'callMenuButton');
            expect(button).toHaveAttribute('aria-haspopup', 'true');
            expect(button).not.toHaveAttribute('aria-disabled');
            expect(button.querySelectorAll('svg')).toHaveLength(2);

            await userEvent.click(button);
            expect(menuItemNames()).toEqual(['Zoom meeting']);
            await userEvent.click(screen.getByRole('menuitem', {name: 'Zoom meeting'}));
            await waitFor(() => expect(onStartCall).toHaveBeenCalledWith(zoom));
        });

        test('renders nothing when no other plugin is registered', () => {
            const {container} = renderCallMenu(makeState({callButtons: [makeStartMenuCallButton()], ...stateOptions}), props);

            expect(container).toBeEmptyDOMElement();
        });

        test('renders nothing, rather than a menu with nothing in it, when the only other plugin drew no label', () => {
            const iconOnly = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', icon: <svg/>, labels: undefined});
            const {container} = renderCallMenu(makeState({callButtons: [makeStartMenuCallButton(), iconOnly], ...stateOptions}), props);

            expect(container).toBeEmptyDOMElement();
        });
    });

    test('treats a Mattermost Calls registration with no start action as no Mattermost Calls', async () => {
        const calls = makeStartMenuCallButton(true, {startCallAction: undefined, getCallLink: () => 'link'});
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', labels: <span>{'Zoom meeting'}</span>});
        renderCallMenu(makeState({callButtons: [calls, zoom]}));

        expect(screen.getAllByRole('button')).toHaveLength(1);
        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();
        await openMenu();
        expect(menuItemNames()).toEqual(['Zoom meeting']);
    });

    test('without Mattermost Calls, names the menu button in its tooltip on keyboard focus', async () => {
        const zoom = makeCallButton(false, {pluginId: 'provider.zoom', labels: <span>{'Zoom meeting'}</span>});
        renderCallMenu(makeState({callButtons: [zoom]}));

        await userEvent.tab();
        expect(screen.getByRole('button', {name: 'Call options'})).toHaveFocus();
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Call options');
    });

    test('offers Mattermost Calls in a group message with a Calls version too old to send GroupCallsAllowed', () => {
        const state = makeState({callButtons: [makeStartMenuCallButton()]});
        const oldCallsState = {...state, 'plugins-com.mattermost.calls': {...state['plugins-com.mattermost.calls'], callsConfig: {DefaultEnabled: true, EnableSIPOutbound: true}}};
        renderCallMenu(oldCallsState as unknown as State, {channel: groupChannel, dmUserId: undefined});

        expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
    });

    test('offers Mattermost Calls in a DM when the license only allows DM calls', () => {
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton()], groupCallsAllowed: false}));

        expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
    });

    test('offers Mattermost Calls for a DM that doesn\'t exist yet, even when the license only allows DM calls', () => {
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton()], groupCallsAllowed: false}), {channel: undefined});

        expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
    });

    test('offers Mattermost Calls in test mode, so the plugin can explain test mode when clicked', () => {
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton()], defaultEnabled: false}));

        expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
        expect(phone('Start call')).toBeEnabled();
    });

    test('leaves out plugins with no start action, in the channel and in a DM', async () => {
        const calls = makeStartMenuCallButton(false);
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', labels: <span>{'Zoom meeting'}</span>});
        const buttonOnly = makeCallButton(false, {id: 'old', pluginId: 'provider.old', icon: <button>{'Old meeting'}</button>, labels: undefined, startCallAction: undefined});
        const state = makeState({callButtons: [calls, zoom, buttonOnly]});

        const {unmount} = renderCallMenu(state, {getDMChannel: jest.fn()});
        await openMenu();
        expect(menuItemNames()).toEqual(['Call settings', 'Zoom meeting']);
        unmount();

        renderCallMenu(state);
        await openMenu();
        expect(menuItemNames()).toEqual(['Call settings', 'Zoom meeting']);
    });
});

describe('CallMenu Copy call link', () => {
    afterEach(() => {
        resetClipboard();
        mockReadAloud.mockClear();
    });

    const linkButton = (extra: Partial<CallButtonAction> = {}) => makeStartMenuCallButton(false, {getCallLink: jest.fn(() => callLink), ...extra});

    const copyLink = async () => {
        await openMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
    };

    test('copies the plugin\'s link for the channel and confirms with a toast, leaving the container open', async () => {
        const writeText = jest.fn().mockResolvedValue(undefined);
        mockClipboard(writeText);
        const callButton = linkButton();
        const {onStartCall, closeContainer} = renderCallMenu(makeState({callButtons: [callButton]}));

        await copyLink();

        expect(await screen.findByRole('status')).toHaveTextContent('Call link copied');
        expect(mockReadAloud).toHaveBeenCalledWith('Call link copied');
        expect(callButton.getCallLink).toHaveBeenCalledWith(dmChannel);
        expect(writeText).toHaveBeenCalledWith(callLink);
        expect(onStartCall).not.toHaveBeenCalled();
        expect(closeContainer).not.toHaveBeenCalled();
    });

    test('says so when the browser blocks the copy', async () => {
        mockClipboard(jest.fn().mockRejectedValue(new Error('blocked')));
        const callButton = linkButton();
        renderCallMenu(makeState({callButtons: [callButton]}));

        await copyLink();

        expect(await screen.findByRole('status')).toHaveTextContent('Couldn\'t copy call link');
        expect(mockReadAloud).toHaveBeenCalledWith('Couldn\'t copy call link');
    });

    test('copies the link of the DM getDMChannel finds', async () => {
        mockClipboard(jest.fn().mockResolvedValue(undefined));
        const callButton = linkButton();
        const getDMChannel = jest.fn().mockResolvedValue(dmChannel);
        renderCallMenu(makeState({callButtons: [callButton]}), {channel: undefined, getDMChannel});

        await copyLink();

        expect(await screen.findByRole('status')).toHaveTextContent('Call link copied');
        expect(getDMChannel).toHaveBeenCalledTimes(1);
        expect(callButton.getCallLink).toHaveBeenCalledWith(dmChannel);
    });

    test('starts the copy before the DM exists, where the browser takes the link as a promise', async () => {
        const items: Array<Record<string, Promise<Blob>>> = [];
        const write = jest.fn().mockImplementation(async ([item]: [{items: Record<string, Promise<Blob>>}]) => {
            await item.items['text/plain'];
        });
        Object.defineProperty(window, 'ClipboardItem', {
            value: class {
                items: Record<string, Promise<Blob>>;
                constructor(clipboardItems: Record<string, Promise<Blob>>) {
                    this.items = clipboardItems;
                    items.push(clipboardItems);
                }
            },
            configurable: true,
        });
        Object.defineProperty(navigator, 'clipboard', {value: {write}, configurable: true});
        let createDM: (channel: typeof dmChannel) => void = () => {};
        const getDMChannel = jest.fn(() => new Promise<typeof dmChannel>((resolve) => {
            createDM = resolve;
        }));

        try {
            renderCallMenu(makeState({callButtons: [linkButton()]}), {channel: undefined, getDMChannel});
            await copyLink();

            // The DM is still being created when the write starts.
            await waitFor(() => expect(write).toHaveBeenCalledTimes(1));
            expect(screen.queryByRole('status')).not.toBeInTheDocument();

            createDM(dmChannel);

            expect(await screen.findByRole('status')).toHaveTextContent('Call link copied');
            const blob = await items[0]['text/plain'];
            const text = await new Promise((resolve) => {
                const reader = new FileReader();
                reader.onload = () => resolve(reader.result);
                reader.readAsText(blob);
            });
            expect(text).toBe(callLink);
        } finally {
            delete (window as {ClipboardItem?: unknown}).ClipboardItem;
        }
    });

    test('says the copy failed when getDMChannel finds no DM', async () => {
        mockClipboard(jest.fn().mockResolvedValue(undefined));
        const callButton = linkButton();
        renderCallMenu(makeState({callButtons: [callButton]}), {
            channel: undefined,
            getDMChannel: jest.fn().mockResolvedValue(undefined),
        });

        await copyLink();

        expect(await screen.findByRole('status')).toHaveTextContent('Couldn\'t copy call link');
        expect(callButton.getCallLink).not.toHaveBeenCalled();
    });

    test('copying again while the toast shows gives it its full time again', async () => {
        jest.useFakeTimers();
        try {
            const user = userEvent.setup({advanceTimers: jest.advanceTimersByTime});
            mockClipboard(jest.fn().mockResolvedValue(undefined));
            const callButton = linkButton();
            renderCallMenu(makeState({callButtons: [callButton]}));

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

    test('is not offered when the plugin does not pass getCallLink', async () => {
        const callButton = makeStartMenuCallButton(false);
        renderCallMenu(makeState({callButtons: [callButton]}));

        await openMenu();

        expect(screen.queryByRole('menuitem', {name: 'Copy call link'})).not.toBeInTheDocument();
    });
});
