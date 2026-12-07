// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';

import type {ChannelMemberRestriction, ChannelMembership, ChannelType} from '@mattermost/types/channels';

import * as UserUtils from 'mattermost-redux/utils/user_utils';

import {Constants} from 'utils/constants';

export type ChannelRole = 'admin' | 'member' | 'guest' | 'commenter' | 'read_only';

export type ElevatedAccess = 'team' | 'system';

export type RoleOption = {
    role: ChannelRole;
    selected: boolean;
    unavailable: boolean;
};

export type MembershipUpdate = {
    schemeUser: boolean;
    schemeAdmin: boolean;
    restriction: ChannelMemberRestriction;
};

export const roleLabels = defineMessages<ChannelRole>({
    admin: {
        id: 'channel_role.admin',
        defaultMessage: 'Admin',
        description: 'Role label for a channel admin in the channel members panel and role menus.',
    },
    member: {
        id: 'channel_role.member',
        defaultMessage: 'Poster',
        description: 'Role label for a regular channel member who can post, reply and react, in the channel members panel and role menus.',
    },
    guest: {
        id: 'channel_role.guest',
        defaultMessage: 'Poster',
        description: 'Role label for a guest who can post, reply and react in a channel, in the channel members panel and role menus. Guest restrictions still apply.',
    },
    commenter: {
        id: 'channel_role.commenter',
        defaultMessage: 'Commenter',
        description: 'Role label for a channel member who can reply in threads but not start threads.',
    },
    read_only: {
        id: 'channel_role.read_only',
        defaultMessage: 'Read-only',
        description: 'Role label for a channel member who can read the channel but not post or react.',
    },
});

export const roleHints = defineMessages<ChannelRole>({
    admin: {
        id: 'channel_role.admin.hint',
        defaultMessage: 'Post, manage members and channel settings',
        description: 'One-line description of what the Admin role can do in a channel, shown under the role in role menus.',
    },
    member: {
        id: 'channel_role.member.hint',
        defaultMessage: 'Post, reply, react and upload',
        description: 'One-line description of what the Poster role can do for a regular member in a channel, shown under the role in role menus.',
    },
    guest: {
        id: 'channel_role.guest.hint',
        defaultMessage: 'Post and react, guest restrictions apply',
        description: 'One-line description of what the Poster role can do for a guest in a channel, shown under the role in role menus.',
    },
    commenter: {
        id: 'channel_role.commenter.hint',
        defaultMessage: 'Reply in threads and react; can\'t start threads',
        description: 'One-line description of what the Commenter role can do in a channel, shown under the role in role menus.',
    },
    read_only: {
        id: 'channel_role.read_only.hint',
        defaultMessage: 'Read and follow threads; no posting or reacting',
        description: 'One-line description of what the Read-only role can do in a channel, shown under the role in role menus.',
    },
});

export const roleMenuMessages = defineMessages({
    triggerAriaLabel: {
        id: 'channel_members_dropdown.trigger_aria_label',
        defaultMessage: 'Role of {name}: {role}',
        description: 'Accessible name of the button that opens the role menu of a channel member. {name} is the member\'s username and {role} is their current role.',
    },
    menuAriaLabel: {
        id: 'channel_members_dropdown.menu_aria_label',
        defaultMessage: 'Change role of {name}',
        description: 'Accessible name of the menu for choosing the role of a channel member. {name} is the member\'s username.',
    },
});

export const elevatedAccessHints = defineMessages<ElevatedAccess>({
    team: {
        id: 'channel_role.elevated_access.team',
        defaultMessage: 'Team admin permissions still let them post',
        description: 'Shown under the Commenter and Read-only options for a team admin, whose team admin permissions override the restriction.',
    },
    system: {
        id: 'channel_role.elevated_access.system',
        defaultMessage: 'System admin permissions still let them post',
        description: 'Shown under the Commenter and Read-only options for a system admin, whose system admin permissions override the restriction.',
    },
});

export const unavailableReasons = defineMessages<'commenter' | 'read_only'>({
    commenter: {
        id: 'channel_role.unavailable.members.commenter',
        defaultMessage: 'Set new members to join as Commenter or Read-only first',
        description: 'Reason shown under the unavailable Commenter option for a member, because the channel default for new members does not allow it yet.',
    },
    read_only: {
        id: 'channel_role.unavailable.members.read_only',
        defaultMessage: 'Set new members to join as Read-only first',
        description: 'Reason shown under the unavailable Read-only option for a member, because the channel default for new members does not allow it yet.',
    },
});

export function restrictionForRole(role: ChannelRole): ChannelMemberRestriction {
    return role === 'commenter' || role === 'read_only' ? role : '';
}

export function roleForRestriction(restriction: ChannelMemberRestriction | undefined): ChannelRole | undefined {
    if (restriction === 'commenter') {
        return 'commenter';
    }
    if (restriction === 'read_only') {
        return 'read_only';
    }
    return undefined;
}

type MembershipLike = {
    roles?: string;
    scheme_admin?: boolean;
    scheme_restriction?: ChannelMemberRestriction;
};

export function getChannelRole(membership: MembershipLike | undefined, isGuest: boolean): ChannelRole {
    if (membership?.scheme_admin || UserUtils.isChannelAdmin(membership?.roles || '')) {
        return 'admin';
    }

    const restricted = roleForRestriction(membership?.scheme_restriction);
    if (restricted) {
        return restricted;
    }
    if (UserUtils.isChannelReadOnly(membership?.roles || '')) {
        return 'read_only';
    }
    if (UserUtils.isChannelCommenter(membership?.roles || '')) {
        return 'commenter';
    }

    return isGuest ? 'guest' : 'member';
}

/**
 * A restriction can be chosen for a member of a public channel only when the channel default for members is at
 * least as restrictive: Commenter needs a default of Commenter or Read-only, Read-only needs a default of Read-only.
 * Guests and members of private channels are not gated: they can't join the channel themselves, so a restriction
 * can't be escaped by leaving and rejoining.
 */
export function isRestrictionAvailable(restriction: ChannelMemberRestriction, defaultRestriction: ChannelMemberRestriction | undefined): boolean {
    switch (restriction) {
    case 'commenter':
        return defaultRestriction === 'commenter' || defaultRestriction === 'read_only';
    case 'read_only':
        return defaultRestriction === 'read_only';
    default:
        return true;
    }
}

const restrictiveness: Record<ChannelRole, number> = {
    admin: 0,
    member: 0,
    guest: 0,
    commenter: 1,
    read_only: 2,
};

/** Order: Read-only is the most restrictive, then Commenter, then Poster. */
export function isLessRestrictive(role: ChannelRole, than: ChannelRole): boolean {
    return restrictiveness[role] < restrictiveness[than];
}

type RoleOptionsInput = {
    isGuest: boolean;
    currentRole: ChannelRole;
    channelType: ChannelType | undefined;
    defaultRestriction: ChannelMemberRestriction | undefined;
    restrictionsEnabled: boolean;
};

export function getRoleOptions({isGuest, currentRole, channelType, defaultRestriction, restrictionsEnabled}: RoleOptionsInput): RoleOption[] {
    const gated = !isGuest && channelType !== Constants.PRIVATE_CHANNEL;
    const roles: ChannelRole[] = [];
    if (!isGuest) {
        roles.push('admin');
    }
    roles.push(isGuest ? 'guest' : 'member');
    roles.push('commenter', 'read_only');

    return roles.
        filter((role) => {
            const restricted = role === 'commenter' || role === 'read_only';
            return !restricted || restrictionsEnabled || role === currentRole;
        }).
        map((role) => ({
            role,
            selected: role === currentRole,
            unavailable: gated && role !== currentRole && !isRestrictionAvailable(restrictionForRole(role), defaultRestriction),
        }));
}

export function getMembershipUpdate(role: ChannelRole, membership: Pick<ChannelMembership, 'scheme_user'> | undefined): MembershipUpdate {
    switch (role) {
    case 'admin':
        return {schemeUser: true, schemeAdmin: true, restriction: ''};
    case 'member':
        return {schemeUser: true, schemeAdmin: false, restriction: ''};
    case 'guest':
        return {schemeUser: Boolean(membership?.scheme_user), schemeAdmin: false, restriction: ''};
    default:
        return {schemeUser: Boolean(membership?.scheme_user), schemeAdmin: false, restriction: restrictionForRole(role)};
    }
}
