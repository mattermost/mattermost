// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useSelector} from 'react-redux';

import {Permissions} from 'mattermost-redux/constants';
import {getConfig} from 'mattermost-redux/selectors/entities/general';
import {haveICurrentTeamPermission} from 'mattermost-redux/selectors/entities/roles';
import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';

import type {GlobalState} from 'types/store';

// What the invite entry points should say. "people" covers adding members.
// "guests" is the only remaining invite the user can send. "none" hides the entry.
export type InviteEntryMode = 'people' | 'guests' | 'none';

// Same gate the invitation modal uses, so a menu never offers an invite the modal will refuse.
export function selectCanInviteGuests(state: GlobalState): boolean {
    const config = getConfig(state);
    const team = getCurrentTeam(state);
    const guestAccountsEnabled = config.EnableGuestAccounts === 'true';
    const isEnterpriseReady = config.BuildEnterpriseReady === 'true';
    const isGroupConstrained = Boolean(team?.group_constrained);
    return !isGroupConstrained && isEnterpriseReady && guestAccountsEnabled && haveICurrentTeamPermission(state, Permissions.INVITE_GUEST);
}

export function selectCanAddUsers(state: GlobalState): boolean {
    return haveICurrentTeamPermission(state, Permissions.ADD_USER_TO_TEAM);
}

export function inviteEntryMode(canAddUsers: boolean, canInviteGuests: boolean): InviteEntryMode {
    if (canAddUsers) {
        return 'people';
    }
    if (canInviteGuests) {
        return 'guests';
    }
    return 'none';
}

export function useInviteCapability() {
    const canAddUsers = useSelector(selectCanAddUsers);
    const canInviteGuests = useSelector(selectCanInviteGuests);
    return {
        canAddUsers,
        canInviteGuests,
        mode: inviteEntryMode(canAddUsers, canInviteGuests),
    };
}
