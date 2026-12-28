// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, renderHook, waitFor} from '@testing-library/react';

import useBackstageListPaging, {SERVER_PAGE_SIZE} from './useBackstageListPaging';

type Item = {id: string; name: string};

const makeItems = (count: number, prefix = 'Item'): Item[] => Array.from({length: count}, (_, i) => ({
    id: `${prefix.toLowerCase()}${i + 1}`,
    name: `${prefix} ${i + 1}`,
}));

const matches = (item: Item, filter: string) => item.name.toLowerCase().includes(filter);
const getId = (item: Item) => item.id;

// Serves `total` items in server pages, failing the pages listed in `failPages`.
function serverPages(total: number, failPages: number[] = []) {
    const all = makeItems(total);
    return jest.fn(async (page: number, perPage: number) => {
        if (failPages.includes(page)) {
            return {error: {message: 'failed'}};
        }
        return {data: all.slice(page * perPage, (page + 1) * perPage)};
    });
}

describe('useBackstageListPaging', () => {
    describe('fetchPage', () => {
        test('fetches server pages of 200 until one comes back short', async () => {
            const fetchPage = serverPages(450);
            const {result} = renderHook(() => useBackstageListPaging({fetchPage, items: [], matches}));

            expect(result.current.loading).toBe(true);
            await waitFor(() => expect(result.current.loading).toBe(false));

            const all = makeItems(450);
            expect(fetchPage.mock.calls).toEqual([
                [0, SERVER_PAGE_SIZE, []],
                [1, SERVER_PAGE_SIZE, all.slice(0, 200)],
                [2, SERVER_PAGE_SIZE, all.slice(200, 400)],
            ]);
            expect(result.current.loadError).toBe('none');
        });

        test('fetches server pages of serverPageSize when given, so a full page of that size is not taken as the last', async () => {
            const fetchPage = serverPages(250);
            const {result} = renderHook(() => useBackstageListPaging({fetchPage, serverPageSize: 100, items: [], matches}));

            await waitFor(() => expect(result.current.loading).toBe(false));

            expect(fetchPage.mock.calls.map(([page, perPage]) => [page, perPage])).toEqual([[0, 100], [1, 100], [2, 100]]);
            expect(result.current.loadError).toBe('none');
        });

        test('stops at an empty page when the total is a multiple of the page size', async () => {
            const fetchPage = serverPages(400);
            const {result} = renderHook(() => useBackstageListPaging({fetchPage, items: [], matches}));

            await waitFor(() => expect(result.current.loading).toBe(false));

            expect(fetchPage).toHaveBeenCalledTimes(3);
            expect(result.current.loadError).toBe('none');
        });

        test('reports a partial failure when a later page fails, and stops fetching', async () => {
            const fetchPage = serverPages(1000, [1]);
            const {result} = renderHook(() => useBackstageListPaging({fetchPage, items: [], matches}));

            await waitFor(() => expect(result.current.loading).toBe(false));

            expect(fetchPage).toHaveBeenCalledTimes(2);
            expect(result.current.loadError).toBe('partial');
        });

        test('reports a full failure when the first page fails', async () => {
            const fetchPage = serverPages(1000, [0]);
            const {result} = renderHook(() => useBackstageListPaging({fetchPage, items: [], matches}));

            await waitFor(() => expect(result.current.loading).toBe(false));

            expect(fetchPage).toHaveBeenCalledTimes(1);
            expect(result.current.loadError).toBe('full');
        });

        test('reports a full failure when the first page rejects, and a partial one when a later page rejects', async () => {
            const firstRejects = jest.fn().mockRejectedValue(new Error('network'));
            const first = renderHook(() => useBackstageListPaging({fetchPage: firstRejects, items: [], matches}));
            await waitFor(() => expect(first.result.current.loading).toBe(false));
            expect(first.result.current.loadError).toBe('full');

            const laterRejects = jest.fn().
                mockResolvedValueOnce({data: makeItems(SERVER_PAGE_SIZE)}).
                mockRejectedValueOnce(new Error('network'));
            const later = renderHook(() => useBackstageListPaging({fetchPage: laterRejects, items: [], matches}));
            await waitFor(() => expect(later.result.current.loading).toBe(false));
            expect(laterRejects).toHaveBeenCalledTimes(2);
            expect(later.result.current.loadError).toBe('partial');
        });

        test('stops requesting pages once unmounted', async () => {
            let resolveFirst: (result: {data: Item[]}) => void = () => {};
            const fetchPage = jest.fn().
                mockReturnValueOnce(new Promise((resolve) => {
                    resolveFirst = resolve;
                })).
                mockResolvedValue({data: []});
            const {unmount} = renderHook(() => useBackstageListPaging({fetchPage, items: [], matches}));

            unmount();
            await act(async () => resolveFirst({data: makeItems(SERVER_PAGE_SIZE)}));

            expect(fetchPage).toHaveBeenCalledTimes(1);
        });

        test('stops the old load when fetchPage changes mid-load, and reports only the new one', async () => {
            let resolveOld: (result: {data: Item[]}) => void = () => {};
            const oldFetch = jest.fn().
                mockReturnValueOnce(new Promise((resolve) => {
                    resolveOld = resolve;
                })).
                mockResolvedValue({error: {message: 'failed'}});
            const newFetch = serverPages(10);
            const {result, rerender} = renderHook(
                ({fetchPage}) => useBackstageListPaging({fetchPage, items: [], matches}),
                {initialProps: {fetchPage: oldFetch}},
            );

            rerender({fetchPage: newFetch});
            await waitFor(() => expect(result.current.loading).toBe(false));
            await act(async () => resolveOld({data: makeItems(SERVER_PAGE_SIZE)}));

            expect(oldFetch).toHaveBeenCalledTimes(1);
            expect(newFetch).toHaveBeenCalledTimes(1);
            expect(result.current.loadError).toBe('none');
        });

        test('fetches nothing and stays loading while disabled', async () => {
            const fetchPage = serverPages(10);
            const {result, rerender} = renderHook(
                ({enabled}) => useBackstageListPaging({fetchPage, items: [], matches, enabled}),
                {initialProps: {enabled: false}},
            );

            expect(fetchPage).not.toHaveBeenCalled();
            expect(result.current.loading).toBe(true);

            rerender({enabled: true});
            await waitFor(() => expect(result.current.loading).toBe(false));
            expect(fetchPage).toHaveBeenCalledTimes(1);
        });
    });

    describe('already-loaded list', () => {
        test('loads with one fetchAll request and never fetches pages', async () => {
            const items = makeItems(260);
            const fetchAll = jest.fn().mockResolvedValue({data: items});
            const {result} = renderHook(() => useBackstageListPaging({fetchAll, items, matches}));

            expect(result.current.loading).toBe(true);
            await waitFor(() => expect(result.current.loading).toBe(false));

            expect(fetchAll).toHaveBeenCalledTimes(1);
            expect(fetchAll).toHaveBeenCalledWith();
            expect(result.current.loadError).toBe('none');
            expect(result.current.pageItems).toEqual(items.slice(0, 50));
            expect(result.current.footerProps).toMatchObject({startCount: 1, endCount: 50, total: 260});
        });

        test('reports a full failure when fetchAll fails', async () => {
            const fetchAll = jest.fn().mockResolvedValue({error: {message: 'failed'}});
            const {result} = renderHook(() => useBackstageListPaging({fetchAll, items: [], matches}));

            await waitFor(() => expect(result.current.loading).toBe(false));

            expect(result.current.loadError).toBe('full');
            expect(result.current.footerProps).toBeUndefined();
        });

        test('reports a full failure when fetchAll rejects', async () => {
            const fetchAll = jest.fn().mockRejectedValue(new Error('network'));
            const {result} = renderHook(() => useBackstageListPaging({fetchAll, items: makeItems(3), matches}));

            await waitFor(() => expect(result.current.loading).toBe(false));

            expect(result.current.loadError).toBe('full');
        });

        test('pages, searches and clamps a list the caller passes without any fetch', () => {
            const {result, rerender} = renderHook(
                ({items}) => useBackstageListPaging({items, matches}),
                {initialProps: {items: makeItems(120)}},
            );

            expect(result.current.loading).toBe(false);
            expect(result.current.loadError).toBe('none');

            act(() => result.current.footerProps!.onNext());
            act(() => result.current.footerProps!.onNext());
            expect(result.current.footerProps).toMatchObject({startCount: 101, endCount: 120, isLastPage: true});

            rerender({items: makeItems(60)});
            expect(result.current.footerProps).toMatchObject({startCount: 51, endCount: 60, total: 60});

            // Item 1 and Items 10-19.
            act(() => result.current.onSearchChange('Item 1'));
            expect(result.current.footerProps).toMatchObject({startCount: 1, endCount: 11, total: 11});
        });
    });

    describe('paging', () => {
        test('shows 50 items per page and moves between pages', () => {
            const items = makeItems(120);
            const {result} = renderHook(() => useBackstageListPaging({items, matches}));

            expect(result.current.pageItems).toEqual(items.slice(0, 50));
            expect(result.current.footerProps).toMatchObject({startCount: 1, endCount: 50, total: 120, isFirstPage: true, isLastPage: false});

            act(() => result.current.footerProps!.onNext());
            expect(result.current.pageItems).toEqual(items.slice(50, 100));
            expect(result.current.footerProps).toMatchObject({startCount: 51, endCount: 100, isFirstPage: false, isLastPage: false});

            act(() => result.current.footerProps!.onNext());
            expect(result.current.pageItems).toEqual(items.slice(100, 120));
            expect(result.current.footerProps).toMatchObject({startCount: 101, endCount: 120, isFirstPage: false, isLastPage: true});

            act(() => result.current.footerProps!.onPrevious());
            expect(result.current.pageItems).toEqual(items.slice(50, 100));
        });

        test('returns the lowercased search and every match across pages', () => {
            const items = makeItems(120);
            const {result} = renderHook(() => useBackstageListPaging({items, matches}));

            expect(result.current.filter).toBe('');
            expect(result.current.matchingItems).toEqual(items);

            // Item 1, Items 10-19 and Items 100-120.
            act(() => result.current.onSearchChange('ITEM 1'));

            expect(result.current.filter).toBe('item 1');
            expect(result.current.matchingItems).toEqual(items.filter((item) => matches(item, 'item 1')));
            expect(result.current.matchingItems).toHaveLength(32);
            expect(result.current.pageItems).toHaveLength(32);
        });

        test('has no footer when nothing matches', () => {
            const {result} = renderHook(() => useBackstageListPaging({items: makeItems(3), matches}));

            act(() => result.current.onSearchChange('nothing'));

            expect(result.current.pageItems).toEqual([]);
            expect(result.current.footerProps).toBeUndefined();
        });

        test('search finds items on any page, ignores case, and starts again at page 1', () => {
            const items = makeItems(120);
            const {result} = renderHook(() => useBackstageListPaging({items, matches}));

            act(() => result.current.footerProps!.onNext());
            act(() => result.current.footerProps!.onNext());

            act(() => result.current.onSearchChange('ITEM 11'));

            // Item 11 and Items 110-119.
            expect(result.current.pageItems.map(getId)).toEqual(['item11', ...Array.from({length: 10}, (_, i) => `item${110 + i}`)]);
            expect(result.current.footerProps).toMatchObject({startCount: 1, endCount: 11, total: 11, isFirstPage: true, isLastPage: true});

            act(() => result.current.onSearchChange(''));
            expect(result.current.footerProps).toMatchObject({startCount: 1, endCount: 50, total: 120});
        });

        test('moves back to the last page when the list shrinks, and stays there when it grows again', () => {
            const {result, rerender} = renderHook(
                ({items}) => useBackstageListPaging({items, matches}),
                {initialProps: {items: makeItems(101)}},
            );

            act(() => result.current.footerProps!.onNext());
            act(() => result.current.footerProps!.onNext());
            expect(result.current.pageItems.map(getId)).toEqual(['item101']);

            rerender({items: makeItems(100)});
            expect(result.current.footerProps).toMatchObject({startCount: 51, endCount: 100, total: 100, isLastPage: true});

            rerender({items: makeItems(101)});
            expect(result.current.footerProps).toMatchObject({startCount: 51, endCount: 100, total: 101, isLastPage: false});
        });
    });

    describe('onPageShown', () => {
        test('reports the shown page once loading is done', async () => {
            const items = makeItems(60);
            const onPageShown = jest.fn();
            const fetchAll = jest.fn().mockResolvedValue({data: items});
            const {result} = renderHook(() => useBackstageListPaging({fetchAll, items, matches, onPageShown, getId}));

            expect(onPageShown).not.toHaveBeenCalled();
            await waitFor(() => expect(result.current.loading).toBe(false));

            expect(onPageShown).toHaveBeenCalledTimes(1);
            expect(onPageShown).toHaveBeenCalledWith(items.slice(0, 50).map(getId));
        });

        test('reports again when the page changes or its items change, and not on unrelated re-renders', () => {
            const onPageShown = jest.fn();
            const {result, rerender} = renderHook(
                ({items, callback}) => useBackstageListPaging({items, matches, onPageShown: callback, getId}),
                {initialProps: {items: makeItems(60), callback: onPageShown}},
            );
            expect(onPageShown).toHaveBeenCalledTimes(1);

            // A new array and a new callback with the same items on the page.
            const laterCallback = jest.fn();
            rerender({items: makeItems(60), callback: laterCallback});
            rerender({items: makeItems(55), callback: laterCallback});
            expect(onPageShown).toHaveBeenCalledTimes(1);
            expect(laterCallback).not.toHaveBeenCalled();

            act(() => result.current.footerProps!.onNext());
            expect(laterCallback).toHaveBeenCalledTimes(1);
            expect(laterCallback).toHaveBeenLastCalledWith(['item51', 'item52', 'item53', 'item54', 'item55']);

            rerender({items: makeItems(55).filter((item) => item.id !== 'item53'), callback: laterCallback});
            expect(laterCallback).toHaveBeenCalledTimes(2);
            expect(laterCallback).toHaveBeenLastCalledWith(['item51', 'item52', 'item54', 'item55']);

            act(() => result.current.onSearchChange('item 52'));
            expect(laterCallback).toHaveBeenCalledTimes(3);
            expect(laterCallback).toHaveBeenLastCalledWith(['item52']);
        });

        test('reports an empty page when nothing matches', () => {
            const onPageShown = jest.fn();
            const {result} = renderHook(() => useBackstageListPaging({items: makeItems(3), matches, onPageShown, getId}));

            act(() => result.current.onSearchChange('nothing'));

            expect(onPageShown).toHaveBeenLastCalledWith([]);
        });
    });
});
