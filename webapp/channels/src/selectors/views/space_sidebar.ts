// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {SpaceSummary} from '@mattermost/types/spaces';

import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {getAllChannels, getChannelMessageCounts, getMyChannelMemberships} from 'mattermost-redux/selectors/entities/channels';
import {getBool, isCollapsedThreadsEnabled} from 'mattermost-redux/selectors/entities/preferences';
import {getLocaleForSorting, getMySpaceChildrenBySpaceId, getSpacesForCurrentTeam} from 'mattermost-redux/selectors/entities/spaces';
import {calculateUnreadCount} from 'mattermost-redux/utils/channel_utils';

import {filterChannelIdsForSection, getBoardChannelIds, getProductRailFilter} from 'selectors/views/product_rail';

import {Preferences} from 'utils/constants';

import type {GlobalState} from 'types/store';

export type SidebarSpaceGroup = {
    space: SpaceSummary;

    // False when the user is only in some of the space's channels. Such a space still heads those channels,
    // but the user can't open it.
    isMember: boolean;

    // The space's own channel, once it's loaded. Only members have it.
    channel?: Channel;
    children: Channel[];
};

export type VisibleSpaceGroup = {
    group: SidebarSpaceGroup;
    showSpaceRow: boolean;
    visibleChildren: Channel[];
};

const emptyGroups: SidebarSpaceGroup[] = [];

export function getSpacesSectionCollapsed(state: GlobalState): boolean {
    return getBool(state, Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SPACES_SECTION_COLLAPSED, false);
}

// getSidebarSpaceGroups returns the spaces the sidebar shows on the current team, each with the user's channels in it.
// Spaces the user can see but isn't in, and has no channels in, are left out: they are for browsing, not the sidebar.
export const getSidebarSpaceGroups: (state: GlobalState) => SidebarSpaceGroup[] = createSelector(
    'getSidebarSpaceGroups',
    getSpacesForCurrentTeam,
    getMySpaceChildrenBySpaceId,
    getAllChannels,
    getMyChannelMemberships,
    getProductRailFilter,
    getBoardChannelIds,
    getLocaleForSorting,
    (spaces, childrenBySpace, allChannels, myMembers, railFilter, boardChannelIds, locale) => {
        if (spaces.length === 0) {
            return emptyGroups;
        }

        const groups: SidebarSpaceGroup[] = [];
        for (const space of spaces) {
            const isMember = space.is_member || Object.hasOwn(myMembers, space.id);
            const allChildren = childrenBySpace[space.id] ?? [];

            let children = allChildren;
            if (railFilter) {
                const ids = new Set(filterChannelIdsForSection(allChildren.map((child) => child.id), railFilter, boardChannelIds));
                children = allChildren.filter((child) => ids.has(child.id));
            }

            if (!isMember && children.length === 0) {
                continue;
            }

            if (railFilter === 'boards' && children.length === 0) {
                continue;
            }

            groups.push({
                space,
                isMember,
                channel: isMember ? allChannels[space.id] : undefined,
                children,
            });
        }

        return groups.sort((a, b) => a.space.display_name.localeCompare(b.space.display_name, locale, {numeric: true}));
    },
);

// getVisibleSpaceGroups applies the collapsed state of the Spaces section. Collapsing hides every row except the
// current channel and, unless the user chose to hide those too, unread ones. The sidebar's rows follow the same
// rules, so keyboard navigation moves through exactly what is on screen.
export function getVisibleSpaceGroups(
    groups: SidebarSpaceGroup[],
    collapsed: boolean,
    currentChannelId: string,
    unreadChannelIds: Set<string>,
    collapseCategoryWithUnreads: boolean,
): VisibleSpaceGroup[] {
    const isVisible = (channelId: string) => {
        if (!collapsed) {
            return true;
        }
        if (channelId === currentChannelId) {
            return true;
        }
        return !collapseCategoryWithUnreads && unreadChannelIds.has(channelId);
    };

    const visible: VisibleSpaceGroup[] = [];
    for (const group of groups) {
        const visibleChildren = group.children.filter((child) => isVisible(child.id));
        const showSpaceRow = visibleChildren.length > 0 || isVisible(group.space.id);

        if (showSpaceRow) {
            visible.push({group, showSpaceRow, visibleChildren});
        }
    }
    return visible;
}

// getSpaceChannelsInOrder lists the channels a user moves through, in the order the Spaces section shows them:
// each space, then its channels.
export function getSpaceChannelsInOrder(visibleGroups: VisibleSpaceGroup[]): Channel[] {
    const channels: Channel[] = [];
    for (const {group, visibleChildren} of visibleGroups) {
        if (group.isMember && group.channel) {
            channels.push(group.channel);
        }
        channels.push(...visibleChildren);
    }
    return channels;
}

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
