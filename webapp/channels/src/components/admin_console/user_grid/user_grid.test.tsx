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
    describe('channel scope role gating', () => {
        const channelMember = {user_id: user1.id, scheme_user: true, scheme_admin: false, scheme_restriction: '' as const};
        const channelProps = {
            ...baseProps,
            scope: 'channel' as const,
            users: [user1],
            memberships: {[user1.id]: channelMember},
            totalCount: 1,
            readOnlyMembersEnabled: true,
        };

        // DataGrid hides every non-fixed column when its container has no width, which is always the case in jsdom.
        beforeEach(() => {
            jest.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1000);
        });

        afterEach(() => {
            jest.restoreAllMocks();
        });

        const openRoleMenu = async () => {
            await userEvent.click(screen.getByRole('button', {name: /^Role of /}));
        };

        test('passes the channel down so Commenter and Read-only follow the user default', async () => {
            const {rerender} = renderWithContext(
                <UserGrid
                    {...channelProps}
                    channel={TestHelper.getChannelMock({default_user_restriction: '' as const})}
                />,
            );

            await openRoleMenu();
            expect(screen.getByTestId('channelRoleOption-admin')).toBeInTheDocument();
            expect(screen.getByTestId('channelRoleOption-commenter')).toHaveAttribute('aria-disabled', 'true');
            expect(screen.getByTestId('channelRoleOption-read_only')).toHaveAttribute('aria-disabled', 'true');

            rerender(
                <UserGrid
                    {...channelProps}
                    channel={TestHelper.getChannelMock({default_user_restriction: 'read_only' as const})}
                />,
            );

            expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
            expect(screen.getByTestId('channelRoleOption-read_only')).not.toHaveAttribute('aria-disabled');
        });

        test('passes the channel type down so a private channel is not gated on the default', async () => {
            renderWithContext(
                <UserGrid
                    {...channelProps}
                    channel={TestHelper.getChannelMock({type: 'P', default_user_restriction: '' as const})}
                />,
            );

            await openRoleMenu();
            expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
            expect(screen.getByTestId('channelRoleOption-read_only')).not.toHaveAttribute('aria-disabled');
        });
    });
});
