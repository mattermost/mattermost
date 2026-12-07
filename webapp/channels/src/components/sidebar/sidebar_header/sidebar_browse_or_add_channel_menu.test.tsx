// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Permissions} from 'mattermost-redux/constants';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import SidebarBrowseOrAddChannelMenu from './sidebar_browse_or_add_channel_menu';

describe('SidebarBrowseOrAddChannelMenu', () => {
    const props = {
        canCreateChannel: true,
        onCreateNewChannelClick: jest.fn(),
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

    test('hides invite when the user cannot add members or invite guests', async () => {
        renderWithContext(<SidebarBrowseOrAddChannelMenu {...props}/>, stateWithPluginItems([]));
        await userEvent.click(screen.getByRole('button', {name: 'Browse or create channels'}));
        expect(screen.queryByRole('menuitem', {name: /invite/i})).not.toBeInTheDocument();
    });

    test('says Invite guests when that is the only invite permission', async () => {
        renderWithContext(<SidebarBrowseOrAddChannelMenu {...props}/>, {
            entities: {
                general: {
                    config: {
                        EnableGuestAccounts: 'true',
                        BuildEnterpriseReady: 'true',
                    },
                },
                teams: {
                    currentTeamId: 'team_id',
                    teams: {
                        team_id: {id: 'team_id', delete_at: 0},
                    },
                    myMembers: {
                        team_id: {roles: 'team_user'},
                    },
                },
                users: {
                    currentUserId: 'user_id',
                    profiles: {
                        user_id: {id: 'user_id', roles: 'system_user'},
                    },
                },
                roles: {
                    roles: {
                        system_user: {permissions: []},
                        team_user: {permissions: [Permissions.INVITE_GUEST]},
                    },
                },
            },
        });
        await userEvent.click(screen.getByRole('button', {name: 'Browse or create channels'}));
        expect(screen.getByRole('menuitem', {name: /Invite guests/})).toBeInTheDocument();
        expect(screen.queryByRole('menuitem', {name: /Invite people/})).not.toBeInTheDocument();
    });
});
