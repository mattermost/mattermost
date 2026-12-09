// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getChannelMessageCounts, getMyChannelMemberships} from 'mattermost-redux/selectors/entities/channels';
import {isCollapsedThreadsEnabled} from 'mattermost-redux/selectors/entities/preferences';
import {calculateUnreadCount} from 'mattermost-redux/utils/channel_utils';

import type {GlobalState} from 'types/store';

export type SpaceUnreadState = {
    showUnread: boolean;
    mentions: number;
    hasUrgent: boolean;
};

// getSpaceUnreadState sums up what is unread in a space and the channels the user has in it, so one row can stand for all of them.
export function getSpaceUnreadState(state: GlobalState, channelIds: string[]): SpaceUnreadState {
    const messageCounts = getChannelMessageCounts(state);
    const myMembers = getMyChannelMemberships(state);
    const collapsedThreads = isCollapsedThreadsEnabled(state);

    const result: SpaceUnreadState = {showUnread: false, mentions: 0, hasUrgent: false};
    for (const channelId of channelIds) {
        const unread = calculateUnreadCount(messageCounts[channelId], myMembers[channelId], collapsedThreads);
        result.showUnread ||= unread.showUnread;
        result.mentions += unread.mentions;
        result.hasUrgent ||= unread.hasUrgent && unread.mentions > 0;
    }
    return result;
}
