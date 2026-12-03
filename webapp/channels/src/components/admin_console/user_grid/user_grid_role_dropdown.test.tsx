// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import UserGridRoleDropdown from './user_grid_role_dropdown';
import type {BaseMembership} from './user_grid_role_dropdown';

describe('components/admin_console/user_grid/UserGridRoleDropdown', () => {
    const member = TestHelper.getUserMock({id: 'user-id', username: 'member-user', roles: 'system_user'});
    const guest = TestHelper.getUserMock({id: 'user-id', username: 'guest-user', roles: 'system_guest'});

    const memberMembership: BaseMembership = {user_id: 'user-id', scheme_user: true, scheme_admin: false, scheme_read_only: false};
    const adminMembership: BaseMembership = {user_id: 'user-id', scheme_user: true, scheme_admin: true, scheme_read_only: false};
    const readOnlyMembership: BaseMembership = {user_id: 'user-id', scheme_user: true, scheme_admin: false, scheme_read_only: true};
    const guestMembership: BaseMembership = {user_id: 'user-id', scheme_user: false, scheme_admin: false, scheme_read_only: false};
    const readOnlyGuestMembership: BaseMembership = {user_id: 'user-id', scheme_user: false, scheme_admin: false, scheme_read_only: true};

    const renderDropdown = (props: Partial<React.ComponentProps<typeof UserGridRoleDropdown>>) => {
        const handleUpdateMembership = jest.fn();
        renderWithContext(
            <UserGridRoleDropdown
                user={member}
                membership={memberMembership}
                scope='channel'
                readOnlyMembersEnabled={true}
                handleUpdateMembership={handleUpdateMembership}
                {...props}
            />,
        );
        return handleUpdateMembership;
    };

    const openMenu = async () => {
        await userEvent.click(screen.getByRole('button'));
    };

    test('shows a regular channel member with Make Channel Admin and Make read-only', async () => {
        const handleUpdateMembership = renderDropdown({});

        expect(screen.getByRole('button', {name: /Member/})).toBeInTheDocument();
        await openMenu();
        expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
        expect(screen.queryByText('Make Channel Member')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Make read-only'));
        expect(handleUpdateMembership).toHaveBeenCalledWith({
            user_id: 'user-id',
            scheme_user: true,
            scheme_admin: false,
            scheme_read_only: true,
        });
    });

    test('hides Make read-only when the feature flag is off', async () => {
        renderDropdown({readOnlyMembersEnabled: false});

        await openMenu();
        expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
        expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
    });

    test('shows a read-only member with Make Channel Member and Make Channel Admin', async () => {
        const handleUpdateMembership = renderDropdown({membership: readOnlyMembership});

        expect(screen.getByRole('button', {name: /Read-only/})).toBeInTheDocument();
        await openMenu();
        expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
        expect(screen.queryByText('Remove read-only')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Make Channel Member'));
        expect(handleUpdateMembership).toHaveBeenCalledWith({
            user_id: 'user-id',
            scheme_user: true,
            scheme_admin: false,
            scheme_read_only: false,
        });
    });

    test('promoting a read-only member to admin clears read-only', async () => {
        const handleUpdateMembership = renderDropdown({membership: readOnlyMembership});

        await openMenu();
        await userEvent.click(screen.getByText('Make Channel Admin'));
        expect(handleUpdateMembership).toHaveBeenCalledWith({
            user_id: 'user-id',
            scheme_user: true,
            scheme_admin: true,
            scheme_read_only: false,
        });
    });

    test('keeps offering Make Channel Member to a read-only member when the feature flag is off', async () => {
        renderDropdown({membership: readOnlyMembership, readOnlyMembersEnabled: false});

        await openMenu();
        expect(screen.getByText('Make Channel Member')).toBeInTheDocument();
    });

    test('a channel admin only offers Make Channel Member', async () => {
        renderDropdown({membership: adminMembership});

        expect(screen.getByRole('button', {name: /Channel Admin/})).toBeInTheDocument();
        await openMenu();
        expect(screen.getByText('Make Channel Member')).toBeInTheDocument();
        expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
    });

    test('a guest only offers Make read-only and keeps scheme_user false', async () => {
        const handleUpdateMembership = renderDropdown({user: guest, membership: guestMembership});

        expect(screen.getByRole('button', {name: /Guest/})).toBeInTheDocument();
        await openMenu();
        expect(screen.queryByText('Make Channel Admin')).not.toBeInTheDocument();
        expect(screen.queryByText('Make Channel Member')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Make read-only'));
        expect(handleUpdateMembership).toHaveBeenCalledWith({
            user_id: 'user-id',
            scheme_user: false,
            scheme_admin: false,
            scheme_read_only: true,
        });
    });

    test('a guest is a plain label when the feature flag is off', () => {
        renderDropdown({user: guest, membership: guestMembership, readOnlyMembersEnabled: false});

        expect(screen.queryByRole('button')).not.toBeInTheDocument();
        expect(screen.getByText('Guest')).toBeInTheDocument();
    });

    test('a read-only guest only offers Remove read-only and keeps scheme_user false', async () => {
        const handleUpdateMembership = renderDropdown({user: guest, membership: readOnlyGuestMembership});

        expect(screen.getByRole('button', {name: /Read-only/})).toBeInTheDocument();
        await openMenu();
        expect(screen.queryByText('Make Channel Admin')).not.toBeInTheDocument();
        expect(screen.queryByText('Make Channel Member')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Remove read-only'));
        expect(handleUpdateMembership).toHaveBeenCalledWith({
            user_id: 'user-id',
            scheme_user: false,
            scheme_admin: false,
            scheme_read_only: false,
        });
    });

    test('team scope never offers read-only and does not send the flag', async () => {
        const handleUpdateMembership = renderDropdown({
            scope: 'team',
            membership: {user_id: 'user-id', scheme_user: true, scheme_admin: false},
        });

        await openMenu();
        expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Make Team Admin'));
        expect(handleUpdateMembership).toHaveBeenCalledWith({
            user_id: 'user-id',
            scheme_user: true,
            scheme_admin: true,
        });
    });

    test('hides Make read-only for a team admin of the channel team', async () => {
        renderDropdown({isTeamAdmin: true});

        await openMenu();
        expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
        expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
    });

    test('a read-only team admin can still be moved out of read-only', async () => {
        const handleUpdateMembership = renderDropdown({membership: readOnlyMembership, isTeamAdmin: true});

        await openMenu();
        expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
        expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Make Channel Member'));
        expect(handleUpdateMembership).toHaveBeenCalledWith({
            user_id: 'user-id',
            scheme_user: true,
            scheme_admin: false,
            scheme_read_only: false,
        });
    });

    test('a regular member who is not a team admin still shows Make read-only', async () => {
        renderDropdown({isTeamAdmin: false});

        await openMenu();
        expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
        expect(screen.getByText('Make read-only')).toBeInTheDocument();
    });

    test('a system admin shows as a plain label', () => {
        renderDropdown({user: TestHelper.getUserMock({id: 'user-id', username: 'admin-user', roles: 'system_user system_admin'})});

        expect(screen.queryByRole('button')).not.toBeInTheDocument();
        expect(screen.getByText('System Admin')).toBeInTheDocument();
    });
});
