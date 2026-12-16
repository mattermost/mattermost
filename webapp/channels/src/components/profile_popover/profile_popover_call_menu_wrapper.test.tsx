// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {Provider} from 'react-redux';
import configureStore from 'redux-mock-store';

import * as channelActions from 'mattermost-redux/actions/channels';

import {
    callLink,
    channelMember,
    currentUserId as currentUser,
    dmChannel,
    makeCallButton,
    makeStartMenuCallButton,
    makeState,
    mockClipboard,
    openChannel,
    renderOptions,
    resetClipboard,
    userId as otherUser,
} from 'components/call_menu/call_menu_test_helpers';

import {render, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import ProfilePopoverCallMenuWrapper from './profile_popover_call_menu_wrapper';

import {TestHelper} from '../../utils/test_helper';

describe('ProfilePopoverCallMenuWrapper', () => {
    const configure = configureStore();
    const mockStore = (state: any) => configure({
        ...state,
        entities: {
            ...state.entities,
            general: {config: {}, license: {}, ...state.entities?.general},
            teams: {currentTeamId: '', teams: {}, ...state.entities?.teams},
            preferences: state.entities?.preferences ?? {myPreferences: {}},
        },
        views: {
            browser: {windowSize: 'desktop'},
            rhs: {isSidebarOpen: false},
            ...state.views,
        },
    });
    const userId = 'user1';
    const currentUserId = 'current_user';
    const dmChannelId = 'dm_channel_id';
    const baseProps = {
        userId,
        currentUserId,
    };
    const PluginComponent = () => {
        return <button>{'Start Call'}</button>;
    };

    test('should not render when calls are disabled', () => {
        const store = mockStore({
            'plugins-com.mattermost.calls': {
                enabled: false,
            },
            entities: {
                channels: {
                    channels: {
                        currentChannelId: dmChannelId,
                        channels: {
                            current_channel_id: TestHelper.getChannelMock({
                                id: dmChannelId,
                                name: `${currentUserId}__${userId}`,
                                display_name: `${currentUserId}__${userId}`,
                                delete_at: 0,
                                type: 'D',
                            }),
                        },
                    },
                },
                users: {
                    profiles: {
                        [currentUserId]: TestHelper.getUserMock({
                            id: currentUserId,
                            roles: 'system_user',
                        }),
                    },
                },
            },
            plugins: {
                plugins: {
                    'com.mattermost.calls': {
                        id: 'com.mattermost.calls',
                        version: '1.0.0',
                    },
                },
            },
        });

        render(
            <Provider store={store}>
                <ProfilePopoverCallMenuWrapper {...baseProps}/>
            </Provider>,
        );

        expect(screen.queryByTestId('startCallButton')).not.toBeInTheDocument();
    });

    test('should render for admin even in test mode', () => {
        const store = mockStore({
            'plugins-com.mattermost.calls': {
                enabled: true,
                config: {
                    DefaultEnabled: false,
                },
            },
            entities: {
                channels: {
                    currentChannelId: dmChannelId,
                    channels: {
                        current_channel_id: TestHelper.getChannelMock({
                            id: dmChannelId,
                            name: `${currentUserId}__${userId}`,
                            display_name: `${currentUserId}__${userId}`,
                            delete_at: 0,
                            type: 'D',
                        }),
                    },
                    myMembers: {
                        [dmChannelId]: TestHelper.getChannelMembershipMock({channel_id: dmChannelId}),
                    },
                },
                users: {
                    currentUserId,
                    profiles: {
                        [currentUserId]: TestHelper.getUserMock({
                            id: currentUserId,
                            roles: 'system_admin',
                        }),
                    },
                },
            },
            plugins: {
                plugins: {
                    'com.mattermost.calls': {
                        id: 'com.mattermost.calls',
                        version: '1.0.0',
                    },
                },
                components: {
                    CallButton: [{
                        pluginId: 'com.mattermost.calls',
                        id: 'CallButton',
                        plugin_id: 'com.mattermost.calls',
                        button: PluginComponent,
                    }],
                },
            },
            views: {
                rhs: {
                    isSidebarOpen: false,
                },
            },
        });

        render(
            <Provider store={store}>
                <ProfilePopoverCallMenuWrapper {...baseProps}/>
            </Provider>,
        );

        expect(screen.getByLabelText('Start call')).toBeInTheDocument();
    });

    test('should render when calls are enabled and not in test mode', () => {
        const store = mockStore({
            'plugins-com.mattermost.calls': {
                enabled: true,
                config: {
                    DefaultEnabled: true,
                },
                channels: {},
                sessions: {},
            },
            entities: {
                channels: {
                    currentChannelId: dmChannelId,
                    channels: {
                        current_channel_id: TestHelper.getChannelMock({
                            id: dmChannelId,
                            name: `${currentUserId}__${userId}`,
                            display_name: `${currentUserId}__${userId}`,
                            delete_at: 0,
                            type: 'D',
                        }),
                    },
                    myMembers: {
                        [dmChannelId]: TestHelper.getChannelMembershipMock({channel_id: dmChannelId}),
                    },
                },
                users: {
                    currentUserId,
                    profiles: {
                        [currentUserId]: TestHelper.getUserMock({
                            id: currentUserId,
                            roles: 'system_admin',
                        }),
                    },
                },
            },
            plugins: {
                plugins: {
                    'com.mattermost.calls': {
                        id: 'com.mattermost.calls',
                        version: '1.0.0',
                    },
                },
                components: {
                    CallButton: [{
                        pluginId: 'com.mattermost.calls',
                        id: 'CallButton',
                        plugin_id: 'com.mattermost.calls',
                        button: PluginComponent,
                    }],
                },
            },
            views: {
                rhs: {
                    isSidebarOpen: false,
                },
            },
        });

        render(
            <Provider store={store}>
                <ProfilePopoverCallMenuWrapper {...baseProps}/>
            </Provider>,
        );

        expect(screen.getByLabelText('Start call')).toBeInTheDocument();
    });

    test('should render when channel is explicitly enabled regardless of test mode', () => {
        const store = mockStore({
            'plugins-com.mattermost.calls': {
                enabled: true,
                config: {
                    DefaultEnabled: false,
                },
                channels: {
                    [dmChannelId]: {enabled: true},
                },
                sessions: {},
            },
            entities: {
                channels: {
                    currentChannelId: dmChannelId,
                    channels: {
                        current_channel_id: TestHelper.getChannelMock({
                            id: dmChannelId,
                            name: `${currentUserId}__${userId}`,
                            display_name: `${currentUserId}__${userId}`,
                            delete_at: 0,
                            type: 'D',
                        }),
                    },
                    myMembers: {
                        [dmChannelId]: TestHelper.getChannelMembershipMock({channel_id: dmChannelId}),
                    },
                },
                users: {
                    currentUserId,
                    profiles: {
                        [currentUserId]: TestHelper.getUserMock({
                            id: currentUserId,
                            roles: 'system_admin',
                        }),
                    },
                },
            },
            plugins: {
                plugins: {
                    'com.mattermost.calls': {
                        id: 'com.mattermost.calls',
                        version: '1.0.0',
                    },
                },
                components: {
                    CallButton: [{
                        pluginId: 'com.mattermost.calls',
                        id: 'CallButton',
                        plugin_id: 'com.mattermost.calls',
                        button: PluginComponent,
                    }],
                },
            },
            views: {
                rhs: {
                    isSidebarOpen: false,
                },
            },
        });

        render(
            <Provider store={store}>
                <ProfilePopoverCallMenuWrapper {...baseProps}/>
            </Provider>,
        );

        expect(screen.getByLabelText('Start call')).toBeInTheDocument();
    });

    test('should not render when channel is explicitly disabled', () => {
        const store = mockStore({
            'plugins-com.mattermost.calls': {
                enabled: true,
                config: {
                    DefaultEnabled: true,
                },
                channels: {
                    [dmChannelId]: {enabled: false},
                },
                sessions: {},
            },
            entities: {
                channels: {
                    currentChannelId: dmChannelId,
                    channels: {
                        current_channel_id: TestHelper.getChannelMock({
                            id: dmChannelId,
                            name: `${currentUserId}__${userId}`,
                            display_name: `${currentUserId}__${userId}`,
                            delete_at: 0,
                            type: 'D',
                        }),
                    },
                    myMembers: {
                        [dmChannelId]: TestHelper.getChannelMembershipMock({channel_id: dmChannelId}),
                    },
                },
                users: {
                    profiles: {
                        [currentUserId]: TestHelper.getUserMock({
                            id: currentUserId,
                            roles: 'system_admin',
                        }),
                    },
                },
            },
            plugins: {
                plugins: {
                    'com.mattermost.calls': {
                        id: 'com.mattermost.calls',
                        version: '1.0.0',
                    },
                },
            },
        });

        render(
            <Provider store={store}>
                <ProfilePopoverCallMenuWrapper {...baseProps}/>
            </Provider>,
        );

        expect(screen.queryByLabelText('Start call')).not.toBeInTheDocument();
    });

    test('shows In call while this user is in the direct-message call', () => {
        const store = mockStore({
            'plugins-com.mattermost.calls': {
                enabled: true,
                config: {
                    DefaultEnabled: true,
                },
                sessions: {
                    [dmChannelId]: {
                        session1: {
                            user_id: currentUserId,
                        },
                    },
                },
            },
            entities: {
                channels: {
                    currentChannelId: dmChannelId,
                    channels: {
                        current_channel_id: TestHelper.getChannelMock({
                            id: dmChannelId,
                            name: `${currentUserId}__${userId}`,
                            display_name: `${currentUserId}__${userId}`,
                            delete_at: 0,
                            type: 'D',
                        }),
                    },
                    myMembers: {
                        [dmChannelId]: TestHelper.getChannelMembershipMock({channel_id: dmChannelId}),
                    },
                },
                users: {
                    currentUserId,
                    profiles: {
                        [currentUserId]: TestHelper.getUserMock({
                            id: currentUserId,
                            roles: 'system_admin',
                        }),
                    },
                },
            },
            plugins: {
                plugins: {
                    'com.mattermost.calls': {
                        id: 'com.mattermost.calls',
                        version: '1.0.0',
                    },
                },
                components: {
                    CallButton: [{
                        id: 'CallButton',
                        pluginId: 'com.mattermost.calls',
                        button: PluginComponent,
                    }],
                },
            },
            views: {
                rhs: {
                    isSidebarOpen: false,
                },
            },
        });

        render(
            <Provider store={store}>
                <ProfilePopoverCallMenuWrapper {...baseProps}/>
            </Provider>,
        );

        const button = screen.getByLabelText('In call');
        expect(button).not.toHaveAttribute('aria-pressed');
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

    afterEach(() => {
        jest.restoreAllMocks();
        resetClipboard();
    });

    test('renders nothing when only a third-party provider is installed', () => {
        const zoom = makeCallButton(false, {pluginId: 'provider.zoom', dropdownText: 'Zoom meeting'});
        renderPopoverButton(makeState({callButtons: [zoom], callsInstalled: false}));

        expect(screen.queryByRole('button')).not.toBeInTheDocument();
    });

    test('opens the menu with the other person\'s numbers instead of starting a call', async () => {
        const callButton = makeCallButton();
        renderPopoverButton(makeState({callButtons: [callButton]}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        expect(screen.getByRole('menuitem', {name: 'Start call'})).toBeInTheDocument();
        expect(screen.getByText('Call DSN')).toBeInTheDocument();
        expect(callButton.startCallAction).not.toHaveBeenCalled();
    });

    test('dials a number through the plugin and closes the popover', async () => {
        const callButton = makeCallButton();
        const hide = jest.fn();
        renderPopoverButton(makeState({callButtons: [callButton]}), hide);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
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
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        expect(hide).toHaveBeenCalledTimes(1);
    });

    test('starts other calling plugins in the DM too', async () => {
        const calls = makeStartMenuCallButton();
        const other = makeCallButton(false, {id: 'other', pluginId: 'provider.other', dropdownText: 'Audio meeting'});
        renderPopoverButton(makeState({callButtons: [calls, other]}));

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Audio meeting'}));

        await waitFor(() => expect(other.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        expect(calls.startCallAction).not.toHaveBeenCalled();
    });

    test('offers Join call when the other person is already in the DM call', async () => {
        const callButton = makeCallButton();
        renderPopoverButton(makeState({callButtons: [callButton], sessions: {[dmChannel.id]: {session1: {user_id: otherUser}}}}));

        await userEvent.click(screen.getByRole('button', {name: 'Join call'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Join call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
    });

    test('leaves Start call out of the menu for a deactivated user, and shows the reason as the button\'s tooltip', async () => {
        const callButton = makeStartMenuCallButton();
        renderPopoverButton(makeState({callButtons: [callButton], otherUserDeleteAt: 1}));

        const button = screen.getByRole('button', {name: 'Start call'});
        await userEvent.hover(button);
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Calls are not available with a deactivated user.');
        await userEvent.click(button);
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

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        expect(createDM).not.toHaveBeenCalled();
        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
        expect(await screen.findByRole('status')).toHaveTextContent('Couldn\'t copy call link');
        expect(callButton.getCallLink).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Copy call link'}));
        await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Call link copied'));
        expect(createDM).toHaveBeenCalledWith(currentUser, otherUser);
        expect(callButton.getCallLink).toHaveBeenCalledWith(dmChannel);
        expect(writeText).toHaveBeenCalledWith(callLink);
        expect(hide).not.toHaveBeenCalled();
    });

    test('starts a call in a DM it creates, with the membership fetched for it', async () => {
        const createDM = jest.spyOn(channelActions, 'createDirectChannel').
            mockReturnValueOnce(async () => ({data: dmChannel}));
        const fetchMember = jest.spyOn(channelActions, 'getMyChannelMember').
            mockReturnValueOnce(async () => ({data: channelMember}));
        const callButton = makeStartMenuCallButton(false);
        const state = makeState({callButtons: [callButton]});
        delete state.entities.channels.channels[dmChannel.id];
        renderPopoverButton(state);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        expect(createDM).toHaveBeenCalledWith(currentUser, otherUser);
        expect(fetchMember).toHaveBeenCalledWith(dmChannel.id);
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
        await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));

        await waitFor(() => expect(callButton.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        expect(fetchMember).toHaveBeenCalledWith(dmChannel.id);
        expect(createDM).not.toHaveBeenCalled();
    });
});
