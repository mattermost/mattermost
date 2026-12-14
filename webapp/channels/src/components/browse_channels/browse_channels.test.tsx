// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';

import type {ActionResult} from 'mattermost-redux/types/actions';

import type {Props} from 'components/browse_channels/browse_channels';
import BrowseChannels from 'components/browse_channels/browse_channels';

import {renderWithContext, screen, userEvent, waitFor, act} from 'tests/react_testing_utils';
import {getHistory} from 'utils/browser_history';
import {TestHelper} from 'utils/test_helper';

jest.useFakeTimers({legacyFakeTimers: true});

describe('components/BrowseChannels', () => {
    const searchResults = {
        data: [{
            id: 'channel-id-1',
            name: 'channel-name-1',
            team_id: 'team_1',
            display_name: 'Channel 1',
            delete_at: 0,
            type: 'O',
            purpose: '',
        }, {
            id: 'channel-id-2',
            name: 'archived-channel',
            team_id: 'team_1',
            display_name: 'Archived',
            delete_at: 123,
            type: 'O',
            purpose: '',
        }, {
            id: 'channel-id-3',
            name: 'private-channel',
            team_id: 'team_1',
            display_name: 'Private',
            delete_at: 0,
            type: 'P',
            purpose: '',
        }, {
            id: 'channel-id-4',
            name: 'private-channel-not-member',
            team_id: 'team_1',
            display_name: 'Private Not Member',
            delete_at: 0,
            type: 'P',
            purpose: '',
        }],
    };

    const archivedChannel = TestHelper.getChannelMock({
        id: 'channel_id_2',
        team_id: 'team_1',
        display_name: 'channel-2',
        name: 'channel-2',
        header: 'channel-2-header',
        purpose: 'channel-2-purpose',
    });

    const privateChannel = TestHelper.getChannelMock({
        id: 'channel_id_3',
        team_id: 'team_1',
        display_name: 'channel-3',
        name: 'channel-3',
        header: 'channel-3-header',
        purpose: 'channel-3-purpose',
        type: 'P',
    });

    const channelActions = {
        joinChannelAction: (userId: string, teamId: string, channelId: string): Promise<ActionResult> => {
            return new Promise((resolve) => {
                if (channelId !== 'channel-1') {
                    return resolve({
                        error: {
                            message: 'error',
                        },
                    });
                }

                return resolve({data: true});
            });
        },
        searchAllChannels: (term: string): Promise<ActionResult> => {
            return new Promise((resolve) => {
                if (term === 'fail') {
                    return resolve({
                        error: {
                            message: 'error',
                        },
                    });
                }

                return resolve(searchResults);
            });
        },
        getChannels: (): Promise<ActionResult<Channel[], Error>> => {
            return new Promise((resolve) => {
                return resolve({
                    data: [TestHelper.getChannelMock({
                        id: 'channel_id_1',
                        team_id: 'team_1',
                        display_name: 'Default Channel',
                        name: 'default-channel',
                        header: 'Default channel header',
                        purpose: 'Default channel purpose',
                    })],
                });
            });
        },
        getArchivedChannels: (): Promise<ActionResult<Channel[], Error>> => {
            return new Promise((resolve) => {
                return resolve({
                    data: [archivedChannel],
                });
            });
        },
    };

    const defaultChannel = TestHelper.getChannelMock({
        id: 'channel_id_1',
        team_id: 'team_1',
        display_name: 'Default Channel',
        name: 'default-channel',
        header: 'Default channel header',
        purpose: 'Default channel purpose',
    });

    const baseProps: Props = {
        channels: [defaultChannel],
        archivedChannels: [archivedChannel],
        privateChannels: [privateChannel],
        currentUserId: 'user-1',
        teamId: 'team_1',
        teamName: 'team_name',
        canCreatePublicChannel: true,
        channelsRequestStarted: false,
        shouldHideJoinedChannels: false,
        shouldHideArchivedChannels: true,
        accessControlEnabled: false,
        boardChannelIds: new Set<string>(),
        boardBrowseFetchers: [],
        myChannelMemberships: {
            'channel-id-3': TestHelper.getChannelMembershipMock({
                channel_id: 'channel-id-3',
                user_id: 'user-1',
            }),
        },
        discoverableFeatureEnabled: false,
        myPendingJoinRequests: {},
        actions: {
            getChannels: jest.fn(channelActions.getChannels),
            getArchivedChannels: jest.fn(channelActions.getArchivedChannels),
            getRecommendedChannelsForUser: jest.fn().mockResolvedValue({data: []}),
            joinChannel: jest.fn(channelActions.joinChannelAction),
            searchAllChannels: jest.fn(channelActions.searchAllChannels),
            openModal: jest.fn(),
            closeModal: jest.fn(),
            closeRightHandSide: jest.fn(),
            setGlobalItem: jest.fn(),
            getChannelsMemberCount: jest.fn(),
            getMyChannelJoinRequests: jest.fn().mockResolvedValue({data: {requests: [], total_count: 0}}),
            withdrawMyChannelJoinRequest: jest.fn().mockResolvedValue({data: {}}),
        },
    };

    // Setup userEvent with fake timers
    const user = userEvent.setup({advanceTimers: jest.advanceTimersByTime});

    test('should load channels on mount', async () => {
        const props = {...baseProps, actions: {...baseProps.actions, getChannels: jest.fn(channelActions.getChannels)}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // on componentDidMount
        expect(props.actions.getChannels).toHaveBeenCalledTimes(1);
        expect(props.actions.getChannels).toHaveBeenCalledWith('team_1', 0, 100);
    });

    test('should call closeModal on Close', async () => {
        const closeModal = jest.fn();
        const props = {...baseProps, actions: {...baseProps.actions, closeModal}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Close the modal by clicking the close button
        await user.click(screen.getByLabelText('Close'));

        // Wait for modal to close and handleExit to be called
        await waitFor(() => {
            expect(closeModal).toHaveBeenCalledTimes(1);
        });
    });

    test('should match state on onChange', async () => {
        const searchAllChannels = jest.fn().mockResolvedValue(searchResults);
        const props = {...baseProps, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Initially, original channels should be shown
        expect(screen.getByText('Default Channel')).toBeInTheDocument();

        // Type in search box
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        // After search, search results should be shown
        await waitFor(() => {
            expect(screen.getByText('Channel 1')).toBeInTheDocument();
        });

        // Clear the search
        await user.clear(searchInput);

        // After clearing, original channels should be shown (onChange resets searchedChannels)
        await waitFor(() => {
            expect(screen.getByText('Default Channel')).toBeInTheDocument();
        });
    });

    test('should call props.getChannels on initial load', async () => {
        const getChannels = jest.fn(channelActions.getChannels);
        const props = {...baseProps, actions: {...baseProps.actions, getChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // getChannels is called on componentDidMount
        expect(getChannels).toHaveBeenCalledTimes(1);
        expect(getChannels).toHaveBeenCalledWith('team_1', 0, 100);
    });

    test('should be on loading state when searching', async () => {
        const searchAllChannels = jest.fn().mockImplementation(() => new Promise(() => {})); // Never resolves
        const props = {...baseProps, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Type in search box to trigger searching state
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'test');

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
        });

        // Should show loading state
        expect(screen.getByText('Loading')).toBeInTheDocument();
    });

    test('should attempt to join the channel and fail', async () => {
        const joinChannel = jest.fn().mockResolvedValue({error: {message: 'error message'}});
        const props = {...baseProps, actions: {...baseProps.actions, joinChannel}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Click join on the first channel
        const joinButtons = screen.getAllByRole('button', {name: /join/i});
        await user.click(joinButtons[0]);

        await waitFor(() => {
            expect(joinChannel).toHaveBeenCalledTimes(1);
        });

        await waitFor(() => {
            expect(screen.getByText('error message')).toBeInTheDocument();
        });
    });

    test('should join the channel', async () => {
        const joinChannel = jest.fn().mockResolvedValue({data: true});
        const props = {...baseProps, actions: {...baseProps.actions, joinChannel}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Click join on the first channel
        const joinButtons = screen.getAllByRole('button', {name: /join/i});
        await user.click(joinButtons[0]);

        await waitFor(() => {
            expect(joinChannel).toHaveBeenCalledTimes(1);
        });

        await waitFor(() => {
            expect(getHistory().push).toHaveBeenCalledTimes(1);
        });
    });

    test('should not perform a search if term is empty', async () => {
        const searchAllChannels = jest.fn().mockResolvedValue(searchResults);
        const props = {...baseProps, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Type in search box
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'test');

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        // searchAllChannels should be called once for 'test'
        expect(searchAllChannels).toHaveBeenCalledTimes(1);

        // Clear the search
        await user.clear(searchInput);

        // Run timers
        await act(async () => {
            jest.runOnlyPendingTimers();
        });

        // searchAllChannels should still be called only once (empty string doesn't trigger search)
        expect(searchAllChannels).toHaveBeenCalledTimes(1);
    });

    test('should handle a failed search', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {...baseProps, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Initially, original channels are shown
        expect(screen.getByText('Default Channel')).toBeInTheDocument();

        // Type 'fail' to trigger failed search (API returns error)
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'fail');

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        expect(searchAllChannels).toHaveBeenCalledWith('fail', {include_deleted: true, nonAdminSearch: true, team_ids: ['team_1']});

        // After failed search, no results message should be shown
        await waitFor(() => {
            expect(screen.getByText(/Try searching different keywords/)).toBeInTheDocument();
        });
    });

    test.each([
        [true, 1],
        [false, 0],
    ])('canCreatePublicChannel=%s: renders %i Create New Channel action(s) in the no-results state', async (canCreatePublicChannel, expectedButtons) => {
        const props = {...baseProps, canCreatePublicChannel};
        renderWithContext(<BrowseChannels {...props}/>);

        await act(async () => {
            await Promise.resolve();
        });

        await user.type(screen.getByPlaceholderText('Search channels'), 'fail');

        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        await waitFor(() => {
            expect(screen.getByText(/Try searching different keywords/)).toBeInTheDocument();
        });

        expect(screen.queryAllByRole('button', {name: 'Create New Channel'})).toHaveLength(expectedButtons);
    });

    test('should perform search and set the correct state', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {...baseProps, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Type search term
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        expect(setTimeout).toHaveBeenCalled();

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        expect(searchAllChannels).toHaveBeenCalledWith('channel', {include_deleted: true, nonAdminSearch: true, team_ids: ['team_1']});

        // Should show search results
        await waitFor(() => {
            expect(screen.getByText('Channel 1')).toBeInTheDocument();
        });
    });

    test('should perform search on archived channels and set the correct state', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {...baseProps, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Open the filter dropdown and click on Archived
        await user.click(screen.getByLabelText('Channel type filter'));
        await user.click(await screen.findByText('Archived channels'));

        // Wait for filter to be applied (archivedChannels should now be shown)
        await waitFor(() => {
            expect(screen.getByText('channel-2')).toBeInTheDocument();
        });

        // Type search term
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        expect(searchAllChannels).toHaveBeenCalledWith('channel', {include_deleted: true, nonAdminSearch: true, team_ids: ['team_1']});

        // Should show only archived channel in results
        await waitFor(() => {
            expect(screen.getByText('Archived')).toBeInTheDocument();
        });

        // Non-archived public channel should not be shown
        expect(screen.queryByText('Channel 1')).not.toBeInTheDocument();
    });

    test('should perform search on private channels and set the correct state', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {...baseProps, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Type search term first (to match original test flow)
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        // Wait for React to process state updates from typing
        await act(async () => {
            await Promise.resolve();
        });

        // Now open the filter dropdown and click on Private
        // This will trigger changeFilter which calls search(searchTerm) again
        await user.click(screen.getByLabelText('Channel type filter'));
        await user.click(await screen.findByText('Private channels'));

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        expect(searchAllChannels).toHaveBeenCalledWith('channel', {include_deleted: true, nonAdminSearch: true, team_ids: ['team_1']});

        // Should show only private channel that user is a member of
        // and public/non-member channels should be filtered out
        await waitFor(() => {
            expect(screen.getByText('Private')).toBeInTheDocument();
            expect(screen.queryByText('Channel 1')).not.toBeInTheDocument();
            expect(screen.queryByText('Private Not Member')).not.toBeInTheDocument();
        });
    });

    test('should perform search on public channels and set the correct state', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {...baseProps, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Type search term first (to match original test flow)
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        // Wait for React to process state updates from typing
        await act(async () => {
            await Promise.resolve();
        });

        // Now open the filter dropdown and click on Public
        // This will trigger changeFilter which calls search(searchTerm) again
        await user.click(screen.getByLabelText('Channel type filter'));
        await user.click(await screen.findByText('Public channels'));

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        expect(searchAllChannels).toHaveBeenCalledWith('channel', {include_deleted: true, nonAdminSearch: true, team_ids: ['team_1']});

        // Should show only public non-archived channel in results
        // and archived/private channels should be filtered out
        await waitFor(() => {
            expect(screen.getByText('Channel 1')).toBeInTheDocument();
            expect(screen.queryByText('Archived')).not.toBeInTheDocument();
            expect(screen.queryByText('Private')).not.toBeInTheDocument();
        });
    });

    test('should perform search on all channels and set the correct state when shouldHideJoinedChannels is true', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {
            ...baseProps,
            shouldHideJoinedChannels: true,
            actions: {...baseProps.actions, searchAllChannels},
        };
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Type search term
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        expect(searchAllChannels).toHaveBeenCalledWith('channel', {include_deleted: true, nonAdminSearch: true, team_ids: ['team_1']});

        // With shouldHideJoinedChannels: true, channels user has joined should be hidden
        // User is a member of 'channel-id-3' (Private), so it should not appear
        await waitFor(() => {
            expect(screen.getByText('Channel 1')).toBeInTheDocument();
            expect(screen.queryByText('Private')).not.toBeInTheDocument();
        });
    });

    test('should perform search on all channels and set the correct state when shouldHideJoinedChannels is true and filter is private', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {
            ...baseProps,
            shouldHideJoinedChannels: true,
            actions: {...baseProps.actions, searchAllChannels},
        };
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Type search term first
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        // Wait for React to process state updates from typing
        await act(async () => {
            await Promise.resolve();
        });

        // Open the filter dropdown and click on Private
        await user.click(screen.getByLabelText('Channel type filter'));
        await user.click(await screen.findByText('Private channels'));

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        expect(searchAllChannels).toHaveBeenCalledWith('channel', {include_deleted: true, nonAdminSearch: true, team_ids: ['team_1']});

        // With Private filter + shouldHideJoinedChannels:
        // - Private filter shows only private channels user is a member of (channel-id-3)
        // - shouldHideJoinedChannels removes channels user has joined (channel-id-3)
        // Result: No channels should be shown
        await waitFor(() => {
            expect(screen.queryByText('Private')).not.toBeInTheDocument();
            expect(screen.queryByText('Channel 1')).not.toBeInTheDocument();
        });
    });

    it('should perform search on all channels and should not show private channels that user is not a member of', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {...baseProps, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        // Wait for component to load
        await act(async () => {
            await Promise.resolve();
        });

        // Type search term
        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        // Run timers for search debounce
        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        // With default "All channels" filter:
        // - Public channels are shown
        // - Private channels user IS a member of are shown
        // - Private channels user is NOT a member of are hidden
        await waitFor(() => {
            expect(screen.getByText('Channel 1')).toBeInTheDocument();
            expect(screen.getByText('Private')).toBeInTheDocument();
            expect(screen.queryByText('Private Not Member')).not.toBeInTheDocument();
        });
    });

    test('Recommended filter fetches recommended channels, boosts them on All, and lists only recommended when filtered', async () => {
        const recommendedChannel = TestHelper.getChannelMock({
            id: 'recommended-channel-id',
            team_id: 'team_1',
            display_name: 'Recommended Channel',
            name: 'recommended-channel',
            type: 'O',
        });

        const getChannels = jest.fn().mockResolvedValue({
            data: [defaultChannel, recommendedChannel],
        });
        const getRecommendedChannelsForUser = jest.fn().mockResolvedValue({data: [recommendedChannel]});
        const props = {
            ...baseProps,
            accessControlEnabled: true,
            channels: [defaultChannel, recommendedChannel],
            actions: {...baseProps.actions, getChannels, getRecommendedChannelsForUser},
        };

        renderWithContext(<BrowseChannels {...props}/>);

        await waitFor(() => {
            expect(getRecommendedChannelsForUser).toHaveBeenCalledWith('team_1');
        });

        await waitFor(() => {
            expect(screen.getByTestId('ChannelRow-recommended-channel')).toBeInTheDocument();
            expect(screen.getByTestId('ChannelRow-default-channel')).toBeInTheDocument();
        });

        const recommendedRow = screen.getByTestId('ChannelRow-recommended-channel');
        const defaultRow = screen.getByTestId('ChannelRow-default-channel');
        expect(
            recommendedRow.compareDocumentPosition(defaultRow) & Node.DOCUMENT_POSITION_FOLLOWING,
        ).not.toBe(0);

        await user.click(screen.getByLabelText('Channel type filter'));
        await user.click(await screen.findByText('Recommended channels'));

        await waitFor(() => {
            expect(screen.getByTestId('ChannelRow-recommended-channel')).toBeInTheDocument();
            expect(screen.queryByTestId('ChannelRow-default-channel')).not.toBeInTheDocument();
        });
    });

    test('Recommended filter entry is hidden when ABAC is disabled', async () => {
        renderWithContext(<BrowseChannels {...baseProps}/>);

        await act(async () => {
            await Promise.resolve();
        });

        await user.click(screen.getByLabelText('Channel type filter'));
        expect(screen.queryByText('Recommended channels')).not.toBeInTheDocument();

        // The recommendation fetch is also gated server-side on
        // `accessControlEnabled`. Lock that in so a future refactor doesn't
        // start fetching unconditionally and silently waste a round-trip.
        expect(baseProps.actions.getRecommendedChannelsForUser).not.toHaveBeenCalled();
    });

    test('hides archived channels from All search results when shouldHideArchivedChannels is true', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {...baseProps, shouldHideArchivedChannels: true, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        await act(async () => {
            await Promise.resolve();
        });

        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        // The active public and private channels are shown, but the archived
        // channel returned by the search is filtered out under the default
        // "All" filter — proving only archived rows are removed.
        await waitFor(() => {
            expect(screen.getByText('Channel 1')).toBeInTheDocument();
            expect(screen.getByText('Private')).toBeInTheDocument();
        });
        expect(screen.queryByText('Archived')).not.toBeInTheDocument();
    });

    test('hides archived channels from the browse list by default (no search)', async () => {
        renderWithContext(<BrowseChannels {...baseProps}/>);

        await act(async () => {
            await Promise.resolve();
        });

        // baseProps.shouldHideArchivedChannels is true, so the archived channel
        // ('channel-2') is absent from the default All browse list.
        expect(screen.getByText('Default Channel')).toBeInTheDocument();
        expect(screen.queryByText('channel-2')).not.toBeInTheDocument();
    });

    test('shows archived channels in the browse list when shouldHideArchivedChannels is false (no search)', async () => {
        const props = {...baseProps, shouldHideArchivedChannels: false};
        renderWithContext(<BrowseChannels {...props}/>);

        await act(async () => {
            await Promise.resolve();
        });

        // With the toggle off, the archived channel is mixed into the All list.
        expect(screen.getByText('Default Channel')).toBeInTheDocument();
        expect(screen.getByText('channel-2')).toBeInTheDocument();
    });

    test('shows archived channels in All search results when shouldHideArchivedChannels is false', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {...baseProps, shouldHideArchivedChannels: false, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        await act(async () => {
            await Promise.resolve();
        });

        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        // With the toggle off, archived channels are mixed back into the results.
        await waitFor(() => {
            expect(screen.getByText('Channel 1')).toBeInTheDocument();
            expect(screen.getByText('Archived')).toBeInTheDocument();
        });
    });

    // Regression: archived private channels used to leak in via the
    // privateChannels list (which is not filtered by the Hide Archived toggle)
    // and, with the toggle off, appear twice — once from privateChannels and
    // once from archivedChannels. The container selector now returns only
    // active private channels, so archived channels of both types come solely
    // from `archivedChannels`.
    const archivedPublicChannel = TestHelper.getChannelMock({
        id: 'archived-public-id',
        team_id: 'team_1',
        display_name: 'Archived Public',
        name: 'archived-public',
        type: 'O',
        delete_at: 123,
    });

    const archivedPrivateChannel = TestHelper.getChannelMock({
        id: 'archived-private-id',
        team_id: 'team_1',
        display_name: 'Archived Private',
        name: 'archived-private',
        type: 'P',
        delete_at: 456,
    });

    const bothTypesArchivedProps: Props = {
        ...baseProps,
        channels: [defaultChannel],
        privateChannels: [privateChannel],
        archivedChannels: [archivedPublicChannel, archivedPrivateChannel],
    };

    test('hides both archived public and private channels from the All list when the toggle is on', async () => {
        const props = {...bothTypesArchivedProps, shouldHideArchivedChannels: true};
        renderWithContext(<BrowseChannels {...props}/>);

        await act(async () => {
            await Promise.resolve();
        });

        expect(screen.getByText('Default Channel')).toBeInTheDocument();
        expect(screen.queryByText('Archived Public')).not.toBeInTheDocument();
        expect(screen.queryByText('Archived Private')).not.toBeInTheDocument();
    });

    test('shows each archived channel exactly once in the All list when the toggle is off', async () => {
        const props = {...bothTypesArchivedProps, shouldHideArchivedChannels: false};
        renderWithContext(<BrowseChannels {...props}/>);

        await act(async () => {
            await Promise.resolve();
        });

        expect(screen.getByText('Archived Public')).toBeInTheDocument();

        // Exactly one row — previously the archived private channel rendered
        // twice because it came from both privateChannels and archivedChannels.
        expect(screen.getAllByText('Archived Private')).toHaveLength(1);
    });

    test('includes archived channels of the matching type under the Public and Private filters when the toggle is off', async () => {
        const props = {...bothTypesArchivedProps, shouldHideArchivedChannels: false};
        renderWithContext(<BrowseChannels {...props}/>);

        await act(async () => {
            await Promise.resolve();
        });

        await user.click(screen.getByLabelText('Channel type filter'));
        await user.click(await screen.findByText('Public channels'));

        // Wait on the private row being pruned — "Archived Public" is present in
        // both the All and Public views, so it isn't a reliable settle signal.
        await waitFor(() => {
            expect(screen.queryByText('Archived Private')).not.toBeInTheDocument();
        });
        expect(screen.getByText('Archived Public')).toBeInTheDocument();

        await user.click(screen.getByRole('button', {name: 'Channel type filter'}));
        await user.click(await screen.findByText('Private channels'));

        await waitFor(() => {
            expect(screen.queryByText('Archived Public')).not.toBeInTheDocument();
        });
        expect(screen.getByText('Archived Private')).toBeInTheDocument();
    });

    test('still shows archived channels when the Archived filter is selected even if shouldHideArchivedChannels is true', async () => {
        const searchAllChannels = jest.fn(channelActions.searchAllChannels);
        const props = {...baseProps, shouldHideArchivedChannels: true, actions: {...baseProps.actions, searchAllChannels}};
        renderWithContext(<BrowseChannels {...props}/>);

        await act(async () => {
            await Promise.resolve();
        });

        await user.click(screen.getByLabelText('Channel type filter'));
        await user.click(await screen.findByText('Archived channels'));

        const searchInput = screen.getByPlaceholderText('Search channels');
        await user.type(searchInput, 'channel');

        await act(async () => {
            jest.runOnlyPendingTimers();
            await Promise.resolve();
        });

        await waitFor(() => {
            expect(screen.getByText('Archived')).toBeInTheDocument();
        });
        expect(screen.queryByText('Channel 1')).not.toBeInTheDocument();
    });

    test('toggling Hide Archived persists the preference', async () => {
        const setGlobalItem = jest.fn();
        const props = {...baseProps, shouldHideArchivedChannels: true, actions: {...baseProps.actions, setGlobalItem}};
        renderWithContext(<BrowseChannels {...props}/>);

        await act(async () => {
            await Promise.resolve();
        });

        // Starts checked (hidden by default); unchecking persists 'false'.
        const hideArchived = screen.getByLabelText('Hide archived channels');
        expect(hideArchived).toHaveAttribute('aria-checked', 'true');

        await user.click(hideArchived);

        expect(setGlobalItem).toHaveBeenCalledWith('hideArchivedChannels', 'false');
    });

    test('Hide Archived checkbox is not shown when the Archived filter is selected', async () => {
        renderWithContext(<BrowseChannels {...baseProps}/>);

        await act(async () => {
            await Promise.resolve();
        });

        expect(screen.getByLabelText('Hide archived channels')).toBeInTheDocument();

        await user.click(screen.getByLabelText('Channel type filter'));
        await user.click(await screen.findByText('Archived channels'));

        await waitFor(() => {
            expect(screen.queryByLabelText('Hide archived channels')).not.toBeInTheDocument();
        });
    });

    // ---------------------------------------------------------------
    // Discoverable Private Channels — row state machine + filter chips
    // ---------------------------------------------------------------

    describe('Discoverable Private Channels', () => {
        const discoverableChannel = TestHelper.getChannelMock({
            id: 'discoverable-channel-id',
            team_id: 'team_1',
            display_name: 'Discoverable Ops',
            name: 'discoverable-ops',
            type: 'P',
            discoverable: true,
        });

        const otherPrivateChannel = TestHelper.getChannelMock({
            id: 'opaque-private-channel-id',
            team_id: 'team_1',
            display_name: 'Opaque Ops',
            name: 'opaque-ops',
            type: 'P',
            discoverable: false,
        });

        const discoverablePropsBase: Props = {
            ...baseProps,
            channels: [],
            privateChannels: [discoverableChannel, otherPrivateChannel],
            discoverableFeatureEnabled: true,
            myChannelMemberships: {},
        };

        test('fetches my pending join requests on mount when the FF is on', async () => {
            renderWithContext(<BrowseChannels {...discoverablePropsBase}/>);
            await act(async () => {
                await Promise.resolve();
            });
            expect(discoverablePropsBase.actions.getMyChannelJoinRequests).toHaveBeenCalledWith({status: 'pending'});
        });

        test('fetches discoverable channels on mount and surfaces them without a search', async () => {
            const fetchedDiscoverable = TestHelper.getChannelMock({
                id: 'fetched-discoverable-id',
                team_id: 'team_1',
                display_name: 'Fetched Discoverable',
                name: 'fetched-discoverable',
                type: 'P',
                discoverable: true,
                delete_at: 0,
            });
            const searchAllChannels = jest.fn().mockResolvedValue({data: [fetchedDiscoverable]});
            const props = {...discoverablePropsBase, privateChannels: [], actions: {...discoverablePropsBase.actions, searchAllChannels}};

            renderWithContext(<BrowseChannels {...props}/>);

            expect(searchAllChannels).toHaveBeenCalledWith('', {team_ids: ['team_1'], nonAdminSearch: true});

            await waitFor(() => {
                expect(screen.getByTestId('ChannelRow-fetched-discoverable')).toBeInTheDocument();
            });
            expect(screen.getByTestId('ChannelRow-fetched-discoverable')).toHaveTextContent(/Request to join/);
        });

        test('does NOT fetch pending requests when the FF is off', async () => {
            const offProps = {...discoverablePropsBase, discoverableFeatureEnabled: false};
            renderWithContext(<BrowseChannels {...offProps}/>);
            await act(async () => {
                await Promise.resolve();
            });
            expect(offProps.actions.getMyChannelJoinRequests).not.toHaveBeenCalled();
        });

        test('renders the Discoverable badge + "Request to join" button on a non-member discoverable row', async () => {
            renderWithContext(<BrowseChannels {...discoverablePropsBase}/>);

            await waitFor(() => {
                expect(screen.getByTestId('ChannelRow-discoverable-ops')).toBeInTheDocument();
            });

            const row = screen.getByTestId('ChannelRow-discoverable-ops');
            expect(row).toHaveTextContent(/Discoverable/);
            expect(row).toHaveTextContent(/Request to join/);
            expect(row.querySelector('.more-modal__name .more-modal__discoverable-badge')).not.toBeInTheDocument();
            expect(row.querySelector('.discoverableIndicatorContainer')).toBeInTheDocument();

            // The non-discoverable private channel still renders on initial
            // mount (filtering only kicks in on search), but it shows the
            // default Join CTA and no Discoverable badge.
            const opaqueRow = screen.getByTestId('ChannelRow-opaque-ops');
            expect(opaqueRow).not.toHaveTextContent(/Discoverable/);
            expect(opaqueRow).not.toHaveTextContent(/Request to join/);
        });

        test('shows a Withdraw button on hover when a pending request exists', async () => {
            const propsWithPending: Props = {
                ...discoverablePropsBase,
                myPendingJoinRequests: {
                    'discoverable-channel-id': {
                        id: 'req1',
                        channel_id: 'discoverable-channel-id',
                        user_id: 'user-1',
                        message: '',
                        status: 'pending',
                        denial_reason: '',
                        create_at: 1,
                        update_at: 1,
                        reviewed_by: '',
                        reviewed_at: 0,
                    },
                },
            };
            renderWithContext(<BrowseChannels {...propsWithPending}/>);

            await waitFor(() => {
                expect(screen.getByTestId('ChannelRow-discoverable-ops')).toBeInTheDocument();
            });

            const row = screen.getByTestId('ChannelRow-discoverable-ops');
            expect(row.querySelector('.more-modal__requested-pill')).not.toBeInTheDocument();
            const withdrawButton = row.querySelector('#withdrawRequestButton');
            expect(withdrawButton).toBeInTheDocument();

            // Pending rows do nothing on Enter, so the Withdraw button must stay
            // keyboard-focusable (no tabindex=-1) to remain operable.
            expect(withdrawButton).not.toHaveAttribute('tabindex', '-1');
            expect(row).toHaveTextContent(/Withdraw/);
            expect(row).not.toHaveTextContent(/Requested/);
            expect(row.querySelector('#requestToJoinChannelButton')).not.toBeInTheDocument();
        });

        test('clicking Request to join opens the RequestJoinChannelModal with the right channel + team', async () => {
            renderWithContext(<BrowseChannels {...discoverablePropsBase}/>);

            await waitFor(() => {
                expect(screen.getByTestId('ChannelRow-discoverable-ops')).toBeInTheDocument();
            });

            const row = screen.getByTestId('ChannelRow-discoverable-ops');
            const requestButton = row.querySelector('#requestToJoinChannelButton') as HTMLButtonElement;
            expect(requestButton).toBeInTheDocument();

            await user.click(requestButton);

            // The row no longer fires the request action directly. It opens
            // the confirmation modal; the modal is what dispatches the request
            // once the user confirms.
            expect(discoverablePropsBase.actions.openModal).toHaveBeenCalledWith(
                expect.objectContaining({
                    modalId: expect.any(String),
                    dialogProps: expect.objectContaining({
                        channel: expect.objectContaining({id: 'discoverable-channel-id'}),
                        teamName: 'team_name',
                    }),
                }),
            );
        });

        test('Discoverable + MyPendingRequests filter menu items appear when the FF is on', async () => {
            renderWithContext(<BrowseChannels {...discoverablePropsBase}/>);

            await waitFor(() => {
                expect(screen.getByLabelText('Channel type filter')).toBeInTheDocument();
            });

            await user.click(screen.getByLabelText('Channel type filter'));
            expect(screen.getByText('Discoverable private channels')).toBeInTheDocument();
            expect(screen.getByText('My pending requests')).toBeInTheDocument();
        });

        test('Discoverable + MyPendingRequests filter menu items are hidden when the FF is off', async () => {
            const offProps = {...discoverablePropsBase, discoverableFeatureEnabled: false};
            renderWithContext(<BrowseChannels {...offProps}/>);

            await waitFor(() => {
                expect(screen.getByLabelText('Channel type filter')).toBeInTheDocument();
            });

            await user.click(screen.getByLabelText('Channel type filter'));
            expect(screen.queryByText('Discoverable private channels')).not.toBeInTheDocument();
            expect(screen.queryByText('My pending requests')).not.toBeInTheDocument();
        });
    });

    describe('as Browse Boards', () => {
        const boardChannel = TestHelper.getChannelMock({id: 'board_id_1', team_id: 'team_1', display_name: 'Roadmap', name: 'roadmap'});
        const permissionState = {
            entities: {
                users: {currentUserId: 'user-1', profiles: {'user-1': TestHelper.getUserMock({id: 'user-1', roles: 'system_user'})}},
                teams: {
                    currentTeamId: 'team_1',
                    myMembers: {team_1: TestHelper.getTeamMembershipMock({team_id: 'team_1', user_id: 'user-1', roles: 'team_user'})},
                },
                roles: {
                    roles: {
                        system_user: {name: 'system_user', permissions: []},
                        team_user: {name: 'team_user', permissions: ['create_public_channel']},
                    },
                },
            },
        };
        const boardProps = (createAction = jest.fn()): Props => ({
            ...baseProps,
            channels: [defaultChannel, boardChannel],
            kind: 'board',
            boardChannelIds: new Set([boardChannel.id, privateChannel.id]),
            boardCreateItem: {id: 'create-board', pluginId: 'boards', text: 'Create new board', action: createAction, icon: null, placement: 'afterCreateChannel'},
        });

        test('lists only boards, in board words, and creates one through the board plugin\'s item', async () => {
            const createAction = jest.fn();
            const closeModal = jest.fn();
            const props = boardProps(createAction);
            renderWithContext(
                <BrowseChannels
                    {...props}
                    actions={{...props.actions, closeModal}}
                />,
                permissionState,
            );
            await act(async () => {
                await Promise.resolve();
            });

            expect(screen.getByText('Browse Boards')).toBeInTheDocument();
            expect(screen.getByPlaceholderText('Search boards')).toBeInTheDocument();
            expect(screen.getByText('Board Type: All')).toBeInTheDocument();
            expect(screen.getByText('Roadmap')).toBeInTheDocument();
            expect(screen.getByText('channel-3')).toBeInTheDocument();
            expect(screen.queryByText('Default Channel')).not.toBeInTheDocument();
            expect(screen.queryByText('Browse Channels')).not.toBeInTheDocument();

            await user.click(screen.getByRole('button', {name: 'Create New Board'}));

            expect(createAction).toHaveBeenCalledWith('team_1');
            expect(closeModal).toHaveBeenCalled();
            expect(props.actions.openModal).not.toHaveBeenCalled();
        });

        test('narrows search results to boards', async () => {
            const searchAllChannels = jest.fn().mockResolvedValue({data: [
                {...boardChannel},
                {...defaultChannel, display_name: 'Default Channel'},
            ]});
            const props = boardProps();
            renderWithContext(
                <BrowseChannels
                    {...props}
                    actions={{...props.actions, searchAllChannels}}
                />,
                permissionState,
            );
            await act(async () => {
                await Promise.resolve();
            });

            await user.type(screen.getByPlaceholderText('Search boards'), 'r');
            await act(async () => {
                jest.runAllTimers();
                await Promise.resolve();
            });

            await waitFor(() => expect(searchAllChannels).toHaveBeenCalled());
            expect(screen.getByText('Roadmap')).toBeInTheDocument();
            expect(screen.queryByText('Default Channel')).not.toBeInTheDocument();
        });

        describe('fetchBrowsable hooks', () => {
            const flush = () => act(async () => {
                await Promise.resolve();
            });

            test('calls each hook with the team id and keeps loading until they resolve', async () => {
                let resolveFirst: () => void = () => {};
                const first = jest.fn(() => new Promise<void>((resolve) => {
                    resolveFirst = resolve;
                }));
                const second = jest.fn().mockResolvedValue(undefined);
                renderWithContext(
                    <BrowseChannels
                        {...boardProps()}
                        boardChannelIds={new Set<string>()}
                        boardBrowseFetchers={[first, second]}
                    />,
                    permissionState,
                );
                await flush();

                expect(first).toHaveBeenCalledWith('team_1');
                expect(second).toHaveBeenCalledWith('team_1');
                expect(screen.getByTestId('loading-screen')).toBeInTheDocument();

                resolveFirst();
                await flush();

                expect(screen.queryByTestId('loading-screen')).not.toBeInTheDocument();
            });

            test('stops loading when a hook rejects or throws', async () => {
                const rejecting = jest.fn().mockRejectedValue(new Error('boom'));
                const throwing = jest.fn(() => {
                    throw new Error('boom');
                });
                renderWithContext(
                    <BrowseChannels
                        {...boardProps()}
                        boardChannelIds={new Set<string>()}
                        boardBrowseFetchers={[rejecting, throwing]}
                    />,
                    permissionState,
                );
                await flush();

                expect(rejecting).toHaveBeenCalledWith('team_1');
                expect(throwing).toHaveBeenCalledWith('team_1');
                expect(screen.queryByTestId('loading-screen')).not.toBeInTheDocument();

                const loggedErrors = (console.error as jest.Mock).mock.calls.filter(([message]) => String(message).startsWith('Browse boards:'));
                expect(loggedErrors).toHaveLength(2);
                (console.error as jest.Mock).mockClear();
            });

            test('stops loading when a hook never settles', async () => {
                const neverSettles = jest.fn(() => new Promise<void>(() => {}));
                renderWithContext(
                    <BrowseChannels
                        {...boardProps()}
                        boardChannelIds={new Set<string>()}
                        boardBrowseFetchers={[neverSettles]}
                    />,
                    permissionState,
                );
                await flush();

                expect(screen.getByTestId('loading-screen')).toBeInTheDocument();

                await act(async () => {
                    jest.advanceTimersByTime(10000);
                    await Promise.resolve();
                });
                await flush();

                expect(screen.queryByTestId('loading-screen')).not.toBeInTheDocument();
            });

            test('does not call the hooks for the default kind', async () => {
                const fetcher = jest.fn().mockResolvedValue(undefined);
                renderWithContext(
                    <BrowseChannels
                        {...baseProps}
                        boardBrowseFetchers={[fetcher]}
                    />,
                    permissionState,
                );
                await flush();

                expect(fetcher).not.toHaveBeenCalled();
            });
        });

        test('has no create button without a board plugin item to create with', async () => {
            renderWithContext(
                <BrowseChannels
                    {...boardProps()}
                    boardCreateItem={undefined}
                />,
                permissionState,
            );
            await act(async () => {
                await Promise.resolve();
            });

            expect(screen.queryByRole('button', {name: 'Create New Board'})).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Create New Channel'})).not.toBeInTheDocument();
        });
    });
});
