// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelCategory} from '@mattermost/types/channel_categories';
import {CategorySorting} from '@mattermost/types/channel_categories';
import type {Channel} from '@mattermost/types/channels';
import type {SpaceSummary} from '@mattermost/types/spaces';

import {Preferences} from 'mattermost-redux/constants';
import {CategoryTypes} from 'mattermost-redux/constants/channel_categories';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import {Preferences as WebappPreferences} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import * as ChannelSidebar from './channel_sidebar';
import {buildSidebarItems, getChannelIdsOfSidebarItems, getSpaceHeaderId} from './sidebar_items';
import type {SidebarItem, SidebarItemsParams} from './sidebar_items';

function makeChannel(id: string, overrides: Partial<Channel> = {}): Channel {
    return TestHelper.getChannelMock({id, name: id, display_name: id, team_id: 'team1', space_id: '', delete_at: 0, last_post_at: 0, ...overrides});
}

function makeSummary(id: string, overrides: Partial<SpaceSummary> = {}): SpaceSummary {
    return {id, team_id: 'team1', name: id, display_name: id, type: 'O', purpose: '', is_member: true, ...overrides};
}

function makeCategory(id: string, channelIds: string[], overrides: Partial<ChannelCategory> = {}): ChannelCategory {
    return {
        id,
        user_id: 'user1',
        team_id: 'team1',
        type: CategoryTypes.CUSTOM,
        display_name: id,
        sorting: CategorySorting.Manual,
        channel_ids: channelIds,
        muted: false,
        collapsed: false,
        ...overrides,
    };
}

function shape(items: SidebarItem[]) {
    return items.map((item) => `${item.depth === 1 ? '  ' : ''}${item.kind}:${item.id}`);
}

type StateOptions = {
    channels: Channel[];
    categories: ChannelCategory[];
    summaries: SpaceSummary[];
    unreadIds?: string[];
    currentChannelId?: string;
    showUnreadsCategory?: boolean;
    collapseWithUnreads?: boolean;
};

function makeState({channels, categories, summaries, unreadIds = [], currentChannelId = '', showUnreadsCategory = false, collapseWithUnreads = false}: StateOptions): GlobalState {
    const myPreferences: Record<string, {value: string}> = {
        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: String(showUnreadsCategory)},
        [getPreferenceKey(WebappPreferences.CATEGORY_DISPLAY_SETTINGS, WebappPreferences.COLLAPSE_CATEGORY_WITH_UNREADS)]: {value: String(collapseWithUnreads)},
    };

    return {
        entities: {
            channels: {
                channels: Object.fromEntries(channels.map((channel) => [channel.id, channel])),
                channelsInTeam: {team1: new Set(channels.map((channel) => channel.id))},
                currentChannelId,
                messageCounts: Object.fromEntries(channels.map((channel) => [channel.id, {total: 10}])),
                myMembers: Object.fromEntries(channels.map((channel) => [
                    channel.id,
                    {notify_props: {}, mention_count: 0, msg_count: unreadIds.includes(channel.id) ? 5 : 10},
                ])),
            },
            channelCategories: {
                byId: Object.fromEntries(categories.map((category) => [category.id, category])),
                orderByTeam: {team1: categories.map((category) => category.id)},
                managedCategoryMappings: {},
            },
            general: {config: {FeatureFlagSpaces: 'true'}},
            posts: {postsInChannel: {}},
            preferences: {myPreferences},
            spaces: {byTeam: {team1: summaries}},
            teams: {currentTeamId: 'team1'},
            users: {currentUserId: 'user1', profiles: {user1: {id: 'user1', locale: 'en'}}},
        },
        storage: {storage: {}},
        views: {
            channel: {lastUnreadChannel: null},
            channelSidebar: {unreadFilterEnabled: false},
        },
    } as unknown as GlobalState;
}

describe('makeGetSidebarItemsForCategory', () => {
    const space = makeChannel('space', {display_name: 'Space'});
    const childA = makeChannel('childA', {display_name: 'Alpha', space_id: 'space'});
    const childB = makeChannel('childB', {display_name: 'Beta', space_id: 'space'});
    const childC = makeChannel('childC', {display_name: 'Charlie', space_id: 'space'});
    const plain1 = makeChannel('plain1', {display_name: 'Plain 1'});
    const plain2 = makeChannel('plain2', {display_name: 'Plain 2'});

    const spaceSummary = makeSummary('space');

    function getItems(state: GlobalState, categoryId: string) {
        const category = state.entities.channelCategories.byId[categoryId];
        return ChannelSidebar.makeGetSidebarItemsForCategory()(state, category);
    }

    test('lists the children of a space under it, in the order of the category that holds the space', () => {
        const state = makeState({
            channels: [space, childA, childB, childC, plain1],
            categories: [makeCategory('cat1', ['plain1', 'childC', 'space', 'childA', 'childB'])],
            summaries: [spaceSummary],
        });

        expect(shape(getItems(state, 'cat1'))).toEqual([
            'channel:plain1',
            'space:space',
            '  child:childC',
            '  child:childA',
            '  child:childB',
        ]);
    });

    test('marks a space and its children with the space and the depth', () => {
        const state = makeState({
            channels: [space, childA, plain1],
            categories: [makeCategory('cat1', ['space', 'childA', 'plain1'])],
            summaries: [spaceSummary],
        });

        expect(getItems(state, 'cat1').map(({id, kind, spaceId, depth}) => ({id, kind, spaceId, depth}))).toEqual([
            {id: 'space', kind: 'space', spaceId: 'space', depth: 0},
            {id: 'childA', kind: 'child', spaceId: 'space', depth: 1},
            {id: 'plain1', kind: 'channel', spaceId: undefined, depth: 0},
        ]);
    });

    test('sorts the children among themselves when the category is sorted alphabetically', () => {
        const state = makeState({
            channels: [space, childA, childB, childC, plain1],
            categories: [makeCategory('cat1', ['childC', 'childB', 'space', 'childA', 'plain1'], {sorting: CategorySorting.Alphabetical})],
            summaries: [spaceSummary],
        });

        expect(shape(getItems(state, 'cat1'))).toEqual([
            'channel:plain1',
            'space:space',
            '  child:childA',
            '  child:childB',
            '  child:childC',
        ]);
    });

    test('shows the children from other categories under the space, after the others, by display name, and hides them from their own category', () => {
        const state = makeState({
            channels: [space, childA, childB, childC, plain1, plain2],
            categories: [
                makeCategory('spaces', ['space', 'childC'], {type: CategoryTypes.SPACES}),
                makeCategory('custom', ['plain1', 'childB', 'childA', 'plain2']),
            ],
            summaries: [spaceSummary],
        });

        expect(shape(getItems(state, 'spaces'))).toEqual([
            'space:space',
            '  child:childC',
            '  child:childA',
            '  child:childB',
        ]);
        expect(shape(getItems(state, 'custom'))).toEqual([
            'channel:plain1',
            'channel:plain2',
        ]);
    });

    test('puts a header over the children of a space the user is not in, where the first of them is, followed by the others', () => {
        const state = makeState({
            channels: [childA, childB, plain1, plain2],
            categories: [makeCategory('cat1', ['plain1', 'childA', 'plain2', 'childB'])],
            summaries: [makeSummary('space', {is_member: false})],
        });

        expect(shape(getItems(state, 'cat1'))).toEqual([
            'channel:plain1',
            'spaceHeader:spaceHeader_cat1_space',
            '  child:childA',
            '  child:childB',
            'channel:plain2',
        ]);

        const header = getItems(state, 'cat1')[1];
        expect(header).toMatchObject({id: getSpaceHeaderId('cat1', 'space'), kind: 'spaceHeader', spaceId: 'space', depth: 0});
    });

    test('groups the children under their header separately in each category', () => {
        const state = makeState({
            channels: [childA, childB, childC],
            categories: [makeCategory('cat1', ['childA', 'childB']), makeCategory('cat2', ['childC'])],
            summaries: [makeSummary('space', {is_member: false})],
        });

        expect(shape(getItems(state, 'cat1'))).toEqual(['spaceHeader:spaceHeader_cat1_space', '  child:childA', '  child:childB']);
        expect(shape(getItems(state, 'cat2'))).toEqual(['spaceHeader:spaceHeader_cat2_space', '  child:childC']);

        const ids = [...getItems(state, 'cat1'), ...getItems(state, 'cat2')].map((item) => item.id);
        expect(new Set(ids).size).toBe(ids.length);
    });

    test('groups the children under a header when the space is in none of the categories', () => {
        const state = makeState({
            channels: [space, childA, plain1],
            categories: [makeCategory('cat1', ['childA', 'plain1'])],
            summaries: [spaceSummary],
        });

        expect(shape(getItems(state, 'cat1'))).toEqual(['spaceHeader:spaceHeader_cat1_space', '  child:childA', 'channel:plain1']);
    });

    test('treats the children of a space without a summary as ordinary channels', () => {
        const state = makeState({
            channels: [childA, plain1],
            categories: [makeCategory('cat1', ['childA', 'plain1'])],
            summaries: [],
        });

        expect(shape(getItems(state, 'cat1'))).toEqual(['channel:childA', 'channel:plain1']);
    });

    test('omits archived children unless one is the current channel', () => {
        const archived = makeChannel('archived', {space_id: 'space', delete_at: 5});
        const categories = [makeCategory('cat1', ['space', 'childA', 'archived'])];

        const without = makeState({channels: [space, childA, archived], categories, summaries: [spaceSummary]});
        const withCurrent = makeState({channels: [space, childA, archived], categories, summaries: [spaceSummary], currentChannelId: 'archived'});

        expect(shape(getItems(without, 'cat1'))).toEqual(['space:space', '  child:childA']);
        expect(shape(getItems(withCurrent, 'cat1'))).toEqual(['space:space', '  child:childA', '  child:archived']);
    });

    test('keeps the same array while nothing in it changes', () => {
        const state = makeState({
            channels: [space, childA, plain1],
            categories: [makeCategory('cat1', ['space', 'childA', 'plain1'])],
            summaries: [spaceSummary],
        });
        const getter = ChannelSidebar.makeGetSidebarItemsForCategory();
        const category = state.entities.channelCategories.byId.cat1;

        const first = getter(state, category);
        const second = getter({...state, entities: {...state.entities, channels: {...state.entities.channels, channels: {...state.entities.channels.channels}}}}, category);

        expect(second).toBe(first);
    });

    describe('with a collapsed category', () => {
        const categories = [makeCategory('cat1', ['plain1', 'space', 'childA', 'childB'], {collapsed: true})];

        test.each([
            {name: 'nothing unread and another channel current', options: {currentChannelId: 'plain2'}, visible: []},
            {name: 'the current ordinary channel', options: {currentChannelId: 'plain1'}, visible: ['plain1']},
            {name: 'an unread child shows its space and itself', options: {unreadIds: ['childB']}, visible: ['space', 'childB']},
            {name: 'the current child shows its space and itself', options: {currentChannelId: 'childA'}, visible: ['space', 'childA']},
            {name: 'an unread space shows itself only', options: {unreadIds: ['space']}, visible: ['space']},
            {name: 'an unread child with collapse-with-unreads on shows nothing', options: {unreadIds: ['childB'], collapseWithUnreads: true}, visible: []},
            {name: 'the current child with collapse-with-unreads on still shows', options: {unreadIds: ['childB'], collapseWithUnreads: true, currentChannelId: 'childA'}, visible: ['space', 'childA']},
        ])('$name', ({options, visible}) => {
            const state = makeState({channels: [space, childA, childB, plain1, plain2], categories, summaries: [spaceSummary], ...options});

            const items = getItems(state, 'cat1').filter((item) => item.visibleWhenCollapsed).map((item) => item.id);

            expect(items).toEqual(visible);
        });

        test('shows the header of a space the user is not in when one of its children shows', () => {
            const state = makeState({
                channels: [childA, childB],
                categories: [makeCategory('cat1', ['childA', 'childB'], {collapsed: true})],
                summaries: [makeSummary('space', {is_member: false})],
                unreadIds: ['childB'],
            });

            const items = getItems(state, 'cat1').filter((item) => item.visibleWhenCollapsed).map((item) => item.id);

            expect(items).toEqual([getSpaceHeaderId('cat1', 'space'), 'childB']);
        });
    });

    describe('with the Unreads category on', () => {
        const categories = [makeCategory('cat1', ['plain1', 'space', 'childA', 'childB', 'plain2'])];

        test('leaves unread channels to the Unreads category but keeps the space and its children together', () => {
            const state = makeState({
                channels: [space, childA, childB, plain1, plain2],
                categories,
                summaries: [spaceSummary],
                unreadIds: ['plain1', 'childA', 'space'],
                showUnreadsCategory: true,
            });

            expect(shape(getItems(state, 'cat1'))).toEqual(['space:space', '  child:childA', '  child:childB', 'channel:plain2']);
            expect(ChannelSidebar.getUnreadChannels(state).map((channel) => channel.id)).toEqual(['plain1']);
        });

        test('moves unread children of a space the user is not in to the Unreads category', () => {
            const state = makeState({
                channels: [childA, childB, plain2],
                categories: [makeCategory('cat1', ['childA', 'childB', 'plain2'])],
                summaries: [makeSummary('space', {is_member: false})],
                unreadIds: ['childA'],
                showUnreadsCategory: true,
            });

            expect(shape(getItems(state, 'cat1'))).toEqual(['spaceHeader:spaceHeader_cat1_space', '  child:childB', 'channel:plain2']);
            expect(ChannelSidebar.getUnreadChannels(state).map((channel) => channel.id)).toEqual(['childA']);
        });

        test('drops the header when every child of it is in the Unreads category', () => {
            const state = makeState({
                channels: [childA, plain2],
                categories: [makeCategory('cat1', ['childA', 'plain2'])],
                summaries: [makeSummary('space', {is_member: false})],
                unreadIds: ['childA'],
                showUnreadsCategory: true,
            });

            expect(shape(getItems(state, 'cat1'))).toEqual(['channel:plain2']);
        });
    });

    describe('with the unread filter on', () => {
        test('lists the spaces and children that are unread in the flat list, and the sidebar keeps no nesting', () => {
            const state = {
                ...makeState({
                    channels: [space, childA, childB, plain1],
                    categories: [makeCategory('cat1', ['space', 'childA', 'childB', 'plain1'])],
                    summaries: [spaceSummary],
                    unreadIds: ['childA', 'space'],
                }),
                views: {channel: {lastUnreadChannel: null}, channelSidebar: {unreadFilterEnabled: true}},
            } as unknown as GlobalState;

            expect(ChannelSidebar.getDisplayedChannels(state).map((channel) => channel.id).sort()).toEqual(['childA', 'space']);
        });
    });

    describe('with the product rail', () => {
        test('shows a space only for the children that belong to the section', () => {
            const items = buildSidebarItems({
                ...baseParams(),
                railFilter: 'boards',
                boardChannelIds: new Set(['childA']),
            });

            expect(shape(items)).toEqual(['space:space', '  child:childA']);
        });

        function baseParams(): SidebarItemsParams {
            return {
                categoryId: 'cat1',
                categoryChannelIds: ['space', 'childA', 'childB', 'plain1'],
                sortedChannelIds: ['space', 'childA', 'childB', 'plain1'],
                channels: {space, childA, childB, plain1},
                summariesById: {space: spaceSummary},
                spaceIdsInSidebar: {space: true},
                childrenBySpaceId: {space: [childA, childB]},
                railFilter: null,
                boardChannelIds: new Set(),
                unreadChannelIds: new Set(),
                showUnreadsCategory: false,
                keptOutOfUnreads: new Set(),
                currentChannelId: '',
                collapseCategoryWithUnreads: false,
            };
        }

        test('hides a space with no children in the boards section', () => {
            const items = buildSidebarItems({...baseParams(), railFilter: 'boards', boardChannelIds: new Set(['plain1'])});

            expect(shape(items)).toEqual(['channel:plain1']);
        });

        test('keeps the space of the channels section whatever its children are', () => {
            const items = buildSidebarItems({...baseParams(), railFilter: 'channels', boardChannelIds: new Set(['childA', 'childB'])});

            expect(shape(items)).toEqual(['space:space', 'channel:plain1']);
        });
    });
});

describe('getChannelsInCategoryOrder and getDisplayedChannels', () => {
    const space = makeChannel('space', {display_name: 'Space'});
    const childA = makeChannel('childA', {display_name: 'Alpha', space_id: 'space'});
    const childB = makeChannel('childB', {display_name: 'Beta', space_id: 'space'});
    const hidden = makeChannel('hidden', {display_name: 'Hidden', space_id: 'outside'});
    const plain1 = makeChannel('plain1', {display_name: 'Plain 1'});

    test('follows the sidebar: a space, its children from every category, and no header', () => {
        const state = makeState({
            channels: [space, childA, childB, hidden, plain1],
            categories: [
                makeCategory('spaces', ['space', 'childB'], {type: CategoryTypes.SPACES}),
                makeCategory('custom', ['hidden', 'childA', 'plain1']),
            ],
            summaries: [makeSummary('space'), makeSummary('outside', {is_member: false})],
        });

        const expected = ['space', 'childB', 'childA', 'hidden', 'plain1'];
        expect(ChannelSidebar.getChannelsInCategoryOrder(state).map((channel) => channel.id)).toEqual(expected);
        expect(ChannelSidebar.getDisplayedChannels(state).map((channel) => channel.id)).toEqual(expected);
    });

    test('does not list a space the user is not a member of', () => {
        const state = makeState({
            channels: [childA, plain1],
            categories: [makeCategory('custom', ['childA', 'plain1'])],
            summaries: [makeSummary('space', {is_member: false})],
        });

        expect(ChannelSidebar.getChannelsInCategoryOrder(state).map((channel) => channel.id)).toEqual(['childA', 'plain1']);
    });

    test('getChannelIdsOfSidebarItems skips headers', () => {
        const items: SidebarItem[] = [
            {id: 'spaceHeader_x', kind: 'spaceHeader', spaceId: 'x', depth: 0, visibleWhenCollapsed: true},
            {id: 'c1', kind: 'child', spaceId: 'x', depth: 1, visibleWhenCollapsed: true},
        ];

        expect(getChannelIdsOfSidebarItems(items)).toEqual(['c1']);
    });
});
