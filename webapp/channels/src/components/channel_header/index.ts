// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ConnectedProps} from 'react-redux';
import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {
    updateChannelNotifyProps,
} from 'mattermost-redux/actions/channels';
import {getCustomEmojisInText} from 'mattermost-redux/actions/emojis';
import {fetchChannelRemotes} from 'mattermost-redux/actions/shared_channels';
import {General} from 'mattermost-redux/constants';
import {
    canManageChannelJoinRequests,
    getCurrentChannel,
    getMyCurrentChannelMembership,
    isCurrentChannelMuted,
    getCurrentChannelStats,
    isMyChannelAutotranslated,
    getPendingJoinRequestsCount,
} from 'mattermost-redux/selectors/entities/channels';
import {getConfig} from 'mattermost-redux/selectors/entities/general';
import {getRemoteNamesForChannel} from 'mattermost-redux/selectors/entities/shared_channels';
import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';
import {
    displayLastActiveLabel,
    getCurrentUser,
    getLastActiveTimestampUnits,
    getLastActivityForUserId,
    getUser,
    makeGetProfilesInChannel,
} from 'mattermost-redux/selectors/entities/users';
import {getUserIdFromChannelName} from 'mattermost-redux/utils/channel_utils';

import {openModal} from 'actions/views/modals';
import {
    showPinnedPosts,
    showChannelFiles,
    closeRightHandSide,
    showChannelMembers,
} from 'actions/views/rhs';
import {getRhsState} from 'selectors/rhs';
import {getChannelMembersModalOverride} from 'selectors/channel_members_modal_override';
import {makeGetCustomStatus, isCustomStatusEnabled, isCustomStatusExpired} from 'selectors/views/custom_status';

import {getChannelKind} from 'utils/channel_kind';
import {canSearchFiles} from 'utils/file_utils';

import type {GlobalState} from 'types/store';

import ChannelHeader from './channel_header';

function makeMapStateToProps() {
    const doGetProfilesInChannel = makeGetProfilesInChannel();
    const getCustomStatus = makeGetCustomStatus();
    let timestampUnits: string[] = [];

    return function mapStateToProps(state: GlobalState) {
        const channel = getCurrentChannel(state);
        const user = getCurrentUser(state);
        const config = getConfig(state);
        let dmUser;
        let gmMembers;
        let customStatus;
        let lastActivityTimestamp;
        let remoteNames: string[] = [];

        if (channel && channel.type === General.DM_CHANNEL) {
            const dmUserId = getUserIdFromChannelName(user.id, channel.name);
            dmUser = getUser(state, dmUserId);
            customStatus = dmUser && getCustomStatus(state, dmUser.id);
            lastActivityTimestamp = dmUser && getLastActivityForUserId(state, dmUser.id);
        } else if (channel && channel.type === General.GM_CHANNEL) {
            gmMembers = doGetProfilesInChannel(state, channel.id);
        }

        if (channel?.shared) {
            remoteNames = getRemoteNamesForChannel(state, channel.id);
        }

        const stats = getCurrentChannelStats(state);

        let isLastActiveEnabled = false;
        if (dmUser) {
            isLastActiveEnabled = displayLastActiveLabel(state, dmUser.id);
            timestampUnits = getLastActiveTimestampUnits(state, dmUser.id);
        }

        const canManageJoinRequests = canManageChannelJoinRequests(state, channel);
        const hasPendingJoinRequests = Boolean(
            canManageJoinRequests &&
            channel &&
            getPendingJoinRequestsCount(state, channel.id) > 0,
        );

        return {
            team: getCurrentTeam(state),
            channel,
            channelMember: getMyCurrentChannelMembership(state),
            channelMembersOverride: channel ? getChannelMembersModalOverride(state, channel.type) : undefined,
            memberCount: stats?.member_count || 0,
            currentUser: user,
            dmUser,
            gmMembers,
            remoteNames,
            rhsState: getRhsState(state),
            isChannelMuted: isCurrentChannelMuted(state),
            hasGuests: stats ? stats.guest_count > 0 : false,
            pinnedPostsCount: stats?.pinnedpost_count || 0,
            customStatus,
            isCustomStatusEnabled: isCustomStatusEnabled(state),
            isCustomStatusExpired: isCustomStatusExpired(state, customStatus),
            lastActivityTimestamp,
            canSearchFiles: canSearchFiles(config),
            isLastActiveEnabled,
            timestampUnits,
            hideGuestTags: config.HideGuestTags === 'true',
            isChannelAutotranslated: channel ? isMyChannelAutotranslated(state, channel.id) : false,
            hasPendingJoinRequests,
            channelKind: getChannelKind(state, channel),
        };
    };
}

const mapDispatchToProps = (dispatch: Dispatch) => ({
    actions: bindActionCreators({
        showPinnedPosts,
        showChannelFiles,
        closeRightHandSide,
        getCustomEmojisInText,
        updateChannelNotifyProps,
        showChannelMembers,
        fetchChannelRemotes,
        openModal,
    }, dispatch),
});

const connector = connect(makeMapStateToProps, mapDispatchToProps);

export type PropsFromRedux = ConnectedProps<typeof connector>;

export default connector(ChannelHeader);
