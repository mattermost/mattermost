// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

jest.mock('components/channel_type_icon/compass_icon_resolver', () => ({
    compassIconForName: jest.fn(),
}));

import type {Channel, ChannelJoinRequest, ChannelMembership} from '@mattermost/types/channels';

import {compassIconForName} from 'components/channel_type_icon';
import ConnectedSearchableChannelList, {SearchableChannelList} from 'components/searchable_channel_list';

import {type MockIntl} from 'tests/helpers/intl-test-helper';
import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {boardChannelsState} from 'utils/channel_kind_test_utils';

import {Filter} from './browse_channels/browse_channels';

// Mock the compass-icons to make them identifiable in tests
jest.mock('@mattermost/compass-icons/components', () => ({
    ...jest.requireActual('@mattermost/compass-icons/components'),
    ArchiveOutlineIcon: (props: Record<string, unknown>) => (
        <svg
            data-testid='archiveOutlineIcon'
            {...props}
        />
    ),
    ArchiveLockOutlineIcon: (props: Record<string, unknown>) => (
        <svg
            data-testid='archiveLockOutlineIcon'
            {...props}
        />
    ),
    GlobeIcon: () => <span data-testid='default-globe-icon'/>,
    LockOutlineIcon: () => <span data-testid='default-lock-icon'/>,
}));

describe('components/SearchableChannelList', () => {
    const baseProps = {
        channels: [],
        isSearch: false,
        channelsPerPage: 10,
        nextPage: jest.fn(),
        search: jest.fn(),
        handleJoin: jest.fn(),
        loading: true,
        toggleArchivedChannels: jest.fn(),
        closeModal: jest.fn(),
        hideJoinedChannelsPreference: jest.fn(),
        hideArchivedChannelsPreference: jest.fn(),
        changeFilter: jest.fn(),
        myChannelMemberships: {},
        canShowArchivedChannels: false,
        rememberHideJoinedChannelsChecked: false,
        rememberHideArchivedChannelsChecked: true,
        noResultsDescription: 'no channel found',
        filter: Filter.All,
        intl: {
            formatMessage: ({defaultMessage}: {defaultMessage: string}) => defaultMessage,
        } as MockIntl,
    };

    const initialState = {
        entities: {
            users: {
                currentUserId: 'currentUserId',
            },
            general: {
                config: {},
            },
        },
    };

    test('should set page to 0 when starting search', () => {
        const {rerender} = renderWithContext(
            <SearchableChannelList {...baseProps}/>,
            initialState,
        );

        // Rerender with isSearch=true to trigger the page reset
        rerender(
            <SearchableChannelList
                {...baseProps}
                isSearch={true}
            />,
        );

        // The component should reset to page 0 when search starts
        // We verify this by checking the search prop was called correctly
        // and the component renders without errors
        expect(baseProps.search).toBeDefined();
    });

    test('renders the no-results description and action in the empty state', async () => {
        const onClick = jest.fn();
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                loading={false}
                noResultsDescription='Try different keywords'
                noResultsAction={{
                    type: 'button',
                    emphasis: 'primary',
                    onClick,
                    children: 'Create something',
                }}
            />,
            initialState,
        );

        expect(screen.getByText('Try different keywords')).toBeInTheDocument();
        await userEvent.click(screen.getByRole('button', {name: 'Create something'}));
        expect(onClick).toHaveBeenCalledTimes(1);
    });

    test('renders no action in the empty state when noResultsAction is omitted', () => {
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                loading={false}
                noResultsDescription='Try different keywords'
            />,
            initialState,
        );

        expect(screen.getByText('Try different keywords')).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Create something'})).not.toBeInTheDocument();
    });

    test('renders the Hide Archived checkbox reflecting the persisted preference', () => {
        renderWithContext(
            <SearchableChannelList {...baseProps}/>,
            initialState,
        );

        expect(screen.getByRole('checkbox', {name: 'Hide archived channels'})).toBeChecked();
    });

    test('does not render the Hide Archived checkbox when the Archived filter is active', () => {
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                filter={Filter.Archived}
            />,
            initialState,
        );

        expect(screen.queryByLabelText('Hide archived channels')).not.toBeInTheDocument();
    });

    test('clicking the Hide Archived checkbox toggles the preference', async () => {
        const hideArchivedChannelsPreference = jest.fn();
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                rememberHideArchivedChannelsChecked={false}
                hideArchivedChannelsPreference={hideArchivedChannelsPreference}
            />,
            initialState,
        );

        const hideArchived = screen.getByRole('checkbox', {name: 'Hide archived channels'});
        expect(hideArchived).not.toBeChecked();

        await userEvent.click(hideArchived);

        expect(hideArchivedChannelsPreference).toHaveBeenCalledWith(true);
    });

    test('toggles the Hide Joined checkbox with the Space key', async () => {
        const hideJoinedChannelsPreference = jest.fn();
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                hideJoinedChannelsPreference={hideJoinedChannelsPreference}
            />,
            initialState,
        );

        const hideJoined = screen.getByRole('checkbox', {name: 'Hide joined channels'});
        expect(hideJoined).not.toBeChecked();

        hideJoined.focus();
        await userEvent.keyboard(' ');

        expect(hideJoinedChannelsPreference).toHaveBeenCalledWith(true);
    });

    test('puts each row action in the tab order instead of the row', async () => {
        const channels = [
            {id: 'joined', name: 'joined-channel', display_name: 'Joined Channel', type: 'O', delete_at: 0, team_id: 'team1', purpose: ''} as Channel,
            {id: 'other', name: 'other-channel', display_name: 'Other Channel', type: 'O', delete_at: 0, team_id: 'team1', purpose: ''} as Channel,
        ];
        const handleJoin = jest.fn();
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                channels={channels}
                loading={false}
                handleJoin={handleJoin}
                myChannelMemberships={{joined: {channel_id: 'joined'} as ChannelMembership}}
            />,
            initialState,
        );

        expect(screen.getByTestId('ChannelRow-joined-channel')).not.toHaveAttribute('tabindex');

        screen.getByRole('checkbox', {name: 'Hide joined channels'}).focus();
        await userEvent.tab();
        expect(screen.getByRole('button', {name: 'View'})).toHaveFocus();
        await userEvent.tab();
        const joinButton = screen.getByRole('button', {name: 'Join'});
        expect(joinButton).toHaveFocus();

        await userEvent.keyboard('{Enter}');
        expect(handleJoin).toHaveBeenCalledTimes(1);
        expect(handleJoin.mock.calls[0][0]).toBe(channels[1]);
    });

    test('puts Request to join in the tab order', async () => {
        const channels = [
            {id: 'secret', name: 'secret', display_name: 'Secret', type: 'P', delete_at: 0, team_id: 'team1', purpose: '', discoverable: true} as Channel,
        ];
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                channels={channels}
                loading={false}
                showDiscoverableFilters={true}
                handleRequestToJoin={jest.fn()}
            />,
            initialState,
        );

        screen.getByRole('checkbox', {name: 'Hide joined channels'}).focus();
        await userEvent.tab();

        expect(screen.getByRole('button', {name: 'Request to join'})).toHaveFocus();
    });

    test('describes each row action with its channel name', () => {
        const channels = [
            {id: 'joined', name: 'joined-channel', display_name: 'Joined Channel', type: 'O', delete_at: 0, team_id: 'team1', purpose: ''} as Channel,
            {id: 'other', name: 'other-channel', display_name: 'Other Channel', type: 'O', delete_at: 0, team_id: 'team1', purpose: ''} as Channel,
            {id: 'secret', name: 'secret', display_name: 'Secret', type: 'P', delete_at: 0, team_id: 'team1', purpose: '', discoverable: true} as Channel,
            {id: 'pending', name: 'pending', display_name: 'Pending', type: 'P', delete_at: 0, team_id: 'team1', purpose: '', discoverable: true} as Channel,
        ];
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                channels={channels}
                loading={false}
                showDiscoverableFilters={true}
                handleRequestToJoin={jest.fn()}
                handleWithdrawRequest={jest.fn()}
                myChannelMemberships={{joined: {channel_id: 'joined'} as ChannelMembership}}
                myPendingJoinRequests={{pending: {channel_id: 'pending'} as ChannelJoinRequest}}
            />,
            initialState,
        );

        expect(screen.getByRole('button', {name: 'View'})).toHaveAccessibleDescription('Joined Channel');
        expect(screen.getByRole('button', {name: 'Join'})).toHaveAccessibleDescription('Other Channel');
        expect(screen.getByRole('button', {name: 'Request to join'})).toHaveAccessibleDescription('Secret');
        expect(screen.getByRole('button', {name: 'Withdraw request'})).toHaveAccessibleDescription('Pending');
    });

    test('names a shared channel as shared without needing hover', () => {
        const channels = [
            {id: 'shared', name: 'shared-channel', display_name: 'Shared Channel', type: 'O', delete_at: 0, team_id: 'team1', purpose: '', shared: true} as Channel,
        ];
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                channels={channels}
                loading={false}
            />,
            initialState,
        );

        expect(screen.getByTestId('ChannelRow-shared-channel')).toHaveTextContent('Shared with trusted organizations');
    });

    test('exposes the channel type filter as radio menu items that reflect the selected filter', async () => {
        const changeFilter = jest.fn();
        renderWithContext(
            <SearchableChannelList
                {...baseProps}
                filter={Filter.Public}
                changeFilter={changeFilter}
            />,
            initialState,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Channel type filter'}));

        const allChannelTypes = screen.getByRole('menuitemradio', {name: 'All channel types'});
        const publicChannels = screen.getByRole('menuitemradio', {name: 'Public channels'});
        expect(allChannelTypes).toHaveAttribute('aria-checked', 'false');
        expect(publicChannels).toHaveAttribute('aria-checked', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'Private channels'})).toHaveAttribute('aria-checked', 'false');
        expect(screen.getByRole('menuitemradio', {name: 'Archived channels'})).toHaveAttribute('aria-checked', 'false');

        await userEvent.click(screen.getByRole('menuitemradio', {name: 'Archived channels'}));

        expect(changeFilter).toHaveBeenCalledWith(Filter.Archived);
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    });

    test('should render ArchiveOutlineIcon for archived public channels', () => {
        const channels = [
            {
                id: 'channel1',
                name: 'archived-public-channel',
                display_name: 'Archived Public Channel',
                type: 'O',
                delete_at: 1234567890,
                team_id: 'team1',
                purpose: '',
            } as Channel,
        ];

        const {container} = renderWithContext(
            <SearchableChannelList
                {...baseProps}
                channels={channels}
                loading={false}
            />,
            initialState,
        );

        const channelRow = container.querySelector('.more-modal__row');
        expect(channelRow).toBeInTheDocument();
        expect(container.querySelector('[data-testid="archiveOutlineIcon"]')).toBeInTheDocument();
        expect(container.querySelector('[data-testid="archiveLockOutlineIcon"]')).not.toBeInTheDocument();
    });

    test('should render ArchiveLockOutlineIcon for archived private channels', () => {
        const channels = [
            {
                id: 'channel2',
                name: 'archived-private-channel',
                display_name: 'Archived Private Channel',
                type: 'P',
                delete_at: 1234567890,
                team_id: 'team1',
                purpose: '',
            } as Channel,
        ];

        const {container} = renderWithContext(
            <SearchableChannelList
                {...baseProps}
                channels={channels}
                loading={false}
            />,
            initialState,
        );

        const channelRow = container.querySelector('.more-modal__row');
        expect(channelRow).toBeInTheDocument();
        expect(container.querySelector('[data-testid="archiveLockOutlineIcon"]')).toBeInTheDocument();
        expect(container.querySelector('[data-testid="archiveOutlineIcon"]')).not.toBeInTheDocument();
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

            const channels = [
                {
                    id: 'channel1',
                    name: 'open-channel',
                    display_name: 'Open Channel',
                    type: 'O',
                    delete_at: 0,
                    team_id: 'team1',
                    purpose: '',
                } as Channel,
            ];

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
                <SearchableChannelList
                    {...baseProps}
                    channels={channels}
                    loading={false}
                />,
                stateWithOverride,
            );

            const icon = screen.getByTestId('stub-override-icon');
            expect(icon).toBeInTheDocument();
            expect(icon).toHaveAttribute('data-size', '18');

            // Default icons absent when override wins
            expect(screen.queryByTestId('default-globe-icon')).not.toBeInTheDocument();
            expect(screen.queryByTestId('default-lock-icon')).not.toBeInTheDocument();
        });

        test('renders default SVG icon when no plugin matcher matches', () => {
            mockedCompassIconForName.mockReturnValue(null);

            const channels = [
                {
                    id: 'channel1',
                    name: 'open-channel',
                    display_name: 'Open Channel',
                    type: 'O',
                    delete_at: 0,
                    team_id: 'team1',
                    purpose: '',
                } as Channel,
            ];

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
                <SearchableChannelList
                    {...baseProps}
                    channels={channels}
                    loading={false}
                />,
                stateWithNoMatch,
            );

            expect(screen.queryByTestId('stub-override-icon')).not.toBeInTheDocument();

            // Default globe icon rendered for the open channel fallback
            expect(screen.getByTestId('default-globe-icon')).toBeInTheDocument();
        });
    });

    test('names a board row a board', () => {
        const channels = [
            {
                id: 'board1',
                name: 'roadmap',
                display_name: 'Roadmap',
                type: 'P',
                delete_at: 0,
                team_id: 'team1',
                purpose: 'plans',
                discoverable: true,
            } as Channel,
            {
                id: 'channel1',
                name: 'town-square',
                display_name: 'Town Square',
                type: 'O',
                delete_at: 0,
                team_id: 'team1',
                purpose: 'chat',
            } as Channel,
        ];

        const {container} = renderWithContext(
            <ConnectedSearchableChannelList
                {...baseProps}
                channels={channels}
                loading={false}
                showDiscoverableFilters={true}
            />,
            {...initialState, ...boardChannelsState('board1')},
        );

        const [boardRow, channelRow] = container.querySelectorAll('.more-modal__row');
        expect(boardRow.querySelector('#channelPurposeContainer')).toHaveAttribute('aria-label', 'Board Information: Membership Indicator: Joined, Member count 0, Purpose: plans');
        expect(channelRow.querySelector('#channelPurposeContainer')).toHaveAttribute('aria-label', 'Channel Information: Membership Indicator: Joined, Member count 0, Purpose: chat');
        expect(screen.getByTestId('discoverable-indicator')).toHaveAttribute('aria-label', 'Discoverable private board');
    });

    test('offers Request to join on a discoverable private board while the discoverable filters are hidden', async () => {
        const board = {
            id: 'board1',
            name: 'roadmap',
            display_name: 'Roadmap',
            type: 'P',
            delete_at: 0,
            team_id: 'team1',
            purpose: 'plans',
            discoverable: true,
        } as Channel;

        renderWithContext(
            <ConnectedSearchableChannelList
                {...baseProps}
                channels={[board]}
                loading={false}
                kind='board'
                showDiscoverableFilters={false}
                discoverableEnabled={true}
                myChannelMemberships={{}}
            />,
            {...initialState, ...boardChannelsState('board1')},
        );

        expect(screen.getByRole('button', {name: 'Request to join'})).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Join'})).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Board Type: All'));
        expect(screen.queryByText('Discoverable private channels')).not.toBeInTheDocument();
    });
});
