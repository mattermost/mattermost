// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {favoriteChannel, unfavoriteChannel} from 'mattermost-redux/actions/channels';
import {getTotalUsersStats} from 'mattermost-redux/actions/users';
import {isChannelInManagedCategory} from 'mattermost-redux/selectors/entities/channel_categories';
import {getCurrentChannel, getDirectTeammate, getMyCurrentChannelMembership, isCurrentChannelFavorite} from 'mattermost-redux/selectors/entities/channels';
import {getConfig} from 'mattermost-redux/selectors/entities/general';
import {get} from 'mattermost-redux/selectors/entities/preferences';
import {canWriteDmGm} from 'mattermost-redux/selectors/entities/render_permissions';
import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUser, getProfilesInCurrentChannel, getCurrentUserId, getUser, getTotalUsersStats as getTotalUsersStatsSelector} from 'mattermost-redux/selectors/entities/users';

import {getCurrentLocale} from 'selectors/i18n';
import {getIsMobileView} from 'selectors/views/browser';

import {getChannelKind} from 'utils/channel_kind';
import {Preferences} from 'utils/constants';
import {getDisplayNameByUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import ChannelIntroMessage from './channel_intro_message';

function mapStateToProps(state: GlobalState) {
    const config = getConfig(state);
    const enableUserCreation = config.EnableUserCreation === 'true';
    const isReadOnly = false;
    const team = getCurrentTeam(state);
    const channel = getCurrentChannel(state);
    const channelMember = getMyCurrentChannelMembership(state);
    const teammate = channel ? getDirectTeammate(state, channel.id) : undefined;
    const currentUser = getCurrentUser(state);
    const creator = channel ? getUser(state, channel.creator_id) : undefined;

    const usersLimit = 10;

    const stats = getTotalUsersStatsSelector(state) || {total_users_count: 0};

    return {
        currentUserId: getCurrentUserId(state),
        channel,
        fullWidth: get(state, Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.CHANNEL_DISPLAY_MODE, Preferences.CHANNEL_DISPLAY_MODE_DEFAULT) === Preferences.CHANNEL_DISPLAY_MODE_FULL_SCREEN,
        locale: getCurrentLocale(state),
        channelProfiles: getProfilesInCurrentChannel(state),
        enableUserCreation,
        isReadOnly,
        isFavorite: isCurrentChannelFavorite(state),
        isInManagedCategory: channel ? isChannelInManagedCategory(state, channel.id) : false,
        teamIsGroupConstrained: Boolean(team?.group_constrained),
        creatorName: getDisplayNameByUser(state, creator),
        teammate,
        teammateName: getDisplayNameByUser(state, teammate),
        currentUser,
        stats,
        usersLimit,
        channelMember,
        isMobileView: getIsMobileView(state),
        channelKind: getChannelKind(state, channel),
        canEditConversationHeader: canWriteDmGm(state, channel?.id),
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators({
            getTotalUsersStats,
            favoriteChannel,
            unfavoriteChannel,
        }, dispatch),
    };
}

export default connect(mapStateToProps, mapDispatchToProps)(ChannelIntroMessage);
