// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';
import type {PropertyField} from '@mattermost/types/properties';
import type {DeepPartial} from '@mattermost/types/utilities';

import {createChannel} from 'mattermost-redux/actions/channels';
import {addSpaceChildren} from 'mattermost-redux/actions/spaces';
import {Client4} from 'mattermost-redux/client';
import Permissions from 'mattermost-redux/constants/permissions';

import {closeModal} from 'actions/views/modals';

import useChannelAttributes from 'components/common/hooks/useChannelAttributes';
import useClassificationMarkings from 'components/common/hooks/useClassificationMarkings';
import {clearPropertyFieldOptionWalks} from 'components/property_fields/graph/page_all_access_control_field_options';
import {clearGraphOptionNameCache} from 'components/property_fields/graph/use_graph_option_names';

import {
    act,
    renderWithContext,
    screen,
    userEvent,
    waitFor,
    within,
    fireEvent,
} from 'tests/react_testing_utils';
import {ModalIdentifiers, suitePluginIds} from 'utils/constants';
import {cleanUpUrlable} from 'utils/url';

import type {GlobalState} from 'types/store';

import NewChannelModal from './new_channel_modal';

jest.mock('actions/views/channel', () => ({
    switchToChannel: jest.fn((channel) => ({type: 'SWITCH_TO_CHANNEL', channel})),
}));

jest.mock('actions/views/modals', () => ({
    closeModal: jest.fn((id) => ({type: 'CLOSE_MODAL', modalId: id})),
    openModal: jest.fn(() => ({type: 'OPEN_MODAL'})),
}));

jest.mock('plugins/pluggable', () => ({
    __esModule: true,
    default: ({pluggableName}: {pluggableName: string}) => <div data-testid={`pluggable-${pluggableName}`}/>,
}));

jest.mock('mattermost-redux/actions/channels');
jest.mock('mattermost-redux/actions/spaces', () => ({
    ...jest.requireActual('mattermost-redux/actions/spaces'),
    addSpaceChildren: jest.fn(),
}));
jest.mock('components/common/hooks/useClassificationMarkings', () => ({
    __esModule: true,
    default: jest.fn(() => ({available: false, loading: false, channelField: null, levels: []})),
}));
jest.mock('components/common/hooks/useChannelAttributes', () => ({
    __esModule: true,
    default: jest.fn(() => ({enabled: false, loading: false, failed: false, fields: []})),
}));

const mockedUseClassificationMarkings = useClassificationMarkings as jest.MockedFunction<typeof useClassificationMarkings>;
const mockedUseChannelAttributes = useChannelAttributes as jest.MockedFunction<typeof useChannelAttributes>;

describe('components/new_channel_modal', () => {
    const initialState: DeepPartial<GlobalState> = {
        entities: {
            general: {
                config: {
                    UseAnonymousURLs: 'false',
                },
            },
            channels: {
                currentChannelId: 'current_channel_id',
                channels: {
                    current_channel_id: {
                        id: 'current_channel_id',
                        display_name: 'Current channel',
                        name: 'current_channel',
                    },
                },
                roles: {
                    current_channel_id: new Set([
                        'channel_user',
                        'channel_admin',
                    ]),
                },
            },
            teams: {
                currentTeamId: 'current_team_id',
                myMembers: {
                    current_team_id: {
                        roles: 'team_user team_admin',
                    },
                },
                teams: {
                    current_team_id: {
                        id: 'current_team_id',
                        description: 'Curent team description',
                        name: 'current-team',
                    },
                },
            },
            preferences: {
                myPreferences: {},
            },
            users: {
                currentUserId: 'current_user_id',
                profiles: {
                    current_user_id: {roles: 'system_admin system_user'},
                },
            },
            roles: {
                roles: {
                    channel_admin: {
                        permissions: [],
                    },
                    channel_user: {
                        permissions: [],
                    },
                    team_admin: {
                        permissions: [],
                    },
                    team_user: {
                        permissions: [Permissions.CREATE_PRIVATE_CHANNEL],
                    },
                    system_admin: {
                        permissions: [Permissions.CREATE_PUBLIC_CHANNEL],
                    },
                    system_user: {
                        permissions: [],
                    },
                },
            },
        },
        plugins: {
            plugins: {focalboard: {id: suitePluginIds.focalboard}},
        },
    };

    test('should match component state with given props', () => {
        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        const heading = screen.getByRole('heading');
        expect(heading).toBeInTheDocument();
        expect(heading).toHaveAttribute('id', 'genericModalLabel');
        expect(heading.parentElement).toHaveClass('GenericModal__header');
        expect(heading).toHaveTextContent('Create a new channel');

        const channelNameHeading = screen.getByText('Channel name');
        expect(channelNameHeading).toBeInTheDocument();
        expect(channelNameHeading).toHaveClass('Input_legend Input_legend___focus');

        const channelNameInput = screen.getByPlaceholderText('Enter a name for your new channel');
        expect(channelNameInput).toBeInTheDocument();
        expect(channelNameInput).toHaveAttribute('value', '');
        expect(channelNameInput).toHaveAttribute('type', 'text');
        expect(channelNameInput).toHaveAttribute('name', 'new-channel-modal-name');
        expect(channelNameInput).toHaveAttribute('id', 'input_new-channel-modal-name');
        expect(channelNameInput).toHaveClass('Input form-control medium new-channel-modal-name-input Input__focus');

        const editUrl = screen.getByText('Edit');
        expect(editUrl).toBeInTheDocument();
        expect(editUrl).toHaveClass('url-input-button-label');
        expect(editUrl.closest('button')).toHaveClass('url-input-button');

        const publicChannelSvg = screen.getByLabelText('Globe Circle Solid Icon');
        expect(publicChannelSvg).toBeInTheDocument();

        const publicChannelHeading = screen.getByText('Public Channel');
        expect(publicChannelHeading).toBeInTheDocument();
        expect(publicChannelHeading.nextSibling).toHaveTextContent('Anyone can join');

        const privateChannelSvg = screen.getByLabelText('Lock Circle Solid Icon');
        expect(privateChannelSvg).toBeInTheDocument();

        const privateChannelHeading = screen.getByText('Private Channel');
        expect(privateChannelHeading).toBeInTheDocument();
        expect(privateChannelHeading.nextSibling).toHaveTextContent('Only invited members');

        const purposeTextArea = screen.getByLabelText('Channel Purpose');
        expect(purposeTextArea).toBeInTheDocument();
        expect(purposeTextArea).toHaveClass('Input form-control medium');

        const purposeDesc = screen.getByText('This will be displayed when browsing for channels.');
        expect(purposeDesc).toBeInTheDocument();

        const cancelButton = screen.getByRole('button', {name: 'Cancel'});
        expect(cancelButton).toBeInTheDocument();
        expect(cancelButton.className).toMatch(/button--emphasis-tertiary/);

        const createChannelButton = screen.getByRole('button', {name: 'Create channel'});
        expect(createChannelButton).toBeInTheDocument();
        expect(createChannelButton.className).toMatch(/button--emphasis-primary/);
        expect(createChannelButton).toBeDisabled();
    });

    test('should handle display name change', async () => {
        const value = 'Channel name';

        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        // Change display name
        const channelNameInput = screen.getByPlaceholderText('Enter a name for your new channel');
        expect(channelNameInput).toBeInTheDocument();
        expect(channelNameInput).toHaveAttribute('value', '');

        await userEvent.type(channelNameInput, value);

        // Display name should have been updated
        expect(channelNameInput).toHaveAttribute('value', value);

        // URL should have been changed according to display name
        const urlInputLabel = screen.getByTestId('urlInputLabel');
        expect(urlInputLabel).toHaveTextContent(cleanUpUrlable(value));
    });

    test('should handle url change', async () => {
        const value = 'Channel name';

        const url = 'channel-name-new';

        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        // Change display name
        const channelNameInput = screen.getByPlaceholderText('Enter a name for your new channel');
        expect(channelNameInput).toBeInTheDocument();
        expect(channelNameInput).toHaveAttribute('value', '');

        await userEvent.type(channelNameInput, value);
        const urlInputLabel = screen.getByTestId('urlInputLabel');
        expect(urlInputLabel).toHaveTextContent(cleanUpUrlable(value));

        // Change URL
        const editUrl = screen.getByText('Edit');
        expect(editUrl).toBeInTheDocument();

        await userEvent.click(editUrl);

        const editUrlInput = screen.getByTestId('channelURLInput');
        await userEvent.clear(editUrlInput);
        await userEvent.type(editUrlInput, url);

        // Tab out of the input since it saves on blur
        await userEvent.tab();

        // URL should have been updated
        await waitFor(() => {
            expect(screen.queryByText(url, {exact: false})).toBeInTheDocument();
        });

        // Change display name again
        await userEvent.type(channelNameInput, `${value} updated`);

        // URL should NOT be updated
        expect(screen.getByText(url, {exact: false})).toBeInTheDocument();
    });

    test('should handle type changes', async () => {
        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        // Change type to private
        const privateChannel = screen.getByText('Private Channel');
        expect(privateChannel).toBeInTheDocument();

        await userEvent.click(privateChannel);

        // Type should have been updated to private
        expect(privateChannel.parentElement?.nextSibling?.firstChild).toHaveAttribute('aria-label', 'Check Circle Icon');

        // Change type to public
        const publicChannel = screen.getByText('Public Channel');
        expect(publicChannel).toBeInTheDocument();

        await userEvent.click(publicChannel);

        // Type should have been updated to public
        expect(publicChannel.parentElement?.nextSibling?.firstChild).toHaveAttribute('aria-label', 'Check Circle Icon');
    });

    test('should handle purpose changes', async () => {
        const value = 'Purpose';

        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        // Change purpose
        const ChannelPurposeTextArea = screen.getByLabelText('Channel Purpose');
        expect(ChannelPurposeTextArea).toBeInTheDocument();

        // Simulate user interaction with purpose field including focus/blur for validation - fireEvent used because userEvent doesn't have direct focus/blur methods
        fireEvent.focus(ChannelPurposeTextArea);
        await userEvent.clear(ChannelPurposeTextArea);
        await userEvent.type(ChannelPurposeTextArea, value);
        fireEvent.blur(ChannelPurposeTextArea);

        // Purpose should have been updated
        expect(ChannelPurposeTextArea).toHaveValue(value);
    });

    test('should enable confirm button when having valid display name, url and type', async () => {
        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        // Confirm button should be disabled
        const createChannelButton = screen.getByRole('button', {name: 'Create channel'});
        expect(createChannelButton).toBeInTheDocument();
        expect(createChannelButton).toBeDisabled();

        // Change display name
        const channelNameInput = screen.getByPlaceholderText('Enter a name for your new channel');
        expect(channelNameInput).toBeInTheDocument();
        expect(channelNameInput).toHaveAttribute('value', '');

        await userEvent.type(channelNameInput, 'Channel name');

        // Change type to private
        const privateChannel = screen.getByText('Private Channel');
        expect(privateChannel).toBeInTheDocument();

        await userEvent.click(privateChannel);

        // Confirm button should be enabled
        expect(createChannelButton).toBeEnabled();
    });

    test('should disable confirm button when display name in error', async () => {
        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        // Change display name
        const channelNameInput = screen.getByPlaceholderText('Enter a name for your new channel');
        expect(channelNameInput).toBeInTheDocument();
        expect(channelNameInput).toHaveAttribute('value', '');

        await userEvent.type(channelNameInput, 'Channel name');

        // Change type to private
        const privateChannel = screen.getByText('Private Channel');
        expect(privateChannel).toBeInTheDocument();

        await userEvent.click(privateChannel);

        // Confirm button should be enabled
        const createChannelButton = screen.getByRole('button', {name: 'Create channel'});
        expect(createChannelButton).toBeEnabled();

        // Change display name to invalid
        await userEvent.clear(channelNameInput);

        // Confirm button should be disabled
        expect(createChannelButton).toBeDisabled();
    });

    test('should disable confirm button when url in error', async () => {
        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        // Change display name
        const channelNameInput = screen.getByPlaceholderText('Enter a name for your new channel');
        expect(channelNameInput).toBeInTheDocument();
        expect(channelNameInput).toHaveAttribute('value', '');

        await userEvent.type(channelNameInput, 'Channel name');

        // Change type to private
        const privateChannel = screen.getByText('Private Channel');
        expect(privateChannel).toBeInTheDocument();

        await userEvent.click(privateChannel);

        // Confirm button should be enabled
        const createChannelButton = screen.getByRole('button', {name: 'Create channel'});
        expect(createChannelButton).toBeEnabled();

        // Change url to invalid
        const editUrl = screen.getByText('Edit');
        expect(editUrl).toBeInTheDocument();

        await userEvent.click(editUrl);

        const editUrlInput = screen.getByTestId('channelURLInput');
        await userEvent.clear(editUrlInput);
        await userEvent.type(editUrlInput, 'c-');

        // Confirm button should be disabled
        expect(createChannelButton).toBeDisabled();
    });

    test('should disable confirm button when server error', async () => {
        // Mock createChannel to return an error
        (createChannel as jest.Mock).mockReturnValue(() => Promise.resolve({error: {message: 'Something went wrong. Please try again.'}}));

        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        // Confirm button should be disabled
        const createChannelButton = screen.getByRole('button', {name: 'Create channel'});
        expect(createChannelButton).toBeDisabled();

        // Change display name
        const channelNameInput = screen.getByPlaceholderText('Enter a name for your new channel');
        expect(channelNameInput).toBeInTheDocument();
        expect(channelNameInput).toHaveAttribute('value', '');

        await userEvent.type(channelNameInput, 'Channel name');

        // Change type to private
        const privateChannel = screen.getByText('Private Channel');
        expect(privateChannel).toBeInTheDocument();

        await userEvent.click(privateChannel);

        // Confirm button should be enabled
        expect(createChannelButton).toBeEnabled();

        // Submit
        await userEvent.click(createChannelButton);

        // Wait for async state updates
        await waitFor(() => {
            const serverError = screen.getByText('Something went wrong. Please try again.');
            expect(serverError).toBeInTheDocument();
        });
        expect(createChannelButton).toBeDisabled();
    });

    test('should request team creation on submit', async () => {
        const name = 'Channel name';

        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        // Confirm button should be disabled
        const createChannelButton = screen.getByRole('button', {name: 'Create channel'});
        expect(createChannelButton).toBeDisabled();

        // Enter data

        const channelNameInput = screen.getByPlaceholderText('Enter a name for your new channel');
        expect(channelNameInput).toBeInTheDocument();
        expect(channelNameInput).toHaveAttribute('value', '');

        await userEvent.type(channelNameInput, name);

        // Display name should be updated
        expect(channelNameInput).toHaveValue(name);

        // Confirm button should be enabled
        expect(createChannelButton).toBeEnabled();

        // Submit
        await userEvent.click(createChannelButton);

        // Request should be sent
        expect(createChannel).toHaveBeenCalledWith({
            create_at: 0,
            creator_id: '',
            delete_at: 0,
            display_name: name,
            group_constrained: false,
            header: '',
            id: '',
            last_post_at: 0,
            last_root_post_at: 0,
            name: 'channel-name',
            purpose: '',
            scheme_id: '',
            team_id: 'current_team_id',
            type: 'O',
            update_at: 0,
        }, '');
    });

    // ---------------------------------------------------------------
    // Discoverable Private Channels — toggle in Create modal
    // ---------------------------------------------------------------

    describe('Discoverable toggle', () => {
        const stateWithDiscoverable: DeepPartial<GlobalState> = {
            ...initialState,
            entities: {
                ...initialState.entities,
                general: {
                    ...initialState.entities!.general,
                    config: {
                        ...initialState.entities!.general!.config,
                        FeatureFlagDiscoverableChannels: 'true',
                    },
                },
                roles: {
                    roles: {
                        ...initialState.entities!.roles!.roles,
                        team_user: {
                            permissions: [
                                Permissions.CREATE_PRIVATE_CHANNEL,
                                Permissions.MANAGE_PRIVATE_CHANNEL_DISCOVERABILITY,
                            ],
                        },
                    },
                },
            },
        };

        test('does not render when channel type is public', async () => {
            renderWithContext(<NewChannelModal/>, stateWithDiscoverable);

            // Default state on this fixture is Public — the toggle should be absent.
            expect(screen.queryByTestId('new-channel-discoverable-section')).not.toBeInTheDocument();
        });

        test('does not render when feature flag is off', async () => {
            renderWithContext(<NewChannelModal/>, initialState);

            await userEvent.click(screen.getByText('Private Channel'));
            expect(screen.queryByTestId('new-channel-discoverable-section')).not.toBeInTheDocument();
        });

        test('renders once Private is selected and FF is on', async () => {
            renderWithContext(<NewChannelModal/>, stateWithDiscoverable);

            await userEvent.click(screen.getByText('Private Channel'));
            expect(screen.getByTestId('new-channel-discoverable-section')).toBeInTheDocument();
            expect(screen.getByText(/Discoverable \(Users can request to join\)/)).toBeInTheDocument();
            expect(screen.getByText(/Browse Channels, the channel switcher, and shared permalinks/)).toBeInTheDocument();
        });

        test('checked toggle sends discoverable: true to createChannel', async () => {
            (createChannel as jest.Mock).mockReturnValue(() => Promise.resolve({data: {id: 'new_channel_id'}}));

            renderWithContext(<NewChannelModal/>, stateWithDiscoverable);

            await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My channel');
            await userEvent.click(screen.getByText('Private Channel'));

            // Toggle the discoverable switch on
            await userEvent.click(screen.getByTestId('newChannelDiscoverableToggle'));

            await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));

            await waitFor(() => {
                expect(createChannel).toHaveBeenCalledWith(
                    expect.objectContaining({type: 'P', discoverable: true}),
                    '',
                );
            });
        });

        test('unchecked toggle omits discoverable from payload', async () => {
            (createChannel as jest.Mock).mockReturnValue(() => Promise.resolve({data: {id: 'new_channel_id'}}));

            renderWithContext(<NewChannelModal/>, stateWithDiscoverable);

            await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My channel');
            await userEvent.click(screen.getByText('Private Channel'));

            // Don't touch the toggle
            await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));

            await waitFor(() => {
                expect(createChannel).toHaveBeenCalledWith(
                    expect.objectContaining({type: 'P'}),
                    '',
                );
            });
            const calls = (createChannel as jest.Mock).mock.calls;
            const payload = calls[calls.length - 1][0];
            expect(payload).not.toHaveProperty('discoverable');
        });
    });

    test('creates the channel in the given space and stays on the current view', async () => {
        const {switchToChannel} = require('actions/views/channel');
        (switchToChannel as jest.Mock).mockClear();
        (createChannel as jest.Mock).mockClear();
        (createChannel as jest.Mock).mockReturnValue(() => Promise.resolve({data: {id: 'new_channel_id', name: 'new-channel'}}));

        renderWithContext(
            <NewChannelModal spaceId='space_id'/>,
            initialState,
        );

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'New channel');
        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));

        await waitFor(() => expect(createChannel).toHaveBeenCalledTimes(1));
        expect((createChannel as jest.Mock).mock.calls[0][0]).toMatchObject({space_id: 'space_id', display_name: 'New channel'});
        expect(closeModal).toHaveBeenCalledWith(ModalIdentifiers.NEW_CHANNEL_MODAL);
        expect(switchToChannel).not.toHaveBeenCalled();
    });

    test('does not send a space when none is given', async () => {
        (createChannel as jest.Mock).mockClear();
        (createChannel as jest.Mock).mockReturnValue(() => Promise.resolve({data: {id: 'new_channel_id', name: 'new-channel'}}));

        renderWithContext(
            <NewChannelModal/>,
            initialState,
        );

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'New channel');
        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));

        await waitFor(() => expect(createChannel).toHaveBeenCalledTimes(1));
        expect((createChannel as jest.Mock).mock.calls[0][0]).not.toHaveProperty('space_id');
    });
});

describe('components/new_channel_modal - plugin channel-type options', () => {
    const {switchToChannel} = require('actions/views/channel');

    const baseState: DeepPartial<GlobalState> = {
        entities: {
            general: {
                config: {
                    UseAnonymousURLs: 'false',
                },
            },
            channels: {
                currentChannelId: 'current_channel_id',
                channels: {
                    current_channel_id: {
                        id: 'current_channel_id',
                        display_name: 'Current channel',
                        name: 'current_channel',
                    },
                },
                roles: {
                    current_channel_id: new Set(['channel_user', 'channel_admin']),
                },
            },
            teams: {
                currentTeamId: 'current_team_id',
                myMembers: {
                    current_team_id: {roles: 'team_user team_admin'},
                },
                teams: {
                    current_team_id: {
                        id: 'current_team_id',
                        description: 'Current team description',
                        name: 'current-team',
                    },
                },
            },
            preferences: {myPreferences: {}},
            users: {
                currentUserId: 'current_user_id',
                profiles: {
                    current_user_id: {roles: 'system_admin system_user'},
                },
            },
            roles: {
                roles: {
                    channel_admin: {permissions: []},
                    channel_user: {permissions: []},
                    team_admin: {permissions: []},
                    team_user: {permissions: [Permissions.CREATE_PRIVATE_CHANNEL]},
                    system_admin: {permissions: [Permissions.CREATE_PUBLIC_CHANNEL]},
                    system_user: {permissions: []},
                },
            },
        },
        plugins: {
            plugins: {focalboard: {id: suitePluginIds.focalboard}},
        },
    };

    const mockChannel: Channel = {
        id: 'new_channel_id',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        team_id: 'current_team_id',
        type: 'O',
        display_name: 'My Channel',
        name: 'my-channel',
        header: '',
        purpose: '',
        last_post_at: 0,
        last_root_post_at: 0,
        creator_id: '',
        scheme_id: '',
        group_constrained: false,
    };

    function stateWithOption(overrides: {isAvailable?: () => boolean; onCreate?: jest.Mock; extraContent?: React.ComponentType<any>; createButtonText?: React.ReactNode} = {}): DeepPartial<GlobalState> {
        const {
            isAvailable = () => true,
            onCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel}),
            extraContent,
            createButtonText,
        } = overrides;

        return {
            ...baseState,
            plugins: {
                ...baseState.plugins,
                components: {
                    ChannelTypeOption: [
                        {
                            id: 'plugin-option',
                            pluginId: 'test-plugin',
                            label: 'Plugin Channel',
                            description: 'A plugin channel type',
                            icon: <i data-testid='plugin-icon'/>,
                            isAvailable,
                            onCreate,
                            extraContent,
                            createButtonText,
                        },
                    ],
                },
            },
        } as DeepPartial<GlobalState>;
    }

    beforeEach(() => {
        jest.clearAllMocks();
        mockedUseClassificationMarkings.mockReturnValue({available: false, loading: false, channelField: null, levels: []});
        (createChannel as jest.Mock).mockReturnValue(() => Promise.resolve({data: mockChannel, error: null}));
    });

    function stateWithPluginOnlyOptions(onCreate: jest.Mock): DeepPartial<GlobalState> {
        const option = (id: string, label: string) => ({
            id,
            pluginId: 'test-plugin',
            label,
            description: `${label} description`,
            icon: <i/>,
            isAvailable: () => true,
            onCreate,
            createButtonText: 'Create board',
            showInNewChannelModal: false,
        });
        return {
            ...baseState,
            plugins: {
                ...baseState.plugins,
                components: {
                    ChannelTypeOption: [option('public-board', 'Public board'), option('private-board', 'Private board')],
                },
            },
        } as DeepPartial<GlobalState>;
    }

    test('an option registered with showInNewChannelModal false is not listed in "Create a new channel"', () => {
        renderWithContext(<NewChannelModal/>, stateWithPluginOnlyOptions(jest.fn()));

        expect(screen.getByText('Create a new channel')).toBeInTheDocument();
        expect(screen.getByText('Public Channel')).toBeInTheDocument();
        expect(screen.queryByText('Public board')).not.toBeInTheDocument();
        expect(screen.queryByText('Private board')).not.toBeInTheDocument();
    });

    test('opened for a plugin, offers only its options under its own title, with the first selected', async () => {
        const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
        renderWithContext(
            <NewChannelModal
                channelTypePluginId='test-plugin'
                modalHeaderText='Create a new board'
                nameLabel='Board name'
                namePlaceholder='Enter a name for your new board'
                purposeLabel='Board description'
                purposeHelpText='This will be displayed when browsing for boards and channels.'
            />,
            stateWithPluginOnlyOptions(onCreate),
        );

        expect(screen.getByText('Create a new board')).toBeInTheDocument();
        expect(screen.queryByText('Public Channel')).not.toBeInTheDocument();
        expect(screen.queryByText('Private Channel')).not.toBeInTheDocument();
        expect(screen.getByText('Public board').closest('button')).toHaveClass('selected');
        expect(screen.getByText('Private board').closest('button')).not.toHaveClass('selected');
        expect(screen.getByPlaceholderText('Enter a name for your new board')).toBeInTheDocument();

        await userEvent.click(screen.getByText('Private board'));
        expect(screen.getByPlaceholderText('Board description')).toBeInTheDocument();
        expect(screen.getByText('This will be displayed when browsing for boards and channels.')).toBeInTheDocument();
        await userEvent.type(screen.getByRole('textbox', {name: 'Board name'}), 'Roadmap');
        await userEvent.click(screen.getByRole('button', {name: 'Create board'}));

        await waitFor(() => expect(onCreate).toHaveBeenCalledWith(expect.objectContaining({type: 'private-board', displayName: 'Roadmap'})));
        expect(createChannel).not.toHaveBeenCalled();
    });

    test('opened for a plugin, a selected option that goes away takes its Create gate with it', async () => {
        const Blocker = ({setCanCreate}: {setCanCreate: (v: boolean) => void}) => {
            React.useEffect(() => {
                setCanCreate(false);
            }, [setCanCreate]);
            return null;
        };
        const state = (blockerAvailable: boolean) => {
            const withOptions = stateWithPluginOnlyOptions(jest.fn());
            const [blocking, other] = withOptions.plugins!.components!.ChannelTypeOption!;
            return {
                ...withOptions,
                plugins: {
                    ...withOptions.plugins,
                    components: {
                        ChannelTypeOption: [{...blocking, extraContent: Blocker, isAvailable: () => blockerAvailable}, other],
                    },
                },
            } as DeepPartial<GlobalState>;
        };
        const {replaceStoreState} = renderWithContext(
            <NewChannelModal channelTypePluginId='test-plugin'/>,
            state(true),
        );

        await userEvent.type(screen.getByRole('textbox', {name: 'Channel name'}), 'Roadmap');
        await waitFor(() => expect(screen.getByRole('button', {name: 'Create board'})).toBeDisabled());

        replaceStoreState(state(false));

        expect(screen.queryByText('Public board')).not.toBeInTheDocument();
        expect(screen.getByText('Private board').closest('button')).toHaveClass('selected');
        await waitFor(() => expect(screen.getByRole('button', {name: 'Create board'})).toBeEnabled());
    });

    describe('opened for a space', () => {
        const spaceBoardState = (onCreate: jest.Mock, pluginId = 'test-plugin') => {
            const withOptions = stateWithPluginOnlyOptions(onCreate);
            return {
                ...withOptions,
                plugins: {
                    ...withOptions.plugins,
                    components: {
                        ChannelTypeOption: withOptions.plugins!.components!.ChannelTypeOption!.map((o) => ({...o, pluginId})),
                    },
                },
            } as DeepPartial<GlobalState>;
        };

        const createBoard = async () => {
            await userEvent.type(screen.getByRole('textbox', {name: 'Board name'}), 'Roadmap');
            await userEvent.click(screen.getByRole('button', {name: 'Create board'}));
        };

        beforeEach(() => {
            (addSpaceChildren as jest.Mock).mockReset();
            (addSpaceChildren as jest.Mock).mockReturnValue(() => Promise.resolve({data: [{channel_id: 'new_channel_id'}]}));
        });

        test('offers the plugin\'s channel types and passes spaceId to onCreate', async () => {
            const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: {...mockChannel, space_id: 'space_id'}});
            renderWithContext(
                <NewChannelModal
                    channelTypePluginId='test-plugin'
                    spaceId='space_id'
                    nameLabel='Board name'
                />,
                spaceBoardState(onCreate),
            );

            expect(screen.queryByText('Public Channel')).not.toBeInTheDocument();
            expect(screen.getByText('Public board').closest('button')).toHaveClass('selected');
            expect(screen.getByText('Private board')).toBeInTheDocument();

            await createBoard();

            await waitFor(() => expect(onCreate).toHaveBeenCalledWith(expect.objectContaining({type: 'public-board', displayName: 'Roadmap', spaceId: 'space_id'})));
        });

        test('still restricts to Public and Private channels when no plugin is named', () => {
            renderWithContext(<NewChannelModal spaceId='space_id'/>, stateWithOption());

            expect(screen.getByText('Public Channel')).toBeInTheDocument();
            expect(screen.queryByText('Plugin Channel')).not.toBeInTheDocument();
        });

        test('does not pass a space outside the space flow', async () => {
            const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
            renderWithContext(
                <NewChannelModal
                    channelTypePluginId='test-plugin'
                    nameLabel='Board name'
                />,
                spaceBoardState(onCreate),
            );

            await createBoard();

            await waitFor(() => expect(onCreate).toHaveBeenCalled());
            expect(onCreate.mock.calls[0][0].spaceId).toBeUndefined();
        });

        test('attaches a returned channel that is not in the space, stays on the current view and closes', async () => {
            const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
            switchToChannel.mockClear();
            renderWithContext(
                <NewChannelModal
                    channelTypePluginId='test-plugin'
                    spaceId='space_id'
                    nameLabel='Board name'
                />,
                spaceBoardState(onCreate),
            );

            await createBoard();

            await waitFor(() => expect(closeModal).toHaveBeenCalledWith(ModalIdentifiers.NEW_CHANNEL_MODAL));
            expect(addSpaceChildren).toHaveBeenCalledTimes(1);
            expect(addSpaceChildren).toHaveBeenCalledWith('space_id', ['new_channel_id']);
            expect(switchToChannel).not.toHaveBeenCalled();
        });

        test('does not attach a returned channel that is already in the space', async () => {
            const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: {...mockChannel, space_id: 'space_id'}});
            switchToChannel.mockClear();
            renderWithContext(
                <NewChannelModal
                    channelTypePluginId='test-plugin'
                    spaceId='space_id'
                    nameLabel='Board name'
                />,
                spaceBoardState(onCreate),
            );

            await createBoard();

            await waitFor(() => expect(closeModal).toHaveBeenCalledWith(ModalIdentifiers.NEW_CHANNEL_MODAL));
            expect(addSpaceChildren).not.toHaveBeenCalled();
            expect(switchToChannel).not.toHaveBeenCalled();
        });

        test('does not create a second channel while the channel is being attached to the space', async () => {
            let resolveAttach!: (value: any) => void;
            (addSpaceChildren as jest.Mock).mockReturnValue(() => new Promise((resolve) => {
                resolveAttach = resolve;
            }));
            const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
            renderWithContext(
                <NewChannelModal
                    channelTypePluginId='test-plugin'
                    spaceId='space_id'
                    nameLabel='Board name'
                />,
                spaceBoardState(onCreate),
            );

            await createBoard();
            await waitFor(() => expect(addSpaceChildren).toHaveBeenCalledTimes(1));

            const createButton = screen.getByRole('button', {name: /create board|creating/i});
            expect(createButton).toBeDisabled();
            await userEvent.click(createButton);
            await userEvent.type(screen.getByRole('textbox', {name: 'Board name'}), '{enter}');
            expect(onCreate).toHaveBeenCalledTimes(1);
            expect(closeModal).not.toHaveBeenCalled();

            await act(async () => {
                resolveAttach({data: [{channel_id: 'new_channel_id'}]});
            });

            await waitFor(() => expect(closeModal).toHaveBeenCalledWith(ModalIdentifiers.NEW_CHANNEL_MODAL));
            expect(onCreate).toHaveBeenCalledTimes(1);
        });

        test.each([
            ['the request fails', {error: new Error('boom')}],
            ['the server rejects that channel', {data: [{channel_id: 'new_channel_id', error: 'api.space.child.forbidden'}]}],
        ])('shows an error and stays open when the attach fails because %s', async (_name, response) => {
            (addSpaceChildren as jest.Mock).mockReturnValue(() => Promise.resolve(response));
            const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
            renderWithContext(
                <NewChannelModal
                    channelTypePluginId='test-plugin'
                    spaceId='space_id'
                    nameLabel='Board name'
                />,
                spaceBoardState(onCreate),
            );

            await createBoard();

            expect(await screen.findByText('The channel was created but could not be added to the space. Add it from the space instead.')).toBeInTheDocument();
            expect(closeModal).not.toHaveBeenCalled();
        });
    });

    test('plugin channel-type option rendering - three buttons with available option', async () => {
        renderWithContext(<NewChannelModal/>, stateWithOption());

        expect(screen.getByText('Public Channel')).toBeInTheDocument();
        expect(screen.getByText('Private Channel')).toBeInTheDocument();
        expect(screen.getByText('Plugin Channel')).toBeInTheDocument();
        expect(screen.queryAllByRole('button').filter((b) => b.classList.contains('public-private-selector-button'))).toHaveLength(3);
    });

    test('selecting plugin button updates selected state', async () => {
        renderWithContext(<NewChannelModal/>, stateWithOption());

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        expect(pluginButton.closest('button')).toHaveClass('selected');
    });

    test('confirm button label - falls back to "Create channel" when the selected option supplies no createButtonText', async () => {
        renderWithContext(<NewChannelModal/>, stateWithOption());

        await userEvent.click(screen.getByText('Plugin Channel'));

        expect(screen.getByRole('button', {name: /create channel/i})).toBeInTheDocument();
    });

    test('confirm button label - uses the selected option createButtonText when supplied', async () => {
        renderWithContext(<NewChannelModal/>, stateWithOption({createButtonText: 'Next'}));

        // Before selecting the plugin option, the default built-in label is shown.
        expect(screen.getByRole('button', {name: /create channel/i})).toBeInTheDocument();

        await userEvent.click(screen.getByText('Plugin Channel'));

        expect(screen.getByRole('button', {name: 'Next'})).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: /create channel/i})).not.toBeInTheDocument();
    });

    test('isAvailable gating - unavailable option renders only Public and Private', () => {
        renderWithContext(<NewChannelModal/>, stateWithOption({isAvailable: () => false}));

        expect(screen.getByText('Public Channel')).toBeInTheDocument();
        expect(screen.getByText('Private Channel')).toBeInTheDocument();
        expect(screen.queryByText('Plugin Channel')).not.toBeInTheDocument();
        expect(screen.queryAllByRole('button').filter((b) => b.classList.contains('public-private-selector-button'))).toHaveLength(2);
    });

    test('isAvailable throw - option dropped, modal renders, error logged', () => {
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
        renderWithContext(<NewChannelModal/>, stateWithOption({isAvailable: () => {
            throw new Error('boom');
        }}));

        expect(screen.getByText('Public Channel')).toBeInTheDocument();
        expect(screen.getByText('Private Channel')).toBeInTheDocument();
        expect(screen.queryByText('Plugin Channel')).not.toBeInTheDocument();
        expect(consoleSpy).toHaveBeenCalledWith(
            expect.stringContaining('test-plugin:plugin-option'),
            expect.any(Error),
        );
        consoleSpy.mockRestore();
    });

    test('CreateResult: created - modal closes and switchToChannel dispatched', async () => {
        const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(onCreate).toHaveBeenCalledTimes(1);
            expect(switchToChannel).toHaveBeenCalledWith(mockChannel);
            expect(closeModal).toHaveBeenCalledWith(ModalIdentifiers.NEW_CHANNEL_MODAL);
        });
        expect(onCreate).toHaveBeenCalledWith(expect.objectContaining({
            teamId: 'current_team_id',
            displayName: 'My Channel',
            url: 'my-channel',
            purpose: '',
            type: 'plugin-option',
            defaultCategoryName: undefined,
            managedCategoryName: undefined,
            classificationId: undefined,
            bannerText: undefined,
        }));
        expect(createChannel).not.toHaveBeenCalled();
    });

    test('passes classification fields to the plugin onCreate callback', async () => {
        const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
        mockedUseClassificationMarkings.mockReturnValue({
            available: true,
            loading: false,
            channelField: null,
            levels: [{id: 'secret', name: 'SECRET', color: '#C8102E', rank: 1}],
        });
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        await userEvent.click(screen.getByText('Plugin Channel'));
        await userEvent.click(screen.getByTestId('channelClassificationToggle-button'));
        await userEvent.click(screen.getByRole('combobox'));
        await userEvent.click(screen.getByText('SECRET'));
        await userEvent.type(screen.getByRole('textbox', {name: 'Channel name'}), 'My Channel');
        await userEvent.click(screen.getByRole('button', {name: /create channel/i}));

        await waitFor(() => expect(onCreate).toHaveBeenCalledWith(expect.objectContaining({
            classificationId: 'secret',
            bannerText: '**SECRET**',
        })));
    });

    test('CreateResult: deferred - modal closes without dispatching switchToChannel', async () => {
        const onCreate = jest.fn().mockResolvedValue({status: 'deferred'});
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(onCreate).toHaveBeenCalledTimes(1);
            expect(closeModal).toHaveBeenCalledWith(ModalIdentifiers.NEW_CHANNEL_MODAL);
        });
        expect(switchToChannel).not.toHaveBeenCalled();
    });

    test('CreateResult: error - modal stays open and error message shown', async () => {
        const onCreate = jest.fn().mockResolvedValue({status: 'error', message: 'rejected'});
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(screen.getByText('rejected')).toBeInTheDocument();
        });
        expect(screen.getByText('Plugin Channel')).toBeInTheDocument();
        expect(switchToChannel).not.toHaveBeenCalled();
        expect(screen.queryByLabelText('Loading')).not.toBeInTheDocument();
    });

    test('onCreate throws - modal stays open with generic error', async () => {
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
        const onCreate = jest.fn().mockRejectedValue(new Error('network failure'));
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(screen.getByText(/something went wrong/i)).toBeInTheDocument();
        });
        expect(screen.getByText('Plugin Channel')).toBeInTheDocument();
        expect(switchToChannel).not.toHaveBeenCalled();
        expect(consoleSpy).toHaveBeenCalledWith(
            expect.stringContaining('test-plugin:plugin-option'),
            expect.anything(),
        );
        consoleSpy.mockRestore();
    });

    test('extraContent rendering - extra content shown when plugin option selected, absent for Public', async () => {
        const ExtraContent = () => (
            <input
                data-testid='extra-content-input'
                placeholder='extra field'
            />
        );
        renderWithContext(<NewChannelModal/>, stateWithOption({extraContent: ExtraContent}));

        expect(screen.queryByTestId('extra-content-input')).not.toBeInTheDocument();

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        expect(screen.getByTestId('extra-content-input')).toBeInTheDocument();

        const publicButton = screen.getByText('Public Channel');
        await userEvent.click(publicButton);

        expect(screen.queryByTestId('extra-content-input')).not.toBeInTheDocument();
    });

    test('setCanCreate(false) from extraContent disables Create button', async () => {
        const ExtraContent = ({setCanCreate}: {setCanCreate: (v: boolean) => void}) => {
            React.useEffect(() => {
                setCanCreate(false);
            }, [setCanCreate]);
            return <div data-testid='extra-blocker'/>;
        };
        renderWithContext(<NewChannelModal/>, stateWithOption({extraContent: ExtraContent}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        await waitFor(() => {
            const createButton = screen.getByRole('button', {name: /create channel/i});
            expect(createButton).toBeDisabled();
        });
    });

    test('pending submit state - Create button disabled and pending indicator shown', async () => {
        let resolveOnCreate!: (value: any) => void;
        const onCreate = jest.fn().mockReturnValue(
            new Promise((resolve) => {
                resolveOnCreate = resolve;
            }),
        );
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(screen.getByLabelText('Loading')).toBeInTheDocument();
            expect(createButton).toBeDisabled();
        });

        await act(async () => {
            resolveOnCreate({status: 'deferred'});
        });
    });

    test('stale unavailable selection - Create is disabled and plugin onCreate not called', async () => {
        const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
        const {store} = renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        // Remove the plugin's option from Redux state (the plugin unloaded mid-flow).
        // This exercises the real useSelector path rather than a rerender closure mutation.
        await act(async () => {
            store.dispatch({
                type: 'REMOVED_WEBAPP_PLUGIN',
                data: {id: 'test-plugin'},
            });
        });

        await waitFor(() => {
            expect(screen.queryByText('Plugin Channel')).not.toBeInTheDocument();
        });

        const createButton = screen.getByRole('button', {name: /create channel/i});
        expect(createButton).toBeDisabled();
        expect(onCreate).not.toHaveBeenCalled();
    });

    test('built-in path regression - selecting Private and clicking Create dispatches createChannel', async () => {
        renderWithContext(<NewChannelModal/>, stateWithOption());

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const privateButton = screen.getByText('Private Channel');
        await userEvent.click(privateButton);

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(createChannel).toHaveBeenCalledWith(
                expect.objectContaining({type: 'P', display_name: 'My Channel'}),
                '',
            );
        });
    });

    test('CreateBoardFromTemplate Pluggable hidden when plugin option is selected', async () => {
        const stateWithBoard: DeepPartial<GlobalState> = {
            ...stateWithOption(),
            plugins: {
                ...(stateWithOption() as any).plugins,
                components: {
                    ...(stateWithOption() as any).plugins.components,
                    CreateBoardFromTemplate: [
                        {
                            id: 'board-plugin',
                            pluginId: suitePluginIds.focalboard,
                            component: () => <div data-testid='board-template'/>,
                            action: jest.fn(),
                        },
                    ],
                },
            },
        };

        renderWithContext(<NewChannelModal/>, stateWithBoard);

        expect(screen.getByTestId('pluggable-CreateBoardFromTemplate')).toBeInTheDocument();

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        expect(screen.queryByTestId('pluggable-CreateBoardFromTemplate')).not.toBeInTheDocument();
    });

    test('isSubmitting is cleared after error so a second submit fires onCreate again', async () => {
        const onCreate = jest.fn().
            mockResolvedValueOnce({status: 'error', message: 'first try failed'}).
            mockResolvedValueOnce({status: 'created', channel: mockChannel});
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(screen.getByText('first try failed')).toBeInTheDocument();
            expect(screen.queryByLabelText('Loading')).not.toBeInTheDocument();
        });

        // Typing in the purpose field clears the server error, re-enabling the Create button
        const purposeInput = screen.getByLabelText('Channel Purpose');
        await userEvent.type(purposeInput, 'x');

        await waitFor(() => {
            expect(createButton).toBeEnabled();
        });

        await userEvent.click(createButton);

        await waitFor(() => {
            expect(onCreate).toHaveBeenCalledTimes(2);
            expect(switchToChannel).toHaveBeenCalledWith(mockChannel);
        });
    });

    test('pluginCanCreate resets to true when switching channel type away from a plugin option', async () => {
        let effectFired = false;
        const ExtraContent = ({setCanCreate}: {setCanCreate: (v: boolean) => void}) => {
            React.useEffect(() => {
                if (!effectFired) {
                    effectFired = true;
                    setCanCreate(false);
                }
            }, [setCanCreate]);
            return <div data-testid='extra-blocker'/>;
        };
        renderWithContext(<NewChannelModal/>, stateWithOption({extraContent: ExtraContent}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        await waitFor(() => {
            expect(screen.getByRole('button', {name: /create channel/i})).toBeDisabled();
        });

        const publicButton = screen.getByText('Public Channel');
        await userEvent.click(publicButton);

        await userEvent.click(pluginButton);

        await waitFor(() => {
            expect(screen.getByRole('button', {name: /create channel/i})).toBeEnabled();
        });
    });

    function stateWithTwoOptions(option1OnCreate: jest.Mock, option2OnCreate: jest.Mock): DeepPartial<GlobalState> {
        return {
            ...baseState,
            plugins: {
                ...baseState.plugins,
                components: {
                    ChannelTypeOption: [
                        {
                            id: 'plugin-option-1',
                            pluginId: 'test-plugin',
                            label: 'Plugin Option 1',
                            description: 'First plugin option',
                            icon: <i data-testid='plugin-icon-1'/>,
                            isAvailable: () => true,
                            onCreate: option1OnCreate,
                        },
                        {
                            id: 'plugin-option-2',
                            pluginId: 'test-plugin',
                            label: 'Plugin Option 2',
                            description: 'Second plugin option',
                            icon: <i data-testid='plugin-icon-2'/>,
                            isAvailable: () => true,
                            onCreate: option2OnCreate,
                        },
                    ],
                },
            },
        } as DeepPartial<GlobalState>;
    }

    test('when multiple plugin options are registered only the selected one fires onCreate', async () => {
        const option1OnCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
        const option2OnCreate = jest.fn().mockResolvedValue({status: 'created', channel: mockChannel});
        renderWithContext(<NewChannelModal/>, stateWithTwoOptions(option1OnCreate, option2OnCreate));

        const option2Button = screen.getByText('Plugin Option 2');
        await userEvent.click(option2Button);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(option2OnCreate).toHaveBeenCalledTimes(1);
            expect(option2OnCreate).toHaveBeenCalledWith(expect.objectContaining({type: 'plugin-option-2'}));
        });
        expect(option1OnCreate).not.toHaveBeenCalled();
    });

    test('malformed result: unknown status - modal stays open, generic error shown, console.error called', async () => {
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
        const onCreate = jest.fn().mockResolvedValue({status: 'unknown'});
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(screen.getByText(/something went wrong/i)).toBeInTheDocument();
        });
        expect(createButton).toBeDisabled();
        expect(switchToChannel).not.toHaveBeenCalled();
        expect(consoleSpy).toHaveBeenCalledWith(
            expect.stringContaining('test-plugin:plugin-option'),
            expect.anything(),
        );
        consoleSpy.mockRestore();
    });

    test('malformed result: created without channel - modal stays open, generic error shown, console.error called', async () => {
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
        const onCreate = jest.fn().mockResolvedValue({status: 'created', channel: undefined});
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(screen.getByText(/something went wrong/i)).toBeInTheDocument();
        });
        expect(switchToChannel).not.toHaveBeenCalled();
        expect(consoleSpy).toHaveBeenCalledWith(
            expect.stringContaining('test-plugin:plugin-option'),
            expect.anything(),
        );
        consoleSpy.mockRestore();
    });

    test('malformed result: error without message - modal stays open, generic error shown, console.error called', async () => {
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
        const onCreate = jest.fn().mockResolvedValue({status: 'error'});
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(screen.getByText(/something went wrong/i)).toBeInTheDocument();
        });
        expect(consoleSpy).toHaveBeenCalledWith(
            expect.stringContaining('test-plugin:plugin-option'),
            expect.anything(),
        );
        expect(switchToChannel).not.toHaveBeenCalled();
        consoleSpy.mockRestore();
    });

    test('onCreate throws - console.error called with plugin and option identifiers', async () => {
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
        const onCreate = jest.fn().mockRejectedValue(new Error('network failure'));
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(screen.getByText(/something went wrong/i)).toBeInTheDocument();
        });
        expect(switchToChannel).not.toHaveBeenCalled();
        expect(consoleSpy).toHaveBeenCalledWith(
            expect.stringContaining('test-plugin:plugin-option'),
            expect.anything(),
        );
        consoleSpy.mockRestore();
    });

    test('mid-flight guard: clicking another option while onCreate is pending leaves type unchanged', async () => {
        let resolveOnCreate!: (value: any) => void;
        const onCreate = jest.fn().mockReturnValue(
            new Promise((resolve) => {
                resolveOnCreate = resolve;
            }),
        );
        renderWithContext(<NewChannelModal/>, stateWithOption({onCreate}));

        const pluginButton = screen.getByText('Plugin Channel');
        await userEvent.click(pluginButton);

        const channelNameInput = screen.getByRole('textbox', {name: 'Channel name'});
        await userEvent.type(channelNameInput, 'My Channel');

        const createButton = screen.getByRole('button', {name: /create channel/i});
        await userEvent.click(createButton);

        await waitFor(() => {
            expect(screen.getByLabelText('Loading')).toBeInTheDocument();
        });

        // Click "Public Channel" while onCreate is still pending
        const publicButton = screen.getByText('Public Channel');
        await userEvent.click(publicButton);

        // Plugin option should still be selected (type unchanged)
        expect(pluginButton.closest('button')).toHaveClass('selected');
        expect(publicButton.closest('button')).not.toHaveClass('selected');

        await act(async () => {
            resolveOnCreate({status: 'deferred'});
        });

        expect(screen.queryByLabelText('Loading')).not.toBeInTheDocument();
        expect(pluginButton.closest('button')).toHaveClass('selected');
    });
});

describe('components/new_channel_modal - channel attributes', () => {
    const createdChannel: Channel = {
        id: 'new_channel_id',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        team_id: 'current_team_id',
        type: 'O',
        display_name: 'My Channel',
        name: 'my-channel',
        header: '',
        purpose: '',
        last_post_at: 0,
        last_root_post_at: 0,
        creator_id: '',
        scheme_id: '',
        group_constrained: false,
    };

    const program: PropertyField = {
        id: 'f_program',
        group_id: 'g_access_control',
        name: 'program',
        type: 'select',
        target_id: '',
        target_type: 'system',
        object_type: 'channel',
        permission_values: 'member',

        // Required, because the create dialog now asks only for required
        // attributes — an optional one is added later from Channel Info.
        attrs: {display_name: 'Program', required: true, options: [{id: 'opt_a', name: 'AURORA'}, {id: 'opt_b', name: 'BOREALIS'}]},
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: '',
        updated_by: '',
    };

    const caveats: PropertyField = {
        ...program,
        id: 'f_caveats',
        name: 'caveats',
        type: 'multiselect',
        attrs: {display_name: 'Caveats', required: true, options: [{id: 'opt_a', name: 'NOFORN'}, {id: 'opt_b', name: 'ORCON'}]},
    };

    const state: DeepPartial<GlobalState> = {
        entities: {
            general: {config: {UseAnonymousURLs: 'false', FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'}},
            channels: {currentChannelId: 'current_channel_id', channels: {}, roles: {}},
            teams: {
                currentTeamId: 'current_team_id',
                myMembers: {current_team_id: {roles: 'team_user'}},
                teams: {current_team_id: {id: 'current_team_id', name: 'current-team'}},
            },
            preferences: {myPreferences: {}},
            users: {currentUserId: 'current_user_id', profiles: {current_user_id: {roles: 'system_admin system_user'}}},
            roles: {
                roles: {
                    team_user: {permissions: []},
                    system_admin: {permissions: [Permissions.CREATE_PUBLIC_CHANNEL]},
                    system_user: {permissions: []},
                },
            },
        },
    };

    beforeEach(() => {
        jest.clearAllMocks();
        mockedUseClassificationMarkings.mockReturnValue({available: false, loading: false, channelField: null, levels: []});
        mockedUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [program]});
        (createChannel as jest.Mock).mockReturnValue(() => Promise.resolve({data: createdChannel, error: null}));
        jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

        // The picker pages the options endpoint and caches the walk and the
        // option names at module level, so both outlive a single test.
        clearPropertyFieldOptionWalks();
        clearGraphOptionNameCache();
        jest.spyOn(Client4, 'getPropertyFieldOptions').mockResolvedValue({
            options: [{id: 'opt_program', name: 'VALUE_PROGRAM', create_at: 1}],
            has_more: false,
        });
    });

    const getProgramCombobox = () => screen.getByRole('combobox', {name: 'Program'});
    const getChips = () => Array.from(document.querySelectorAll<HTMLElement>('[data-chip]'));
    const createButton = () => screen.getByRole('button', {name: 'Create channel'}).closest('button');
    const alertIn = (name: string) => within(screen.getByTestId(`channelAttributeRow-${name}`)).queryByRole('alert');

    async function fillName() {
        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My Channel');
    }

    async function fillAndSelect() {
        await fillName();
        await userEvent.click(getProgramCombobox());
        await userEvent.click(screen.getByRole('option', {name: 'AURORA'}));
    }

    test('sends the selected attribute values with the channel it creates', async () => {
        renderWithContext(<NewChannelModal/>, state);

        await fillAndSelect();
        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));

        // One call, not two: the server needs the values in hand to refuse a
        // channel that would not meet its own requirements.
        await waitFor(() => expect(createChannel).toHaveBeenCalledTimes(1));
        expect((createChannel as jest.Mock).mock.calls[0][0]).toMatchObject({
            property_values: [{field_id: program.id, value: 'opt_a'}],
        });
        expect(Client4.patchPropertyValues).not.toHaveBeenCalled();
    });

    test('blocks creation while a required attribute is empty', async () => {
        renderWithContext(<NewChannelModal/>, state);

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My Channel');

        // The server enforces this too; the dialog does it as well so the user
        // finds out while typing rather than on submit.
        expect(screen.getByRole('button', {name: 'Create channel'}).closest('button')).toBeDisabled();

        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));
        expect(createChannel).not.toHaveBeenCalled();
    });

    test('marks a required attribute in the form', () => {
        renderWithContext(<NewChannelModal/>, state);

        expect(screen.getByTestId('channelAttributeRow-program')).toHaveTextContent('Program*');
    });

    test('does not ask for optional attributes at creation', async () => {
        mockedUseChannelAttributes.mockReturnValue({
            enabled: true,
            loading: false,
            failed: false,
            fields: [{...program, attrs: {...program.attrs, required: false}}],
        });

        renderWithContext(<NewChannelModal/>, state);

        // Reachable from Channel Info instead, so creation stays short.
        expect(screen.queryByTestId('channelAttributeRow-program')).not.toBeInTheDocument();

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My Channel');
        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));

        await waitFor(() => expect(createChannel).toHaveBeenCalled());
        expect((createChannel as jest.Mock).mock.calls[0][0]).not.toHaveProperty('property_values');
    });

    test('does not offer an optional classification field at channel creation', async () => {
        // Classification is a channel attribute like any other now: the create
        // dialog only asks for required attributes, so an optional classification
        // is added later from Channel Info, same as any other optional attribute.
        const classification = {
            ...program,
            id: 'f_classification',
            name: 'classification',
            attrs: {display_name: 'Classification', options: [{id: 'lvl1', name: 'SECRET'}]},
        };
        mockedUseClassificationMarkings.mockReturnValue({
            available: true,
            loading: false,
            channelField: classification,
            levels: [],
        });
        mockedUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [classification]});

        renderWithContext(<NewChannelModal/>, state);

        expect(screen.queryByTestId('channelAttributeRow-classification')).not.toBeInTheDocument();

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My Channel');
        expect(screen.getByRole('button', {name: 'Create channel'}).closest('button')).toBeEnabled();

        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));
        await waitFor(() => expect(createChannel).toHaveBeenCalled());
    });

    test('surfaces a server refusal instead of closing', async () => {
        (createChannel as jest.Mock).mockReturnValue(() => Promise.resolve({
            data: null,
            error: {message: 'This channel is missing required attributes.'},
        }));

        renderWithContext(<NewChannelModal/>, state);

        await fillAndSelect();
        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));

        await waitFor(() => expect(screen.getByText('This channel is missing required attributes.')).toBeInTheDocument());
    });

    test('hides required attributes and never blocks Create when ChannelAttributesRequired is off', async () => {
        const stateWithRequiredEnforcementOff: DeepPartial<GlobalState> = {
            ...state,
            entities: {
                ...state.entities,
                general: {config: {...state.entities?.general?.config, FeatureFlagChannelAttributesRequired: 'false'}},
            },
        };

        renderWithContext(<NewChannelModal/>, stateWithRequiredEnforcementOff);

        expect(screen.queryByTestId('channelAttributeRow-program')).not.toBeInTheDocument();

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My Channel');
        expect(screen.getByRole('button', {name: 'Create channel'}).closest('button')).toBeEnabled();

        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));
        await waitFor(() => expect(createChannel).toHaveBeenCalled());
        expect((createChannel as jest.Mock).mock.calls[0][0]).not.toHaveProperty('property_values');
    });

    test('still offers a required classification field, without the required marker, when ChannelAttributesRequired is off', async () => {
        // Classification is the one courtesy exception: the System Console hides
        // the Required toggle for channel fields when ChannelAttributesRequired is off,
        // so there is no admin path to freshly require anything during that window.
        // Classification keeps showing anyway (unconditionally), just without the
        // required marker and without blocking Create, since nothing enforces it.
        const classification = {
            ...program,
            id: 'f_classification',
            name: 'classification',
            attrs: {display_name: 'Classification', required: true, options: [{id: 'lvl1', name: 'SECRET'}]},
        };
        mockedUseClassificationMarkings.mockReturnValue({
            available: true,
            loading: false,
            channelField: classification,
            levels: [],
        });
        mockedUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [classification, program]});

        const stateWithRequiredEnforcementOff: DeepPartial<GlobalState> = {
            ...state,
            entities: {
                ...state.entities,
                general: {config: {...state.entities?.general?.config, FeatureFlagChannelAttributesRequired: 'false'}},
            },
        };

        renderWithContext(<NewChannelModal/>, stateWithRequiredEnforcementOff);

        const row = screen.getByTestId('channelAttributeRow-classification');
        expect(row).toBeInTheDocument();
        expect(row).not.toHaveTextContent('Classification*');
        expect(screen.queryByTestId('channelAttributeRow-program')).not.toBeInTheDocument();

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My Channel');
        expect(screen.getByRole('button', {name: 'Create channel'}).closest('button')).toBeEnabled();

        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));
        await waitFor(() => expect(createChannel).toHaveBeenCalled());
    });

    test('does not offer classification when ChannelAttributesRequired is off but classification markings are not enabled', async () => {
        // classification.available false (the "Enable classification markings"
        // radio in the Classification Markings page is off / not configured) means
        // there is no classification field to special-case in the first place.
        mockedUseClassificationMarkings.mockReturnValue({available: false, loading: false, channelField: null, levels: []});
        mockedUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [program]});

        const stateWithRequiredEnforcementOff: DeepPartial<GlobalState> = {
            ...state,
            entities: {
                ...state.entities,
                general: {config: {...state.entities?.general?.config, FeatureFlagChannelAttributesRequired: 'false'}},
            },
        };

        renderWithContext(<NewChannelModal/>, stateWithRequiredEnforcementOff);

        expect(screen.queryByTestId('channelAttributeRow-classification')).not.toBeInTheDocument();
        expect(screen.queryByTestId('channelAttributeRow-program')).not.toBeInTheDocument();
    });

    test('does not offer classification unconditionally when ChannelAttributes itself is off, even with ChannelAttributesRequired off', async () => {
        // The exception is scoped to channelAttributes.enabled specifically —
        // if the umbrella feature itself is off, useChannelAttributes never
        // surfaces the classification field here at all, so nothing to special-case.
        mockedUseClassificationMarkings.mockReturnValue({available: true, loading: false, channelField: null, levels: []});
        mockedUseChannelAttributes.mockReturnValue({enabled: false, loading: false, failed: false, fields: []});

        const stateWithRequiredEnforcementOff: DeepPartial<GlobalState> = {
            ...state,
            entities: {
                ...state.entities,
                general: {config: {...state.entities?.general?.config, FeatureFlagChannelAttributesRequired: 'false'}},
            },
        };

        renderWithContext(<NewChannelModal/>, stateWithRequiredEnforcementOff);

        expect(screen.queryByTestId('channelAttributeRow-classification')).not.toBeInTheDocument();
    });

    test('a required classification field behaves like any other required field when enforcement is on', async () => {
        // With enforcement on (ChannelAttributesRequired = true), classification
        // gets no special treatment: required + enforced blocks Create like any other field.
        const classification = {
            ...program,
            id: 'f_classification',
            name: 'classification',
            attrs: {display_name: 'Classification', required: true, options: [{id: 'lvl1', name: 'SECRET'}]},
        };
        mockedUseClassificationMarkings.mockReturnValue({
            available: true,
            loading: false,
            channelField: classification,
            levels: [],
        });
        mockedUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [classification]});

        renderWithContext(<NewChannelModal/>, state);

        const row = screen.getByTestId('channelAttributeRow-classification');
        expect(row).toHaveTextContent('Classification*');

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My Channel');
        expect(screen.getByRole('button', {name: 'Create channel'}).closest('button')).toBeDisabled();
    });

    describe('keyboard in the modal', () => {
        let documentKeys: string[];
        const onDocumentKeyDown = (e: KeyboardEvent) => documentKeys.push(e.key);

        beforeEach(() => {
            documentKeys = [];
            document.addEventListener('keydown', onDocumentKeyDown);
        });

        afterEach(() => {
            document.removeEventListener('keydown', onDocumentKeyDown);
        });

        test('Enter that picks an option does not confirm the modal', async () => {
            renderWithContext(<NewChannelModal/>, state);
            await fillAndSelect();

            const user = userEvent.setup();
            await user.click(getProgramCombobox());
            await user.keyboard('{ArrowDown}{Enter}');

            expect(getProgramCombobox()).toHaveValue('BOREALIS');
            expect(createChannel).not.toHaveBeenCalled();
            expect(documentKeys).not.toContain('Enter');

            await user.click(screen.getByRole('button', {name: 'Create channel'}));

            await waitFor(() => expect(createChannel).toHaveBeenCalledTimes(1));
            expect((createChannel as jest.Mock).mock.calls[0][0]).toMatchObject({
                property_values: [{field_id: 'f_program', value: 'opt_b'}],
            });
        });

        test('Escape on an open menu closes only the menu', async () => {
            renderWithContext(<NewChannelModal/>, state);

            const user = userEvent.setup();
            const combobox = getProgramCombobox();
            await user.click(combobox);
            expect(combobox).toHaveAttribute('aria-expanded', 'true');

            await user.keyboard('{Escape}');

            // The modal listens for Escape on document, so a key that never gets there cannot close it.
            expect(combobox).toHaveAttribute('aria-expanded', 'false');
            expect(documentKeys).not.toContain('Escape');
            expect(closeModal).not.toHaveBeenCalled();
            expect(screen.getByRole('button', {name: 'Create channel'})).toBeInTheDocument();

            // Control: with the menu closed, Escape reaches the modal. closeModal itself
            // waits on the exit transition, which jsdom doesn't run, so it isn't asserted here.
            await user.keyboard('{Escape}');
            expect(documentKeys).toContain('Escape');
        });

        test('Enter on a closed field confirms a complete form', async () => {
            renderWithContext(<NewChannelModal/>, state);
            await fillAndSelect();

            const combobox = getProgramCombobox();
            act(() => combobox.focus());
            expect(combobox).toHaveAttribute('aria-expanded', 'false');

            await userEvent.keyboard('{Enter}');

            await waitFor(() => expect(createChannel).toHaveBeenCalledTimes(1));
            expect((createChannel as jest.Mock).mock.calls[0][0]).toMatchObject({
                property_values: [{field_id: 'f_program', value: 'opt_a'}],
            });
        });

        test('Enter on a closed field does not create an incomplete channel', async () => {
            renderWithContext(<NewChannelModal/>, state);
            await fillName();

            act(() => getProgramCombobox().focus());
            await userEvent.keyboard('{Enter}');

            expect(createChannel).not.toHaveBeenCalled();
            expect(createButton()).toBeDisabled();
        });

        test('Enter on a focused chip removes it without confirming', async () => {
            mockedUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [caveats]});

            renderWithContext(<NewChannelModal/>, state);
            await fillName();

            const user = userEvent.setup();
            const combobox = screen.getByRole('combobox', {name: 'Caveats'});
            await user.click(combobox);
            await user.click(screen.getByRole('option', {name: 'NOFORN'}));
            await user.click(combobox);
            await user.click(screen.getByRole('option', {name: 'ORCON'}));
            expect(getChips()).toHaveLength(2);

            await user.tab({shift: true});
            expect(document.activeElement).toHaveAttribute('data-chip');

            await user.keyboard('{Enter}');

            // One chip left keeps the form complete, so a bubbled Enter would have created the channel.
            expect(getChips()).toHaveLength(1);
            expect(createChannel).not.toHaveBeenCalled();
        });
    });

    describe('Enter in a multiselect input', () => {
        test('confirms a complete form when the menu is closed', async () => {
            mockedUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [caveats]});

            renderWithContext(<NewChannelModal/>, state);
            await fillName();

            const user = userEvent.setup();
            const combobox = screen.getByRole('combobox', {name: 'Caveats'});
            await user.click(combobox);
            await user.click(screen.getByRole('option', {name: 'NOFORN'}));
            await user.keyboard('{Escape}');

            expect(getChips()).toHaveLength(1);
            expect(combobox).toHaveFocus();
            expect(combobox).toHaveAttribute('aria-expanded', 'false');
            expect(createChannel).not.toHaveBeenCalled();

            await user.keyboard('{Enter}');

            await waitFor(() => expect(createChannel).toHaveBeenCalledTimes(1));
            expect((createChannel as jest.Mock).mock.calls[0][0]).toMatchObject({
                property_values: [{field_id: 'f_caveats', value: ['opt_a']}],
            });
        });
    });

    test('clearing a required attribute disables Create and shows the error', async () => {
        renderWithContext(<NewChannelModal/>, state);
        await fillAndSelect();
        expect(createButton()).toBeEnabled();

        await userEvent.click(screen.getByTestId('channelAttribute-program-clear'));

        expect(createButton()).toBeDisabled();
        expect(alertIn('program')).toHaveTextContent('This field is required');

        await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));
        expect(createChannel).not.toHaveBeenCalled();
    });

    describe('rank classification', () => {
        const classification: PropertyField = {
            ...program,
            id: 'f_classification',
            name: 'classification',
            type: 'rank',
            attrs: {
                display_name: 'Classification',
                required: true,
                options: [
                    {id: 'lvl1', name: 'UNCLASSIFIED', rank: 1, color: '#007A33'},
                    {id: 'lvl2', name: 'SECRET', rank: 2, color: '#C8102E'},
                ],
            },
        };

        beforeEach(() => {
            mockedUseClassificationMarkings.mockReturnValue({available: true, loading: false, channelField: classification, levels: []});
            mockedUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [classification]});
        });

        test('a required rank Classification is offered highest first and blocks Create', async () => {
            renderWithContext(<NewChannelModal/>, state);
            await fillName();

            const combobox = screen.getByRole('combobox', {name: 'Classification'});
            expect(combobox).toHaveAttribute('aria-required', 'true');
            expect(screen.getByTestId('channelAttributeRow-classification')).toHaveTextContent('Classification*');
            expect(createButton()).toBeDisabled();

            await userEvent.click(combobox);
            expect(screen.getAllByRole('option').map((o) => o.id)).toEqual([
                'channelAttribute-f_classification-listbox-option-lvl2',
                'channelAttribute-f_classification-listbox-option-lvl1',
            ]);

            await userEvent.click(screen.getByRole('option', {name: 'SECRET, Rank 2'}));
            expect(createButton()).toBeEnabled();

            await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));

            await waitFor(() => expect(createChannel).toHaveBeenCalledTimes(1));
            expect((createChannel as jest.Mock).mock.calls[0][0].property_values).toEqual([{field_id: 'f_classification', value: 'lvl2'}]);
        });

        test('a rank Classification is optional with ChannelAttributesRequired off', async () => {
            const stateWithRequiredEnforcementOff: DeepPartial<GlobalState> = {
                ...state,
                entities: {
                    ...state.entities,
                    general: {config: {...state.entities?.general?.config, FeatureFlagChannelAttributesRequired: 'false'}},
                },
            };
            renderWithContext(<NewChannelModal/>, stateWithRequiredEnforcementOff);

            const combobox = screen.getByRole('combobox', {name: 'Classification'});
            expect(combobox).not.toHaveAttribute('aria-required');
            expect(screen.getByTestId('channelAttributeRow-classification')).not.toHaveTextContent('Classification*');

            await fillName();
            expect(createButton()).toBeEnabled();

            const user = userEvent.setup();
            await user.click(combobox);
            await user.tab();
            expect(alertIn('classification')).not.toBeInTheDocument();
            expect(combobox).not.toHaveAttribute('aria-invalid');

            await user.click(combobox);
            await user.click(screen.getByRole('option', {name: 'SECRET, Rank 2'}));
            await user.click(screen.getByTestId('channelAttribute-classification-clear'));

            expect(alertIn('classification')).not.toBeInTheDocument();
            expect(createButton()).toBeEnabled();
        });
    });

    describe('graph attributes', () => {
        const graphProgram: PropertyField = {
            ...program,
            type: 'graph',
        };

        beforeEach(() => {
            mockedUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [graphProgram]});
        });

        test('offers a required graph attribute at creation', () => {
            renderWithContext(<NewChannelModal/>, state);

            expect(screen.getByTestId('channelAttributeRow-program')).toBeInTheDocument();
        });

        test('blocks creation while a required graph attribute has no value', async () => {
            renderWithContext(<NewChannelModal/>, state);

            await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My Channel');
            expect(screen.getByRole('button', {name: 'Create channel'}).closest('button')).toBeDisabled();

            await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));
            expect(createChannel).not.toHaveBeenCalled();
        });

        test('sends the picked graph option ids with the channel it creates', async () => {
            renderWithContext(<NewChannelModal/>, state);

            await userEvent.type(screen.getByPlaceholderText('Enter a name for your new channel'), 'My Channel');
            await userEvent.click(screen.getByTestId('channelAttribute-program'));
            await userEvent.click(await screen.findByRole('menuitemcheckbox', {name: 'VALUE_PROGRAM'}));

            // Graph attribute menus stay open for multi-select; close so the confirm
            // button is no longer aria-hidden by the floating focus manager.
            await userEvent.keyboard('{Escape}');
            await waitFor(() => {
                expect(screen.queryByRole('menuitemcheckbox', {name: 'VALUE_PROGRAM'})).not.toBeInTheDocument();
            });

            await userEvent.click(screen.getByRole('button', {name: 'Create channel'}));

            await waitFor(() => expect(createChannel).toHaveBeenCalledTimes(1));
            expect((createChannel as jest.Mock).mock.calls[0][0]).toMatchObject({
                property_values: [{field_id: graphProgram.id, value: ['opt_program']}],
            });
        });
    });
});
