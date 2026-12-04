// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import {CategorySorting} from '@mattermost/types/channel_categories';
import type {Channel, ChannelMembership} from '@mattermost/types/channels';

import {Client4} from 'mattermost-redux/client';
import {insertWithoutDuplicates} from 'mattermost-redux/utils/array_utils';

import {getSidebarItemsByCategoryForCurrentTeam} from 'selectors/views/channel_sidebar';
import type {SidebarItem} from 'selectors/views/sidebar_items';
import configureStore from 'store';

import ReduxTestHelper from 'packages/mattermost-redux/test/test_helper';
import {ModalIdentifiers} from 'utils/constants';
import type {SidebarDropResult} from 'utils/sidebar_drop';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import * as Actions from './channel_sidebar';

describe('adjustTargetIndexForMove', () => {
    const channelIds = ['one', 'twoDeleted', 'three', 'four', 'fiveDeleted', 'six', 'seven'];

    const initialState = {
        entities: {
            channelCategories: {
                byId: {
                    category1: {
                        id: 'category1',
                        channel_ids: channelIds,
                        sorting: CategorySorting.Manual,
                    },
                },
            },
            channels: {
                channels: {
                    new: {id: 'new', delete_at: 0},
                    one: {id: 'one', delete_at: 0},
                    twoDeleted: {id: 'twoDeleted', delete_at: 1},
                    three: {id: 'three', delete_at: 0},
                    four: {id: 'four', delete_at: 0},
                    fiveDeleted: {id: 'fiveDeleted', delete_at: 1},
                    six: {id: 'six', delete_at: 0},
                    seven: {id: 'seven', delete_at: 0},
                },
            },
        },
    };

    describe('should place newly added channels correctly in the category', () => {
        const testCases = [
            {
                inChannelIds: ['new', 'one', 'three', 'four', 'six', 'seven'],
                expectedChannelIds: ['new', 'one', 'twoDeleted', 'three', 'four', 'fiveDeleted', 'six', 'seven'],
            },
            {
                inChannelIds: ['one', 'new', 'three', 'four', 'six', 'seven'],
                expectedChannelIds: ['one', 'new', 'twoDeleted', 'three', 'four', 'fiveDeleted', 'six', 'seven'],
            },
            {
                inChannelIds: ['one', 'three', 'new', 'four', 'six', 'seven'],
                expectedChannelIds: ['one', 'twoDeleted', 'three', 'new', 'four', 'fiveDeleted', 'six', 'seven'],
            },
            {
                inChannelIds: ['one', 'three', 'four', 'new', 'six', 'seven'],
                expectedChannelIds: ['one', 'twoDeleted', 'three', 'four', 'new', 'fiveDeleted', 'six', 'seven'],
            },
            {
                inChannelIds: ['one', 'three', 'four', 'six', 'new', 'seven'],
                expectedChannelIds: ['one', 'twoDeleted', 'three', 'four', 'fiveDeleted', 'six', 'new', 'seven'],
            },
            {
                inChannelIds: ['one', 'three', 'four', 'six', 'seven', 'new'],
                expectedChannelIds: ['one', 'twoDeleted', 'three', 'four', 'fiveDeleted', 'six', 'seven', 'new'],
            },
        ];

        for (let i = 0; i < testCases.length; i++) {
            const testCase = testCases[i];

            test('at ' + i, async () => {
                const store = configureStore(initialState);

                const targetIndex = testCase.inChannelIds.indexOf('new');

                const newIndex = Actions.adjustTargetIndexForMove(store.getState(), 'category1', ['new'], targetIndex, 'new');

                const actualChannelIds = insertWithoutDuplicates(channelIds, 'new', newIndex);
                expect(actualChannelIds).toEqual(testCase.expectedChannelIds);
            });
        }
    });

    describe('should be able to move channels forwards', () => {
        const testCases = [
            {
                inChannelIds: ['one', 'three', 'four', 'six', 'seven'],
                expectedChannelIds: ['one', 'twoDeleted', 'three', 'four', 'fiveDeleted', 'six', 'seven'],
            },
            {
                inChannelIds: ['three', 'one', 'four', 'six', 'seven'],
                expectedChannelIds: ['twoDeleted', 'three', 'one', 'four', 'fiveDeleted', 'six', 'seven'],
            },
            {
                inChannelIds: ['three', 'four', 'one', 'six', 'seven'],
                expectedChannelIds: ['twoDeleted', 'three', 'four', 'one', 'fiveDeleted', 'six', 'seven'],
            },
            {
                inChannelIds: ['three', 'four', 'six', 'one', 'seven'],
                expectedChannelIds: ['twoDeleted', 'three', 'four', 'fiveDeleted', 'six', 'one', 'seven'],
            },
            {
                inChannelIds: ['three', 'four', 'six', 'seven', 'one'],
                expectedChannelIds: ['twoDeleted', 'three', 'four', 'fiveDeleted', 'six', 'seven', 'one'],
            },
        ];

        for (let i = 0; i < testCases.length; i++) {
            const testCase = testCases[i];

            test('at ' + i, async () => {
                const store = configureStore(initialState);

                const targetIndex = testCase.inChannelIds.indexOf('one');

                const newIndex = Actions.adjustTargetIndexForMove(store.getState(), 'category1', ['one'], targetIndex, 'one');

                const actualChannelIds = insertWithoutDuplicates(channelIds, 'one', newIndex);
                expect(actualChannelIds).toEqual(testCase.expectedChannelIds);
            });
        }
    });

    describe('should be able to move channels backwards', () => {
        const testCases = [
            {
                inChannelIds: ['one', 'three', 'four', 'six', 'seven'],
                expectedChannelIds: ['one', 'twoDeleted', 'three', 'four', 'fiveDeleted', 'six', 'seven'],
            },
            {
                inChannelIds: ['one', 'three', 'four', 'seven', 'six'],
                expectedChannelIds: ['one', 'twoDeleted', 'three', 'four', 'seven', 'fiveDeleted', 'six'],
            },
            {
                inChannelIds: ['one', 'three', 'seven', 'four', 'six'],
                expectedChannelIds: ['one', 'twoDeleted', 'three', 'seven', 'four', 'fiveDeleted', 'six'],
            },
            {
                inChannelIds: ['one', 'seven', 'three', 'four', 'six'],
                expectedChannelIds: ['one', 'seven', 'twoDeleted', 'three', 'four', 'fiveDeleted', 'six'],
            },
            {
                inChannelIds: ['seven', 'one', 'three', 'four', 'six'],
                expectedChannelIds: ['seven', 'one', 'twoDeleted', 'three', 'four', 'fiveDeleted', 'six'],
            },
        ];

        for (let i = 0; i < testCases.length; i++) {
            const testCase = testCases[i];

            test('at ' + i, async () => {
                const store = configureStore(initialState);

                const targetIndex = testCase.inChannelIds.indexOf('seven');

                const newIndex = Actions.adjustTargetIndexForMove(store.getState(), 'category1', ['seven'], targetIndex, 'seven');

                const actualChannelIds = insertWithoutDuplicates(channelIds, 'seven', newIndex);
                expect(actualChannelIds).toEqual(testCase.expectedChannelIds);
            });
        }
    });
});

describe('multiSelectChannelTo', () => {
    const channelIds = ['one', 'two', 'three', 'four', 'five', 'six', 'seven'];

    const initialState = {
        entities: {
            users: {
                currentUserId: 'user',
            },
            channelCategories: {
                byId: {
                    category1: {
                        id: 'category1',
                        channel_ids: channelIds.map((id) => `category1_${id}`),
                        sorting: CategorySorting.Manual,
                    },
                    category2: {
                        id: 'category2',
                        channel_ids: channelIds.map((id) => `category2_${id}`),
                        sorting: CategorySorting.Manual,
                    },
                },
                orderByTeam: {
                    team1: ['category1', 'category2'],
                },
            },
            channels: {
                currentChannelId: 'category1_one',
                channels: {
                    ...channelIds.reduce((init: {[key: string]: Partial<Channel>}, val) => {
                        init[`category1_${val}`] = {id: `category1_${val}`, delete_at: 0};
                        return init;
                    }, {}),
                    ...channelIds.reduce((init: {[key: string]: Partial<Channel>}, val) => {
                        init[`category2_${val}`] = {id: `category2_${val}`, delete_at: 0};
                        return init;
                    }, {}),
                },
                myMembers: {
                    ...channelIds.reduce((init: {[key: string]: Partial<ChannelMembership>}, val) => {
                        init[`category1_${val}`] = {channel_id: `category1_${val}`, user_id: 'user'};
                        return init;
                    }, {}),
                    ...channelIds.reduce((init: {[key: string]: Partial<ChannelMembership>}, val) => {
                        init[`category2_${val}`] = {channel_id: `category2_${val}`, user_id: 'user'};
                        return init;
                    }, {}),
                },
                channelsInTeam: {
                    team1: new Set(channelIds.map((id) => `category1_${id}`).concat(channelIds.map((id) => `category2_${id}`))),
                },
            },
            teams: {
                currentTeamId: 'team1',
            },
        },
        views: {
            channelSidebar: {
                multiSelectedChannelIds: [],
                lastSelectedChannel: '',
            },
        },
    };

    test('should only select current channel if is selected ID and none other are selected', () => {
        const store = configureStore(initialState);

        store.dispatch(Actions.multiSelectChannelTo('category1_one'));

        expect(store.getState().views.channelSidebar.multiSelectedChannelIds).toEqual(['category1_one']);
    });

    test('should select group of channels in ascending order', () => {
        const store = configureStore({
            ...initialState,
            views: {
                channelSidebar: {
                    multiSelectedChannelIds: ['category1_two'],
                    lastSelectedChannel: 'category1_two',
                },
            },
        });

        store.dispatch(Actions.multiSelectChannelTo('category1_seven'));

        expect(store.getState().views.channelSidebar.multiSelectedChannelIds).toEqual(['category1_two', 'category1_three', 'category1_four', 'category1_five', 'category1_six', 'category1_seven']);
    });

    test('should select group of channels in descending order and sort by ascending', () => {
        const store = configureStore({
            ...initialState,
            views: {
                channelSidebar: {
                    multiSelectedChannelIds: ['category1_five'],
                    lastSelectedChannel: 'category1_five',
                },
            },
        });

        store.dispatch(Actions.multiSelectChannelTo('category1_one'));

        expect(store.getState().views.channelSidebar.multiSelectedChannelIds).toEqual(['category1_one', 'category1_two', 'category1_three', 'category1_four', 'category1_five']);
    });

    test('should select group of channels where some other channels were already selected', () => {
        const store = configureStore({
            ...initialState,
            views: {
                channelSidebar: {
                    multiSelectedChannelIds: ['category1_five', 'category2_six', 'category2_three'],
                    lastSelectedChannel: 'category1_five',
                },
            },
        });

        store.dispatch(Actions.multiSelectChannelTo('category1_one'));

        expect(store.getState().views.channelSidebar.multiSelectedChannelIds).toEqual(['category1_one', 'category1_two', 'category1_three', 'category1_four', 'category1_five']);
    });

    test('should select group of channels where some other channels were already selected but in new selection', () => {
        const store = configureStore({
            ...initialState,
            views: {
                channelSidebar: {
                    multiSelectedChannelIds: ['category1_five', 'category1_three', 'category1_one'],
                    lastSelectedChannel: 'category1_five',
                },
            },
        });

        store.dispatch(Actions.multiSelectChannelTo('category1_one'));

        expect(store.getState().views.channelSidebar.multiSelectedChannelIds).toEqual(['category1_one', 'category1_two', 'category1_three', 'category1_four', 'category1_five']);
    });

    test('should select group of channels across categories', () => {
        const store = configureStore({
            ...initialState,
            views: {
                channelSidebar: {
                    multiSelectedChannelIds: ['category1_five'],
                    lastSelectedChannel: 'category1_five',
                },
            },
        });

        store.dispatch(Actions.multiSelectChannelTo('category2_two'));

        expect(store.getState().views.channelSidebar.multiSelectedChannelIds).toEqual(['category1_five', 'category1_six', 'category1_seven', 'category2_one', 'category2_two']);
    });
});

describe('applySidebarDrop', () => {
    const teamId = 'team1';
    const userId = 'user1';

    function makeStore(spaceOfChild = '') {
        return configureStore({
            entities: {
                general: {config: {}},
                users: {currentUserId: userId},
                teams: {currentTeamId: teamId},
                channelCategories: {
                    byId: {
                        spacesCategory: {id: 'spacesCategory', team_id: teamId, type: 'spaces', channel_ids: ['space1', 'space2'], sorting: CategorySorting.Manual},
                        channelsCategory: {id: 'channelsCategory', team_id: teamId, type: 'channels', channel_ids: ['chan1', 'child1'], sorting: CategorySorting.Manual},
                    },
                    orderByTeam: {[teamId]: ['spacesCategory', 'channelsCategory']},
                },
                channels: {
                    currentChannelId: 'chan1',
                    channels: {
                        space1: TestHelper.getChannelMock({id: 'space1', team_id: teamId, type: 'O'}),
                        space2: TestHelper.getChannelMock({id: 'space2', team_id: teamId, type: 'O'}),
                        chan1: TestHelper.getChannelMock({id: 'chan1', team_id: teamId, type: 'O'}),
                        child1: TestHelper.getChannelMock({id: 'child1', team_id: teamId, type: 'O', space_id: spaceOfChild}),
                    },
                    myMembers: {
                        space1: {channel_id: 'space1', user_id: userId},
                        space2: {channel_id: 'space2', user_id: userId},
                        chan1: {channel_id: 'chan1', user_id: userId},
                        child1: {channel_id: 'child1', user_id: userId},
                    },
                    channelsInTeam: {[teamId]: new Set(['space1', 'space2', 'chan1', 'child1'])},
                },
            },
            views: {channelSidebar: {multiSelectedChannelIds: [], lastSelectedChannel: ''}},
        } as unknown as GlobalState);
    }

    const categoryIdsOf = (store: ReturnType<typeof makeStore>) => ({
        spaces: store.getState().entities.channelCategories.byId.spacesCategory.channel_ids,
        channels: store.getState().entities.channelCategories.byId.channelsCategory.channel_ids,
    });

    const spaceOf = (store: ReturnType<typeof makeStore>, id: string) => store.getState().entities.channels.channels[id].space_id ?? '';

    type Calls = {categoryUpdates: unknown[]; added: Array<{space: string; body: unknown}>; removed: string[]; patched: Array<{channel: string; body: unknown}>};

    function mockServer({categoriesStatus = 200, addResults, removeStatus = 200, patchStatus = 200}: {categoriesStatus?: number; addResults?: Record<string, Array<{channel_id: string; error?: string}> | number>; removeStatus?: number; patchStatus?: number} = {}) {
        const calls: Calls = {categoryUpdates: [], added: [], removed: [], patched: []};
        const base = Client4.getBaseRoute();

        nock(base).persist().put((uri) => uri.includes('/channels/categories')).reply(function(_uri, body) {
            calls.categoryUpdates.push(body);
            return [categoriesStatus, categoriesStatus === 200 ? body : {message: 'categories failed'}];
        });
        nock(base).persist().post((uri) => (/\/channels\/[^/]+\/space\/children$/).test(uri)).reply(function(uri, body) {
            const space = uri.split('/channels/')[1].split('/')[0];
            calls.added.push({space, body});
            const configured = addResults?.[space];
            if (typeof configured === 'number') {
                return [configured, {message: 'add failed'}];
            }
            return [200, configured ?? (body as {channel_ids: string[]}).channel_ids.map((id) => ({channel_id: id}))];
        });
        nock(base).persist().delete((uri) => (/\/channels\/[^/]+\/space\/children\/[^/]+$/).test(uri)).reply(function(uri) {
            calls.removed.push(uri.split('/channels/')[1].split('/')[0]);
            return [removeStatus, removeStatus === 200 ? {status: 'OK'} : {message: 'remove failed'}];
        });
        nock(base).persist().put((uri) => (/\/channels\/[^/]+\/patch$/).test(uri)).reply(function(uri, body) {
            const channel = uri.split('/channels/')[1].split('/')[0];
            calls.patched.push({channel, body});
            if (patchStatus !== 200) {
                return [patchStatus, {message: 'patch failed'}];
            }
            return [200, TestHelper.getChannelMock({id: channel, team_id: teamId, type: 'O', space_id: (body as {space_id: string}).space_id})];
        });

        return calls;
    }

    beforeAll(() => {
        ReduxTestHelper.initBasic(Client4);
    });

    afterAll(() => {
        ReduxTestHelper.tearDown();
    });

    afterEach(() => {
        nock.cleanAll();
    });

    test('does nothing for a snapBack', async () => {
        const store = makeStore();
        const calls = mockServer();

        const result = await store.dispatch(Actions.applySidebarDrop({kind: 'snapBack'}));

        expect(result).toEqual({data: false});
        expect(calls.categoryUpdates).toHaveLength(0);
        expect(categoryIdsOf(store).channels).toEqual(['chan1', 'child1']);
    });

    test('a reorder moves the channel in its category without touching spaces', async () => {
        const store = makeStore();
        const calls = mockServer();

        const result = await store.dispatch(Actions.applySidebarDrop({kind: 'reorder', categoryId: 'channelsCategory', channelIds: ['child1'], index: 0}));

        expect(result.error).toBeUndefined();
        expect(categoryIdsOf(store).channels).toEqual(['child1', 'chan1']);
        expect(calls.added).toHaveLength(0);
        expect(calls.removed).toHaveLength(0);
    });

    describe('join', () => {
        const join: SidebarDropResult = {kind: 'join', spaceId: 'space1', channelId: 'chan1', categoryId: 'spacesCategory', index: 1};

        test('moves the channel to the category of the space and adds it to the space', async () => {
            const store = makeStore();
            const calls = mockServer();

            const result = await store.dispatch(Actions.applySidebarDrop(join));

            expect(result).toEqual({data: true});
            expect(categoryIdsOf(store)).toEqual({spaces: ['space1', 'chan1', 'space2'], channels: ['child1']});
            expect(spaceOf(store, 'chan1')).toBe('space1');
            expect(calls.added).toEqual([{space: 'space1', body: {channel_ids: ['chan1']}}]);
            expect(calls.removed).toHaveLength(0);
        });

        test('shows the channel in its space while the server has not answered yet', async () => {
            const store = makeStore();
            mockServer();

            const pending = store.dispatch(Actions.applySidebarDrop(join));

            expect(spaceOf(store, 'chan1')).toBe('space1');

            await pending;
        });

        test('puts everything back when the server does not accept the channel in the space', async () => {
            const store = makeStore();
            const calls = mockServer({addResults: {space1: [{channel_id: 'chan1', error: 'app.channel.space.not_allowed'}]}});

            const result = await store.dispatch(Actions.applySidebarDrop(join));

            expect(result.error).toBeDefined();
            expect(categoryIdsOf(store)).toEqual({spaces: ['space1', 'space2'], channels: ['chan1', 'child1']});
            expect(spaceOf(store, 'chan1')).toBe('');
            expect(calls.categoryUpdates).toHaveLength(2);
            expect(calls.categoryUpdates[1]).toEqual(expect.arrayContaining([
                expect.objectContaining({id: 'channelsCategory', channel_ids: ['chan1', 'child1']}),
                expect.objectContaining({id: 'spacesCategory', channel_ids: ['space1', 'space2']}),
            ]));
        });

        test('puts everything back when the request to add the channel fails', async () => {
            const store = makeStore();
            mockServer({addResults: {space1: 500}});

            const result = await store.dispatch(Actions.applySidebarDrop(join));

            expect(result.error).toBeDefined();
            expect(categoryIdsOf(store)).toEqual({spaces: ['space1', 'space2'], channels: ['chan1', 'child1']});
            expect(spaceOf(store, 'chan1')).toBe('');
        });

        test('does not ask for the space when the category move fails', async () => {
            const store = makeStore();
            const calls = mockServer({categoriesStatus: 500});

            const result = await store.dispatch(Actions.applySidebarDrop(join));

            expect(result.error).toBeDefined();
            expect(calls.added).toHaveLength(0);
            expect(categoryIdsOf(store)).toEqual({spaces: ['space1', 'space2'], channels: ['chan1', 'child1']});
            expect(spaceOf(store, 'chan1')).toBe('');
        });

        test('moves the channel between spaces with a single patch of its space', async () => {
            const store = makeStore('space1');
            const calls = mockServer();

            const result = await store.dispatch(Actions.applySidebarDrop({kind: 'join', spaceId: 'space2', leaveSpaceId: 'space1', channelId: 'child1', categoryId: 'spacesCategory', index: 2}));

            expect(result).toEqual({data: true});
            expect(calls.patched).toEqual([{channel: 'child1', body: {space_id: 'space2'}}]);
            expect(calls.removed).toHaveLength(0);
            expect(calls.added).toHaveLength(0);
            expect(spaceOf(store, 'child1')).toBe('space2');
            expect(categoryIdsOf(store)).toEqual({spaces: ['space1', 'space2', 'child1'], channels: ['chan1']});
        });

        test.each([
            ['refuses the change', 403],
            ['finds that the channel has moved meanwhile', 409],
            ['fails', 500],
        ])('keeps the channel in its old space, with no other request about it, when the server %s', async (_name, patchStatus) => {
            const store = makeStore('space1');
            const calls = mockServer({patchStatus});

            const result = await store.dispatch(Actions.applySidebarDrop({kind: 'join', spaceId: 'space2', leaveSpaceId: 'space1', channelId: 'child1', categoryId: 'spacesCategory', index: 2}));

            expect(result.error).toBeDefined();
            expect(calls.patched).toHaveLength(1);
            expect(calls.removed).toHaveLength(0);
            expect(calls.added).toHaveLength(0);
            expect(spaceOf(store, 'child1')).toBe('space1');
            expect(categoryIdsOf(store)).toEqual({spaces: ['space1', 'space2'], channels: ['chan1', 'child1']});
            expect(calls.categoryUpdates).toHaveLength(2);
        });

        test('does not patch the channel when the category move fails', async () => {
            const store = makeStore('space1');
            const calls = mockServer({categoriesStatus: 500});

            const result = await store.dispatch(Actions.applySidebarDrop({kind: 'join', spaceId: 'space2', leaveSpaceId: 'space1', channelId: 'child1', categoryId: 'spacesCategory', index: 2}));

            expect(result.error).toBeDefined();
            expect(calls.patched).toHaveLength(0);
            expect(spaceOf(store, 'child1')).toBe('space1');
        });
    });

    describe('leave', () => {
        const leave: SidebarDropResult = {kind: 'leave', spaceId: 'space1', channelId: 'child1', categoryId: 'channelsCategory', index: 0};

        test('removes the channel from the space and moves it in the category', async () => {
            const store = makeStore('space1');
            const calls = mockServer();

            const result = await store.dispatch(Actions.applySidebarDrop(leave));

            expect(result).toEqual({data: true});
            expect(calls.removed).toEqual(['space1']);
            expect(calls.added).toHaveLength(0);
            expect(spaceOf(store, 'child1')).toBe('');
            expect(categoryIdsOf(store).channels).toEqual(['child1', 'chan1']);
        });

        test('puts the channel back in its space and its place when the server refuses', async () => {
            const store = makeStore('space1');
            const calls = mockServer({removeStatus: 403});

            const result = await store.dispatch(Actions.applySidebarDrop(leave));

            expect(result.error).toBeDefined();
            expect(calls.removed).toEqual(['space1']);
            expect(spaceOf(store, 'child1')).toBe('space1');
            expect(categoryIdsOf(store).channels).toEqual(['chan1', 'child1']);
            expect(calls.categoryUpdates).toHaveLength(2);
        });
    });
});

describe('dropInSidebar', () => {
    const teamId = 'team1';
    const userId = 'user1';

    const row = (id: string, kind: SidebarItem['kind'], spaceId?: string): SidebarItem => ({
        id,
        kind,
        spaceId,
        depth: kind === 'child' ? 1 : 0,
        visibleWhenCollapsed: false,
    });

    function makeStore({canManage = true}: {canManage?: boolean} = {}) {
        return configureStore({
            entities: {
                general: {config: {FeatureFlagSpaces: 'true'}, license: {}},
                spaces: {byTeam: {[teamId]: [{id: 'space1', team_id: teamId, name: 'space1', display_name: 'Space', type: 'O', purpose: '', is_member: true}]}},
                users: {currentUserId: userId, profiles: {[userId]: {id: userId, roles: 'system_user'}}},
                roles: {roles: {system_user: {permissions: canManage ? ['manage_public_channel_properties'] : []}}},
                teams: {currentTeamId: teamId, myMembers: {}},
                channelCategories: {
                    byId: {
                        channelsCategory: {id: 'channelsCategory', team_id: teamId, type: 'channels', channel_ids: ['chan1', 'space1', 'child1'], sorting: CategorySorting.Manual},
                    },
                    orderByTeam: {[teamId]: ['channelsCategory']},
                },
                channels: {
                    currentChannelId: 'chan1',
                    channels: {
                        space1: TestHelper.getChannelMock({id: 'space1', team_id: teamId, type: 'O'}),
                        chan1: TestHelper.getChannelMock({id: 'chan1', team_id: teamId, type: 'O'}),
                        child1: TestHelper.getChannelMock({id: 'child1', team_id: teamId, type: 'O', space_id: 'space1'}),
                    },
                    myMembers: {
                        space1: {channel_id: 'space1', user_id: userId, roles: ''},
                        chan1: {channel_id: 'chan1', user_id: userId, roles: ''},
                        child1: {channel_id: 'child1', user_id: userId, roles: ''},
                    },
                    roles: {},
                    channelsInTeam: {[teamId]: new Set(['space1', 'chan1', 'child1'])},
                },
            },
            views: {channelSidebar: {multiSelectedChannelIds: [], lastSelectedChannel: ''}},
        } as unknown as GlobalState);
    }

    const rows = [row('chan1', 'channel'), row('space1', 'space', 'space1'), row('child1', 'child', 'space1')];

    const baseParams = {
        sourceCategoryId: 'channelsCategory',
        sourceItems: rows,
        destCategoryId: 'channelsCategory',
        destItems: rows,
        destCategoryChannelIds: ['chan1', 'space1', 'child1'],
        draggedId: 'chan1',
        destinationIndex: 0,
    };

    const toast = (store: ReturnType<typeof makeStore>) => store.getState().views.modals.modalState[ModalIdentifiers.INFO_TOAST];

    function mockServer({addStatus = 200}: {addStatus?: number} = {}) {
        const calls = {categoryUpdates: 0, added: 0};
        const base = Client4.getBaseRoute();

        nock(base).persist().put((uri) => uri.includes('/channels/categories')).reply(function(_uri, body) {
            calls.categoryUpdates++;
            return [200, body];
        });
        nock(base).persist().post((uri) => (/\/channels\/[^/]+\/space\/children$/).test(uri)).reply(function(_uri, body) {
            calls.added++;
            if (addStatus !== 200) {
                return [addStatus, {message: 'add failed'}];
            }
            return [200, (body as {channel_ids: string[]}).channel_ids.map((id) => ({channel_id: id}))];
        });

        return calls;
    }

    beforeAll(() => {
        ReduxTestHelper.initBasic(Client4);
    });

    afterAll(() => {
        ReduxTestHelper.tearDown();
    });

    afterEach(() => {
        nock.cleanAll();
    });

    test('joins a channel dropped on the row of a space when the user can manage both, without a notice', async () => {
        const store = makeStore();
        const calls = mockServer();

        const result = await store.dispatch(Actions.dropInSidebar({...baseParams, combineTargetId: 'space1'}));

        expect(result.data).toEqual(expect.objectContaining({kind: 'join', spaceId: 'space1', channelId: 'chan1'}));
        expect(store.getState().entities.channels.channels.chan1.space_id).toBe('space1');
        expect(calls.added).toBe(1);
        expect(toast(store)).toBeUndefined();
    });

    test('refuses a channel dropped on the row of a space when the user can not manage it, and says so', async () => {
        const store = makeStore({canManage: false});
        const calls = mockServer();

        const result = await store.dispatch(Actions.dropInSidebar({...baseParams, combineTargetId: 'space1'}));

        expect(result.data).toEqual({kind: 'snapBack'});
        expect(store.getState().entities.channels.channels.chan1.space_id).toBeFalsy();
        expect(store.getState().entities.channelCategories.byId.channelsCategory.channel_ids).toEqual(['chan1', 'space1', 'child1']);
        expect(calls.added).toBe(0);
        expect(toast(store).dialogProps.content.message).toBe('You don\'t have permission to add this channel to the space.');
    });

    test('puts a channel dropped among the channels of a space just below them when the user can not manage it, and says so', async () => {
        const store = makeStore({canManage: false});
        mockServer();

        // Between the space row and its channel, after chan1 has left the top of the list.
        const result = await store.dispatch(Actions.dropInSidebar({...baseParams, destinationIndex: 1}));

        expect(result.data).toEqual(expect.objectContaining({kind: 'rejectedToBelow', spaceId: 'space1'}));
        expect(store.getState().entities.channels.channels.chan1.space_id).toBeFalsy();

        // The channel is listed after the space and its channels, outside of them.
        expect(getSidebarItemsByCategoryForCurrentTeam(store.getState()).channelsCategory.map((item) => `${item.kind}:${item.id}`)).toEqual(['space:space1', 'child:child1', 'channel:chan1']);
        expect(toast(store).dialogProps.content.message).toBe('You don\'t have permission to add this channel to the space.');
    });

    test('puts everything back and shows an error notice when the server refuses', async () => {
        const store = makeStore();
        mockServer({addStatus: 403});

        const result = await store.dispatch(Actions.dropInSidebar({...baseParams, combineTargetId: 'space1'}));

        expect(result.error).toBeDefined();
        expect(store.getState().entities.channels.channels.chan1.space_id).toBeFalsy();
        expect(store.getState().entities.channelCategories.byId.channelsCategory.channel_ids).toEqual(['chan1', 'space1', 'child1']);
        expect(toast(store).dialogProps.content.message).toBe('Couldn\'t update the space. Try again.');
    });

    test('does not say anything about a plain reorder', async () => {
        const store = makeStore();
        mockServer();

        const result = await store.dispatch(Actions.dropInSidebar({...baseParams, draggedId: 'chan1', destinationIndex: 2}));

        expect(result.error).toBeUndefined();
        expect(toast(store)).toBeUndefined();
    });
});
