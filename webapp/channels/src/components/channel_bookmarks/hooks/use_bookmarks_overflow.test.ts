// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, renderHook} from '@testing-library/react';

import {useBookmarksOverflow} from './use_bookmarks_overflow';

function sizedElement(width: number) {
    const element = document.createElement('div');
    element.getBoundingClientRect = () => ({width} as DOMRect);
    return element;
}

// A 400px bar leaves 304px for items: two 100px items (plus gaps) fit.
function setup(initialOrder: string[]) {
    const hook = renderHook(({order}) => useBookmarksOverflow(order), {initialProps: {order: initialOrder}});
    act(() => {
        hook.result.current.containerRef(sizedElement(400) as HTMLDivElement);
        ['a', 'b', 'c', 'd', 'e'].forEach((id) => hook.result.current.registerItemRef(id, sizedElement(100)));
    });
    return hook;
}

describe('useBookmarksOverflow', () => {
    beforeEach(() => {
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    it('splits bookmarks that load after mount without waiting for the resize debounce', () => {
        const {result, rerender} = setup([]);

        rerender({order: ['a', 'b', 'c', 'd', 'e']});

        expect(result.current.visibleItems).toEqual(['a', 'b']);
        expect(result.current.overflowItems).toEqual(['c', 'd', 'e']);
    });

    it('recalculates the split when the order changes to another channel', () => {
        const {result, rerender} = setup(['a']);
        expect(result.current.visibleItems).toEqual(['a']);

        rerender({order: ['a', 'b', 'c', 'd', 'e']});

        expect(result.current.visibleItems).toEqual(['a', 'b']);
        expect(result.current.overflowItems).toEqual(['c', 'd', 'e']);
    });
});
