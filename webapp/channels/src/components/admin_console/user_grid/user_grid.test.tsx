// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {TeamMembership} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import UserGrid from './user_grid';

describe('components/admin_console/user_grid/UserGrid', () => {
    function createUser(id: string, username: string, bot: boolean): UserProfile {
        return TestHelper.getUserMock({
            id,
            username,
            is_bot: bot,
        });
    }

    function createMembership(userId: string, admin: boolean): TeamMembership {
        return TestHelper.getTeamMembershipMock({
            team_id: 'team',
            user_id: userId,
            roles: admin ? 'team_user team_admin' : 'team_user',
            scheme_admin: admin,
        });
    }

    const user1 = createUser('userid1', 'user-1', false);
    const membership1 = createMembership('userId1', false);
    const user2 = createUser('userid2', 'user-2', false);
    const membership2 = createMembership('userId2', false);
    const notSavedUser = createUser('userid-not-saved', 'user-not-saved', false);
    const scope: 'team' | 'channel' = 'team';
    const baseProps = {
        users: [user1, user2],
        memberships: {[user1.id]: membership1, [user2.id]: membership2},

        excludeUsers: {},
        includeUsers: {},
        scope,

        loadPage: jest.fn(),
        onSearch: jest.fn(),
        removeUser: jest.fn(),
        updateMembership: jest.fn(),

        totalCount: 2,
        loading: false,
        term: '',

        filterProps: {
            options: {},
            keys: [],
            onFilter: jest.fn(),
        },
    };

    test('should return pagination props while taking into account added or removed users when getPaginationProps is called', () => {
        // Test initial state: 2 users should show "1 - 2 of 2"
        const {rerender} = renderWithContext(
            <UserGrid {...baseProps}/>,
        );

        expect(screen.getByText('1 - 2 of 2')).toBeInTheDocument();

        // Test with 1 included user: should show "1 - 3 of 3"
        rerender(
            <UserGrid
                {...baseProps}
                includeUsers={{[notSavedUser.id]: notSavedUser}}
            />,
        );

        expect(screen.getByText('1 - 3 of 3')).toBeInTheDocument();

        // Test with 1 excluded user: should show "1 - 1 of 1"
        rerender(
            <UserGrid
                {...baseProps}
                includeUsers={{}}
                excludeUsers={{[user1.id]: user1}}
            />,
        );

        expect(screen.getByText('1 - 1 of 1')).toBeInTheDocument();
    });

    describe('read-only for team admins', () => {
        // DataGrid hides non-fixed columns such as Role when the container has no width, as in jsdom.
        beforeEach(() => {
            jest.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(2000);
        });

        afterEach(() => {
            jest.restoreAllMocks();
        });

        const channelMembership = (userId: string) => ({user_id: userId, scheme_user: true, scheme_admin: false, scheme_read_only: false});
        const channelProps = {
            ...baseProps,
            scope: 'channel' as const,
            readOnlyMembersEnabled: true,
            memberships: {[user1.id]: channelMembership(user1.id), [user2.id]: channelMembership(user2.id)},
        };

        test.each([
            ['scheme_admin', {scheme_admin: true, roles: 'team_user'}],
            ['the team_admin role', {scheme_admin: false, roles: 'team_user team_admin'}],
        ])('does not offer Make read-only to a team admin identified by %s', async (_, teamAdminFields) => {
            renderWithContext(
                <UserGrid
                    {...channelProps}
                    teamMemberships={{
                        [user1.id]: TestHelper.getTeamMembershipMock({user_id: user1.id, ...teamAdminFields}),
                        [user2.id]: createMembership(user2.id, false),
                    }}
                />,
            );

            await userEvent.click(document.getElementById(`userGridRoleDropdown_${user1.username}`)!);
            expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
            expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
        });

        test('offers Make read-only to a member who is not a team admin', async () => {
            renderWithContext(
                <UserGrid
                    {...channelProps}
                    teamMemberships={{[user2.id]: createMembership(user2.id, false)}}
                />,
            );

            await userEvent.click(document.getElementById(`userGridRoleDropdown_${user2.username}`)!);
            expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
            expect(screen.getByText('Make read-only')).toBeInTheDocument();
        });
    });
});
