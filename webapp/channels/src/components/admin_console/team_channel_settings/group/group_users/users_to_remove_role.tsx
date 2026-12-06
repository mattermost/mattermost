// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useIntl} from 'react-intl';

import type {ChannelMembership} from '@mattermost/types/channels';
import type {Group} from '@mattermost/types/groups';
import type {TeamMembership} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {roleForRestriction, roleLabels} from 'components/channel_role_menu/channel_roles';

type ProfileWithGroups = Partial<UserProfile & {
    groups: Array<Partial<Group>>;
}>;

interface GroupUsersRoleProps {
    user: ProfileWithGroups;
    membership: TeamMembership | ChannelMembership;
    scope: 'team' | 'channel';
}

export default function UsersToRemoveRole(props: GroupUsersRoleProps) {
    const intl = useIntl();
    const {user, membership, scope} = props;

    let role = 'guest';
    if (user.roles?.includes('system_admin')) {
        role = 'system_admin';
    } else if (membership) {
        if (scope === 'team') {
            if (membership.scheme_admin) {
                role = 'team_admin';
            } else if (membership.scheme_user) {
                role = 'team_user';
            }
        }

        if (scope === 'channel') {
            if (membership.scheme_admin) {
                role = 'channel_admin';
            } else if (roleForRestriction((membership as ChannelMembership).scheme_restriction)) {
                role = (membership as ChannelMembership).scheme_restriction as string;
            } else if (membership.scheme_user) {
                role = 'channel_user';
            }
        }
    }

    let localizedRole;
    switch (role) {
    case 'system_admin':
        localizedRole = intl.formatMessage({id: 'admin.user_grid.system_admin', defaultMessage: 'System Admin'});
        break;

    case 'team_admin':
        localizedRole = intl.formatMessage({id: 'admin.user_grid.team_admin', defaultMessage: 'Team Admin'});
        break;

    case 'channel_admin':
        localizedRole = intl.formatMessage({id: 'admin.user_grid.channel_admin', defaultMessage: 'Channel Admin'});
        break;

    case 'commenter':
        localizedRole = intl.formatMessage(roleLabels.commenter);
        break;

    case 'read_only':
        localizedRole = intl.formatMessage(roleLabels.read_only);
        break;

    case 'team_user':
        localizedRole = intl.formatMessage({id: 'admin.group_teams_and_channels_row.member', defaultMessage: 'Member'});
        break;

    case 'channel_user':
        localizedRole = intl.formatMessage(roleLabels.member);
        break;

    default:
        localizedRole = scope === 'channel' ? intl.formatMessage(roleLabels.guest) : intl.formatMessage({id: 'admin.user_grid.guest', defaultMessage: 'Guest'});
    }

    return (
        <div className='UsersToRemoveRole'>
            {localizedRole}
        </div>
    );
}
