// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Team, TeamMembership} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import TeamMembersDropdown from './team_members_dropdown';

describe('components/team_members_dropdown', () => {
    const currentUser = {id: 'current-user', roles: 'system_user', username: 'me'} as UserProfile;
    const user = {id: 'user-1', roles: 'system_user', username: 'alice', delete_at: 0} as UserProfile;
    const teamMember = {team_id: 'team-1', user_id: 'user-1', roles: 'team_user', scheme_admin: false} as TeamMembership;
    const currentTeam = {id: 'team-1', group_constrained: false} as Team;

    const getBaseProps = () => ({
        user,
        currentUser,
        teamMember,
        teamUrl: '/team',
        currentTeam,
        index: 0,
        totalUsers: 1,
        collapsedThreads: false,
        actions: {
            getMyTeamMembers: jest.fn(),
            getMyTeamUnreads: jest.fn(),
            getUser: jest.fn(),
            getTeamMember: jest.fn(),
            getTeamStats: jest.fn(),
            getChannelStats: jest.fn(),
            updateTeamMemberSchemeRoles: jest.fn().mockResolvedValue({data: true}),
            updateUserActive: jest.fn(),
            removeUserFromTeamAndGetStats: jest.fn().mockResolvedValue({data: true}),
        },
    });

    test('renders the role menu items as native buttons', async () => {
        renderWithContext(<TeamMembersDropdown {...getBaseProps()}/>);

        await userEvent.click(screen.getByRole('button', {name: 'Member'}));

        const items = await screen.findAllByRole('menuitem');
        expect(items.map((item) => item.tagName)).toEqual(['BUTTON', 'BUTTON']);
        expect(items.map((item) => item.textContent)).toEqual(['Remove from Team', 'Make Team Admin']);
    });

    test('activates a menu item with the keyboard', async () => {
        const props = getBaseProps();
        renderWithContext(<TeamMembersDropdown {...props}/>);

        screen.getByRole('button', {name: 'Member'}).focus();
        await userEvent.keyboard('{Enter}');
        await screen.findByRole('menu');

        await userEvent.keyboard('{ArrowDown}');
        expect(screen.getByRole('menuitem', {name: 'Make Team Admin'})).toHaveFocus();

        await userEvent.keyboard('{Enter}');

        await waitFor(() => {
            expect(props.actions.updateTeamMemberSchemeRoles).toHaveBeenCalledWith('team-1', 'user-1', true, true);
        });
    });
});
