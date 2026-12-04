// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelCategory} from '@mattermost/types/channel_categories';
import {CategorySorting} from '@mattermost/types/channel_categories';
import type {Channel} from '@mattermost/types/channels';
import type {RelationOneToOne} from '@mattermost/types/utilities';

import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {
    makeGetCategoriesForTeam,
    makeGetNonManagedCategoriesForTeam,
    makeGetChannelsByCategory,
    makeGetChannelIdsForCategory,
} from 'mattermost-redux/selectors/entities/channel_categories';
import {
    getAllChannels,
    getCurrentChannelId,
    getMyChannelMemberships,
    getUnreadChannelIds,
    sortUnreadChannels,
} from 'mattermost-redux/selectors/entities/channels';
import {shouldShowUnreadsCategory, isCollapsedThreadsEnabled, getBool} from 'mattermost-redux/selectors/entities/preferences';
import {getSpaceSummariesById, isChannelInSpacesSection} from 'mattermost-redux/selectors/entities/spaces';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';
import {memoizeResult} from 'mattermost-redux/utils/helpers';

import {filterChannelIdsForSection, getBoardChannelIds, getProductRailFilter} from 'selectors/views/product_rail';
import {getSidebarSpaceGroups, getSpaceChannelsInOrder, getSpacesSectionCollapsed, getVisibleSpaceGroups} from 'selectors/views/space_sidebar';
import type {VisibleSpaceGroup} from 'selectors/views/space_sidebar';

import {Preferences} from 'utils/constants';

import type {DraggingState, GlobalState} from 'types/store';

export function isUnreadFilterEnabled(state: GlobalState): boolean {
    return state.views.channelSidebar.unreadFilterEnabled && !shouldShowUnreadsCategory(state);
}

// When enabled, collapsing a category hides its unread channels too. Only the current channel stays visible.
export function shouldCollapseCategoryWithUnreads(state: GlobalState): boolean {
    return getBool(
        state,
        Preferences.CATEGORY_DISPLAY_SETTINGS,
        Preferences.COLLAPSE_CATEGORY_WITH_UNREADS,
        Preferences.COLLAPSE_CATEGORY_WITH_UNREADS_DEFAULT === 'true',
    );
}

export const getCategoriesForCurrentTeam: (state: GlobalState) => ChannelCategory[] = (() => {
    const getCategoriesForTeam = makeGetCategoriesForTeam();

    return memoizeResult((state: GlobalState) => {
        const currentTeamId = getCurrentTeamId(state);
        return getCategoriesForTeam(state, currentTeamId);
    });
})();

export const getNonManagedCategoriesForCurrentTeam: (state: GlobalState) => ChannelCategory[] = (() => {
    const getNonManagedCategoriesForTeam = makeGetNonManagedCategoriesForTeam();

    return memoizeResult((state: GlobalState) => {
        const currentTeamId = getCurrentTeamId(state);
        return getNonManagedCategoriesForTeam(state, currentTeamId);
    });
})();

export const getAutoSortedCategoryIds: (state: GlobalState) => Set<string> = (() => createSelector(
    'getAutoSortedCategoryIds',
    (state: GlobalState) => getCategoriesForCurrentTeam(state),
    (categories) => {
        return new Set(categories.filter((category) =>
            category.sorting === CategorySorting.Alphabetical ||
            category.sorting === CategorySorting.Recency).map((category) => category.id));
    },
))();

export const getChannelsByCategoryForCurrentTeam: (state: GlobalState) => RelationOneToOne<ChannelCategory, Channel[]> = (() => {
    const getChannelsByCategory = makeGetChannelsByCategory();

    return memoizeResult((state: GlobalState) => {
        const currentTeamId = getCurrentTeamId(state);
        return getChannelsByCategory(state, currentTeamId);
    });
})();

const getUnreadChannelIdsSet = createSelector(
    'getUnreadChannelIdsSet',
    (state: GlobalState) => getUnreadChannelIds(state, state.views.channel.lastUnreadChannel),
    (unreadChannelIds) => {
        return new Set(unreadChannelIds);
    },
);

// getVisibleSpaceGroupsForCurrentTeam returns the spaces in the Spaces section of the sidebar, each with the channels
// of it that are visible given whether the section is collapsed.
export const getVisibleSpaceGroupsForCurrentTeam: (state: GlobalState) => VisibleSpaceGroup[] = createSelector(
    'getVisibleSpaceGroupsForCurrentTeam',
    getSidebarSpaceGroups,
    getSpacesSectionCollapsed,
    getCurrentChannelId,
    getUnreadChannelIdsSet,
    shouldCollapseCategoryWithUnreads,
    getVisibleSpaceGroups,
);

// getChannelsInCategoryOrder returns an array of channels on the current team that are currently visible in the sidebar.
// Channels are returned in the same order as in the sidebar, starting with the Spaces section. Channels in the Unreads
// category are not included. Channels in a space are never moved to the Unreads category, so the Spaces section keeps
// them together.
export const getChannelsInCategoryOrder = (() => {
    return createSelector(
        'getChannelsInCategoryOrder',
        getCategoriesForCurrentTeam,
        getChannelsByCategoryForCurrentTeam,
        getCurrentChannelId,
        getUnreadChannelIdsSet,
        shouldShowUnreadsCategory,
        getProductRailFilter,
        getBoardChannelIds,
        shouldCollapseCategoryWithUnreads,
        getVisibleSpaceGroupsForCurrentTeam,
        (categories, channelsByCategory, currentChannelId, unreadChannelIds, showUnreadsCategory, railSection, boardChannelIds, collapseCategoryWithUnreads, visibleSpaceGroups) => {
            const channelsInCategories = categories.map((category) => {
                const channels = channelsByCategory[category.id];

                return channels.filter((channel: Channel) => {
                    if (railSection && boardChannelIds.has(channel.id) !== (railSection === 'boards')) {
                        return false;
                    }

                    const isUnread = unreadChannelIds.has(channel.id);

                    if (showUnreadsCategory) {
                        // Filter out channels that have been moved to the Unreads category
                        if (isUnread) {
                            return false;
                        }
                    }

                    if (category.collapsed) {
                        // Filter out channels that would be hidden by a collapsed category
                        if (currentChannelId !== channel.id && (collapseCategoryWithUnreads || !isUnread)) {
                            return false;
                        }
                    }

                    return true;
                });
            }).flat();

            if (visibleSpaceGroups.length === 0) {
                return channelsInCategories;
            }

            return [...getSpaceChannelsInOrder(visibleSpaceGroups), ...channelsInCategories];
        },
    );
})();

// getUnreadChannels returns an array of all unread channels on the current team for display with the unread filter
// enabled. Channels are sorted by recency with channels containing a mention grouped first.
export const getUnreadChannels = (() => {
    const getUnsortedUnreadChannels = createSelector(
        'getUnreadChannels',
        getAllChannels,
        getUnreadChannelIdsSet,
        getCurrentChannelId,
        isUnreadFilterEnabled,
        getProductRailFilter,
        getBoardChannelIds,
        getSpaceSummariesById,
        (allChannels, unreadChannelIds, currentChannelId, unreadFilterEnabled, railSection, boardChannelIds, spaceSummariesById) => {
            const unreadChannels: Channel[] = [];

            for (const channelId of unreadChannelIds) {
                const channel = allChannels[channelId];

                if (channel) {
                    // The unreads category leaves spaces and their channels in the Spaces section. The unread filter,
                    // which replaces the whole sidebar with a flat list, includes them.
                    if (!unreadFilterEnabled && isChannelInSpacesSection(channel, spaceSummariesById)) {
                        continue;
                    }

                    // Only include channels in the product rail's current section
                    if (railSection && boardChannelIds.has(channel.id) !== (railSection === 'boards')) {
                        continue;
                    }

                    // Only include an archived channel if it's the current channel
                    if (channel.delete_at > 0 && channel.id !== currentChannelId) {
                        continue;
                    }

                    unreadChannels.push(channel);
                }
            }

            // This selector is used for both the unread filter and the unreads category which treat the current
            // channel differently
            if (unreadFilterEnabled) {
                // The current channel is already in unreadChannels if it was previously unread but we need to add it
                // if it wasn't previously unread
                if (currentChannelId && unreadChannels.findIndex((channel) => channel.id === currentChannelId) === -1) {
                    // ...as long as it belongs in the product rail's current section
                    const inRailSection = !railSection || boardChannelIds.has(currentChannelId) === (railSection === 'boards');
                    if (allChannels[currentChannelId] && inRailSection) {
                        unreadChannels.push(allChannels[currentChannelId]);
                    }
                }
            }

            return unreadChannels;
        },
    );

    const sortChannels = createSelector(
        'sortChannels',
        (_: GlobalState, channels: Channel[]) => channels,
        getMyChannelMemberships,
        (state: GlobalState) => state.views.channel.lastUnreadChannel,
        isCollapsedThreadsEnabled,
        (channels, myMembers, lastUnreadChannel, crtEnabled) => {
            return sortUnreadChannels(channels, myMembers, lastUnreadChannel, crtEnabled);
        },
    );

    return (state: GlobalState) => {
        const channels = getUnsortedUnreadChannels(state);
        return sortChannels(state, channels);
    };
})();

// WARNING: below functions are used in getDisplayedChannels only. Do not use it elsewhere.
function concatChannels(channelsA: Channel[], channelsB: Channel[]) {
    return [...channelsA, ...channelsB];
}
const memoizedConcatChannels = memoizeResult(concatChannels);

// Returns an array of channels in the order that they currently appear in the sidebar. Channels are filtered out if they
// are hidden such as by a collapsed category or the unread filter.
export const getDisplayedChannels = createSelector(
    'getDisplayedChannels',
    isUnreadFilterEnabled,
    getUnreadChannels,
    shouldShowUnreadsCategory,
    getChannelsInCategoryOrder,
    (unreadFilterEnabled, unreadChannels, showUnreadsCategory, channelsInCategoryOrder) => {
        if (unreadFilterEnabled) {
            return unreadChannels;
        }

        if (showUnreadsCategory) {
            return memoizedConcatChannels(unreadChannels, channelsInCategoryOrder);
        }

        return channelsInCategoryOrder;
    },
);

// Returns a selector that, given a category, returns the ids of channels visible in that category. The returned channels do not
// include unread channels when the Unreads category is enabled.
export function makeGetFilteredChannelIdsForCategory(): (state: GlobalState, category: ChannelCategory) => string[] {
    const getChannelIdsForCategory = makeGetChannelIdsForCategory();

    return createSelector(
        'makeGetFilteredChannelIdsForCategory',
        getChannelIdsForCategory,
        getUnreadChannelIdsSet,
        (state: GlobalState) => shouldShowUnreadsCategory(state),
        getProductRailFilter,
        getBoardChannelIds,
        (allChannelIds, unreadChannelIdsSet, showUnreadsCategory, railSection, boardChannelIds) => {
            const channelIds = filterChannelIdsForSection(allChannelIds, railSection, boardChannelIds);

            if (!showUnreadsCategory) {
                return channelIds;
            }

            const filtered = channelIds.filter((id) => !unreadChannelIdsSet.has(id));

            return filtered.length === channelIds.length ? channelIds : filtered;
        },
    );
}

// Returns a selector that, given a category, returns the ids of channels visible in that category. The returned channels do not
// include unread channels when the Unreads category is enabled.
export function makeGetUnreadIdsForCategory(): (state: GlobalState, category: ChannelCategory) => string[] {
    const getChannelIdsForCategory = makeGetChannelIdsForCategory();
    const emptyList: string[] = [];

    return createSelector(
        'makeGetFilteredChannelIdsForCategory',
        getChannelIdsForCategory,
        getUnreadChannelIdsSet,
        (state: GlobalState) => shouldShowUnreadsCategory(state),
        getProductRailFilter,
        getBoardChannelIds,
        (allChannelIds, unreadChannelIdsSet, showUnreadsCategory, railSection, boardChannelIds) => {
            if (showUnreadsCategory) {
                return emptyList;
            }

            const channelIds = filterChannelIdsForSection(allChannelIds, railSection, boardChannelIds);

            const filtered = channelIds.filter((id) => unreadChannelIdsSet.has(id));

            if (filtered.length === 0) {
                return emptyList;
            }

            return filtered.length === channelIds.length ? channelIds : filtered;
        },
    );
}

const emptyCategoryIds = new Set<string>();

// The ids of the current team's categories that the product rail's Channels or Boards section
// leaves with nothing to show, which the sidebar hides: in Boards, any category without boards;
// in Channels, one holding only boards. The sidebar list and each category read this one answer,
// so the list can number the categories it shows without gaps for dragging.
export const getCategoryIdsHiddenByProductRail: (state: GlobalState) => Set<string> = createSelector(
    'getCategoryIdsHiddenByProductRail',
    getCategoriesForCurrentTeam,
    getChannelsByCategoryForCurrentTeam,
    getUnreadChannelIdsSet,
    shouldShowUnreadsCategory,
    getProductRailFilter,
    getBoardChannelIds,
    (categories, channelsByCategory, unreadChannelIds, showUnreadsCategory, railFilter, boardChannelIds) => {
        if (!railFilter) {
            return emptyCategoryIds;
        }

        const hidden = new Set<string>();
        for (const category of categories) {
            const channelIds = (channelsByCategory[category.id] ?? []).map((channel) => channel.id);
            const shown = filterChannelIdsForSection(channelIds, railFilter, boardChannelIds).
                filter((id) => !showUnreadsCategory || !unreadChannelIds.has(id));

            if (shown.length === 0 && (railFilter === 'boards' || channelIds.length > 0)) {
                hidden.add(category.id);
            }
        }
        return hidden;
    },
);

export function getDraggingState(state: GlobalState): DraggingState {
    return state.views.channelSidebar.draggingState;
}

export function isChannelSelected(state: GlobalState, channelId: string): boolean {
    return state.views.channelSidebar.multiSelectedChannelIds.indexOf(channelId) !== -1;
}
