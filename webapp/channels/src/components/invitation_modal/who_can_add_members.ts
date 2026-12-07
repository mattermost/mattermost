// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {MessageDescriptor} from 'react-intl';
import {defineMessages} from 'react-intl';

import type {Role} from '@mattermost/types/roles';
import type {Team} from '@mattermost/types/teams';

import {Permissions} from 'mattermost-redux/constants';

export type WhoCanAddMembers = 'teamAdmins' | 'systemAdmins' | 'admins';

// A team scheme replaces the default team-admin role, and this client cannot
// read that scheme, so the copy stays generic. A missing role means the same.
export function whoCanAddMembers(team: Team | undefined | null, teamAdminRole: Role | undefined | null): WhoCanAddMembers {
    if (!team || team.scheme_id) {
        return 'admins';
    }
    if (!teamAdminRole) {
        return 'admins';
    }
    if (teamAdminRole.permissions.includes(Permissions.ADD_USER_TO_TEAM)) {
        return 'teamAdmins';
    }
    return 'systemAdmins';
}

const messages = defineMessages({
    memberTeamAdmins: {
        id: 'invite_modal.member_disabled.team_admins',
        defaultMessage: 'Only team admins can invite members to {team}',
        description: 'Help under the disabled Member radio in the Invite People modal, when team admins can still add members. {team} is the team display name.',
    },
    memberSystemAdmins: {
        id: 'invite_modal.member_disabled.system_admins',
        defaultMessage: 'Only system admins can invite members to {team}',
        description: 'Help under the disabled Member radio in the Invite People modal, when only system admins can add members. {team} is the team display name.',
    },
    memberAdmins: {
        id: 'invite_modal.member_disabled.admins',
        defaultMessage: 'Only admins can invite members to {team}',
        description: 'Help under the disabled Member radio in the Invite People modal, when the exact admin role is unknown. {team} is the team display name.',
    },
    rowMember: {
        id: 'invite_modal.guest_existing_user.row',
        defaultMessage: 'Can only be invited as a member.',
        description: 'Secondary text on a disabled person row in the guest invite picker, when the current user can invite members.',
    },
    rowTeamAdmins: {
        id: 'invite_modal.guest_existing_user.row_team_admins',
        defaultMessage: 'Can only be added as a member by team admins.',
        description: 'Secondary text on a disabled person row in the guest invite picker, when team admins can add members and the current user cannot.',
    },
    rowSystemAdmins: {
        id: 'invite_modal.guest_existing_user.row_system_admins',
        defaultMessage: 'Can only be added as a member by system admins.',
        description: 'Secondary text on a disabled person row in the guest invite picker, when only system admins can add members.',
    },
    rowAdmins: {
        id: 'invite_modal.guest_existing_user.row_admins',
        defaultMessage: 'Can only be added as a member by admins.',
        description: 'Secondary text on a disabled person row in the guest invite picker, when the exact admin role is unknown.',
    },
    fieldMember: {
        id: 'invite_modal.guest_existing_user.field',
        defaultMessage: '{name} already has an account and can only be invited as a member.',
        description: 'Error under the To field when a guest invite includes an existing member and the current user can invite members. {name} is that person\'s display name.',
    },
    fieldTeamAdmins: {
        id: 'invite_modal.guest_existing_user.field_team_admins',
        defaultMessage: '{name} already has an account and can only be added as a member by team admins.',
        description: 'Error under the To field when a guest invite includes an existing member and team admins can add members. {name} is that person\'s display name.',
    },
    fieldSystemAdmins: {
        id: 'invite_modal.guest_existing_user.field_system_admins',
        defaultMessage: '{name} already has an account and can only be added as a member by system admins.',
        description: 'Error under the To field when a guest invite includes an existing member and only system admins can add members. {name} is that person\'s display name.',
    },
    fieldAdmins: {
        id: 'invite_modal.guest_existing_user.field_admins',
        defaultMessage: '{name} already has an account and can only be added as a member by admins.',
        description: 'Error under the To field when a guest invite includes an existing member and the exact admin role is unknown. {name} is that person\'s display name.',
    },
    resultMember: {
        id: 'invite_modal.guest_existing_user.result',
        defaultMessage: 'Already has an account, so they can only be invited as a member.',
        description: 'Not-sent reason in the invite results table for an existing member included in a guest invite, when the current user can invite members.',
    },
    resultTeamAdmins: {
        id: 'invite_modal.guest_existing_user.result_team_admins',
        defaultMessage: 'Already has an account, so they can only be added as a member by team admins.',
        description: 'Not-sent reason in the invite results table for an existing member included in a guest invite, when team admins can add members.',
    },
    resultSystemAdmins: {
        id: 'invite_modal.guest_existing_user.result_system_admins',
        defaultMessage: 'Already has an account, so they can only be added as a member by system admins.',
        description: 'Not-sent reason in the invite results table for an existing member included in a guest invite, when only system admins can add members.',
    },
    resultAdmins: {
        id: 'invite_modal.guest_existing_user.result_admins',
        defaultMessage: 'Already has an account, so they can only be added as a member by admins.',
        description: 'Not-sent reason in the invite results table for an existing member included in a guest invite, when the exact admin role is unknown.',
    },
});

function messageForWho(who: WhoCanAddMembers, variants: Record<WhoCanAddMembers, MessageDescriptor>): MessageDescriptor {
    switch (who) {
    case 'teamAdmins':
        return variants.teamAdmins;
    case 'systemAdmins':
        return variants.systemAdmins;
    case 'admins':
        return variants.admins;
    default: {
        const exhaustiveCheck: never = who;
        return exhaustiveCheck;
    }
    }
}

export function memberDisabledMessage(who: WhoCanAddMembers): MessageDescriptor {
    return messageForWho(who, {
        teamAdmins: messages.memberTeamAdmins,
        systemAdmins: messages.memberSystemAdmins,
        admins: messages.memberAdmins,
    });
}

export function guestBlockedRowMessage(canAddUsers: boolean, who: WhoCanAddMembers): MessageDescriptor {
    if (canAddUsers) {
        return messages.rowMember;
    }
    return messageForWho(who, {
        teamAdmins: messages.rowTeamAdmins,
        systemAdmins: messages.rowSystemAdmins,
        admins: messages.rowAdmins,
    });
}

export function guestBlockedFieldMessage(canAddUsers: boolean, who: WhoCanAddMembers): MessageDescriptor {
    if (canAddUsers) {
        return messages.fieldMember;
    }
    return messageForWho(who, {
        teamAdmins: messages.fieldTeamAdmins,
        systemAdmins: messages.fieldSystemAdmins,
        admins: messages.fieldAdmins,
    });
}

export function guestBlockedResultMessage(canAddUsers: boolean, who: WhoCanAddMembers): MessageDescriptor {
    if (canAddUsers) {
        return messages.resultMember;
    }
    return messageForWho(who, {
        teamAdmins: messages.resultTeamAdmins,
        systemAdmins: messages.resultSystemAdmins,
        admins: messages.resultAdmins,
    });
}
