// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {Constants} from 'utils/constants';

import type {CallButtonAction} from 'types/store/plugins';

import {CallMenu, getPluginProvidedCallGroups} from './call_menu';
import {
    callLink,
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

const renderCallMenu = (isSplitButton: boolean, state: State, props: Partial<CallMenuProps> = {}) => {
    const onStartCall = jest.fn();
    const closeContainer = jest.fn();
    const result = renderWithContext(
        <CallMenu
            menuId='callMenu'
            buttonId='callMenuButton'
            isSplitButton={isSplitButton}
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

const menuItemNames = () => screen.getAllByRole('menuitem').map((item) => item.textContent);

describe('getPluginProvidedCallGroups', () => {
    test('sets Mattermost Calls apart from every other calling plugin', () => {
        const calls = makeCallButton();
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom'});
        const meet = makeCallButton(false, {id: 'meet', pluginId: 'provider.meet'});

        expect(getPluginProvidedCallGroups([zoom, calls, meet])).toEqual({mattermostCallsPlugin: calls, otherPlugins: [zoom, meet]});
    });

    test('puts a lone third-party plugin under others', () => {
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom'});

        expect(getPluginProvidedCallGroups([zoom])).toEqual({mattermostCallsPlugin: undefined, otherPlugins: [zoom]});
    });

    test('is empty without registrations', () => {
        expect(getPluginProvidedCallGroups()).toEqual({mattermostCallsPlugin: undefined, otherPlugins: []});
    });
});

describe.each([
    ['split button', true],
    ['icon button', false],
])('CallMenu with the %s', (_label, isSplitButton) => {
    // The split button opens the menu from the chevron beside Start call; the icon button opens it itself.
    const menuButton = (name: string) => screen.getByRole('button', {name: isSplitButton ? 'Call options' : name});

    test('renders nothing without Mattermost Calls or another calling plugin', () => {
        const {container} = renderCallMenu(isSplitButton, makeState({callButtons: []}));

        expect(container).toBeEmptyDOMElement();
    });

    test('offers the other person\'s phone numbers in a DM', async () => {
        const callButton = makeStartMenuCallButton();
        renderCallMenu(isSplitButton, makeState({callButtons: [callButton]}));

        await userEvent.click(menuButton('Start call'));

        expect(menuItemNames()).toEqual(['Start call', 'Call DSN312-555-0174', 'Call settings']);
    });

    test.each([
        ['outside a DM', {}, {dmUserId: undefined}],
        ['when outbound dialing is off', {dialing: false}, {}],
        ['when the plugin has no phone action', {withPhoneAction: false}, {}],
    ])('offers no phone numbers %s', async (_case, opts: {dialing?: boolean; withPhoneAction?: boolean}, props) => {
        const callButton = makeStartMenuCallButton(opts.withPhoneAction ?? true);
        renderCallMenu(isSplitButton, makeState({callButtons: [callButton], dialing: opts.dialing}), {...props});

        await userEvent.click(menuButton('Start call'));

        expect(menuItemNames()).toEqual(['Start call', 'Call settings']);
    });

    test('runs each action through the plugin, closing the container first', async () => {
        const callButton = makeStartMenuCallButton();
        const {onStartCall, closeContainer} = renderCallMenu(isSplitButton, makeState({callButtons: [callButton]}));

        await userEvent.click(menuButton('Start call'));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Call settings'}));
        await waitFor(() => expect(callButton.callSettingsAction).toHaveBeenCalled());

        await userEvent.click(menuButton('Start call'));
        await userEvent.click(screen.getByRole('menuitem', {name: /Call DSN/}));
        await waitFor(() => expect(callButton.startPhoneCallAction).toHaveBeenCalledWith({number: '312-555-0174', userId, label: 'DSN', fieldId: 'dsn'}));

        await userEvent.click(menuButton('Start call'));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));
        await waitFor(() => expect(onStartCall).toHaveBeenCalledWith(callButton));

        expect(closeContainer).toHaveBeenCalledTimes(3);
    });

    test('lists Mattermost Calls first, then starts another plugin through onStartCall', async () => {
        const calls = makeStartMenuCallButton(true, {getCallLink: () => 'link'});
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', dropdownText: 'Audio meeting'});
        const {onStartCall, closeContainer} = renderCallMenu(isSplitButton, makeState({callButtons: [other, calls]}));

        await userEvent.click(menuButton('Start call'));
        expect(menuItemNames()).toEqual(['Start call', 'Copy call link', 'Call DSN312-555-0174', 'Call settings', 'Audio meeting']);

        await userEvent.click(screen.getByRole('menuitem', {name: 'Audio meeting'}));
        await waitFor(() => expect(onStartCall).toHaveBeenCalledWith(other));
        expect(closeContainer).toHaveBeenCalledTimes(1);
    });

    test('keeps other plugins reachable during a Mattermost call', async () => {
        const calls = makeStartMenuCallButton();
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', dropdownText: 'Other service'});
        const {onStartCall} = renderCallMenu(isSplitButton, makeState({callButtons: [calls, other], ...inCall}));

        await userEvent.click(menuButton('In call'));
        expect(screen.getByRole('menuitem', {name: 'In call'})).toHaveAttribute('aria-disabled', 'true');
        await userEvent.click(screen.getByRole('menuitem', {name: 'Other service'}));
        await waitFor(() => expect(onStartCall).toHaveBeenCalledWith(other));
    });

    test.each([
        ['in an archived channel', 'Calls are not available in archived channels.', {}, {channel: {...dmChannel, delete_at: 1}}],
        ['with a deactivated user', 'Calls are not available with a deactivated user.', {otherUserDeleteAt: 1}, {}],
        ['in an archived DM with a deactivated user, giving the archived channel', 'Calls are not available in archived channels.', {otherUserDeleteAt: 1}, {channel: {...dmChannel, delete_at: 1}}],
    ])('leaves out Start call, phone numbers and Copy call link %s, and says why in the button\'s tooltip', async (_label, reason, stateOptions, props) => {
        const callButton = makeStartMenuCallButton(true, {getCallLink: () => callLink});
        renderCallMenu(isSplitButton, makeState({callButtons: [callButton], ...stateOptions}), props);

        await userEvent.hover(screen.getByRole('button', {name: 'Start call'}));
        expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);
        await userEvent.click(menuButton('Start call'));
        expect(menuItemNames()).toEqual(['Call settings']);
    });

    test('still offers Join call where a call can\'t be started', async () => {
        const callButton = makeStartMenuCallButton();
        const state = makeState({callButtons: [callButton], calls: {[dmChannel.id]: {id: 'call'}}, otherUserDeleteAt: 1});
        const {onStartCall} = renderCallMenu(isSplitButton, state);

        await userEvent.click(menuButton('Join call'));
        expect(menuItemNames()).toEqual(['Join call', 'Call settings']);
        await userEvent.click(screen.getByRole('menuitem', {name: 'Join call'}));
        await waitFor(() => expect(onStartCall).toHaveBeenCalledWith(callButton));
    });

    test('offers no Join call in an archived channel whose call is still listed, and says why', async () => {
        const callButton = makeCallButton();
        const archived = {...dmChannel, delete_at: 1};
        const {onStartCall} = renderCallMenu(isSplitButton, makeState({callButtons: [callButton], calls: {[dmChannel.id]: {id: 'call'}}}), {channel: archived});

        const button = screen.getByRole('button', {name: 'Join call'});
        expect(button).toHaveAccessibleDescription('Calls are not available in archived channels.');
        await userEvent.click(button);
        expect(screen.queryByRole('menuitem', {name: 'Join call'})).not.toBeInTheDocument();
        expect(onStartCall).not.toHaveBeenCalled();
    });

    test('offers no Join call, Start call or phone numbers when an older Calls version\'s call is full, and says why', async () => {
        const callButton = makeStartMenuCallButton();
        const full = {sessions: {[dmChannel.id]: {session1: {user_id: userId}}}, maxCallParticipants: 1};
        const {onStartCall} = renderCallMenu(isSplitButton, makeState({callButtons: [callButton], ...full}));

        expect(screen.getByRole('button', {name: 'Join call'})).toHaveAccessibleDescription('This call is full.');
        if (isSplitButton) {
            await userEvent.click(screen.getByRole('button', {name: 'Join call'}));
            expect(onStartCall).not.toHaveBeenCalled();
        }
        await userEvent.click(menuButton('Join call'));
        expect(menuItemNames()).toEqual(['Call settings']);
    });

    test('offers no phone numbers while there is a call to join', async () => {
        const callButton = makeStartMenuCallButton();
        renderCallMenu(isSplitButton, makeState({callButtons: [callButton], calls: {[dmChannel.id]: {id: 'call'}}}));

        await userEvent.click(menuButton('Join call'));

        expect(menuItemNames()).toEqual(['Join call', 'Call settings']);
    });

    test('offers Join call while the other person is in the DM call', async () => {
        const callButton = makeCallButton();
        renderCallMenu(isSplitButton, makeState({callButtons: [callButton], sessions: {[dmChannel.id]: {session1: {user_id: userId}}}}));

        await userEvent.click(menuButton('Join call'));

        expect(screen.queryByRole('menuitem', {name: 'Start call'})).not.toBeInTheDocument();
        expect(screen.getByRole('menuitem', {name: 'Join call'})).toBeEnabled();
    });

    test('keeps the menu during a call, offering Copy call link and Call settings but no phone numbers', async () => {
        const callButton = makeStartMenuCallButton(true, {getCallLink: () => 'link'});
        renderCallMenu(isSplitButton, makeState({callButtons: [callButton], ...inCall}));

        expect(screen.queryByRole('button', {name: 'Start call'})).not.toBeInTheDocument();
        await userEvent.click(menuButton('In call'));

        expect(menuItemNames()).toEqual(['In call', 'Copy call link', 'Call settings']);
    });

    test('prefers the plugin\'s own in-call state over sessions', () => {
        const ringing = makeStartMenuCallButton(false, {isInCall: () => true});
        const {unmount} = renderCallMenu(isSplitButton, makeState({callButtons: [ringing]}));
        expect(screen.getByRole('button', {name: 'In call'})).toBeInTheDocument();
        unmount();

        const notInCall = makeStartMenuCallButton(false, {isInCall: () => false});
        renderCallMenu(isSplitButton, makeState({callButtons: [notInCall], ...inCall}));
        expect(screen.getByRole('button', {name: 'Start call'})).toBeInTheDocument();
    });

    test('says Starting call while the plugin says it is starting the call, then In call', () => {
        const connecting = makeStartMenuCallButton(false, {isInCall: () => true, isConnecting: () => 'starting'});
        const {unmount} = renderCallMenu(isSplitButton, makeState({callButtons: [connecting]}));
        expect(screen.getByRole('button', {name: 'Starting call…'})).toHaveAttribute('aria-disabled', 'true');
        unmount();

        const connected = makeStartMenuCallButton(false, {isInCall: () => true, isConnecting: () => false});
        renderCallMenu(isSplitButton, makeState({callButtons: [connected]}));
        expect(screen.getByRole('button', {name: 'In call'})).toBeInTheDocument();
    });

    test('says Joining call while the plugin joins a call already going', async () => {
        let connecting = false;
        const callButton = makeStartMenuCallButton(false, {isInCall: () => connecting, isConnecting: () => connecting && 'joining'});
        const state = makeState({callButtons: [callButton], calls: {[dmChannel.id]: {id: 'call'}}});
        const {updateStoreState} = renderCallMenu(isSplitButton, state);

        await userEvent.click(menuButton('Join call'));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Join call'}));
        connecting = true;
        updateStoreState({...state});

        expect(await screen.findByRole('button', {name: 'Joining call…'})).toHaveAttribute('aria-disabled', 'true');
    });

    test('says Joining call when the call is joined from outside this menu, such as the call post', () => {
        let connecting = false;
        const callButton = makeStartMenuCallButton(false, {isInCall: () => connecting, isConnecting: () => connecting && 'joining'});
        const state = makeState({callButtons: [callButton], calls: {[dmChannel.id]: {id: 'call'}}});
        const {updateStoreState} = renderCallMenu(isSplitButton, state);
        expect(screen.getByRole('button', {name: 'Join call'})).toBeInTheDocument();

        connecting = true;
        updateStoreState({...state});

        expect(screen.getByRole('button', {name: 'Joining call…'})).toHaveAttribute('aria-disabled', 'true');
    });

    test('keeps saying Starting call when the new call appears while it connects, as the plugin still starts it', () => {
        let connecting = false;
        const callButton = makeStartMenuCallButton(false, {isInCall: () => connecting, isConnecting: () => connecting && 'starting'});
        const state = makeState({callButtons: [callButton]});
        const {updateStoreState} = renderCallMenu(isSplitButton, state);
        expect(screen.getByRole('button', {name: 'Start call'})).not.toHaveAttribute('aria-disabled');
        expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();

        connecting = true;
        updateStoreState({...state});
        expect(screen.getByRole('button', {name: 'Starting call…'})).toHaveAttribute('aria-disabled', 'true');

        updateStoreState({'plugins-com.mattermost.calls': {calls: {[dmChannel.id]: {id: 'call'}}}} as Partial<State>);
        expect(screen.getByRole('button', {name: 'Starting call…'})).toHaveAttribute('aria-disabled', 'true');
    });

    test('shows no connecting state without isConnecting', () => {
        const callButton = makeStartMenuCallButton(false);
        renderCallMenu(isSplitButton, makeState({callButtons: [callButton]}));

        expect(screen.getByRole('button', {name: 'Start call'})).not.toHaveAttribute('aria-disabled');
        expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();
    });

    test('keeps the call button in place when a call starts', async () => {
        const callButton = makeStartMenuCallButton(false);
        const {updateStoreState} = renderCallMenu(isSplitButton, makeState({callButtons: [callButton]}));
        const button = screen.getByRole('button', {name: 'Start call'});
        button.focus();

        updateStoreState(makeState({callButtons: [callButton], ...inCall}));

        expect(await screen.findByRole('button', {name: 'In call'})).toBe(button);
        expect(button).toHaveFocus();

        // The split button's left half ignores clicks in a call, but isn't disabled, which would drop its focus in a
        // browser. The chevron stays usable.
        if (isSplitButton) {
            expect(button).not.toBeDisabled();
            expect(button).toHaveAttribute('aria-disabled', 'true');
            expect(screen.getByRole('button', {name: 'Call options'})).toBeEnabled();
        }
    });

    test('keeps focus in the open menu when a call starts elsewhere', async () => {
        const callButton = makeStartMenuCallButton(false);
        const {updateStoreState} = renderCallMenu(isSplitButton, makeState({callButtons: [callButton]}));
        menuButton('Start call').focus();
        await userEvent.keyboard('{Enter}');
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Start call'})).toHaveFocus());

        updateStoreState(makeState({callButtons: [callButton], ...inCall}));

        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'In call'})).toHaveFocus());
        await userEvent.keyboard('{ArrowDown}');
        expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus();
    });

    test('ignores clicks for a moment after the right-hand sidebar closes', () => {
        jest.useFakeTimers();
        try {
            const callButton = makeStartMenuCallButton(false);
            const state = makeState({callButtons: [callButton]});
            state.views.rhs.isSidebarOpen = true;
            const {updateStoreState} = renderCallMenu(isSplitButton, state);
            expect(screen.getByRole('button', {name: 'Start call'})).not.toHaveAttribute('aria-disabled');
            expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();

            updateStoreState({views: {rhs: {isSidebarOpen: false}}});

            // Either button ignores clicks through aria-disabled, keeping focus, rather than being disabled.
            expect(screen.getByRole('button', {name: 'Start call'})).toHaveAttribute('aria-disabled', 'true');
            expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();

            act(() => {
                jest.advanceTimersByTime(Constants.CHANNEL_HEADER_BUTTON_DISABLE_TIMEOUT);
            });
            expect(screen.getByRole('button', {name: 'Start call'})).not.toHaveAttribute('aria-disabled');
            expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();
        } finally {
            jest.useRealTimers();
        }
    });
});

describe('CallMenu', () => {
    describe.each([
        ['the plugin is not installed', {callsInstalled: false}, {}],
        ['calls are turned off in the channel', {channels: {[dmChannel.id]: {enabled: false}}}, {}],
        ['the license only allows DM calls and the channel is a group message', {groupCallsAllowed: false}, {channel: groupChannel, dmUserId: undefined}],
    ])('where Mattermost Calls can\'t run because %s', (_label, stateOptions, props) => {
        test('leaves it out, keeping the other plugins', async () => {
            const calls = makeStartMenuCallButton();
            const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', dropdownText: 'Zoom meeting'});
            renderCallMenu(true, makeState({callButtons: [calls, zoom], ...stateOptions}), props);

            await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

            expect(menuItemNames()).toEqual(['Zoom meeting']);
        });

        test('renders nothing when no other plugin is registered', () => {
            const {container} = renderCallMenu(true, makeState({callButtons: [makeStartMenuCallButton()], ...stateOptions}), props);

            expect(container).toBeEmptyDOMElement();
        });
    });

    test('offers Mattermost Calls in a group message with a Calls version too old to send GroupCallsAllowed', () => {
        const state = makeState({callButtons: [makeStartMenuCallButton()]});
        const oldCallsState = {...state, 'plugins-com.mattermost.calls': {...state['plugins-com.mattermost.calls'], callsConfig: {DefaultEnabled: true, EnableSIPOutbound: true}}};
        renderCallMenu(true, oldCallsState as unknown as State, {channel: groupChannel, dmUserId: undefined});

        expect(screen.getByRole('button', {name: 'Call options'})).toBeInTheDocument();
    });

    test('offers Mattermost Calls in a DM when the license only allows DM calls', () => {
        renderCallMenu(true, makeState({callButtons: [makeStartMenuCallButton()], groupCallsAllowed: false}));

        expect(screen.getByRole('button', {name: 'Call options'})).toBeInTheDocument();
    });

    test('offers Mattermost Calls for a DM that doesn\'t exist yet, even when the license only allows DM calls', () => {
        renderCallMenu(true, makeState({callButtons: [makeStartMenuCallButton()], groupCallsAllowed: false}), {channel: undefined});

        expect(screen.getByRole('button', {name: 'Call options'})).toBeInTheDocument();
    });

    test('asks the plugin whether calls are available rather than reading its state', async () => {
        const isCallsAvailable = jest.fn(() => false);
        const calls = makeStartMenuCallButton(false, {isCallsAvailable});
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', dropdownText: 'Zoom meeting'});
        renderCallMenu(true, makeState({callButtons: [calls, zoom]}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        expect(menuItemNames()).toEqual(['Zoom meeting']);
        expect(isCallsAvailable).toHaveBeenCalledWith(expect.anything(), dmChannel);
    });

    test('follows the plugin when it says calls are available, even where its state says otherwise', () => {
        const calls = makeStartMenuCallButton(false, {isCallsAvailable: () => true});
        renderCallMenu(true, makeState({callButtons: [calls], groupCallsAllowed: false}), {channel: groupChannel, dmUserId: undefined});

        expect(screen.getByRole('button', {name: 'Call options'})).toBeInTheDocument();
    });

    test('asks the plugin about a DM that doesn\'t exist yet with an empty id', () => {
        const isCallsAvailable = jest.fn(() => true);
        renderCallMenu(true, makeState({callButtons: [makeStartMenuCallButton(false, {isCallsAvailable})]}), {channel: undefined});

        expect(isCallsAvailable).toHaveBeenCalledWith(expect.anything(), {id: '', type: 'D'});
    });

    test('offers Mattermost Calls in test mode, so the plugin can explain test mode when clicked', () => {
        renderCallMenu(true, makeState({callButtons: [makeStartMenuCallButton()], defaultEnabled: false}));

        expect(screen.getByRole('button', {name: 'Start call'})).not.toHaveAttribute('aria-disabled');
        expect(screen.getByRole('button', {name: 'Start call'})).toBeEnabled();
    });

    test('leaves out plugins that registered only a button when calls go to a DM through getDMChannel', async () => {
        const calls = makeStartMenuCallButton(false);
        const zoom = makeCallButton(false, {id: 'zoom', pluginId: 'provider.zoom', dropdownText: 'Zoom meeting'});
        const buttonOnly = makeCallButton(false, {id: 'old', pluginId: 'provider.old', button: <button>{'Old meeting'}</button>, dropdownButton: undefined, startCallAction: undefined});
        const state = makeState({callButtons: [calls, zoom, buttonOnly]});

        const {unmount} = renderCallMenu(false, state, {getDMChannel: jest.fn()});
        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        expect(menuItemNames()).toEqual(['Start call', 'Call settings', 'Zoom meeting']);
        unmount();

        renderCallMenu(false, state);
        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        expect(menuItemNames()).toEqual(['Start call', 'Call settings', 'Zoom meeting', 'Old meeting']);
    });

    test('without Mattermost Calls, falls back to the icon button even where a split button was asked for', async () => {
        const zoom = makeCallButton(false, {pluginId: 'provider.zoom', dropdownText: 'Zoom meeting'});
        renderCallMenu(true, makeState({callButtons: [zoom]}));

        expect(screen.queryByRole('group')).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();
        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        expect(menuItemNames()).toEqual(['Zoom meeting']);
    });
});

describe('CallMenu Copy call link', () => {
    afterEach(() => {
        resetClipboard();
        mockReadAloud.mockClear();
    });

    const linkButton = (extra: Partial<CallButtonAction> = {}) => makeStartMenuCallButton(false, {getCallLink: jest.fn(() => callLink), ...extra});

    const copyLink = async () => {
        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
    };

    test('copies the plugin\'s link for the channel and confirms with a toast, leaving the container open', async () => {
        const writeText = jest.fn().mockResolvedValue(undefined);
        mockClipboard(writeText);
        const callButton = linkButton();
        const {onStartCall, closeContainer} = renderCallMenu(false, makeState({callButtons: [callButton]}));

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
        renderCallMenu(false, makeState({callButtons: [callButton]}));

        await copyLink();

        expect(await screen.findByRole('status')).toHaveTextContent('Couldn\'t copy call link');
        expect(mockReadAloud).toHaveBeenCalledWith('Couldn\'t copy call link');
    });

    test('copies the link of the DM getDMChannel finds', async () => {
        mockClipboard(jest.fn().mockResolvedValue(undefined));
        const callButton = linkButton();
        const getDMChannel = jest.fn().mockResolvedValue(dmChannel);
        renderCallMenu(false, makeState({callButtons: [callButton]}), {channel: undefined, getDMChannel});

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
            renderCallMenu(false, makeState({callButtons: [linkButton()]}), {channel: undefined, getDMChannel});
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
        renderCallMenu(false, makeState({callButtons: [callButton]}), {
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
            renderCallMenu(false, makeState({callButtons: [callButton]}));

            await user.click(screen.getByRole('button', {name: 'Start call'}));
            await user.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
            await act(() => jest.runOnlyPendingTimersAsync());
            await act(() => jest.advanceTimersByTimeAsync(1000));

            // The menu copies once its close animation ends, about 1.1s into the first toast.
            await user.click(screen.getByRole('button', {name: 'Start call'}));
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
        renderCallMenu(false, makeState({callButtons: [callButton]}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        expect(screen.queryByRole('menuitem', {name: 'Copy call link'})).not.toBeInTheDocument();
    });
});
