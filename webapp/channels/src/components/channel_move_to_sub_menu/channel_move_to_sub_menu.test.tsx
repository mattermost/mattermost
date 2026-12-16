// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {DeepPartial} from '@mattermost/types/utilities';

import {CategoryTypes} from 'mattermost-redux/constants/channel_categories';

import * as channelSidebarActions from 'actions/views/channel_sidebar';

import * as Menu from 'components/menu';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import ChannelMoveToSubMenu from './index';

describe('ChannelMoveToSubMenu', () => {
    const team = TestHelper.getTeamMock({id: 'team1'});
    const channel = TestHelper.getChannelMock({id: 'channel1', team_id: team.id});
    const favorites = TestHelper.getCategoryMock({id: 'favorites', team_id: team.id, type: CategoryTypes.FAVORITES, display_name: 'Favorites', channel_ids: []});
    const channels = TestHelper.getCategoryMock({id: 'channels', team_id: team.id, type: CategoryTypes.CHANNELS, display_name: 'Channels', channel_ids: [channel.id]});
    const custom = TestHelper.getCategoryMock({id: 'custom', team_id: team.id, type: CategoryTypes.CUSTOM, display_name: 'Projects', channel_ids: []});

    const state = {
        entities: {
            teams: {currentTeamId: team.id, teams: {[team.id]: team}},
            channels: {channels: {[channel.id]: channel}},
            channelCategories: {
                byId: {favorites, channels, custom},
                orderByTeam: {[team.id]: [favorites.id, channels.id, custom.id]},
            },
        },
        views: {
            channelSidebar: {multiSelectedChannelIds: []},
        },
    };

    async function openMoveToSubMenu(initialState: DeepPartial<GlobalState> = state) {
        renderWithContext(
            <Menu.Container
                menuButton={{id: 'menuButton', children: 'Channel options'}}
                menu={{id: 'menu'}}
            >
                <ChannelMoveToSubMenu channel={channel}/>
            </Menu.Container>,
            initialState,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Channel options'}));
        await userEvent.hover(screen.getByRole('menuitem', {name: 'Move to...'}));
        await screen.findAllByRole('menuitemradio', {name: 'Projects'});
    }

    test('should expose the categories as radio items with only the current category checked', async () => {
        await openMoveToSubMenu();

        expect(screen.getAllByRole('menuitemradio')).toHaveLength(3);
        expect(screen.getAllByRole('menuitemradio', {checked: true})).toEqual([
            screen.getByRole('menuitemradio', {name: 'Channels'}),
        ]);
        expect(screen.getByRole('menuitem', {name: 'New Category'})).toBeInTheDocument();
    });

    test('should check only the current category when two categories share a name', async () => {
        const projectsWithChannel = TestHelper.getCategoryMock({id: 'custom2', team_id: team.id, type: CategoryTypes.CUSTOM, display_name: 'Projects', channel_ids: [channel.id]});
        const channelsWithoutChannel = {...channels, channel_ids: []};

        await openMoveToSubMenu({
            ...state,
            entities: {
                ...state.entities,
                channelCategories: {
                    byId: {favorites, channels: channelsWithoutChannel, custom, custom2: projectsWithChannel},
                    orderByTeam: {[team.id]: [favorites.id, channels.id, custom.id, projectsWithChannel.id]},
                },
            },
        });

        const checked = screen.getAllByRole('menuitemradio', {checked: true});
        expect(checked).toHaveLength(1);
        expect(checked[0]).toHaveAttribute('id', `moveToCategory-${channel.id}-${projectsWithChannel.id}`);
    });

    test('should move the channel and close the menu when another category is selected', async () => {
        const addChannelsInSidebar = jest.spyOn(channelSidebarActions, 'addChannelsInSidebar').mockReturnValue(() => Promise.resolve({data: true}));

        await openMoveToSubMenu();
        await userEvent.click(screen.getByRole('menuitemradio', {name: 'Projects'}));

        expect(addChannelsInSidebar).toHaveBeenCalledWith(custom.id, channel.id);
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    });
});
