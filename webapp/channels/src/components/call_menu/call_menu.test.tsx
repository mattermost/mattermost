// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {Constants} from 'utils/constants';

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
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', dropdownButton: <span>{'Zoom meeting'}</span>});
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

        expect(menuItemNames()).toEqual(['Call DSN312-555-0174', 'Call settings']);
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
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', dropdownButton: <span>{'Audio meeting'}</span>});
        const {onStartCall, closeContainer} = renderCallMenu(makeState({callButtons: [other, calls]}));

        await openMenu();
        expect(menuItemNames()).toEqual(['Copy call link', 'Call DSN312-555-0174', 'Call settings', 'Audio meeting']);

        await userEvent.click(screen.getByRole('menuitem', {name: 'Audio meeting'}));
        await waitFor(() => expect(onStartCall).toHaveBeenCalledWith(other));
        expect(closeContainer).toHaveBeenCalledTimes(1);
    });

    test('keeps other plugins reachable during a Mattermost call', async () => {
        const calls = makeStartMenuCallButton();
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', dropdownButton: <span>{'Other service'}</span>});
        const {onStartCall} = renderCallMenu(makeState({callButtons: [calls, other], ...inCall}));

        expect(phone('In call')).toHaveAttribute('aria-pressed', 'true');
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

    test('shows no chevron during a call with nothing else to offer, rather than a menu with nothing to do', () => {
        renderCallMenu(makeState({callButtons: [makeCallButton()], ...inCall}));

        expect(phone('In call')).toHaveAttribute('aria-pressed', 'true');
        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();
    });

    test('prefers the plugin\'s own in-call state over sessions', () => {
        const ringing = makeStartMenuCallButton(false, {isInCall: () => true});
        const {unmount} = renderCallMenu(makeState({callButtons: [ringing]}));
        expect(phone('In call')).toBeInTheDocument();
        unmount();

        const notInCall = makeStartMenuCallButton(false, {isInCall: () => false});
        renderCallMenu(makeState({callButtons: [notInCall], ...inCall}));
        expect(phone('Start call')).toBeInTheDocument();
    });

    test('says Starting call while the plugin says it is starting the call, then In call', () => {
        const connecting = makeStartMenuCallButton(false, {isInCall: () => true, isConnecting: () => 'starting'});
        const {unmount} = renderCallMenu(makeState({callButtons: [connecting]}));
        expect(phone('Starting call…')).toHaveAttribute('aria-disabled', 'true');
        unmount();

        const connected = makeStartMenuCallButton(false, {isInCall: () => true, isConnecting: () => false});
        renderCallMenu(makeState({callButtons: [connected]}));
        expect(phone('In call')).toBeInTheDocument();
    });

    test('says Joining call while the plugin joins a call already going', async () => {
        let connecting = false;
        const calls = makeStartMenuCallButton(false, {isInCall: () => connecting, isConnecting: () => connecting && 'joining'});
        const state = makeState({callButtons: [calls], calls: {[dmChannel.id]: {id: 'call'}}});
        const {updateStoreState} = renderCallMenu(state);

        await userEvent.click(phone('Join call'));
        connecting = true;
        updateStoreState({...state});

        expect(await screen.findByRole('button', {name: 'Joining call…'})).toHaveAttribute('aria-disabled', 'true');
    });

    test('says Joining call when the call is joined from outside this menu, such as the call post', () => {
        let connecting = false;
        const calls = makeStartMenuCallButton(false, {isInCall: () => connecting, isConnecting: () => connecting && 'joining'});
        const state = makeState({callButtons: [calls], calls: {[dmChannel.id]: {id: 'call'}}});
        const {updateStoreState} = renderCallMenu(state);
        expect(phone('Join call')).toBeInTheDocument();

        connecting = true;
        updateStoreState({...state});

        expect(phone('Joining call…')).toHaveAttribute('aria-disabled', 'true');
    });

    test('keeps saying Starting call when the new call appears while it connects, as the plugin still starts it', () => {
        let connecting = false;
        const calls = makeStartMenuCallButton(false, {isInCall: () => connecting, isConnecting: () => connecting && 'starting'});
        const state = makeState({callButtons: [calls]});
        const {updateStoreState} = renderCallMenu(state);
        expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
        expect(phone('Start call')).toBeEnabled();

        connecting = true;
        updateStoreState({...state});
        expect(phone('Starting call…')).toHaveAttribute('aria-disabled', 'true');

        updateStoreState({'plugins-com.mattermost.calls': {calls: {[dmChannel.id]: {id: 'call'}}}} as Partial<State>);
        expect(phone('Starting call…')).toHaveAttribute('aria-disabled', 'true');
    });

    test('shows no connecting state without isConnecting', () => {
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton(false)]}));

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

    test('ignores clicks for a moment after the right-hand sidebar closes', () => {
        jest.useFakeTimers();
        try {
            const state = makeState({callButtons: [makeStartMenuCallButton(false)]});
            state.views.rhs.isSidebarOpen = true;
            const {updateStoreState} = renderCallMenu(state);
            expect(phone('Start call')).not.toHaveAttribute('aria-disabled');

            updateStoreState({views: {rhs: {isSidebarOpen: false}}});

            // The phone ignores clicks through aria-disabled, keeping focus, rather than being disabled. The chevron
            // only opens the menu, so it isn't guarded.
            expect(phone('Start call')).toHaveAttribute('aria-disabled', 'true');
            expect(phone('Start call')).toBeEnabled();
            expect(phone('Call options')).not.toHaveAttribute('aria-disabled');

            act(() => {
                jest.advanceTimersByTime(Constants.CHANNEL_HEADER_BUTTON_DISABLE_TIMEOUT);
            });
            expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
        } finally {
            jest.useRealTimers();
        }
    });

    describe.each([
        ['the plugin is not installed', {callsInstalled: false}, {}],
        ['calls are turned off in the channel', {channels: {[dmChannel.id]: {enabled: false}}}, {}],
        ['the license only allows DM calls and the channel is a group message', {groupCallsAllowed: false}, {channel: groupChannel, dmUserId: undefined}],
    ])('where Mattermost Calls can\'t run because %s', (_label, stateOptions, props) => {
        test('makes the phone ignore clicks and say why, keeping the other plugins behind the chevron', async () => {
            const calls = makeStartMenuCallButton();
            const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', dropdownButton: <span>{'Zoom meeting'}</span>});
            const {onStartCall} = renderCallMenu(makeState({callButtons: [calls, zoom], ...stateOptions}), props);

            const button = phone('Start call');
            expect(button).toHaveAttribute('aria-disabled', 'true');
            expect(button).toHaveAccessibleDescription('Mattermost calls are not available here.');
            await userEvent.click(button);
            expect(onStartCall).not.toHaveBeenCalled();

            await openMenu();
            expect(menuItemNames()).toEqual(['Zoom meeting']);
        });

        test('renders nothing when no other plugin is registered', () => {
            const {container} = renderCallMenu(makeState({callButtons: [makeStartMenuCallButton()], ...stateOptions}), props);

            expect(container).toBeEmptyDOMElement();
        });
    });

    test('without Mattermost Calls, says why on keyboard focus, and starts another plugin from the chevron', async () => {
        const zoom = makeCallButton(false, {pluginId: 'provider.zoom', dropdownButton: <span>{'Zoom meeting'}</span>});
        const {onStartCall} = renderCallMenu(makeState({callButtons: [zoom]}));

        await userEvent.tab();
        expect(phone('Start call')).toHaveFocus();
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Mattermost calls are not available here.');

        await openMenu();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Zoom meeting'}));
        await waitFor(() => expect(onStartCall).toHaveBeenCalledWith(zoom));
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

    test('asks the plugin whether calls are available rather than reading its state', async () => {
        const isCallsAvailable = jest.fn(() => false);
        const calls = makeStartMenuCallButton(false, {isCallsAvailable});
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', dropdownButton: <span>{'Zoom meeting'}</span>});
        renderCallMenu(makeState({callButtons: [calls, zoom]}));

        expect(phone('Start call')).toHaveAttribute('aria-disabled', 'true');
        await openMenu();

        expect(menuItemNames()).toEqual(['Zoom meeting']);
        expect(isCallsAvailable).toHaveBeenCalledWith(expect.anything(), dmChannel);
    });

    test('follows the plugin when it says calls are available, even where its state says otherwise', () => {
        const calls = makeStartMenuCallButton(false, {isCallsAvailable: () => true});
        renderCallMenu(makeState({callButtons: [calls], groupCallsAllowed: false}), {channel: groupChannel, dmUserId: undefined});

        expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
    });

    test('asks the plugin about a DM that doesn\'t exist yet with an empty id', () => {
        const isCallsAvailable = jest.fn(() => true);
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton(false, {isCallsAvailable})]}), {channel: undefined});

        expect(isCallsAvailable).toHaveBeenCalledWith(expect.anything(), {id: '', type: 'D'});
    });

    test('offers Mattermost Calls in test mode, so the plugin can explain test mode when clicked', () => {
        renderCallMenu(makeState({callButtons: [makeStartMenuCallButton()], defaultEnabled: false}));

        expect(phone('Start call')).not.toHaveAttribute('aria-disabled');
        expect(phone('Start call')).toBeEnabled();
    });

    test('leaves out plugins with no start action, in the channel and in a DM', async () => {
        const calls = makeStartMenuCallButton(false);
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', dropdownButton: <span>{'Zoom meeting'}</span>});
        const buttonOnly = makeCallButton(false, {id: 'old', pluginId: 'provider.old', button: <button>{'Old meeting'}</button>, dropdownButton: undefined, startCallAction: undefined});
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
