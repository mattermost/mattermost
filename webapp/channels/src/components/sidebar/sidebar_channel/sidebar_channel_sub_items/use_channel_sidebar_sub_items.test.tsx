// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createMemoryHistory} from 'history';
import {useStore} from 'react-redux';
import type {Store} from 'redux';

import type {Channel} from '@mattermost/types/channels';

import {act, renderHookWithContext} from 'tests/react_testing_utils';
import {StoragePrefixes} from 'utils/constants';

import type {GlobalState} from 'types/store';

import {useChannelSidebarSubItems} from './use_channel_sidebar_sub_items';

// The global mock replaces useHistory, but these tests navigate a real memory history.
jest.mock('react-router-dom', () => jest.requireActual('react-router-dom'));

describe('useChannelSidebarSubItems', () => {
    const channel = {id: 'channel_id', name: 'town-square', type: 'O'} as Channel;

    const stateWithItems = (getItems = jest.fn(() => [
        {id: 'a', label: 'Board view', subpath: 'views/a'},
        {id: 'b', label: 'Table view', subpath: 'views/b'},
    ])) => ({
        plugins: {
            components: {
                ChannelSidebarSubItems: [{id: 'reg', pluginId: 'plugin', getItems}],
            },
        },
    });

    function renderSubItemsHook(state = {}, path = '/team/channels/town-square') {
        const history = createMemoryHistory({initialEntries: [path]});
        const renders = {count: 0};
        const current = {store: undefined as Store<GlobalState> | undefined};
        const result = renderHookWithContext(() => {
            renders.count++;
            current.store = useStore<GlobalState>();
            return useChannelSidebarSubItems(channel, 'team');
        }, state, {history});
        return {...result, history, renders, getStore: () => current.store!};
    }

    test('does not re-render on navigation when the channel has no sub-items', () => {
        const {history, renders, result} = renderSubItemsHook();
        const rendersBeforeNavigation = renders.count;

        act(() => {
            history.push('/team/channels/town-square/views/a');
            history.push('/team/channels/other');
        });

        expect(renders.count).toBe(rendersBeforeNavigation);
        expect(result.current.items).toHaveLength(0);
        expect(result.current.activeKey).toBeUndefined();
    });

    test('tracks navigation when the channel has sub-items', () => {
        const {history, result} = renderSubItemsHook(stateWithItems());
        expect(result.current.items).toHaveLength(2);
        expect(result.current.activeKey).toBeUndefined();

        act(() => {
            history.push('/team/channels/town-square/views/b');
        });
        expect(result.current.activeKey).toBe('plugin:b');

        act(() => {
            history.push('/team/channels/town-square');
        });
        expect(result.current.activeKey).toBeUndefined();
    });

    test('marks an item registered with a trailing slash active below its subpath', () => {
        const state = stateWithItems(jest.fn(() => [{id: 'b', label: 'Table view', subpath: 'views/b/'}]));
        const {result} = renderSubItemsHook(state, '/team/channels/town-square/views/b/details');

        expect(result.current.activeKey).toBe('plugin:b');
    });

    test('starts tracking navigation once sub-items appear', () => {
        const {history, replaceStoreState, result} = renderSubItemsHook(stateWithItems(jest.fn(() => [])), '/team/channels/town-square/views/a');
        expect(result.current.items).toHaveLength(0);
        expect(result.current.activeKey).toBeUndefined();

        replaceStoreState(stateWithItems(jest.fn(() => [{id: 'a', label: 'Board view', subpath: 'views/a'}])));
        expect(result.current.activeKey).toBe('plugin:a');

        act(() => {
            history.push('/team/channels/town-square');
        });
        expect(result.current.activeKey).toBeUndefined();
    });

    test('keeps the same items array when the state changes without changing the items', () => {
        const getItems = () => [{id: 'a', label: 'Board view', subpath: 'views/a'}];
        const {replaceStoreState, result} = renderSubItemsHook(stateWithItems(jest.fn(getItems)));
        const items = result.current.items;

        replaceStoreState(stateWithItems(jest.fn(getItems)));

        expect(result.current.items).toBe(items);
    });

    test('toggle stores the expanded state and removes the stored key when collapsing', () => {
        const storageKey = `${StoragePrefixes.CHANNEL_SIDEBAR_SUB_ITEMS_EXPANDED}user_id_team_id_channel_id`;
        const {getStore, result} = renderSubItemsHook({
            ...stateWithItems(),
            entities: {
                users: {currentUserId: 'user_id'},
                teams: {currentTeamId: 'team_id'},
            },
        });
        expect(result.current.isExpanded).toBe(false);
        expect(getStore().getState().storage.storage).not.toHaveProperty([storageKey]);

        act(() => {
            result.current.toggle();
        });
        expect(result.current.isExpanded).toBe(true);
        expect(getStore().getState().storage.storage[storageKey].value).toBe(true);

        act(() => {
            result.current.toggle();
        });
        expect(result.current.isExpanded).toBe(false);
        expect(getStore().getState().storage.storage).not.toHaveProperty([storageKey]);
    });

    describe('ancestor expansion', () => {
        const expandedKey = (itemKey: string) => `${StoragePrefixes.CHANNEL_SIDEBAR_SUB_ITEM_EXPANDED}user_id_team_id_channel_id_${itemKey}`;
        const item = (id: string, parentId?: string) => ({id, label: id, subpath: `views/${id}`, parentId});
        const stateWithTree = (items: Array<ReturnType<typeof item>>, expanded: Record<string, boolean> = {}) => ({
            ...stateWithItems(jest.fn(() => items)),
            entities: {
                users: {currentUserId: 'user_id'},
                teams: {currentTeamId: 'team_id'},
            },
            storage: {
                storage: Object.fromEntries(Object.entries(expanded).map(([key, value]) => [expandedKey(key), {value, timestamp: new Date()}])),
            },
        });
        const isExpanded = (store: Store<GlobalState>, itemKey: string) => store.getState().storage.storage[expandedKey(itemKey)]?.value;
        const activePath = '/team/channels/town-square/views/a';

        test('expands the new parent when the active item is moved under a collapsed item', () => {
            const {getStore, replaceStoreState, result} = renderSubItemsHook(stateWithTree([item('a'), item('p')]), activePath);
            expect(result.current.activeKey).toBe('plugin:a');
            expect(isExpanded(getStore(), 'plugin:p')).toBeUndefined();

            replaceStoreState(stateWithTree([item('p'), item('a', 'p')]));

            expect(result.current.activeKey).toBe('plugin:a');
            expect(isExpanded(getStore(), 'plugin:p')).toBe(true);
        });

        test('does not reopen an ancestor the user collapsed when the tree changes', () => {
            const {getStore, replaceStoreState} = renderSubItemsHook(stateWithTree([item('p'), item('a', 'p')]), activePath);
            expect(isExpanded(getStore(), 'plugin:p')).toBe(true);

            replaceStoreState(stateWithTree([item('p'), item('a', 'p'), item('b')], {'plugin:p': false}));
            expect(isExpanded(getStore(), 'plugin:p')).toBe(false);

            replaceStoreState(stateWithTree([item('q'), item('p', 'q'), item('a', 'p')], {'plugin:p': false}));
            expect(isExpanded(getStore(), 'plugin:p')).toBe(false);
            expect(isExpanded(getStore(), 'plugin:q')).toBe(true);
        });
    });
});
