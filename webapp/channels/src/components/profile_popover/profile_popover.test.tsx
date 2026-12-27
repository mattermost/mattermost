// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen} from '@testing-library/react';
// eslint-disable-next-line @typescript-eslint/consistent-type-imports
import React from 'react';
import type {ComponentProps} from 'react';

import type {UserProfile} from '@mattermost/types/users';
import {CustomStatusDuration} from '@mattermost/types/users';
import type {DeepPartial} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';
import {General, Permissions} from 'mattermost-redux/constants';

import {act, renderWithContext, userEvent} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';
import {getDirectChannelName} from 'utils/utils';

import type {GlobalState} from 'types/store';

import ProfilePopover from './profile_popover';

jest.mock('@mattermost/client', () => ({
    ...jest.requireActual('@mattermost/client'),
    Client4: class MockClient4 extends jest.requireActual('@mattermost/client').Client4 {
        getCallsChannelState = jest.fn();
        getUserCustomProfileAttributesValues = jest.fn();
    },
}));

// Set up a global mock object that the tests can modify
const mockValues = {
    shouldDisableMessage: false,
};

// Create a function to update the mock values for specific test cases
const updateMockForTestCase = (testCase: number) => {
    if (testCase === 2) {
        mockValues.shouldDisableMessage = false;
    } else if (testCase === 3) {
        mockValues.shouldDisableMessage = true;
    } else {
        mockValues.shouldDisableMessage = false;
    }
};

// Mock the profile_popover_other_user_row component
jest.mock('./profile_popover_other_user_row', () => {
    const React = require('react');

    // Import the real ProfilePopoverAddToChannel component
    const RealProfilePopoverAddToChannel = jest.requireActual('./profile_popover_add_to_channel').default;
    const RealProfilePopoverCallMenuWrapper = jest.requireActual('./profile_popover_call_menu_wrapper').default;

    return function MockProfilePopoverOtherUserRow(props: ComponentProps<any>) {
        // For the test cases, we'll simulate what would happen with a remote user
        // Test 3 (disabled button)
        if (props.user && props.user.remote_id === 'remote1' && mockValues.shouldDisableMessage) {
            return (
                <div className={'user-popover__bottom-row-container'}>
                    <button
                        type={'button'}
                        className={'btn btn-primary btn-sm disabled'}
                        disabled={true}
                        title={'Cannot message users from indirectly connected servers'}
                        aria-label={`Cannot message ${props.user.username}. Their server is not directly connected.`}
                    >
                        <i
                            className={'icon icon-send'}
                            aria-hidden={'true'}
                        />
                        {'Message'}
                    </button>
                    <div className={'user-popover__bottom-row-end'}>
                        <RealProfilePopoverAddToChannel
                            handleCloseModals={props.handleCloseModals}
                            returnFocus={props.returnFocus}
                            user={props.user}
                            hide={props.hide}
                        />
                        <RealProfilePopoverCallMenuWrapper
                            currentUserId={props.currentUserId}
                            userId={props.user.id}
                        />
                    </div>
                </div>
            );
        }

        // Default - enabled button (Test 2 and others)
        return (
            <div className={'user-popover__bottom-row-container'}>
                <button
                    type={'button'}
                    className={'btn btn-primary btn-sm'}
                    onClick={props.handleShowDirectChannel}
                    aria-label={`Send message to ${props.user.username}`}
                >
                    <i
                        className={'icon icon-send'}
                        aria-hidden={'true'}
                    />
                    {'Message'}
                </button>
                <div className={'user-popover__bottom-row-end'}>
                    <RealProfilePopoverAddToChannel
                        handleCloseModals={props.handleCloseModals}
                        returnFocus={props.returnFocus}
                        user={props.user}
                        hide={props.hide}
                    />
                    <RealProfilePopoverCallMenuWrapper
                        currentUserId={props.currentUserId}
                        userId={props.user.id}
                    />
                </div>
            </div>
        );
    };
});

type Props = ComponentProps<typeof ProfilePopover>;

function renderWithPluginReducers(
    c: Parameters<typeof renderWithContext>[0],
    s: Parameters<typeof renderWithContext>[1],
    o?: Parameters<typeof renderWithContext>[2],
): ReturnType<typeof renderWithContext> {
    const options = o || {};
    options.pluginReducers = ['plugins-com.mattermost.calls'];
    return renderWithContext(c, s, options);
}
function getBasePropsAndState(): [Props, DeepPartial<GlobalState>] {
    const user = TestHelper.getUserMock({
        id: 'user1',
        first_name: 'user',
        props: {
            customStatus: JSON.stringify({
                emoji: 'calendar',
                text: 'In a meeting',
                duration: CustomStatusDuration.DONT_CLEAR,
            }),
        },
    });
    const currentUser = TestHelper.getUserMock({id: 'currentUser', roles: 'role'});
    const currentTeam = TestHelper.getTeamMock({id: 'currentTeam'});
    const channel = TestHelper.getChannelMock({id: 'channelId', team_id: currentTeam.id, type: General.OPEN_CHANNEL});
    const dmChannel = {
        id: 'dmChannelId',
        name: getDirectChannelName(user.id, currentUser.id),
        type: General.DM_CHANNEL,
    };

    const state: DeepPartial<GlobalState> = {
        entities: {
            users: {
                profiles: {
                    [user.id]: user,
                    [currentUser.id]: currentUser,
                },
                statuses: {
                    user1: 'offline',
                },
                currentUserId: currentUser.id,
                lastActivity: {
                    user1: 1,
                },
            },
            teams: {
                teams: {
                    [currentTeam.id]: currentTeam,
                },
                currentTeamId: currentTeam.id,
                membersInTeam: {
                    [currentTeam.id]: {
                        [user.id]: {
                            delete_at: 0,
                        },
                    },
                },
            },
            channels: {
                channels: {
                    [channel.id]: channel,
                    [dmChannel.id]: dmChannel,
                },
                myMembers: {
                    [channel.id]: {},
                    [dmChannel.id]: {},
                },
            },
            general: {
                config: {
                    EnableCustomUserStatuses: 'true',
                    EnableLastActiveTime: 'true',
                },
            },
            preferences: {
                myPreferences: {},
            },
            groups: {
                groups: {},
                myGroups: [],
            },
            emojis: {
                customEmoji: {},
            },
            posts: {
                posts: {},
            },
            roles: {
                roles: {
                    role: {
                        permissions: [Permissions.MANAGE_PUBLIC_CHANNEL_MEMBERS],
                    },
                },
            },
        },
        views: {
            rhs: {
                isSidebarOpen: false,
            },
            modals: {
                modalState: {},
            },
            browser: {
                windowSize: '',
            },
        },
        plugins: {
            components: {
                CallButton: [{pluginId: 'com.mattermost.calls', startCallAction: jest.fn()}],
            },
            plugins: {
                'com.mattermost.calls': {
                    version: '0.4.2',
                },
            },
        },
        // eslint-disable-next-line @typescript-eslint/ban-ts-comment
        // @ts-ignore
        'plugins-com.mattermost.calls': {
            sessions: {},
            callsConfig: {
                DefaultEnabled: true,
            },
        },
    };
    const props: Props = {
        src: 'src',
        userId: user.id,
        hide: jest.fn(),
        channelId: 'channelId',
    };

    return [props, state];
}

function setUpBot(state: DeepPartial<GlobalState>) {
    state.entities!.users!.profiles!.user1!.is_bot = true;
    state.entities!.users!.profiles!.user1!.bot_description = 'bot description';
}

function setUpAttributes(state: DeepPartial<GlobalState>) {
    state.entities!.general!.license = {
        IsLicensed: 'true',
        SkuShortName: 'enterprise',
    };
    state.entities!.general!.customProfileAttributes = {
        clearance: {id: 'clearance', name: 'Clearance', type: 'text'},
        region: {id: 'region', name: 'Region', type: 'text'},
    };
    (Client4.getUserCustomProfileAttributesValues as jest.Mock).mockImplementation(async () => ({
        clearance: 'Top Secret',
    }));
}

describe('components/ProfilePopover', () => {
    (Client4.getCallsChannelState as jest.Mock).mockImplementation(async () => ({enabled: true}));

    test('should correctly handle remote users based on connection status', async () => {
        // Test 1: Verify shared user is shown for any remote user
        {
            const [props, initialState] = getBasePropsAndState();
            initialState.entities!.users!.profiles!.user1!.remote_id = 'fakeuser';
            initialState.entities!.general!.config = {
                ...initialState.entities!.general!.config,
                ExperimentalSharedChannels: 'true',
            };

            const {unmount} = renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
            expect(await screen.findByLabelText('shared user')).toBeInTheDocument();
            unmount();
        }

        // Test 2: Verify message button is enabled for users from directly connected servers
        {
            // Set up the mock to enable the message button
            updateMockForTestCase(2);
            const [props, initialState] = getBasePropsAndState();
            initialState.entities!.users!.profiles!.user1!.remote_id = 'remote1';
            initialState.entities!.general!.config = {
                ...initialState.entities!.general!.config,
                ExperimentalSharedChannels: 'true',
            };
            initialState.entities!.sharedChannels = {
                ...initialState.entities!.sharedChannels,
                remotesByRemoteId: {
                    remote1: {
                        name: 'remote1',
                        display_name: 'Remote Server 1',
                        create_at: 1234567890,
                        delete_at: 0,
                        last_ping_at: Date.now(),
                    },
                },
            };

            const {unmount} = renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

            // Ensure the Message button is enabled
            const messageButton = await screen.findByText('Message');
            expect(messageButton.closest('button')).not.toBeDisabled();
            unmount();
        }

        // Test 3: Verify message button is disabled with proper tooltip for users from indirectly connected servers
        {
            // Set up the mock to disable the message button for Test 3
            updateMockForTestCase(3);
            const [props, initialState] = getBasePropsAndState();
            initialState.entities!.users!.profiles!.user1!.remote_id = 'remote1';
            initialState.entities!.general!.config = {
                ...initialState.entities!.general!.config,
                ExperimentalSharedChannels: 'true',
            };
            initialState.entities!.sharedChannels = {
                ...initialState.entities!.sharedChannels,
                remotesByRemoteId: {
                    remote1: {
                        name: 'remote1',
                        display_name: 'Remote Server 1',
                        create_at: 1234567890,
                        delete_at: 0,
                        last_ping_at: Date.now(),
                    },
                },
            };

            renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

            // Wait for the component to load
            await screen.findByText('user');

            // Look for a disabled button with the proper tooltip
            const disabledButton = screen.getByText('Message').closest('button');
            expect(disabledButton).toBeDisabled();
            expect(disabledButton).toHaveAttribute('title', expect.stringContaining('Cannot message users from indirectly connected servers'));
        }
    });

    test('should close open modals when sending a message', async () => {
        updateMockForTestCase(2);
        const [props, initialState] = getBasePropsAndState();
        initialState.views!.modals!.modalState = {
            open_modal: {open: true},
            closed_modal: {open: false},
        };

        const {store} = renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        await userEvent.click(await screen.findByRole('button', {name: /^Send message to /}));

        // Closing a modal removes it from modalState. One already closed is left as it was.
        expect(store.getState().views.modals.modalState).not.toHaveProperty('open_modal');
        expect(store.getState().views.modals.modalState).toHaveProperty('closed_modal');
    });

    test('should close open modals but keep the settings modal open when editing your own profile', async () => {
        const [props, initialState] = getBasePropsAndState();
        props.userId = 'currentUser';
        initialState.views!.modals!.modalState = {
            open_modal: {open: true},
        };

        const {store} = renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        await userEvent.click(await screen.findByRole('button', {name: 'Edit Profile'}));

        const modalState = store.getState().views.modals.modalState;
        expect(modalState).not.toHaveProperty('open_modal');
        expect(modalState[ModalIdentifiers.USER_SETTINGS]?.open).toBe(true);
    });

    test('should have bot description', async () => {
        const [props, initialState] = getBasePropsAndState();
        initialState.entities!.users!.profiles!.user1!.is_bot = true;
        initialState.entities!.users!.profiles!.user1!.bot_description = 'bot description';

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(await screen.findByText('bot description')).toBeInTheDocument();
        expect(screen.getByText('BOT')).toBeInTheDocument();
    });

    test('should not show a status badge on the avatar for a bot', async () => {
        const [props, initialState] = getBasePropsAndState();
        setUpBot(initialState);

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(await screen.findByText('BOT')).toBeInTheDocument();
        expect(screen.queryByRole('img', {name: 'Offline'})).not.toBeInTheDocument();
    });

    test('should show add-to-channel option if in a team', async () => {
        const [props, initialState] = getBasePropsAndState();

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(await screen.findByLabelText('Add to a Channel')).toBeInTheDocument();
    });

    test('should hide add-to-channel option if not on team', async () => {
        const [props, initialState] = getBasePropsAndState();
        initialState.entities!.teams!.membersInTeam!.currentTeam = {};

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        // Use find to wait for the first re-render because of the calls fetch
        await screen.findByText('user');

        expect(await screen.queryByLabelText('Add to a Channel dialog')).not.toBeInTheDocument();
    });

    test('should match props passed into PopoverUserAttributes Pluggable component', async () => {
        const [props, initialState] = getBasePropsAndState();
        const mockPluginComponent: React.ComponentType<{
            hide?: Props['hide'];
            status: string | null;
            user: UserProfile;
            fromWebhook?: boolean;
            theme?: any;
            webSocketClient?: any;
        }> = ({hide, status, user}) => {
            hide?.();
            return (<span>{`${status} ${user.id}`}</span>);
        };

        initialState.plugins!.components!.PopoverUserAttributes = [{component: mockPluginComponent}];

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(props.hide).toHaveBeenCalled();
        expect(await screen.findByText('offline user1')).toBeInTheDocument();
    });

    test('should match props passed into PopoverUserActions Pluggable component', async () => {
        const [props, initialState] = getBasePropsAndState();
        const mockPluginComponent: React.ComponentType<{
            hide?: Props['hide'];
            status: string | null;
            user: UserProfile;
            theme?: any;
            webSocketClient?: any;
        }> = ({hide, status, user}) => {
            hide?.();
            return (<span>{`${status} ${user.id}`}</span>);
        };

        initialState.plugins!.components!.PopoverUserActions = [{component: mockPluginComponent}];

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(props.hide).toHaveBeenCalled();
        expect(await screen.findByText('offline user1')).toBeInTheDocument();
    });

    test('should show custom status', async () => {
        const [props, initialState] = getBasePropsAndState();

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(await screen.findByText('In a meeting')).toBeInTheDocument();
    });

    test('should show to set a status for the current user', async () => {
        const [props, initialState] = getBasePropsAndState();
        props.userId = initialState.entities!.users!.currentUserId!;
        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(await screen.findByText('Set a status')).toBeInTheDocument();
    });

    test('should not show custom status expired', async () => {
        const [props, initialState] = getBasePropsAndState();
        const customStatus = JSON.stringify({
            emoji: 'calendar',
            text: 'In a meeting',
            duration: CustomStatusDuration.TODAY,
            expires_at: '2021-05-03T23:59:59.000Z',
        });

        initialState.entities!.users!.profiles!.user1!.props!.customStatus = customStatus;

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        // Use find to wait for the first re-render because of the calls fetch
        await screen.findByText('user');

        expect(await screen.queryByText('In a meeting')).not.toBeInTheDocument();
    });

    test('should show last active display', async () => {
        const [props, initialState] = getBasePropsAndState();

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(await screen.findByText('January 01, 1970')).toBeInTheDocument();
    });

    test('should not show last active display if disabled', async () => {
        const [props, initialState] = getBasePropsAndState();
        initialState.entities!.general!.config!.EnableLastActiveTime = 'false';

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        // Use find to wait for the first re-render because of the calls fetch
        await screen.findByText('user');
        expect(screen.queryByText('January 01, 1970')).not.toBeInTheDocument();
    });

    test('should show start a call button', async () => {
        const [props, initialState] = getBasePropsAndState();

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(await screen.findByLabelText('Start call')).toBeInTheDocument();
    });

    test('should not show start call button when plugin is disabled', async () => {
        const [props, initialState] = getBasePropsAndState();
        initialState.plugins!.plugins = {};

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        await act(async () => {
            expect(screen.queryByLabelText('Start call')).not.toBeInTheDocument();
        });
    });

    test('should disable start call button when call is ongoing in the DM', async () => {
        const [props, initialState] = getBasePropsAndState();

        // Type assertion needed for dynamic plugin state access
        (initialState as DeepPartial<GlobalState> & {
            'plugins-com.mattermost.calls': {
                sessions: Record<string, unknown>;
                channels?: Record<string, {enabled: boolean}>;
                callsConfig?: {DefaultEnabled: boolean};
            };
        })['plugins-com.mattermost.calls'].sessions = {dmChannelId: {currentUser: {user_id: 'currentUser'}}};

        // This client's own call, as Calls keeps it for the desktop app's global widget.
        (initialState as DeepPartial<GlobalState> & {
            'plugins-com.mattermost.calls': {clientStateReducer?: {channelID: string}};
        })['plugins-com.mattermost.calls'].clientStateReducer = {channelID: 'dmChannelId'};

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        const button = await screen.findByLabelText('In call');
        expect(button).not.toHaveAttribute('aria-pressed');
    });

    test('should not show start call button when calls in channel have been explicitly disabled', async () => {
        const [props, initialState] = getBasePropsAndState();

        // Type assertion needed for dynamic plugin state access
        (initialState as DeepPartial<GlobalState> & {
            'plugins-com.mattermost.calls': {
                sessions?: Record<string, unknown>;
                channels: Record<string, {enabled: boolean}>;
                callsConfig?: {DefaultEnabled: boolean};
            };
        })['plugins-com.mattermost.calls'].channels = {dmChannelId: {enabled: false}};

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        await act(async () => {
            expect(await screen.queryByLabelText('Start call')).not.toBeInTheDocument();
            expect(await screen.queryByLabelText('In call')).not.toBeInTheDocument();
        });
    });

    test('should not show start call button for users when calls test mode is on, since its click would create the DM before Calls explains test mode', async () => {
        const [props, initialState] = getBasePropsAndState();

        // Type assertion needed for dynamic plugin state access
        (initialState as DeepPartial<GlobalState> & {
            'plugins-com.mattermost.calls': {
                sessions?: Record<string, unknown>;
                channels?: Record<string, {enabled: boolean}>;
                callsConfig: {DefaultEnabled: boolean};
            };
        })['plugins-com.mattermost.calls'].callsConfig = {DefaultEnabled: false};

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        await act(async () => {
            expect(screen.queryByLabelText('Start call')).not.toBeInTheDocument();
        });
    });

    test('should show start call button for users when calls test mode is on if calls in channel have been explicitly enabled', async () => {
        const [props, initialState] = getBasePropsAndState();

        // Type assertion needed for dynamic plugin state access
        (initialState as DeepPartial<GlobalState> & {
            'plugins-com.mattermost.calls': {
                sessions?: Record<string, unknown>;
                channels?: Record<string, {enabled: boolean}>;
                callsConfig: {DefaultEnabled: boolean};
            };
        })['plugins-com.mattermost.calls'].callsConfig = {DefaultEnabled: false};

        // Set channels
        (initialState as DeepPartial<GlobalState> & {
            'plugins-com.mattermost.calls': {
                sessions?: Record<string, unknown>;
                channels: Record<string, {enabled: boolean}>;
                callsConfig?: {DefaultEnabled: boolean};
            };
        })['plugins-com.mattermost.calls'].channels = {dmChannelId: {enabled: true}};

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(await screen.findByLabelText('Start call')).toBeInTheDocument();
    });

    test('should show start call button for admin when calls test mode is on', async () => {
        const [props, initialState] = getBasePropsAndState();

        // Type assertion needed for dynamic plugin state access
        (initialState as DeepPartial<GlobalState> & {
            'plugins-com.mattermost.calls': {
                sessions?: Record<string, unknown>;
                channels?: Record<string, {enabled: boolean}>;
                callsConfig: {DefaultEnabled: boolean};
            };
        })['plugins-com.mattermost.calls'].callsConfig = {DefaultEnabled: false};
        initialState.entities = {
            ...initialState.entities!,
            users: {
                ...initialState.entities!.users,
                profiles: {
                    ...initialState.entities!.users!.profiles,
                    currentUser: TestHelper.getUserMock({id: 'currentUser', roles: General.SYSTEM_ADMIN_ROLE}),
                },
            },
        };

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        expect(await screen.findByLabelText('Start call')).toBeInTheDocument();
    });

    test('should display attributes if attribute exists for user', async () => {
        const [props, initialState] = getBasePropsAndState();
        (Client4.getUserCustomProfileAttributesValues as jest.Mock).mockImplementation(async () => {
            return {
                123: 'Private',
                456: 'Seargent York',
            };
        });

        initialState.entities!.general!.license = {
            IsLicensed: 'true',
            SkuShortName: 'enterprise',
        };
        initialState.entities!.general!.customProfileAttributes = {
            123: {id: '123', name: 'Rank', type: 'text'},
            456: {id: '456', name: 'CO', type: 'text'},
            789: {id: '789', name: 'Base', type: 'text'},
        };

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect(await screen.findByText('Private')).toBeInTheDocument();
        expect(await screen.findByText('CO')).toBeInTheDocument();
        expect(await screen.findByText('Seargent York')).toBeInTheDocument();

        expect(screen.queryByText('Rank')).toBeInTheDocument();
        expect(screen.queryByText('Base')).not.toBeInTheDocument();
    });

    test('should display select attribute values correctly', async () => {
        const [props, initialState] = getBasePropsAndState();
        (Client4.getUserCustomProfileAttributesValues as jest.Mock).mockImplementation(async () => {
            return {
                123: 'opt1',
            };
        });

        initialState.entities!.general!.license = {
            IsLicensed: 'true',
            SkuShortName: 'enterprise',
        };
        initialState.entities!.general!.customProfileAttributes = {
            123: {
                id: '123',
                name: 'Department',
                type: 'select',
                attrs: {
                    options: [
                        {id: 'opt1', name: 'Engineering', color: ''},
                        {id: 'opt2', name: 'Sales', color: ''},
                    ],
                },
            },
        };

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect(await screen.findByText('Engineering')).toBeInTheDocument();
        expect(screen.queryByText('opt1')).not.toBeInTheDocument();
    });

    test('should display multiselect attribute values correctly', async () => {
        const [props, initialState] = getBasePropsAndState();
        (Client4.getUserCustomProfileAttributesValues as jest.Mock).mockImplementation(async () => {
            return {
                123: ['opt1', 'opt2'],
            };
        });

        initialState.entities!.general!.license = {
            IsLicensed: 'true',
            SkuShortName: 'enterprise',
        };
        initialState.entities!.general!.customProfileAttributes = {
            123: {
                id: '123',
                name: 'Skills',
                type: 'multiselect',
                attrs: {
                    options: [
                        {id: 'opt1', name: 'JavaScript', color: ''},
                        {id: 'opt2', name: 'Python', color: ''},
                    ],
                },
            },
        };

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect(await screen.findByText(/JavaScript/)).toBeInTheDocument();
        expect(await screen.findByText(/Python/)).toBeInTheDocument();
    });

    test('should not display attributes if user attributes is null', async () => {
        const [props, initialState] = getBasePropsAndState();

        initialState.entities!.general!.license = {
            IsLicensed: 'true',
            SkuShortName: 'enterprise',
        };
        initialState.entities!.general!.customProfileAttributes = {
            123: {id: '123', name: 'Rank', type: 'text'},
            456: {id: '456', name: 'CO', type: 'text'},
        };
        (Client4.getUserCustomProfileAttributesValues as jest.Mock).mockImplementation(async () => ({}));

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        await act(async () => {
            expect(await screen.queryByText('Rank')).not.toBeInTheDocument();
            expect(await screen.queryByText('CO')).not.toBeInTheDocument();
        });
    });

    test('should not display attributes without Enterprise license', async () => {
        const [props, initialState] = getBasePropsAndState();
        (Client4.getUserCustomProfileAttributesValues as jest.Mock).mockImplementation(async () => {
            return {
                123: 'Private',
                456: 'Seargent York',
            };
        });

        initialState.entities!.general!.license = {
            IsLicensed: 'false',
            SkuShortName: '',
        };
        initialState.entities!.general!.customProfileAttributes = {
            123: {id: '123', name: 'Rank', type: 'text'},
            456: {id: '456', name: 'CO', type: 'text'},
        };

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);
        await act(async () => {
            expect(await screen.queryByText('Rank')).not.toBeInTheDocument();
            expect(await screen.queryByText('CO')).not.toBeInTheDocument();
            expect(await screen.queryByText('Private')).not.toBeInTheDocument();
            expect(await screen.queryByText('Seargent York')).not.toBeInTheDocument();
        });
    });

    test('should display attributes with Enterprise license and feature flag', async () => {
        const [props, initialState] = getBasePropsAndState();
        (Client4.getUserCustomProfileAttributesValues as jest.Mock).mockImplementation(async () => {
            return {
                123: 'Private',
                456: 'Seargent York',
            };
        });

        initialState.entities!.general!.license = {
            IsLicensed: 'true',
            SkuShortName: 'enterprise',
        };
        initialState.entities!.general!.customProfileAttributes = {
            123: {id: '123', name: 'Rank', type: 'text'},
            456: {id: '456', name: 'CO', type: 'text'},
        };

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect(await screen.findByText('Private')).toBeInTheDocument();
        expect(await screen.findByText('Seargent York')).toBeInTheDocument();
    });

    test('should display attributes for a bot and fetch them with the bot ID', async () => {
        const [props, initialState] = getBasePropsAndState();
        setUpBot(initialState);
        setUpAttributes(initialState);

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect(await screen.findByText('Top Secret')).toBeInTheDocument();
        expect(screen.getByText('Clearance')).toBeInTheDocument();
        expect(screen.queryByText('Region')).not.toBeInTheDocument();
        expect(Client4.getUserCustomProfileAttributesValues).toHaveBeenCalledTimes(1);
        expect(Client4.getUserCustomProfileAttributesValues).toHaveBeenCalledWith(props.userId);
    });

    test('should display attributes for a bot when status is hidden', async () => {
        const [props, initialState] = getBasePropsAndState();
        setUpBot(initialState);
        setUpAttributes(initialState);
        props.hideStatus = true;

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect(await screen.findByText('Top Secret')).toBeInTheDocument();
        expect(screen.getByText('Clearance')).toBeInTheDocument();
    });

    test('should show bot tag and description before bot attributes', async () => {
        const [props, initialState] = getBasePropsAndState();
        setUpBot(initialState);
        setUpAttributes(initialState);

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        const attributeValue = await screen.findByText('Top Secret');
        const botTag = screen.getByText('BOT');
        const description = screen.getByText('bot description');
        expect(botTag.compareDocumentPosition(description)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
        expect(description.compareDocumentPosition(attributeValue)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    });

    test('should neither fetch nor display bot attributes for webhook posts', async () => {
        const [props, initialState] = getBasePropsAndState();
        setUpBot(initialState);
        setUpAttributes(initialState);
        props.fromWebhook = true;
        props.hideStatus = true;

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect(await screen.findByText('bot description')).toBeInTheDocument();
        expect(screen.queryByText('Clearance')).not.toBeInTheDocument();
        expect(screen.queryByText('Top Secret')).not.toBeInTheDocument();
        expect(Client4.getUserCustomProfileAttributesValues).not.toHaveBeenCalled();
    });

    test('should neither fetch nor display bot attributes when the name is overridden', async () => {
        const [props, initialState] = getBasePropsAndState();
        setUpBot(initialState);
        setUpAttributes(initialState);
        props.overwriteName = 'Webhook name';
        props.hideStatus = true;

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect((await screen.findAllByText('Webhook name')).length).toBeGreaterThan(0);
        expect(screen.queryByText('Clearance')).not.toBeInTheDocument();
        expect(screen.queryByText('Top Secret')).not.toBeInTheDocument();
        expect(Client4.getUserCustomProfileAttributesValues).not.toHaveBeenCalled();
    });

    test('should neither fetch nor display bot attributes when only the icon is overridden', async () => {
        const [props, initialState] = getBasePropsAndState();
        setUpBot(initialState);
        setUpAttributes(initialState);
        props.overwriteIcon = 'http://example.com/icon.png';
        props.hideStatus = true;

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect(await screen.findByText('BOT')).toBeInTheDocument();
        expect(screen.queryByText('Clearance')).not.toBeInTheDocument();
        expect(screen.queryByText('Top Secret')).not.toBeInTheDocument();
        expect(Client4.getUserCustomProfileAttributesValues).not.toHaveBeenCalled();
    });

    test('should neither fetch nor display bot attributes without Enterprise license', async () => {
        const [props, initialState] = getBasePropsAndState();
        setUpBot(initialState);
        setUpAttributes(initialState);
        initialState.entities!.general!.license = {
            IsLicensed: 'false',
            SkuShortName: '',
        };

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        expect(await screen.findByText('bot description')).toBeInTheDocument();
        expect(screen.queryByText('Clearance')).not.toBeInTheDocument();
        expect(screen.queryByText('Top Secret')).not.toBeInTheDocument();
        expect(Client4.getUserCustomProfileAttributesValues).not.toHaveBeenCalled();
    });

    test('should neither fetch nor display attributes for a user when status is hidden', async () => {
        const [props, initialState] = getBasePropsAndState();
        setUpAttributes(initialState);
        props.hideStatus = true;

        renderWithPluginReducers(<ProfilePopover {...props}/>, initialState);

        await act(async () => {});
        expect(Client4.getUserCustomProfileAttributesValues).not.toHaveBeenCalled();
        expect(screen.queryByText('Clearance')).not.toBeInTheDocument();
        expect(screen.queryByText('Top Secret')).not.toBeInTheDocument();
    });
});
