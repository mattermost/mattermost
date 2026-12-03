// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';
import type {TypedMessageDescriptor} from 'react-intl';

export const rolesRolesStrings: {readonly all_users: TypedMessageDescriptor; readonly channel_admin: TypedMessageDescriptor; readonly channel_user: TypedMessageDescriptor; readonly system_admin: TypedMessageDescriptor; readonly system_user: TypedMessageDescriptor; readonly team_admin: TypedMessageDescriptor; readonly team_user: TypedMessageDescriptor} = defineMessages({
    all_users: {
        id: 'admin.permissions.roles.all_users.name',
        defaultMessage: 'All Members',
    },
    channel_admin: {
        id: 'admin.permissions.roles.channel_admin.name',
        defaultMessage: 'Channel Admin',
    },
    channel_user: {
        id: 'admin.permissions.roles.channel_user.name',
        defaultMessage: 'Channel User',
    },
    system_admin: {
        id: 'admin.permissions.roles.system_admin.name',
        defaultMessage: 'System Admin',
    },
    system_user: {
        id: 'admin.permissions.roles.system_user.name',
        defaultMessage: 'System User',
    },
    team_admin: {
        id: 'admin.permissions.roles.team_admin.name',
        defaultMessage: 'Team Admin',
    },
    team_user: {
        id: 'admin.permissions.roles.team_user.name',
        defaultMessage: 'Team User',
    },
});
