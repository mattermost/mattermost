// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {SpaceSummary} from '@mattermost/types/spaces';

import {insertMultipleWithoutDuplicates} from 'mattermost-redux/utils/array_utils';

import {buildSidebarItems} from 'selectors/views/sidebar_items';
import type {SidebarItem} from 'selectors/views/sidebar_items';

import {TestHelper} from 'utils/test_helper';

import {resolveSidebarDrop} from './sidebar_drop';
import type {SidebarDropParams, SidebarDropResult} from './sidebar_drop';

function channel(id: string): SidebarItem {
    return {id, kind: 'channel', depth: 0, visibleWhenCollapsed: false};
}

function space(id: string): SidebarItem {
    return {id, kind: 'space', spaceId: id, depth: 0, visibleWhenCollapsed: false};
}

function header(spaceId: string, categoryId = 'headers'): SidebarItem {
    return {id: `spaceHeader_${categoryId}_${spaceId}`, kind: 'spaceHeader', spaceId, depth: 0, visibleWhenCollapsed: false};
}

function child(id: string, spaceId: string): SidebarItem {
    return {id, kind: 'child', spaceId, depth: 1, visibleWhenCollapsed: false};
}

// Category "main": A, then the space S with c1 and c2 of its own category and e1 from another category, then B and C.
// The category holds [A, S, B, c1, c2, C]: the children are hidden there and ordered by their place in it.
const mainItems = [channel('A'), space('S'), child('c1', 'S'), child('c2', 'S'), child('e1', 'S'), channel('B'), channel('C')];
const mainChannelIds = ['A', 'S', 'B', 'c1', 'c2', 'C'];

// Category "other": plain channels D and E, and a second space T with t1.
const otherItems = [channel('D'), space('T'), child('t1', 'T'), channel('E')];
const otherChannelIds = ['D', 'T', 't1', 'E'];

// Category "headers": the user is not in the space U, so a header stands over u1 and u2, which sit at 1 and 3 in it.
const headerItems = [channel('X'), header('U'), child('u1', 'U'), child('u2', 'U'), channel('Y')];
const headerChannelIds = ['X', 'u1', 'Y', 'u2'];

// Category "moreHeaders": u3 is a channel of the same space U that the user keeps in another category.
const moreHeaderItems = [channel('Z'), header('U', 'moreHeaders'), child('u3', 'U')];
const moreHeaderChannelIds = ['Z', 'u3'];

const categories: Record<string, {items: SidebarItem[]; channelIds: string[]}> = {
    main: {items: mainItems, channelIds: mainChannelIds},
    other: {items: otherItems, channelIds: otherChannelIds},
    headers: {items: headerItems, channelIds: headerChannelIds},
    moreHeaders: {items: moreHeaderItems, channelIds: moreHeaderChannelIds},
};

type Case = {
    name: string;
    from?: string;
    to?: string;
    dragged: string;
    draggedIds?: string[];
    index?: number;
    combine?: string;
    canManage?: (channelId: string) => boolean;
    expected: SidebarDropResult;
};

function resolve({from = 'main', to = from, dragged, draggedIds, index = 0, combine, canManage = () => true}: Case) {
    const params: SidebarDropParams = {
        sourceCategoryId: from,
        sourceItems: categories[from].items,
        destCategoryId: to,
        destItems: categories[to].items,
        destCategoryChannelIds: categories[to].channelIds,
        draggedId: dragged,
        draggedIds,
        destinationIndex: index,
        combineTargetId: combine,
        canManage,
    };
    return resolveSidebarDrop(params);
}

describe('resolveSidebarDrop', () => {
    describe('reorder', () => {
        test.each<Case>([
            {
                name: 'moves a channel down past a space block by dropping it below the block',
                dragged: 'A',
                index: 6,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['A'], index: 5},
            },
            {
                name: 'moves a channel below the channel after a block',
                dragged: 'A',
                index: 5,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['A'], index: 2},
            },
            {
                name: 'moves a channel above a space',
                dragged: 'C',
                index: 1,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['C'], index: 1},
            },
            {
                name: 'moves a channel to the top of its category',
                dragged: 'B',
                index: 0,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['B'], index: 0},
            },
            {
                name: 'places a channel dropped under the last row of a block after the space, since the children are hidden in the category',
                dragged: 'C',
                index: 5,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['C'], index: 2},
            },
            {
                name: 'moves a channel into another category after the channel above the drop',
                from: 'other',
                to: 'main',
                dragged: 'D',
                index: 7,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['D'], index: 6},
            },
            {
                name: 'moves a channel into another category above everything',
                from: 'other',
                to: 'main',
                dragged: 'E',
                index: 0,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['E'], index: 0},
            },
            {
                name: 'places a channel below a header block after the first channel of the group',
                from: 'main',
                to: 'headers',
                dragged: 'B',
                index: 4,
                expected: {kind: 'reorder', categoryId: 'headers', channelIds: ['B'], index: 2},
            },
            {
                name: 'places a channel above a header before the channel above it',
                from: 'main',
                to: 'headers',
                dragged: 'B',
                index: 1,
                expected: {kind: 'reorder', categoryId: 'headers', channelIds: ['B'], index: 1},
            },
            {
                name: 'moves a channel of the space above its sibling, after the space',
                dragged: 'c2',
                index: 2,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['c2'], index: 2},
            },
            {
                name: 'moves a channel of the space below its sibling',
                dragged: 'c1',
                index: 3,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['c1'], index: 4},
            },
            {
                name: 'keeps a channel of the space in it when it is dropped under the last row of the block',
                dragged: 'c1',
                index: 4,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['c1'], index: 4},
            },
            {
                name: 'moves a channel of a header above its sibling by ordering the group where its first channel is',
                from: 'headers',
                dragged: 'u2',
                index: 2,
                expected: {kind: 'reorder', categoryId: 'headers', channelIds: ['u2', 'u1'], index: 1},
            },
            {
                name: 'moves a channel of a header below its sibling without carrying the header past the channels between them',
                from: 'headers',
                dragged: 'u1',
                index: 3,
                expected: {kind: 'reorder', categoryId: 'headers', channelIds: ['u2', 'u1'], index: 1},
            },
            {
                name: 'moves a channel of a header from another category into the group, ordering the group where its first channel is',
                from: 'moreHeaders',
                to: 'headers',
                dragged: 'u3',
                index: 4,
                expected: {kind: 'reorder', categoryId: 'headers', channelIds: ['u1', 'u2', 'u3'], index: 1},
            },
            {
                name: 'moves a channel of a header from another category into the group, above the first channel',
                from: 'moreHeaders',
                to: 'headers',
                dragged: 'u3',
                index: 2,
                expected: {kind: 'reorder', categoryId: 'headers', channelIds: ['u3', 'u1', 'u2'], index: 1},
            },
            {
                name: 'moves several selected channels together after the channel above the drop',
                dragged: 'A',
                draggedIds: ['A', 'C'],
                index: 4,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['A', 'C'], index: 1},
            },
            {
                name: 'moves several selected channels to the top',
                dragged: 'C',
                draggedIds: ['B', 'C'],
                index: 0,
                expected: {kind: 'reorder', categoryId: 'main', channelIds: ['B', 'C'], index: 0},
            },
        ])('$name', (testCase) => {
            expect(resolve(testCase)).toEqual(testCase.expected);
        });
    });

    describe('join', () => {
        test.each<Case>([
            {
                name: 'joins a channel dropped right under the space row, placing it after the space',
                dragged: 'C',
                index: 2,
                expected: {kind: 'join', spaceId: 'S', channelId: 'C', categoryId: 'main', index: 2},
            },
            {
                name: 'joins a channel dropped between two children, after the first',
                dragged: 'C',
                index: 3,
                expected: {kind: 'join', spaceId: 'S', channelId: 'C', categoryId: 'main', index: 4},
            },
            {
                name: 'joins a channel dropped among the children of other categories, after the last one of the category',
                dragged: 'C',
                index: 4,
                expected: {kind: 'join', spaceId: 'S', channelId: 'C', categoryId: 'main', index: 5},
            },
            {
                name: 'joins a channel from another category and moves it to the category of the space',
                from: 'other',
                to: 'main',
                dragged: 'D',
                index: 3,
                expected: {kind: 'join', spaceId: 'S', channelId: 'D', categoryId: 'main', index: 4},
            },
            {
                name: 'joins the space of a header, between its children',
                from: 'headers',
                dragged: 'Y',
                index: 3,
                expected: {kind: 'join', spaceId: 'U', channelId: 'Y', categoryId: 'headers', index: 2},
            },
            {
                name: 'joins the space of a header when dropped right under the header, before its first child',
                from: 'headers',
                dragged: 'Y',
                index: 2,
                expected: {kind: 'join', spaceId: 'U', channelId: 'Y', categoryId: 'headers', index: 1},
            },
            {
                name: 'moves a channel of one space into another: it leaves the first and joins the second',
                from: 'main',
                to: 'other',
                dragged: 'c1',
                index: 2,
                expected: {kind: 'join', spaceId: 'T', channelId: 'c1', categoryId: 'other', index: 2, leaveSpaceId: 'S'},
            },
            {
                name: 'joins the space a channel is combined onto, as its last channel of the category',
                dragged: 'C',
                combine: 'S',
                expected: {kind: 'join', spaceId: 'S', channelId: 'C', categoryId: 'main', index: 5},
            },
            {
                name: 'joins the space a channel of another category is combined onto',
                from: 'other',
                to: 'main',
                dragged: 'D',
                combine: 'S',
                expected: {kind: 'join', spaceId: 'S', channelId: 'D', categoryId: 'main', index: 5},
            },
            {
                name: 'joins the space whose child a channel is combined onto',
                dragged: 'C',
                combine: 'c1',
                expected: {kind: 'join', spaceId: 'S', channelId: 'C', categoryId: 'main', index: 5},
            },
            {
                name: 'joins the space of the header a channel is combined onto',
                from: 'headers',
                dragged: 'Y',
                combine: 'spaceHeader_headers_U',
                expected: {kind: 'join', spaceId: 'U', channelId: 'Y', categoryId: 'headers', index: 3},
            },
            {
                name: 'moves a channel combined onto another space: it leaves the first and joins the second',
                from: 'main',
                to: 'other',
                dragged: 'c1',
                combine: 'T',
                expected: {kind: 'join', spaceId: 'T', channelId: 'c1', categoryId: 'other', index: 3, leaveSpaceId: 'S'},
            },
        ])('$name', (testCase) => {
            expect(resolve(testCase)).toEqual(testCase.expected);
        });
    });

    describe('leave', () => {
        test.each<Case>([
            {
                name: 'takes a channel out when it is dropped below the row after the block',
                dragged: 'c1',
                index: 5,
                expected: {kind: 'leave', spaceId: 'S', channelId: 'c1', categoryId: 'main', index: 3},
            },
            {
                name: 'takes a channel out when it is dropped above the space',
                dragged: 'c2',
                index: 0,
                expected: {kind: 'leave', spaceId: 'S', channelId: 'c2', categoryId: 'main', index: 0},
            },
            {
                name: 'takes a channel out into another category',
                from: 'main',
                to: 'other',
                dragged: 'e1',
                index: 4,
                expected: {kind: 'leave', spaceId: 'S', channelId: 'e1', categoryId: 'other', index: 4},
            },
            {
                name: 'takes a channel of a header out',
                from: 'headers',
                dragged: 'u1',
                index: 0,
                expected: {kind: 'leave', spaceId: 'U', channelId: 'u1', categoryId: 'headers', index: 0},
            },
            {
                name: 'takes a channel out when the user may only manage the channel',
                dragged: 'c1',
                index: 5,
                canManage: (id) => id === 'c1',
                expected: {kind: 'leave', spaceId: 'S', channelId: 'c1', categoryId: 'main', index: 3},
            },
            {
                name: 'takes a channel out when the user may only manage the space',
                dragged: 'c1',
                index: 5,
                canManage: (id) => id === 'S',
                expected: {kind: 'leave', spaceId: 'S', channelId: 'c1', categoryId: 'main', index: 3},
            },
        ])('$name', (testCase) => {
            expect(resolve(testCase)).toEqual(testCase.expected);
        });
    });

    describe('moveBlock', () => {
        test.each<Case>([
            {
                name: 'moves a space with its channels below the last channel',
                dragged: 'S',
                index: 6,
                expected: {kind: 'moveBlock', categoryId: 'main', channelIds: ['S', 'c1', 'c2', 'e1'], index: 3},
            },
            {
                name: 'moves a space with its channels to the top',
                dragged: 'S',
                index: 0,
                expected: {kind: 'moveBlock', categoryId: 'main', channelIds: ['S', 'c1', 'c2', 'e1'], index: 0},
            },
            {
                name: 'moves a space with its channels into another category',
                from: 'main',
                to: 'other',
                dragged: 'S',
                index: 1,
                expected: {kind: 'moveBlock', categoryId: 'other', channelIds: ['S', 'c1', 'c2', 'e1'], index: 1},
            },
            {
                name: 'puts a space dropped inside another space below that space',
                from: 'main',
                to: 'other',
                dragged: 'S',
                index: 2,
                expected: {kind: 'moveBlock', categoryId: 'other', channelIds: ['S', 'c1', 'c2', 'e1'], index: 2},
            },
            {
                name: 'moves a space with its channels together even when it lands where its own channels are',
                dragged: 'S',
                index: 2,
                expected: {kind: 'moveBlock', categoryId: 'main', channelIds: ['S', 'c1', 'c2', 'e1'], index: 1},
            },
        ])('$name', (testCase) => {
            expect(resolve(testCase)).toEqual(testCase.expected);
        });
    });

    describe('rejectedToBelow', () => {
        test.each<Case>([
            {
                name: 'puts a channel below the block when the user cannot manage the space',
                dragged: 'C',
                index: 3,
                canManage: (id) => id !== 'S',
                expected: {kind: 'rejectedToBelow', spaceId: 'S', categoryId: 'main', channelIds: ['C'], index: 2},
            },
            {
                name: 'puts a channel below the block when the user cannot manage the channel',
                dragged: 'C',
                index: 3,
                canManage: (id) => id !== 'C',
                expected: {kind: 'rejectedToBelow', spaceId: 'S', categoryId: 'main', channelIds: ['C'], index: 2},
            },
            {
                name: 'puts a channel below the block of a header when the user cannot manage the space',
                from: 'headers',
                dragged: 'Y',
                index: 3,
                canManage: (id) => id !== 'U',
                expected: {kind: 'rejectedToBelow', spaceId: 'U', categoryId: 'headers', channelIds: ['Y'], index: 2},
            },
            {
                name: 'puts a channel from another category below the block',
                from: 'other',
                to: 'main',
                dragged: 'D',
                index: 3,
                canManage: () => false,
                expected: {kind: 'rejectedToBelow', spaceId: 'S', categoryId: 'main', channelIds: ['D'], index: 2},
            },
            {
                name: 'puts selected channels below the block they were dropped in',
                dragged: 'A',
                draggedIds: ['A', 'C'],
                index: 3,
                expected: {kind: 'rejectedToBelow', spaceId: 'S', categoryId: 'main', channelIds: ['A', 'C'], index: 1},
            },
        ])('$name', (testCase) => {
            expect(resolve(testCase)).toEqual(testCase.expected);
        });
    });

    describe('snapBack', () => {
        test.each<Case>([
            {name: 'when a channel is dropped where it was', dragged: 'B', index: 5, expected: {kind: 'snapBack'}},
            {name: 'when a space is dropped where it was', dragged: 'S', index: 1, expected: {kind: 'snapBack'}},
            {name: 'when the last channel of a block is dropped where it was', dragged: 'e1', index: 4, expected: {kind: 'snapBack'}},
            {name: 'when a header is dragged', dragged: 'spaceHeader_headers_U', from: 'headers', index: 0, expected: {kind: 'snapBack'}},
            {name: 'when the dragged row is unknown', dragged: 'nothing', index: 0, expected: {kind: 'snapBack'}},
            {
                name: 'when a channel of one space goes into another and the user cannot manage the channel',
                from: 'main',
                to: 'other',
                dragged: 'c1',
                index: 2,
                canManage: (id) => id !== 'c1',
                expected: {kind: 'snapBack'},
            },
            {
                name: 'when a channel of one space goes into another and the user cannot manage the new space',
                from: 'main',
                to: 'other',
                dragged: 'c1',
                index: 2,
                canManage: (id) => id !== 'T',
                expected: {kind: 'snapBack'},
            },
            {
                name: 'when a channel leaves its space and the user manages neither',
                dragged: 'c1',
                index: 5,
                canManage: () => false,
                expected: {kind: 'snapBack'},
            },
            {
                name: 'when a channel is combined onto its own space',
                dragged: 'c1',
                combine: 'S',
                expected: {kind: 'snapBack'},
            },
            {
                name: 'when a channel is combined onto a space the user cannot manage',
                dragged: 'C',
                combine: 'S',
                canManage: (id) => id !== 'S',
                expected: {kind: 'snapBack'},
            },
            {
                name: 'when a channel is combined onto an ordinary channel',
                dragged: 'C',
                combine: 'B',
                expected: {kind: 'snapBack'},
            },
            {
                name: 'when a space is combined onto a space',
                from: 'main',
                to: 'other',
                dragged: 'S',
                combine: 'T',
                expected: {kind: 'snapBack'},
            },
            {
                name: 'when selected channels are combined onto a space',
                dragged: 'A',
                draggedIds: ['A', 'C'],
                combine: 'S',
                expected: {kind: 'snapBack'},
            },
            {
                name: 'when the combine target is unknown',
                dragged: 'C',
                combine: 'nothing',
                expected: {kind: 'snapBack'},
            },
        ])('$name', (testCase) => {
            expect(resolve(testCase)).toEqual(testCase.expected);
        });
    });

    test('clamps a destination index past the end of the list', () => {
        const result = resolve({name: '', dragged: 'A', index: 100, expected: {kind: 'snapBack'}});

        expect(result).toEqual({kind: 'reorder', categoryId: 'main', channelIds: ['A'], index: 5});
    });
});

// What the sidebar shows once a result is applied: the result's index is applied to the category's channel_ids and the
// space of the channel is changed, then the category is laid out again.
describe('resolveSidebarDrop and buildSidebarItems together', () => {
    const spaceOf: Record<string, string> = {c1: 'S', c2: 'S', e1: 'S', t1: 'T', u1: 'U', u2: 'U'};
    const allIds = ['A', 'B', 'C', 'S', 'c1', 'c2', 'e1', 'D', 'E', 'T', 't1', 'X', 'Y', 'u1', 'u2'];

    function layout(channelIds: string[], spaces: Record<string, string>, memberOf: string[]): SidebarItem[] {
        const channels: Record<string, Channel> = {};
        for (const id of allIds) {
            channels[id] = TestHelper.getChannelMock({id, display_name: id, space_id: spaces[id] ?? ''});
        }
        const summariesById: Record<string, SpaceSummary> = {};
        for (const id of ['S', 'T', 'U']) {
            summariesById[id] = {id, team_id: 'team1', name: id, display_name: id, type: 'O', purpose: '', is_member: memberOf.includes(id)};
        }
        const childrenBySpaceId: Record<string, Channel[]> = {};
        for (const id of allIds.filter((channelId) => spaces[channelId])) {
            (childrenBySpaceId[spaces[id]] ||= []).push(channels[id]);
        }
        return buildSidebarItems({
            categoryId: 'main',
            categoryChannelIds: channelIds,
            sortedChannelIds: channelIds,
            channels,
            summariesById,
            spaceIdsInSidebar: Object.fromEntries(memberOf.filter((id) => channelIds.includes(id)).map((id) => [id, true as const])),
            childrenBySpaceId,
            railFilter: null,
            boardChannelIds: new Set(),
            unreadChannelIds: new Set(),
            showUnreadsCategory: false,
            keptOutOfUnreads: new Set(),
            currentChannelId: '',
            collapseCategoryWithUnreads: false,
        });
    }

    function show(items: SidebarItem[]) {
        return items.map((item) => `${item.depth === 1 ? '  ' : ''}${item.id}`);
    }

    const channelIds = ['A', 'S', 'B', 'c1', 'c2', 'C'];
    const before = layout(channelIds, spaceOf, ['S']);

    test('the layout of the fixture is the one the drop tests describe', () => {
        expect(show(before)).toEqual(['A', 'S', '  c1', '  c2', '  e1', 'B', 'C']);
    });

    test.each([
        {name: 'a channel moved below a block', dragged: 'A', index: 6, expected: ['S', '  c1', '  c2', '  e1', 'B', 'C', 'A']},
        {name: 'a channel moved above a space', dragged: 'C', index: 1, expected: ['A', 'C', 'S', '  c1', '  c2', '  e1', 'B']},
        {name: 'a channel joining a space under it', dragged: 'C', index: 2, expected: ['A', 'S', '  C', '  c1', '  c2', '  e1', 'B']},
        {name: 'a channel joining a space between its children', dragged: 'C', index: 3, expected: ['A', 'S', '  c1', '  C', '  c2', '  e1', 'B']},
        {name: 'a channel dropped under the block of a space it cannot join', dragged: 'C', index: 3, canManage: () => false, expected: ['A', 'S', '  c1', '  c2', '  e1', 'C', 'B']},
        {name: 'a child moved above its sibling', dragged: 'c2', index: 2, expected: ['A', 'S', '  c2', '  c1', '  e1', 'B', 'C']},
        {name: 'a child moved to the end of the children of its category', dragged: 'c1', index: 3, expected: ['A', 'S', '  c2', '  c1', '  e1', 'B', 'C']},
        {name: 'a child leaving its space for below the next row', dragged: 'c1', index: 5, expected: ['A', 'S', '  c2', '  e1', 'B', 'c1', 'C']},
        {name: 'a child leaving its space for above it', dragged: 'c2', index: 0, expected: ['c2', 'A', 'S', '  c1', '  e1', 'B', 'C']},
        {name: 'a space moved below the last channel', dragged: 'S', index: 6, expected: ['A', 'B', 'C', 'S', '  c1', '  c2', '  e1']},
        {name: 'a space moved to the top', dragged: 'S', index: 0, expected: ['S', '  c1', '  c2', '  e1', 'A', 'B', 'C']},
    ] as Array<{name: string; dragged: string; index: number; canManage?: () => boolean; expected: string[]}>)('$name', ({dragged, index, canManage = () => true, expected}) => {
        const result = resolveSidebarDrop({
            sourceCategoryId: 'main',
            sourceItems: before,
            destCategoryId: 'main',
            destItems: before,
            destCategoryChannelIds: channelIds,
            draggedId: dragged,
            destinationIndex: index,
            canManage,
        });

        expect(result.kind).not.toBe('snapBack');

        let nextIds = channelIds;
        const nextSpaces = {...spaceOf};
        if (result.kind === 'join' || result.kind === 'leave') {
            nextIds = insertMultipleWithoutDuplicates(channelIds, [result.channelId], result.index);
            nextSpaces[result.channelId] = result.kind === 'join' ? result.spaceId : '';
        } else if (result.kind !== 'snapBack') {
            nextIds = insertMultipleWithoutDuplicates(channelIds, result.channelIds, result.index);
        }

        // e1 sits in another category, so the category's own list never holds it unless it moved here.
        expect(show(layout(nextIds, nextSpaces, ['S']))).toEqual(expected);
    });

    describe('under the header of a space the user is not in', () => {
        const headerIds = ['X', 'u1', 'Y', 'u2'];
        const headerRows = layout(headerIds, spaceOf, []);

        test('the layout of the fixture has the header over the group, where its first channel is', () => {
            expect(show(headerRows)).toEqual(['X', 'spaceHeader_main_U', '  u1', '  u2', 'Y']);
        });

        test.each([
            {name: 'a channel moved below its sibling', dragged: 'u1', index: 3},
            {name: 'a channel moved above its sibling', dragged: 'u2', index: 2},
        ])('$name keeps the header where it was', ({dragged, index}) => {
            const result = resolveSidebarDrop({
                sourceCategoryId: 'main',
                sourceItems: headerRows,
                destCategoryId: 'main',
                destItems: headerRows,
                destCategoryChannelIds: headerIds,
                draggedId: dragged,
                destinationIndex: index,
                canManage: () => true,
            });

            expect(result.kind).toBe('reorder');
            const channelIdsToMove = result.kind === 'reorder' ? result.channelIds : [];
            const nextIds = insertMultipleWithoutDuplicates(headerIds, channelIdsToMove, result.kind === 'reorder' ? result.index : 0);

            expect(show(layout(nextIds, spaceOf, []))).toEqual(['X', 'spaceHeader_main_U', '  u2', '  u1', 'Y']);
        });
    });
});
