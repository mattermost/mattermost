// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelCategory} from '@mattermost/types/channel_categories';
import {CategorySorting} from '@mattermost/types/channel_categories';
import type {Channel} from '@mattermost/types/channels';
import type {RelationOneToOne} from '@mattermost/types/utilities';

import {General} from 'mattermost-redux/constants';
import Permissions from 'mattermost-redux/constants/permissions';
import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {
    getSpaceIdsInSidebar,
    makeGetCategoriesForTeam,
    makeGetNonManagedCategoriesForTeam,
    makeGetChannelsByCategory,
    makeGetChannelIdsForCategory,
} from 'mattermost-redux/selectors/entities/channel_categories';
import {
    getAllChannels,
    getChannel,
    getCurrentChannelId,
    getMyChannelMemberships,
    getUnreadChannelIds,
    sortUnreadChannels,
} from 'mattermost-redux/selectors/entities/channels';
import {shouldShowUnreadsCategory, isCollapsedThreadsEnabled, getBool} from 'mattermost-redux/selectors/entities/preferences';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {getMySpaceChildrenBySpaceId, getSpaceSummariesById} from 'mattermost-redux/selectors/entities/spaces';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';
import {memoizeResult} from 'mattermost-redux/utils/helpers';

import {filterChannelIdsForSection, getBoardChannelIds, getProductRailFilter} from 'selectors/views/product_rail';
import {areSidebarItemsEqual, buildSidebarItems, getChannelIdsOfSidebarItems} from 'selectors/views/sidebar_items';
import type {SidebarItem} from 'selectors/views/sidebar_items';
import {getSidebarSpaceGroups, getSpacesSectionCollapsed, getVisibleSpaceGroups} from 'selectors/views/space_sidebar';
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

// The ids of the spaces that have a row in the sidebar and of their channels. The Unreads category leaves them where
// they are: a space and its channels are kept together, and a channel under its space is not also listed elsewhere.
export const getChannelIdsKeptOutOfUnreadsCategory: (state: GlobalState) => Set<string> = (() => {
    const emptySet = new Set<string>();
    let lastResult = emptySet;

    const select = createSelector(
        'getChannelIdsKeptOutOfUnreadsCategory',
        getAllChannels,
        getSpaceIdsInSidebar,
        (allChannels, spaceIdsInSidebar) => {
            const spaceIds = Object.keys(spaceIdsInSidebar);
            if (spaceIds.length === 0) {
                return emptySet;
            }

            const ids = new Set<string>(spaceIds);
            for (const channel of Object.values(allChannels)) {
                if (channel.space_id && spaceIdsInSidebar[channel.space_id]) {
                    ids.add(channel.id);
                }
            }
            return ids;
        },
    );

    return (state: GlobalState) => {
        const result = select(state);
        if (result !== lastResult && (result.size !== lastResult.size || [...result].some((id) => !lastResult.has(id)))) {
            lastResult = result;
        }
        return lastResult;
    };
})();

type SidebarItemsContext = Omit<Parameters<typeof buildSidebarItems>[0], 'categoryChannelIds' | 'sortedChannelIds'>;

const getSidebarItemsContext: (state: GlobalState) => SidebarItemsContext = createSelector(
    'getSidebarItemsContext',
    getAllChannels,
    getSpaceSummariesById,
    getSpaceIdsInSidebar,
    getMySpaceChildrenBySpaceId,
    getProductRailFilter,
    getBoardChannelIds,
    getUnreadChannelIdsSet,
    (state: GlobalState) => shouldShowUnreadsCategory(state),
    getChannelIdsKeptOutOfUnreadsCategory,
    getCurrentChannelId,
    shouldCollapseCategoryWithUnreads,
    (
        channels,
        summariesById,
        spaceIdsInSidebar,
        childrenBySpaceId,
        railFilter,
        boardChannelIds,
        unreadChannelIds,
        showUnreadsCategory,
        keptOutOfUnreads,
        currentChannelId,
        collapseCategoryWithUnreads,
    ) => ({
        channels,
        summariesById,
        spaceIdsInSidebar,
        childrenBySpaceId,
        railFilter,
        boardChannelIds,
        unreadChannelIds,
        showUnreadsCategory,
        keptOutOfUnreads,
        currentChannelId,
        collapseCategoryWithUnreads,
    }),
);

// Returns a selector that, given a category, returns the rows the sidebar shows for it, top to bottom, in a flat list:
// channels, spaces with the channels under them, and headers over the channels of a space the user is not in. See
// buildSidebarItems for how they are laid out. Every row is returned, including those a collapsed category hides: the
// row's visibleWhenCollapsed says whether it stays. The list does not include unread channels when the Unreads
// category is enabled, except the spaces and channels of spaces that the Unreads category leaves alone.
//
// The index @hello-pangea/dnd reports for a drop in the category is an index in this list. resolveSidebarDrop turns it
// into a move.
export function makeGetSidebarItemsForCategory(): (state: GlobalState, category: ChannelCategory) => SidebarItem[] {
    const getSortedChannelIds = makeGetChannelIdsForCategory({keepSpaceChannels: true});
    let lastItems: SidebarItem[] = [];

    const select = createSelector(
        'makeGetSidebarItemsForCategory',
        (_: GlobalState, category: ChannelCategory) => category.channel_ids,
        getSortedChannelIds,
        getSidebarItemsContext,
        (categoryChannelIds, sortedChannelIds, context) => {
            const items = buildSidebarItems({...context, categoryChannelIds, sortedChannelIds});
            if (areSidebarItemsEqual(items, lastItems)) {
                return lastItems;
            }

            lastItems = items;
            return items;
        },
    );

    return select;
}

// The rows of every category of the current team, by category id. A category's list is the same array until its rows
// change.
export const getSidebarItemsByCategoryForCurrentTeam: (state: GlobalState) => RelationOneToOne<ChannelCategory, SidebarItem[]> = (() => {
    const selectors = new Map<string, ReturnType<typeof makeGetSidebarItemsForCategory>>();
    let lastResult: RelationOneToOne<ChannelCategory, SidebarItem[]> = {};

    return (state: GlobalState) => {
        const categories = getCategoriesForCurrentTeam(state);

        const categoryIds = new Set(categories.map((category) => category.id));
        for (const categoryId of selectors.keys()) {
            if (!categoryIds.has(categoryId)) {
                selectors.delete(categoryId);
            }
        }

        const result: RelationOneToOne<ChannelCategory, SidebarItem[]> = {};
        let unchanged = Object.keys(lastResult).length === categories.length;
        for (const category of categories) {
            let selector = selectors.get(category.id);
            if (!selector) {
                selector = makeGetSidebarItemsForCategory();
                selectors.set(category.id, selector);
            }

            result[category.id] = selector(state, category);
            unchanged = unchanged && lastResult[category.id] === result[category.id];
        }

        if (!unchanged) {
            lastResult = result;
        }
        return lastResult;
    };
})();

// getChannelsInCategoryOrder returns an array of channels on the current team that are currently visible in the sidebar.
// Channels are returned in the same order as in the sidebar: a space is followed by its channels, and the header over
// the channels of a space the user is not in is not a channel. Channels in the Unreads category are not included,
// except those of a space, which the Unreads category leaves alone.
export const getChannelsInCategoryOrder = (() => {
    return createSelector(
        'getChannelsInCategoryOrder',
        getCategoriesForCurrentTeam,
        getSidebarItemsByCategoryForCurrentTeam,
        getAllChannels,
        (categories, itemsByCategory, allChannels) => {
            return categories.flatMap((category) => {
                const items = itemsByCategory[category.id] ?? [];
                const visibleItems = category.collapsed ? items.filter((item) => item.visibleWhenCollapsed) : items;

                return getChannelIdsOfSidebarItems(visibleItems).
                    map((id) => allChannels[id]).
                    filter((channel) => Boolean(channel));
            });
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
        getChannelIdsKeptOutOfUnreadsCategory,
        (allChannels, unreadChannelIds, currentChannelId, unreadFilterEnabled, railSection, boardChannelIds, keptOutOfUnreads) => {
            const unreadChannels: Channel[] = [];

            for (const channelId of unreadChannelIds) {
                const channel = allChannels[channelId];

                if (channel) {
                    // The unreads category leaves spaces and their channels under the space. The unread filter,
                    // which replaces the whole sidebar with a flat list, includes them.
                    if (!unreadFilterEnabled && keptOutOfUnreads.has(channel.id)) {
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
        getChannelIdsKeptOutOfUnreadsCategory,
        (allChannelIds, unreadChannelIdsSet, showUnreadsCategory, railSection, boardChannelIds, keptOutOfUnreads) => {
            const channelIds = filterChannelIdsForSection(allChannelIds, railSection, boardChannelIds);

            if (!showUnreadsCategory) {
                return channelIds;
            }

            const filtered = channelIds.filter((id) => !unreadChannelIdsSet.has(id) || keptOutOfUnreads.has(id));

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
        getChannelIdsKeptOutOfUnreadsCategory,
        (allChannelIds, unreadChannelIdsSet, showUnreadsCategory, railSection, boardChannelIds, keptOutOfUnreads) => {
            const channelIds = filterChannelIdsForSection(allChannelIds, railSection, boardChannelIds);

            // With the Unreads category on, the unread channels are listed there, except those it leaves in place.
            const filtered = channelIds.filter((id) => unreadChannelIdsSet.has(id) && (!showUnreadsCategory || keptOutOfUnreads.has(id)));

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
    getSidebarItemsByCategoryForCurrentTeam,
    getProductRailFilter,
    (categories, channelsByCategory, itemsByCategory, railFilter) => {
        if (!railFilter) {
            return emptyCategoryIds;
        }

        const hidden = new Set<string>();
        for (const category of categories) {
            const channelCount = (channelsByCategory[category.id] ?? []).length;
            const shownCount = (itemsByCategory[category.id] ?? []).length;

            if (shownCount === 0 && (railFilter === 'boards' || channelCount > 0)) {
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

// Whether the user may change the space membership of the channel, which is what adding a channel to a space or taking it
// out takes of the channel and, for adding, of the space too (the server decides it in checkSpaceChildPermission): to
// manage its properties. Only open and private channels can be managed, so a direct message, or a channel that is not
// known, can't.
export function canManageSpaceMembership(state: GlobalState, channelId: string): boolean {
    const channel = getChannel(state, channelId);
    const summary = getSpaceSummariesById(state)[channelId];

    const type = channel?.type ?? summary?.type;
    const teamId = channel?.team_id ?? summary?.team_id;

    let permission;
    if (type === General.OPEN_CHANNEL) {
        permission = Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES;
    } else if (type === General.PRIVATE_CHANNEL) {
        permission = Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES;
    } else {
        return false;
    }

    return haveIChannelPermission(state, teamId, channelId, permission);
}
