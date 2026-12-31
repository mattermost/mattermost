// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import userEvent from '@testing-library/user-event';
import React from 'react';

jest.mock('components/channel_type_icon/compass_icon_resolver', () => ({
    compassIconForName: jest.fn(),
}));

jest.mock('actions/views/modals', () => ({
    openModal: jest.fn((modalData) => ({type: 'MOCK_OPEN_MODAL', modalData})),
}));

jest.mock('@mattermost/compass-icons/components', () => ({
    ...jest.requireActual('@mattermost/compass-icons/components'),
    GlobeIcon: () => <span data-testid='default-globe-icon'/>,
    LockOutlineIcon: () => <span data-testid='default-lock-icon'/>,
}));

import type {Channel, ChannelType} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import {Permissions} from 'mattermost-redux/constants';

import {openModal} from 'actions/views/modals';

import {compassIconForName} from 'components/channel_type_icon';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {boardChannelsState} from 'utils/channel_kind_test_utils';
import {Constants, ModalIdentifiers} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import ChannelIntroMessage from './channel_intro_message';

describe('components/post_view/ChannelIntroMessages', () => {
    const channel = {
        create_at: 1508265709607,
        creator_id: 'creator_id',
        delete_at: 0,
        display_name: 'test channel',
        header: 'test',
        id: 'channel_id',
        last_post_at: 1508265709635,
        name: 'testing',
        purpose: 'test',
        team_id: 'team-id',
        type: 'O',
        update_at: 1508265709607,
    } as Channel;

    const user1 = {id: 'user1', roles: 'system_user'};
    const users = [
        {id: 'user1', roles: 'system_user'},
        {id: 'guest1', roles: 'system_guest'},
        {id: 'test-user-id', roles: 'system_user'},
    ] as UserProfile[];

    const baseProps = {
        currentUserId: 'test-user-id',
        channel,
        fullWidth: true,
        locale: 'en',
        channelProfiles: [],
        isReadOnly: false,
        isFavorite: false,
        isInManagedCategory: false,
        enableUserCreation: false,
        teamIsGroupConstrained: false,
        creatorName: 'creatorName',
        currentUser: users[0],
        stats: {total_users_count: 20},
        usersLimit: 10,
        isMobileView: false,
        channelKind: 'channel' as const,
        canEditConversationHeader: true,
        actions: {
            getTotalUsersStats: jest.fn().mockResolvedValue([]),
            favoriteChannel: jest.fn().mockResolvedValue([]),
            unfavoriteChannel: jest.fn().mockResolvedValue([]),
        },
    };

    const initialState = {
        entities: {
            general: {config: {}},
            users: {
                profiles: {
                    user1: TestHelper.getUserMock({
                        id: 'user1',
                        username: 'my teammate',
                    }),
                },
            },

            roles: {
                roles: {},
            },
            channels: {roles: {channel_id: ['system_user']},
                currentChannelId: 'channel_id',
                myMembers: {},
            },
            teams: {
                teams: {},
            },
            preferences: {
                myPreferences: {},
            },
        },

        plugins: {
            components: {},
        },
    } as any;

    describe('test Open Channel', () => {
        test('should match component state, without boards', () => {
            renderWithContext(
                <ChannelIntroMessage{...baseProps}/>, initialState,
            );

            const beginningHeading = screen.getByText('test channel');

            expect(beginningHeading).toBeInTheDocument();
            expect(beginningHeading).toHaveClass('channel-intro__title');

            expect(screen.getByText('This is the start of test channel. Any team member can join and read this channel.')).toBeInTheDocument();
        });

        test('should call a board a board', () => {
            const boardState = boardChannelsState('channel_id');
            renderWithContext(
                <ChannelIntroMessage
                    {...baseProps}
                    channelKind='board'
                />,
                {...initialState, plugins: {...initialState.plugins, ...boardState.plugins}},
            );

            expect(screen.getByText('This is the start of test channel. Any team member can join and read this board.')).toBeInTheDocument();
            expect(screen.queryByText(/read this channel/)).not.toBeInTheDocument();
            expect(screen.getByText(/Public board created by creatorName on/)).toBeInTheDocument();
            expect(screen.queryByText(/Public channel created/)).not.toBeInTheDocument();
            expect(screen.getByText(/This board's purpose is: test/)).toBeInTheDocument();
            expect(screen.queryByText(/This channel's purpose/)).not.toBeInTheDocument();
        });
    });

    describe('action buttons', () => {
        const stateWithHeaderPermission = {
            ...initialState,
            entities: {
                ...initialState.entities,
                users: {
                    ...initialState.entities.users,
                    currentUserId: 'test-user-id',
                    profiles: {
                        ...initialState.entities.users.profiles,
                        'test-user-id': TestHelper.getUserMock({id: 'test-user-id', roles: 'system_user'}),
                    },
                },
                roles: {
                    roles: {
                        system_user: {permissions: [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]},
                    },
                },
            },
        } as any;

        beforeEach(() => {
            jest.mocked(openModal).mockClear();
            baseProps.actions.favoriteChannel.mockClear();
            baseProps.actions.unfavoriteChannel.mockClear();
        });

        test('Favorite is a toggle with a constant name; state is exposed via aria-pressed', () => {
            const {rerender} = renderWithContext(
                <ChannelIntroMessage{...baseProps}/>, initialState,
            );

            expect(screen.getByRole('button', {name: 'Favorite'})).toHaveAttribute('aria-pressed', 'false');

            rerender(
                <ChannelIntroMessage
                    {...baseProps}
                    isFavorite={true}
                />,
            );

            expect(screen.getByRole('button', {name: 'Favorite'})).toHaveAttribute('aria-pressed', 'true');
            expect(screen.queryByRole('button', {name: 'Favorited'})).not.toBeInTheDocument();
        });

        test('Favorite toggles the favorite state of the channel', async () => {
            const {rerender} = renderWithContext(
                <ChannelIntroMessage{...baseProps}/>, initialState,
            );

            await userEvent.click(screen.getByRole('button', {name: 'Favorite'}));
            expect(baseProps.actions.favoriteChannel).toHaveBeenCalledWith('channel_id');
            expect(baseProps.actions.unfavoriteChannel).not.toHaveBeenCalled();

            rerender(
                <ChannelIntroMessage
                    {...baseProps}
                    isFavorite={true}
                />,
            );

            await userEvent.click(screen.getByRole('button', {name: 'Favorite'}));
            expect(baseProps.actions.unfavoriteChannel).toHaveBeenCalledWith('channel_id');
        });

        test('Favorite is disabled in a managed category', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...baseProps}
                    isInManagedCategory={true}
                />,
                initialState,
            );

            expect(screen.getByRole('button', {name: 'Favorite'})).toBeDisabled();
        });

        test('Set header is a dialog trigger that opens the edit header modal', async () => {
            renderWithContext(
                <ChannelIntroMessage{...baseProps}/>, stateWithHeaderPermission,
            );

            const button = screen.getByRole('button', {name: 'Set header'});
            expect(button).toHaveAttribute('aria-haspopup', 'dialog');
            expect(button).not.toHaveAttribute('aria-pressed');

            await userEvent.click(button);

            expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
                modalId: ModalIdentifiers.EDIT_CHANNEL_HEADER,
                dialogProps: {channel},
            }));
        });

        test('Set header is hidden without permission to edit channel properties', () => {
            renderWithContext(
                <ChannelIntroMessage{...baseProps}/>, initialState,
            );

            expect(screen.queryByRole('button', {name: 'Set header'})).not.toBeInTheDocument();
        });

        test('Notifications is a dialog trigger that opens the channel notifications modal', async () => {
            renderWithContext(
                <ChannelIntroMessage{...baseProps}/>, initialState,
            );

            const button = screen.getByRole('button', {name: 'Notifications'});
            expect(button).toHaveAttribute('aria-haspopup', 'dialog');
            expect(button).not.toHaveAttribute('aria-pressed');

            await userEvent.click(button);

            expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
                modalId: ModalIdentifiers.CHANNEL_NOTIFICATIONS,
                dialogProps: expect.objectContaining({channel, currentUser: baseProps.currentUser}),
            }));
        });
    });

    describe('total user count', () => {
        const stateWithInvitePermissions = {
            ...initialState,
            entities: {
                ...initialState.entities,
                users: {
                    ...initialState.entities.users,
                    currentUserId: 'test-user-id',
                    profiles: {
                        ...initialState.entities.users.profiles,
                        'test-user-id': TestHelper.getUserMock({id: 'test-user-id', roles: 'system_user'}),
                    },
                },
                teams: {
                    ...initialState.entities.teams,
                    currentTeamId: 'team-id',
                },
                roles: {
                    roles: {
                        system_user: {permissions: [Permissions.ADD_USER_TO_TEAM, Permissions.INVITE_GUEST, Permissions.INVITE_USER]},
                    },
                },
            },
        } as any;

        const channelsUsingCount = [
            {name: 'open channel', channel},
            {name: 'default channel', channel: {...channel, name: Constants.DEFAULT_CHANNEL}},
            {name: 'off-topic channel', channel: {...channel, name: Constants.OFFTOPIC_CHANNEL}},
        ];

        for (const testCase of channelsUsingCount) {
            describe(testCase.name, () => {
                const props = {...baseProps, channel: testCase.channel, enableUserCreation: true};

                test('should not render any action buttons while the count is unknown', () => {
                    const {container} = renderWithContext(
                        <ChannelIntroMessage
                            {...props}
                            stats={{}}
                        />,
                        stateWithInvitePermissions,
                    );

                    expect(screen.getByText('test channel')).toBeInTheDocument();
                    expect(container.querySelector('.channel-intro__actions')).not.toBeInTheDocument();
                    expect(screen.queryByRole('button')).not.toBeInTheDocument();
                    expect(container.querySelector('.loading-screen, .fa-spinner')).not.toBeInTheDocument();
                });

                test('should only render the invite button when there are fewer users than the limit', () => {
                    renderWithContext(
                        <ChannelIntroMessage
                            {...props}
                            stats={{total_users_count: 3}}
                        />,
                        stateWithInvitePermissions,
                    );

                    expect(screen.getByRole('button', {name: /Invite others to the workspace/})).toBeInTheDocument();
                    expect(screen.queryByRole('button', {name: 'Favorite'})).not.toBeInTheDocument();
                    expect(screen.queryByRole('button', {name: 'Notifications'})).not.toBeInTheDocument();
                });

                test('should render the channel action buttons when there are at least as many users as the limit', () => {
                    renderWithContext(
                        <ChannelIntroMessage
                            {...props}
                            stats={{total_users_count: 10}}
                        />,
                        stateWithInvitePermissions,
                    );

                    expect(screen.getByRole('button', {name: 'Favorite'})).toBeInTheDocument();
                    expect(screen.getByRole('button', {name: 'Notifications'})).toBeInTheDocument();
                    expect(screen.queryByRole('button', {name: /Invite others to the workspace/})).not.toBeInTheDocument();
                });

                test('should go straight from no action buttons to the final layout once the count loads', () => {
                    const {rerender} = renderWithContext(
                        <ChannelIntroMessage
                            {...props}
                            stats={{}}
                        />,
                        stateWithInvitePermissions,
                    );

                    expect(screen.queryByRole('button', {name: 'Favorite'})).not.toBeInTheDocument();

                    rerender(
                        <ChannelIntroMessage
                            {...props}
                            stats={{total_users_count: 3}}
                        />,
                    );

                    expect(screen.getByRole('button', {name: /Invite others to the workspace/})).toBeInTheDocument();
                    expect(screen.queryByRole('button', {name: 'Favorite'})).not.toBeInTheDocument();
                });
            });
        }

        test('should request the count on mount only when it is unknown', () => {
            const getTotalUsersStats = jest.fn();
            const {unmount} = renderWithContext(
                <ChannelIntroMessage
                    {...baseProps}
                    stats={{}}
                    actions={{...baseProps.actions, getTotalUsersStats}}
                />,
                initialState,
            );
            expect(getTotalUsersStats).toHaveBeenCalledTimes(1);
            unmount();

            getTotalUsersStats.mockClear();
            renderWithContext(
                <ChannelIntroMessage
                    {...baseProps}
                    stats={{total_users_count: 3}}
                    actions={{...baseProps.actions, getTotalUsersStats}}
                />,
                initialState,
            );
            expect(getTotalUsersStats).not.toHaveBeenCalled();
        });
    });

    describe('test Group Channel', () => {
        const groupChannel = {
            ...channel,
            type: Constants.GM_CHANNEL as ChannelType,
        };
        const props = {
            ...baseProps,
            channel: groupChannel,
        };

        test('should match component state, no profiles', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...props}
                />, initialState,
            );

            expect(screen.queryByText('test channel')).not.toBeInTheDocument();
            expect(screen.queryByText('Any member can join and read this channel.')).not.toBeInTheDocument();

            // there are no profiles in the dom, channel type is GM_CHANNEL, teammate text should be displayed
            expect(screen.getByText('This is the start of your group message history with these teammates.', {exact: false})).toBeInTheDocument();

            expect(screen.getByText('This is the start of your', {exact: false})).toHaveClass('channel-intro__text');
        });

        test('should match component state, with profiles', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...props}
                    channelProfiles={users}
                />, initialState,
            );

            expect(screen.getByText('This is the start of your group message history with these teammates. ', {exact: false})).toBeInTheDocument();

            const headerDialog = screen.getByLabelText('Set header');
            expect(headerDialog).toBeInTheDocument();
            expect(headerDialog).toHaveTextContent('Set header');

            // one for user1 and one for guest

            const image = screen.getAllByAltText('user profile image');
            expect(image).toHaveLength(2);
            expect(image[0]).toHaveAttribute('src', '/api/v4/users/user1/image?_=0');
            expect(image[0]).toHaveAttribute('loading', 'lazy');

            expect(image[1]).toHaveAttribute('src', '/api/v4/users/guest1/image?_=0');
            expect(image[1]).toHaveAttribute('loading', 'lazy');

            const notificationPreferencesButton = screen.getByText('Notifications');
            expect(notificationPreferencesButton).toBeInTheDocument();
        });

        test('should not offer to set the header when the user cannot write to it', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...props}
                    channelProfiles={users}
                    canEditConversationHeader={false}
                />, initialState,
            );

            expect(screen.queryByLabelText('Set header')).not.toBeInTheDocument();
            expect(screen.getByText('Notifications')).toBeInTheDocument();
        });
    });

    describe('test DIRECT Channel', () => {
        const directChannel = {
            ...channel,
            type: Constants.DM_CHANNEL as ChannelType,
        };
        const props = {
            ...baseProps,
            channel: directChannel,
        };

        test('should match component state, without teammate', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...props}
                />, initialState,
            );

            const message = screen.getByText('This is the start of your direct message history with this teammate. Messages and files shared here are not shown to anyone else.', {exact: false});
            expect(message).toBeInTheDocument();
            expect(message).toHaveClass('channel-intro__text');
        });

        test('should match component state, with teammate', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...props}
                    teammate={user1 as UserProfile}
                    teammateName='my teammate'
                />, initialState,
            );
            expect(screen.getByText('This is the start of your direct message history with my teammate.', {exact: false})).toBeInTheDocument();

            const teammate = screen.getByText('my teammate');

            expect(teammate).toBeInTheDocument();
            expect(teammate).toHaveTextContent('my teammate');
            expect(teammate).toHaveClass('style--none');

            const image = screen.getByRole('img');

            expect(image).toBeInTheDocument();
            expect(image).toHaveAttribute('src', '/api/v4/users/user1/image?_=0');
            expect(image).toHaveAttribute('loading', 'lazy');

            const headerDialog = screen.getByLabelText('Set header');

            expect(headerDialog).toBeInTheDocument();
            expect(headerDialog).toHaveTextContent('Set header');
        });

        test('should not offer to set the header when the user cannot write to it', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...props}
                    teammate={user1 as UserProfile}
                    teammateName='my teammate'
                    canEditConversationHeader={false}
                />, initialState,
            );

            expect(screen.getByText('my teammate')).toBeInTheDocument();
            expect(screen.queryByLabelText('Set header')).not.toBeInTheDocument();
        });
    });

    describe('test DEFAULT Channel', () => {
        const directChannel = {
            ...channel,
            name: Constants.DEFAULT_CHANNEL,
            type: Constants.OPEN_CHANNEL as ChannelType,
        };
        const props = {
            ...baseProps,
            channel: directChannel,
        };

        test('should match component state, readonly', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...props}
                    isReadOnly={true}
                />, initialState,
            );

            const beginningHeading = screen.getByText('test channel');

            expect(beginningHeading).toBeInTheDocument();
            expect(beginningHeading).toHaveClass('channel-intro__title');

            expect(screen.getByText('Messages can only be posted by admins. Everyone automatically becomes a permanent member of this channel when they join the team.', {exact: false})).toBeInTheDocument();
        });

        test('should match component state without any permission', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...props}
                    teamIsGroupConstrained={true}
                />, initialState,
            );

            //no permission is given, invite link should not be in the dom
            expect(screen.queryByText('Add other groups to this team')).not.toBeInTheDocument();

            const beginningHeading = screen.getByText('test channel');

            expect(beginningHeading).toBeInTheDocument();
            expect(beginningHeading).toHaveClass('channel-intro__title');
            expect(screen.getByText('Post messages here that you want everyone to see. Everyone automatically becomes a member of this channel when they join the team.', {exact: false})).toBeInTheDocument();
        });

        describe('group constrained team', () => {
            const getState = (permissions: string[]) => ({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    users: {
                        ...initialState.entities.users,
                        currentUserId: 'test-user-id',
                        profiles: {
                            ...initialState.entities.users.profiles,
                            'test-user-id': TestHelper.getUserMock({id: 'test-user-id', roles: 'system_user'}),
                        },
                    },
                    roles: {
                        roles: {
                            system_user: {permissions},
                        },
                    },
                },
            } as any);

            test('should show add groups to team with manage team permission', () => {
                renderWithContext(
                    <ChannelIntroMessage
                        {...props}
                        enableUserCreation={true}
                        teamIsGroupConstrained={true}
                        stats={{total_users_count: 1}}
                    />,
                    getState([Permissions.INVITE_USER, Permissions.ADD_USER_TO_TEAM, Permissions.MANAGE_TEAM]),
                );

                expect(screen.getByText('Add other groups to this team')).toBeInTheDocument();
            });

            test('should not show add groups to team without manage team permission', () => {
                renderWithContext(
                    <ChannelIntroMessage
                        {...props}
                        enableUserCreation={true}
                        teamIsGroupConstrained={true}
                        stats={{total_users_count: 1}}
                    />,
                    getState([Permissions.INVITE_USER, Permissions.ADD_USER_TO_TEAM]),
                );

                expect(screen.queryByText('Add other groups to this team')).not.toBeInTheDocument();
            });
        });
    });

    describe('test OFF TOPIC Channel', () => {
        const directChannel = {
            ...channel,
            type: Constants.OPEN_CHANNEL as ChannelType,
            name: Constants.OFFTOPIC_CHANNEL,
            display_name: Constants.OFFTOPIC_CHANNEL,
        };
        const props = {
            ...baseProps,
            channel: directChannel,
        };

        test('should match component state', () => {
            renderWithContext(
                <ChannelIntroMessage
                    {...props}
                />, initialState,
            );
            screen.getByText('This is the start of off-topic, a channel for non-work-related conversations.');
            expect(screen.getByText('This is the start of off-topic, a channel for non-work-related conversations.')).toHaveClass('channel-intro__text');
        });
    });

    describe('ChannelIntro body override', () => {
        const privateChannel = {
            ...channel,
            type: Constants.PRIVATE_CHANNEL as ChannelType,
        };

        const makeStateWithIntroReg = (regs: any[]) => ({
            ...initialState,
            entities: {
                ...initialState.entities,
                channels: {
                    ...initialState.entities.channels,
                    channels: {channel_id: privateChannel},
                },
            },
            plugins: {
                components: {
                    ChannelIntro: regs,
                },
            },
        } as any);

        test('matching ChannelIntro registration — override body renders, action buttons still render', () => {
            const state = makeStateWithIntroReg([{
                id: 'intro-reg-1',
                pluginId: 'test-plugin',
                matcher: () => true,
                component: () => <div data-testid='intro-override-body'/>,
            }]);

            renderWithContext(
                <ChannelIntroMessage
                    {...baseProps}
                    channel={privateChannel}
                />,
                state,
            );

            // Override body is present
            expect(screen.getByTestId('intro-override-body')).toBeInTheDocument();

            // Default body title is absent (it was replaced)
            expect(screen.queryByText('test channel')).not.toBeInTheDocument();

            // Action buttons row is still rendered by the server — Favorite button is always shown
            expect(screen.getByLabelText('Favorite')).toBeInTheDocument();
        });

        test('no matching registration — default body renders', () => {
            const state = makeStateWithIntroReg([{
                id: 'intro-reg-1',
                pluginId: 'test-plugin',
                matcher: () => false,
                component: () => <div data-testid='intro-override-body'/>,
            }]);

            renderWithContext(
                <ChannelIntroMessage
                    {...baseProps}
                    channel={privateChannel}
                />,
                state,
            );

            // Default body title is present
            expect(screen.getByText('test channel')).toBeInTheDocument();

            // Override body is absent
            expect(screen.queryByTestId('intro-override-body')).not.toBeInTheDocument();
        });

        test('DM channel — ChannelIntro registration does not affect DM intro (non-standard channel)', () => {
            const dmChannel = {
                ...channel,
                type: Constants.DM_CHANNEL as ChannelType,
            };
            const state = makeStateWithIntroReg([{
                id: 'intro-reg-1',
                pluginId: 'test-plugin',
                matcher: () => true,
                component: () => <div data-testid='intro-override-body'/>,
            }]);

            renderWithContext(
                <ChannelIntroMessage
                    {...baseProps}
                    channel={dmChannel}
                />,
                state,
            );

            // DM intro renders its own layout — override body should not appear
            expect(screen.queryByTestId('intro-override-body')).not.toBeInTheDocument();

            // DM text is present
            expect(screen.getByText('This is the start of your direct message history with this teammate.', {exact: false})).toBeInTheDocument();
        });
    });

    describe('plugin channel icon override', () => {
        const mockedCompassIconForName = jest.mocked(compassIconForName);

        afterEach(() => {
            mockedCompassIconForName.mockReset();
        });

        test('renders override SVG icon with size prop when plugin matcher matches', () => {
            const StubIcon = ({size}: {size?: number}) => (
                <span
                    data-testid='stub-override-icon'
                    data-size={size}
                />
            );
            mockedCompassIconForName.mockReturnValue(StubIcon as any);

            const stateWithOverride = {
                ...initialState,
                plugins: {
                    components: {
                        ChannelIconOverride: [{
                            id: '1',
                            pluginId: 'test-plugin',
                            matcher: () => true,
                            iconName: 'shield-outline',
                        }],
                    },
                },
            } as any;

            renderWithContext(
                <ChannelIntroMessage {...baseProps}/>,
                stateWithOverride,
            );

            const icon = screen.getByTestId('stub-override-icon');
            expect(icon).toBeInTheDocument();
            expect(icon).toHaveAttribute('data-size', '14');

            // Default icons are absent when override wins
            expect(screen.queryByTestId('default-globe-icon')).not.toBeInTheDocument();
            expect(screen.queryByTestId('default-lock-icon')).not.toBeInTheDocument();
        });

        test('renders default SVG icon when no plugin matcher matches', () => {
            mockedCompassIconForName.mockReturnValue(null);

            const stateWithNoMatch = {
                ...initialState,
                plugins: {
                    components: {
                        ChannelIconOverride: [{
                            id: '1',
                            pluginId: 'test-plugin',
                            matcher: () => false,
                            iconName: 'shield-outline',
                        }],
                    },
                },
            } as any;

            renderWithContext(
                <ChannelIntroMessage {...baseProps}/>,
                stateWithNoMatch,
            );

            expect(screen.queryByTestId('stub-override-icon')).not.toBeInTheDocument();

            // Default globe icon rendered for the open channel fallback
            expect(screen.getByTestId('default-globe-icon')).toBeInTheDocument();
        });
    });
});
