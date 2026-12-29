// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';

import {SYSTEM_BOT_ROLE} from '../access_control/bot_scope';

export interface RoleDefinition {
    value: string;
    label: MessageDescriptor;
    description: MessageDescriptor;
}

export const roleMessages = defineMessages({
    guestLabel: {id: 'admin.permission_policies.role.system_guest.label', defaultMessage: 'Guest users'},
    guestDescription: {id: 'admin.permission_policies.role.system_guest.description', defaultMessage: 'Applies only to guest users'},
    memberLabel: {id: 'admin.permission_policies.role.system_user.label', defaultMessage: 'Members'},
    memberDescription: {id: 'admin.permission_policies.role.system_user.description', defaultMessage: 'Applies to regular members, including bot accounts. System administrators and bot accounts fall back to this rule if no role specific policy with the same permission exists'},
    adminLabel: {id: 'admin.permission_policies.role.system_admin.label', defaultMessage: 'System administrators'},
    adminDescription: {id: 'admin.permission_policies.role.system_admin.description', defaultMessage: 'Applies only to system administrators'},
    botLabel: {id: 'admin.permission_policies.role.system_bot.label', defaultMessage: 'Bot accounts'},
    botDescription: {id: 'admin.permission_policies.role.system_bot.description', defaultMessage: 'Applies only to bot accounts'},
    selectRole: {id: 'admin.permission_policies.role.select', defaultMessage: 'Select a role'},
});

export const teamRoleMessages = defineMessages({
    memberDescription: {
        id: 'admin.permission_policies.role.team_user.description',
        defaultMessage: 'Applies to regular members, including bot accounts. Team administrators and bot accounts fall back to this rule if no role specific policy with the same permission exists',
        description: 'Description under the \'Members\' option in the role dropdown of the team permission policy editor in Team Settings.',
    },
    adminLabel: {
        id: 'admin.permission_policies.role.team_admin.label',
        defaultMessage: 'Team administrators',
        description: 'Name of the team administrators role in the role dropdown and the policy list of team permission policies in Team Settings.',
    },
    adminDescription: {
        id: 'admin.permission_policies.role.team_admin.description',
        defaultMessage: 'Applies only to team administrators',
        description: 'Description under the \'Team administrators\' option in the role dropdown of the team permission policy editor in Team Settings.',
    },
});

export const AVAILABLE_ROLES: RoleDefinition[] = [
    {value: 'system_user', label: roleMessages.memberLabel, description: roleMessages.memberDescription},
    {value: 'system_admin', label: roleMessages.adminLabel, description: roleMessages.adminDescription},
    {value: 'system_guest', label: roleMessages.guestLabel, description: roleMessages.guestDescription},
    {value: SYSTEM_BOT_ROLE, label: roleMessages.botLabel, description: roleMessages.botDescription},
];

// Team permission rules target team roles, plus Bot accounts as at system scope.
// Same order as AVAILABLE_ROLES.
export const TEAM_ROLES: RoleDefinition[] = [
    {value: 'team_user', label: roleMessages.memberLabel, description: teamRoleMessages.memberDescription},
    {value: 'team_admin', label: teamRoleMessages.adminLabel, description: teamRoleMessages.adminDescription},
    {value: 'team_guest', label: roleMessages.guestLabel, description: roleMessages.guestDescription},
    {value: SYSTEM_BOT_ROLE, label: roleMessages.botLabel, description: roleMessages.botDescription},
];
