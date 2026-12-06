// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import UsersToRemoveRole from './users_to_remove_role';

describe('components/admin_console/team_channel_settings/group/group_users/UsersToRemoveRole', () => {
    const user = {id: 'user-id', roles: 'system_user'};
    const guest = {id: 'guest-id', roles: 'system_guest'};

    test.each([
        ['a channel member', {scheme_user: true}, user, 'Poster'],
        ['a channel guest', {scheme_user: false}, guest, 'Poster'],
        ['a commenter', {scheme_user: true, scheme_restriction: 'commenter' as const}, user, 'Commenter'],
        ['a read-only member', {scheme_user: true, scheme_restriction: 'read_only' as const}, user, 'Read-only'],
        ['a channel admin', {scheme_user: true, scheme_admin: true}, user, 'Channel Admin'],
    ])('labels %s in channel scope as %s', (_, membership, profile, label) => {
        renderWithContext(
            <UsersToRemoveRole
                user={profile}
                membership={TestHelper.getChannelMembershipMock(membership)}
                scope='channel'
            />,
        );

        expect(screen.getByText(label)).toBeInTheDocument();
    });

    test('keeps Member and Guest for the team scope', () => {
        const {rerender} = renderWithContext(
            <UsersToRemoveRole
                user={user}
                membership={TestHelper.getTeamMembershipMock({scheme_user: true})}
                scope='team'
            />,
        );
        expect(screen.getByText('Member')).toBeInTheDocument();

        rerender(
            <UsersToRemoveRole
                user={guest}
                membership={TestHelper.getTeamMembershipMock({scheme_user: false})}
                scope='team'
            />,
        );
        expect(screen.getByText('Guest')).toBeInTheDocument();
    });
});
