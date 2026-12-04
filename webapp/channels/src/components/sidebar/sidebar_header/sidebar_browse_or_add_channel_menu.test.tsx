// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import SidebarBrowseOrAddChannelMenu from './sidebar_browse_or_add_channel_menu';

describe('SidebarBrowseOrAddChannelMenu', () => {
    const props = {
        canCreateChannel: true,
        onCreateNewChannelClick: jest.fn(),
        onCreateNewSpaceClick: jest.fn(),
        canJoinPublicChannel: true,
        onBrowseChannelClick: jest.fn(),
        onOpenDirectMessageClick: jest.fn(),
        canCreateCustomGroups: true,
        onCreateNewUserGroupClick: jest.fn(),
        unreadFilterEnabled: false,
        onCreateNewCategoryClick: jest.fn(),
        onInvitePeopleClick: jest.fn(),
    };

    const stateWithPluginItems = (items: Array<{id: string; text: string; placement?: 'default' | 'afterCreateChannel'}>) => ({
        entities: {
            teams: {currentTeamId: 'team_id'},
        },
        plugins: {
            components: {
                SidebarBrowseOrAddChannelMenu: items.map((item) => ({
                    ...item,
                    pluginId: 'plugin_id',
                    action: jest.fn(),
                    icon: null,
                })),
            },
        },
    });

    async function menuItemIds(items: Parameters<typeof stateWithPluginItems>[0]) {
        renderWithContext(<SidebarBrowseOrAddChannelMenu {...props}/>, stateWithPluginItems(items));
        await userEvent.click(screen.getByRole('button', {name: 'Browse or create channels'}));
        return screen.getAllByRole('menuitem').map((item) => item.id);
    }

    test('lists a plugin item after the built-in items by default', async () => {
        const ids = await menuItemIds([{id: 'default_item', text: 'Default item'}]);

        expect(ids.indexOf('default_item_pluginmenuitem')).toBe(ids.indexOf('createUserGroupMenuItem') + 1);
    });

    test('lists a plugin item placed afterCreateChannel second, right below "Create new channel"', async () => {
        const ids = await menuItemIds([
            {id: 'default_item', text: 'Default item'},
            {id: 'create_item', text: 'Create item', placement: 'afterCreateChannel'},
        ]);

        expect(ids.slice(0, 3)).toEqual(['createNewChannelMenuItem', 'create_item_pluginmenuitem', 'browseChannelsMenuItem']);
        expect(ids.indexOf('default_item_pluginmenuitem')).toBe(ids.indexOf('createUserGroupMenuItem') + 1);
    });

    describe('Create new space', () => {
        const spacesState = (flag: string) => ({
            ...stateWithPluginItems([]),
            entities: {
                teams: {currentTeamId: 'team_id'},
                general: {config: {FeatureFlagSpaces: flag}},
            },
        });

        async function openMenu(flag: string, canCreateChannel = true) {
            const onCreateNewSpaceClick = jest.fn();
            renderWithContext(
                <SidebarBrowseOrAddChannelMenu
                    {...props}
                    canCreateChannel={canCreateChannel}
                    onCreateNewSpaceClick={onCreateNewSpaceClick}
                />,
                spacesState(flag),
            );
            await userEvent.click(screen.getByRole('button', {name: 'Browse or create channels'}));
            return onCreateNewSpaceClick;
        }

        test('is listed right after "Create new channel" when the feature is on', async () => {
            await openMenu('true');

            const ids = screen.getAllByRole('menuitem').map((item) => item.id);
            expect(ids.slice(0, 2)).toEqual(['createNewChannelMenuItem', 'createNewSpaceMenuItem']);
        });

        test('opens the new space modal when chosen', async () => {
            const onCreateNewSpaceClick = await openMenu('true');

            await userEvent.click(screen.getByRole('menuitem', {name: 'Create new space'}));

            await waitFor(() => expect(onCreateNewSpaceClick).toHaveBeenCalledTimes(1));
        });

        test('is not listed when the feature is off', async () => {
            await openMenu('false');

            expect(screen.queryByRole('menuitem', {name: 'Create new space'})).not.toBeInTheDocument();
        });

        test('is not listed when the user cannot create channels', async () => {
            await openMenu('true', false);

            expect(screen.queryByRole('menuitem', {name: 'Create new space'})).not.toBeInTheDocument();
        });
    });
});
