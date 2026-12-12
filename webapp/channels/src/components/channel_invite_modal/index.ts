// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {getTeamStats, getTeamMembersByIds} from 'mattermost-redux/actions/teams';
import {getProfilesNotInChannel, getProfilesInChannel, searchProfiles} from 'mattermost-redux/actions/users';
import {Permissions} from 'mattermost-redux/constants';
import {getRecentProfilesFromDMs, getChannel} from 'mattermost-redux/selectors/entities/channels';
import {getConfig, getLicense} from 'mattermost-redux/selectors/entities/general';
import {makeGetAllAssociatedGroupsForReference} from 'mattermost-redux/selectors/entities/groups';
import {getTeammateNameDisplaySetting, isCustomGroupsEnabled} from 'mattermost-redux/selectors/entities/preferences';
import {haveITeamPermission} from 'mattermost-redux/selectors/entities/roles';
import {getCurrentTeam, getMembersInCurrentTeam, getMembersInTeam, getTeam} from 'mattermost-redux/selectors/entities/teams';
import {getProfilesNotInCurrentChannel, getProfilesInCurrentChannel, getProfilesNotInCurrentTeam, getProfilesNotInTeam, getUserStatuses, makeGetProfilesNotInChannel, makeGetProfilesInChannel} from 'mattermost-redux/selectors/entities/users';

import {addUsersToChannel} from 'actions/channel_actions';
import {loadStatusesForProfilesList} from 'actions/status_actions';
import {searchAssociatedGroupsForReference} from 'actions/views/group';
import {closeModal} from 'actions/views/modals';

import {isMembershipPolicyEnforced} from 'utils/channel_utils';

import type {GlobalState} from 'types/store';

import ChannelInviteModal from './channel_invite_modal';

type OwnProps = {
    channelId?: string;
    teamId?: string;
};

export function channelInvitePermissions(state: GlobalState, team?: Team) {
    const config = getConfig(state);
    const license = getLicense(state);
    const guestAccountsEnabled = config.EnableGuestAccounts === 'true';
    const isLicensed = license && license.IsLicensed === 'true';
    const isGroupConstrained = Boolean(team?.group_constrained);

    return {
        canInviteGuests: !isGroupConstrained && isLicensed && guestAccountsEnabled && haveITeamPermission(state, team?.id, Permissions.INVITE_GUEST),
        canAddUsers: haveITeamPermission(state, team?.id, Permissions.ADD_USER_TO_TEAM),
    };
}

function makeMapStateToProps(initialState: GlobalState, initialProps: OwnProps) {
    const getAllAssociatedGroupsForReference = makeGetAllAssociatedGroupsForReference();
    let doGetProfilesNotInChannel: (state: GlobalState, channelId: string, filters?: any) => UserProfile[];
    if (initialProps.channelId && initialProps.teamId) {
        doGetProfilesNotInChannel = makeGetProfilesNotInChannel();
    }

    let doGetProfilesInChannel: (state: GlobalState, channelId: string, filters?: any) => UserProfile[];
    if (initialProps.channelId && initialProps.teamId) {
        doGetProfilesInChannel = makeGetProfilesInChannel();
    }

    return (state: GlobalState, props: OwnProps) => {
        // Only channels whose policy controls membership pivot the invite
        // picker to "ABAC mode" (cleared Redux profiles, fresh API fetches).
        // Permission-only policies — e.g. an upload_file_attachment policy
        // — keep policy_enforced=true but must NOT empty the picker.
        const channel = props.channelId ? getChannel(state, props.channelId) : null;
        const isAbacChannel = isMembershipPolicyEnforced(channel);

        let profilesNotInCurrentChannel: UserProfile[];
        let profilesInCurrentChannel: UserProfile[];
        let profilesNotInCurrentTeam: UserProfile[];
        let membersInTeam;

        if (isAbacChannel) {
            // For ABAC channels, return empty arrays to force component to use fresh API data
            profilesNotInCurrentChannel = [];
            profilesInCurrentChannel = [];
            profilesNotInCurrentTeam = [];
            membersInTeam = props.teamId ? getMembersInTeam(state, props.teamId) : getMembersInCurrentTeam(state);
        } else if (props.channelId && props.teamId) {
            profilesNotInCurrentChannel = doGetProfilesNotInChannel(state, props.channelId);
            profilesInCurrentChannel = doGetProfilesInChannel(state, props.channelId);
            profilesNotInCurrentTeam = getProfilesNotInTeam(state, props.teamId);
            membersInTeam = getMembersInTeam(state, props.teamId);
        } else {
            profilesNotInCurrentChannel = getProfilesNotInCurrentChannel(state);
            profilesInCurrentChannel = getProfilesInCurrentChannel(state);
            profilesNotInCurrentTeam = getProfilesNotInCurrentTeam(state);
            membersInTeam = getMembersInCurrentTeam(state);
        }

        // For ABAC channels, also return empty DM profiles to avoid contamination
        const profilesFromRecentDMs = isAbacChannel ? [] : getRecentProfilesFromDMs(state);
        const config = getConfig(state);
        const license = getLicense(state);

        const currentTeam = props.teamId ? getTeam(state, props.teamId) : getCurrentTeam(state);
        const {canInviteGuests, canAddUsers} = channelInvitePermissions(state, currentTeam);

        const emailInvitationsEnabled = config.EnableEmailInvitations === 'true';
        const enableCustomUserGroups = isCustomGroupsEnabled(state);

        const isGroupsEnabled = enableCustomUserGroups || (license?.IsLicensed === 'true' && license?.LDAPGroups === 'true');

        const userStatuses = getUserStatuses(state);

        const teammateNameDisplaySetting = getTeammateNameDisplaySetting(state);
        const groups = getAllAssociatedGroupsForReference(state, true);

        return {
            profilesNotInCurrentChannel,
            profilesInCurrentChannel,
            profilesNotInCurrentTeam,
            membersInTeam,
            teammateNameDisplaySetting,
            profilesFromRecentDMs,
            userStatuses,
            canInviteGuests,
            canAddUsers,
            emailInvitationsEnabled,
            groups,
            isGroupsEnabled,
        };
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators({
            addUsersToChannel,
            getProfilesNotInChannel,
            getProfilesInChannel,
            getTeamStats,
            loadStatusesForProfilesList,
            searchProfiles,
            closeModal,
            searchAssociatedGroupsForReference,
            getTeamMembersByIds,
        }, dispatch),
    };
}

export default connect(makeMapStateToProps, mapDispatchToProps)(ChannelInviteModal);
