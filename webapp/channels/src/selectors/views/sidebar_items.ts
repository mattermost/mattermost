// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {SpaceSummary} from '@mattermost/types/spaces';

import type {ProductRailFilter} from 'selectors/views/product_rail';

// What one row of a sidebar category is:
// - 'channel': an ordinary channel, DM or GM.
// - 'space': the row of a space the user is a member of, followed by its channels. spaceId is the space's own id.
// - 'child': a channel under its space, whose row is either a 'space' or a 'spaceHeader'. depth is 1.
// - 'spaceHeader': a title that is not a channel, standing in for a space the user is not a member of above the
//   channels of it that the category holds. Its id is spaceHeader_<categoryId>_<spaceId>: the channels of a space can sit
//   in several categories, and every row of the sidebar needs an id of its own for drag and drop.
export type SidebarItemKind = 'channel' | 'space' | 'child' | 'spaceHeader';

export type SidebarItem = {
    id: string;
    kind: SidebarItemKind;
    spaceId?: string;
    depth: 0 | 1;

    // Whether the row still shows when its category is collapsed: the current channel and the unread ones, unless the
    // user chose to collapse those too. A space shows when it or any of its channels does, and a header when any of
    // its channels does.
    visibleWhenCollapsed: boolean;
};

export const SPACE_HEADER_ID_PREFIX = 'spaceHeader_';

export function getSpaceHeaderId(categoryId: string, spaceId: string): string {
    return `${SPACE_HEADER_ID_PREFIX}${categoryId}_${spaceId}`;
}

export type SidebarItemsParams = {
    categoryId: string;

    // The category's own channel ids: the channels that sit in it, as opposed to the ones shown under a space in it.
    categoryChannelIds: string[];

    // The category's channels in the order it sorts them, including the channels of spaces the sidebar shows under
    // their space. See makeGetChannelIdsForCategory's keepSpaceChannels.
    sortedChannelIds: string[];
    channels: Record<string, Channel>;
    summariesById: Record<string, SpaceSummary>;

    // The spaces that have a row in the sidebar.
    spaceIdsInSidebar: Record<string, true>;

    // The user's channels in each space on the current team, sorted by display name.
    childrenBySpaceId: Record<string, Channel[]>;
    railFilter: ProductRailFilter;
    boardChannelIds: Set<string>;
    unreadChannelIds: Set<string>;
    showUnreadsCategory: boolean;

    // The channels the Unreads category leaves in their category.
    keptOutOfUnreads: Set<string>;
    currentChannelId: string;
    collapseCategoryWithUnreads: boolean;
};

// buildSidebarItems lays out the rows of one category, top to bottom.
//
// A space the user is a member of is followed by its channels. Those the category holds come first, in the order the
// category sorts them (the order of channel_ids when it is sorted manually), which makes the order of a space's
// channels the user's own. Channels of the space that sit in another category come after, by display name; the
// category they sit in does not show them.
//
// The channels of a space the user is not a member of stay in their own categories, under a header placed where the
// first of them is, followed by the others in that category.
export function buildSidebarItems(params: SidebarItemsParams): SidebarItem[] {
    const {
        categoryId,
        categoryChannelIds,
        sortedChannelIds,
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
    } = params;

    const inRailSection = (id: string) => !railFilter || boardChannelIds.has(id) === (railFilter === 'boards');
    const movedToUnreads = (id: string) => showUnreadsCategory && unreadChannelIds.has(id) && !keptOutOfUnreads.has(id);
    const visibleWhenCollapsed = (id: string) => id === currentChannelId || (!collapseCategoryWithUnreads && unreadChannelIds.has(id));
    const isListed = (id: string) => inRailSection(id) && !movedToUnreads(id);

    const nestedInCategory: Record<string, string[]> = {};
    const headerGroups: Record<string, string[]> = {};

    for (const id of sortedChannelIds) {
        const channel = channels[id];
        const spaceId = channel?.space_id;
        if (!spaceId || summariesById[id]) {
            continue;
        }

        if (spaceIdsInSidebar[spaceId]) {
            (nestedInCategory[spaceId] ||= []).push(id);
        } else if (summariesById[spaceId]) {
            (headerGroups[spaceId] ||= []).push(id);
        }
    }

    const categoryIdSet = new Set(categoryChannelIds);
    const items: SidebarItem[] = [];
    const emittedHeaders = new Set<string>();

    for (const id of sortedChannelIds) {
        const channel = channels[id];
        const spaceId = channel?.space_id;
        const isSpaceRow = Boolean(summariesById[id]) && Boolean(spaceIdsInSidebar[id]);

        if (isSpaceRow) {
            const inCategory = nestedInCategory[id] ?? [];
            const elsewhere = (childrenBySpaceId[id] ?? []).
                map((child) => child.id).
                filter((childId) => !categoryIdSet.has(childId));
            const childIds = [...inCategory, ...elsewhere].filter(isListed);

            if (!inRailSection(id) && childIds.length === 0) {
                continue;
            }

            items.push({
                id,
                kind: 'space',
                spaceId: id,
                depth: 0,
                visibleWhenCollapsed: visibleWhenCollapsed(id) || childIds.some(visibleWhenCollapsed),
            });
            for (const childId of childIds) {
                items.push({id: childId, kind: 'child', spaceId: id, depth: 1, visibleWhenCollapsed: visibleWhenCollapsed(childId)});
            }
            continue;
        }

        if (spaceId && !summariesById[id]) {
            if (spaceIdsInSidebar[spaceId]) {
                // Shown under its space, which is in this category or in another one.
                continue;
            }

            const group = headerGroups[spaceId];
            if (group) {
                if (emittedHeaders.has(spaceId)) {
                    continue;
                }
                emittedHeaders.add(spaceId);

                const listed = group.filter(isListed);
                if (listed.length === 0) {
                    continue;
                }

                items.push({
                    id: getSpaceHeaderId(categoryId, spaceId),
                    kind: 'spaceHeader',
                    spaceId,
                    depth: 0,
                    visibleWhenCollapsed: listed.some(visibleWhenCollapsed),
                });
                for (const childId of listed) {
                    items.push({id: childId, kind: 'child', spaceId, depth: 1, visibleWhenCollapsed: visibleWhenCollapsed(childId)});
                }
                continue;
            }
        }

        if (isListed(id)) {
            items.push({id, kind: 'channel', depth: 0, visibleWhenCollapsed: visibleWhenCollapsed(id)});
        }
    }

    return items;
}

export function areSidebarItemsEqual(a: SidebarItem[], b: SidebarItem[]): boolean {
    if (a === b) {
        return true;
    }
    if (a.length !== b.length) {
        return false;
    }
    return a.every((item, index) => {
        const other = b[index];
        return item.id === other.id &&
            item.kind === other.kind &&
            item.spaceId === other.spaceId &&
            item.depth === other.depth &&
            item.visibleWhenCollapsed === other.visibleWhenCollapsed;
    });
}

// getChannelIdsOfSidebarItems lists the ids of the items that are channels, which a header is not.
export function getChannelIdsOfSidebarItems(items: SidebarItem[]): string[] {
    return items.filter((item) => item.kind !== 'spaceHeader').map((item) => item.id);
}
