// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable no-underscore-dangle */

import {act, fireEvent, render, screen} from '@testing-library/react';
import React, {createRef} from 'react';

import {COMBINED_USER_ACTIVITY, DATE_LINE, START_OF_NEW_MESSAGES} from 'mattermost-redux/utils/post_list';

import DynamicVirtualizedList from './index';
import type {DynamicVirtualizedChildProps, DynamicVirtualizedListProps} from './index';

const mockResizeCallbacks = new Map<string, (height: number) => void>();

jest.mock('./list_item_size_observer', () => ({
    ListItemSizeObserver: {
        getInstance: () => ({
            observe: (itemId: string, _element: Element, callback: (height: number) => void) => {
                mockResizeCallbacks.set(itemId, callback);
                return () => mockResizeCallbacks.delete(itemId);
            },
        }),
    },
}));

const LIST_HEIGHT = 300;
const ROW_HEIGHT = 100;

// Like a post showing its header, the topmost row is taller than the others
const TOP_ROW_EXTRA_HEIGHT = 40;

describe('DynamicVirtualizedList', () => {
    let rowHeights: Record<string, number>;
    let scrollTops: WeakMap<HTMLElement, number>;
    let currentItemData: string[];
    let boundingRectNoise: number;

    const originalDescriptors = {
        offsetHeight: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetHeight'),
        scrollTop: Object.getOwnPropertyDescriptor(Element.prototype, 'scrollTop'),
        scrollHeight: Object.getOwnPropertyDescriptor(Element.prototype, 'scrollHeight'),
        getBoundingClientRect: Object.getOwnPropertyDescriptor(Element.prototype, 'getBoundingClientRect'),
    };

    const renderedRowHeight = (row: HTMLElement) => {
        const content = row.firstElementChild as HTMLElement | null;
        if (!content?.dataset.testid) {
            return 0;
        }

        return (rowHeights[content.dataset.testid] ?? ROW_HEIGHT) + (content.dataset.top === 'true' ? TOP_ROW_EXTRA_HEIGHT : 0);
    };

    const totalHeight = () => Array.from(document.querySelectorAll<HTMLElement>('.item_measurer')).
        reduce((total, row) => total + renderedRowHeight(row), 0);

    beforeAll(() => {
        Object.defineProperty(HTMLElement.prototype, 'offsetHeight', {
            configurable: true,
            get() {
                return this.classList.contains('item_measurer') ? renderedRowHeight(this) : 0;
            },
        });
        Object.defineProperty(Element.prototype, 'scrollTop', {
            configurable: true,
            get() {
                return scrollTops.get(this) ?? 0;
            },
            set(value: number) {
                scrollTops.set(this, Math.max(0, value));
            },
        });
        Object.defineProperty(Element.prototype, 'scrollHeight', {
            configurable: true,
            get() {
                return this.id === 'testList' ? totalHeight() : 0;
            },
        });
        Object.defineProperty(Element.prototype, 'getBoundingClientRect', {
            configurable: true,
            value() {
                const height = this.classList.contains('item_measurer') ? renderedRowHeight(this) + boundingRectNoise : 0;
                return {x: 0, y: 0, top: 0, left: 0, right: 0, bottom: height, width: 0, height, toJSON: () => ({})};
            },
        });
    });

    afterAll(() => {
        for (const [name, descriptor] of Object.entries(originalDescriptors)) {
            const target = name === 'offsetHeight' ? HTMLElement.prototype : Element.prototype;
            if (descriptor) {
                Object.defineProperty(target, name, descriptor);
            } else {
                Reflect.deleteProperty(target, name);
            }
        }
    });

    beforeEach(() => {
        mockResizeCallbacks.clear();
        scrollTops = new WeakMap();
        boundingRectNoise = 0;

        // item-0 is the newest item at the bottom, item-9 the oldest one at the top
        currentItemData = Array.from({length: 10}, (_, i) => `item-${i}`);
        rowHeights = Object.fromEntries(currentItemData.map((id) => [id, ROW_HEIGHT]));
    });

    const Row = ({itemId, previousItemId}: DynamicVirtualizedChildProps) => (
        <div
            data-testid={itemId}
            data-top={String(!previousItemId)}
        >
            {itemId}
        </div>
    );

    const baseProps: DynamicVirtualizedListProps = {
        id: 'testList',
        canLoadMorePosts: jest.fn(() => Promise.resolve()),
        children: Row,
        correctScrollToBottom: true,
        height: LIST_HEIGHT,
        initRangeToRender: [0, 9],
        initScrollToIndex: () => ({index: 0, position: 'end'}),
        itemData: [],
        onItemsRendered: jest.fn(),
        onScroll: jest.fn(),
        overscanCountBackward: 30,
        overscanCountForward: 30,
        scrollToFailed: jest.fn(),
        style: {},
        width: 500,
    };

    const renderList = (props: Partial<DynamicVirtualizedListProps> = {}) => {
        const result = render(
            <DynamicVirtualizedList
                {...baseProps}
                {...props}
                itemData={currentItemData}
            />,
        );

        const scroller = screen.getByRole('list').parentElement as HTMLElement;

        return {
            scroller,
            setProps: (nextProps: Partial<DynamicVirtualizedListProps>) => {
                result.rerender(
                    <DynamicVirtualizedList
                        {...baseProps}
                        {...nextProps}
                        itemData={currentItemData}
                    />,
                );
            },
            setItemData: (itemData: string[]) => {
                currentItemData = itemData;
                result.rerender(
                    <DynamicVirtualizedList
                        {...baseProps}
                        {...props}
                        itemData={itemData}
                    />,
                );
            },
        };
    };

    const userScrollTo = (scroller: HTMLElement, scrollTop: number) => {
        scroller.scrollTop = scrollTop;
        fireEvent.scroll(scroller);
    };

    const resizeRow = (itemId: string, height: number) => {
        rowHeights[itemId] = height;
        act(() => {
            mockResizeCallbacks.get(itemId)?.(renderedRowHeight(screen.getByTestId(itemId).parentElement as HTMLElement));
        });
    };

    test('starts scrolled to the bottom', () => {
        const {scroller} = renderList();

        expect(scroller.scrollTop).toBe(totalHeight() - LIST_HEIGHT);
    });

    test('keeps the visible rows in place when rows above the viewport change height', () => {
        const {scroller} = renderList();

        // item-9 is 140px tall, so item-5 starts at the top of the viewport and item-9 to item-6 are above it
        userScrollTo(scroller, 440);

        resizeRow('item-8', 250);
        expect(scroller.scrollTop).toBe(590);

        // Several rows can resize before the resulting scroll event is handled, e.g. when multiple images load at once
        resizeRow('item-6', 200);
        expect(scroller.scrollTop).toBe(690);

        resizeRow('item-7', 20);
        expect(scroller.scrollTop).toBe(610);
    });

    test('keeps the visible rows in place within a pixel when rows above the viewport get fractional heights', () => {
        const {scroller} = renderList();
        userScrollTo(scroller, 440);

        const visibleRowTop = () => {
            let top = 0;
            for (const row of document.querySelectorAll<HTMLElement>('.item_measurer')) {
                if (row.firstElementChild === screen.getByTestId('item-5')) {
                    return top - scroller.scrollTop;
                }
                top += renderedRowHeight(row);
            }
            throw new Error('item-5 is not rendered');
        };
        expect(visibleRowTop()).toBe(0);

        // Like images scaled to the width of the list, each resize would be overcompensated by up to a pixel if the
        // rounded up heights were used, adding up to 2px here
        resizeRow('item-8', 250.3);
        resizeRow('item-6', 180.6);
        resizeRow('item-7', 300.7);
        resizeRow('item-9', 160.4);

        expect(Math.abs(visibleRowTop())).toBeLessThan(1);

        // Scroll events in between don't let the error add up either
        fireEvent.scroll(scroller);
        resizeRow('item-8', 400.3);
        fireEvent.scroll(scroller);
        resizeRow('item-6', 120.9);

        expect(Math.abs(visibleRowTop())).toBeLessThan(1);
    });

    test('keeps the visible rows in place when a row partially above the viewport changes height', () => {
        const {scroller} = renderList();
        userScrollTo(scroller, 450);

        resizeRow('item-5', 250);

        expect(scroller.scrollTop).toBe(600);
    });

    test('does not change the scroll position when a visible row changes height', () => {
        const {scroller} = renderList();
        userScrollTo(scroller, 440);

        resizeRow('item-5', 250);

        expect(scroller.scrollTop).toBe(440);
    });

    test('does not change the scroll position when a row below the viewport changes height', () => {
        const {scroller} = renderList();
        userScrollTo(scroller, 440);

        resizeRow('item-1', 250);

        expect(scroller.scrollTop).toBe(440);
    });

    test('stays at the bottom when a row changes height while scrolled to the bottom', () => {
        const {scroller} = renderList();

        resizeRow('item-8', 250);

        expect(totalHeight()).toBe(1190);
        expect(scroller.scrollTop).toBe(totalHeight() - LIST_HEIGHT);
    });

    test('stays at the bottom when rows above the viewport grow before scrolling to the bottom is applied', () => {
        const {scroller} = renderList();
        expect(scroller.scrollTop).toBe(740);

        // The state update that scrolls to the bottom isn't applied until the end of act, like in browsers that
        // apply it after the next frame, where another image can finish loading and be observed before that
        act(() => {
            rowHeights['item-8'] = 250;
            mockResizeCallbacks.get('item-8')?.(renderedRowHeight(screen.getByTestId('item-8').parentElement as HTMLElement));
            rowHeights['item-7'] = 250;
            mockResizeCallbacks.get('item-7')?.(renderedRowHeight(screen.getByTestId('item-7').parentElement as HTMLElement));
        });

        expect(totalHeight()).toBe(1340);
        expect(scroller.scrollTop).toBe(totalHeight() - LIST_HEIGHT);
    });

    test('does not undo a scroll requested after a resize correction when another row above the viewport resizes', () => {
        const listRef = React.createRef<DynamicVirtualizedList>();
        render(
            <DynamicVirtualizedList
                {...baseProps}
                ref={listRef}
                itemData={currentItemData}
            />,
        );
        const scroller = screen.getByRole('list').parentElement as HTMLElement;
        userScrollTo(scroller, 440);

        resizeRow('item-8', 250);
        expect(scroller.scrollTop).toBe(590);

        // Neither the correction nor this scroll has been reported by a scroll event yet
        act(() => {
            listRef.current?.scrollTo(700);
        });
        expect(scroller.scrollTop).toBe(700);

        resizeRow('item-6', 200);
        expect(scroller.scrollTop).toBe(800);
    });

    test('does not change the scroll position when a row is measured for the first time above the viewport', () => {
        const {scroller, setItemData} = renderList({loaderId: 'loader'});
        userScrollTo(scroller, 440);

        // The parent compensates for rows added at the top based on the scroll height
        setItemData([...currentItemData, 'loader']);

        expect(screen.getByTestId('loader')).toBeInTheDocument();
        expect(scroller.scrollTop).toBe(440);
    });

    test('does not compensate twice for a row resized by the same update that changes the items', () => {
        const {scroller, setItemData} = renderList();
        userScrollTo(scroller, 440);

        // item-9 stops being the topmost row in this update, so it loses its extra height and that's already covered
        // by the parent's compensation for the update. The added items are not measured yet so they are not rendered.
        setItemData([...currentItemData, 'item-10', 'item-11']);
        resizeRow('item-9', ROW_HEIGHT);
        expect(scroller.scrollTop).toBe(440);

        // item-5 is now partially above the viewport
        resizeRow('item-5', 200);
        expect(scroller.scrollTop).toBe(540);

        // A later resize of item-9 is compensated from its height after the update
        resizeRow('item-9', 250);
        expect(scroller.scrollTop).toBe(690);
    });

    test('compensates for a row that resized before an update to the items and back to its measured height in it', () => {
        const {scroller, setItemData} = renderList();
        userScrollTo(scroller, 440);

        // item-9 grows from 140px to 180px before it's observed, then loses its extra height as the topmost row in the
        // update, so it's back at its measured size and the size observer has nothing to report. The parent only
        // compensates for the 40px it lost in the update.
        rowHeights['item-9'] = 140;
        setItemData([...currentItemData, 'item-10']);
        expect(scroller.scrollTop).toBe(480);

        resizeRow('item-9', 250);
        expect(scroller.scrollTop).toBe(590);
    });

    test('does not measure the rendered rows when items are added at the bottom', () => {
        const {scroller, setItemData} = renderList();
        userScrollTo(scroller, 440);

        const getBoundingClientRect = jest.spyOn(Element.prototype, 'getBoundingClientRect');
        try {
            setItemData(['item-new', ...currentItemData]);

            const measuredRows = getBoundingClientRect.mock.contexts.
                filter((element) => (element as Element).firstElementChild?.getAttribute('data-testid') !== 'item-new');
            expect(measuredRows).toHaveLength(0);
        } finally {
            getBoundingClientRect.mockRestore();
        }
    });

    test('keeps the visible rows in place when older items are rendered while scrolling up', async () => {
        const {scroller, setItemData} = renderList();
        userScrollTo(scroller, 440);
        setItemData([...currentItemData, 'item-10', 'item-11']);

        userScrollTo(scroller, 430);
        expect(screen.getByTestId('item-10')).toBeInTheDocument();
        await act(() => new Promise((resolve) => requestAnimationFrame(resolve)));

        // item-10 and item-11 add 240px above the viewport since item-11 is now the topmost row
        expect(scroller.scrollTop).toBe(670);
    });

    test('does not move when the size observer first reports older items rendered on a scaled display', async () => {
        // At a display scale like 1.0000000577, a 100px row's bounding box is 100.0000019px tall,
        // while the size observer reports 100px
        boundingRectNoise = 0.0000019;

        const {scroller, setItemData} = renderList();
        userScrollTo(scroller, 440);
        setItemData([...currentItemData, 'item-10', 'item-11']);

        userScrollTo(scroller, 430);
        await act(() => new Promise((resolve) => requestAnimationFrame(resolve)));
        expect(scroller.scrollTop).toBe(670);

        resizeRow('item-10', ROW_HEIGHT);
        resizeRow('item-11', ROW_HEIGHT);

        expect(scroller.scrollTop).toBe(670);
    });

    test('stays at the bottom when a row grows in the same update that changes the items', () => {
        const {scroller, setItemData} = renderList();
        expect(scroller.scrollTop).toBe(740);

        rowHeights['item-5'] = 250;
        setItemData([...currentItemData, 'item-10']);

        expect(scroller.scrollTop).toBe(totalHeight() - LIST_HEIGHT);
    });

    test('does not move to the bottom when a row grows in the same update that changes the items while scrolled up', () => {
        const {scroller, setItemData} = renderList();
        userScrollTo(scroller, 440);

        rowHeights['item-1'] = 250;
        setItemData([...currentItemData, 'item-10']);

        expect(scroller.scrollTop).toBe(440);
    });

    describe('when a row above the viewport shrinks while scrolled to the bottom', () => {
        const shrinkWithClampedScroll = (scroller: HTMLElement) => {
            expect(scroller.scrollTop).toBe(740);

            // The browser clamps scrollTop to the new maximum before the resize is observed
            rowHeights['item-8'] = 20;
            scroller.scrollTop = totalHeight() - LIST_HEIGHT;
            expect(scroller.scrollTop).toBe(660);

            resizeRow('item-8', 20);
        };

        test('stays at the bottom', () => {
            const {scroller} = renderList();

            shrinkWithClampedScroll(scroller);

            expect(scroller.scrollTop).toBe(totalHeight() - LIST_HEIGHT);
        });

        test('does not compensate a second time when not correcting the scroll to the bottom', () => {
            const {scroller} = renderList({correctScrollToBottom: false});

            shrinkWithClampedScroll(scroller);

            expect(scroller.scrollTop).toBe(660);
        });

        test('does not snap to the bottom when the list was near but not at the bottom', () => {
            const {scroller} = renderList();
            userScrollTo(scroller, 700);

            rowHeights['item-8'] = 20;
            scroller.scrollTop = totalHeight() - LIST_HEIGHT;
            expect(scroller.scrollTop).toBe(660);

            resizeRow('item-8', 20);

            expect(scroller.scrollTop).toBe(620);
        });

        test('keeps the position after a row above the viewport grows and shrinks before a scroll event', () => {
            const {scroller} = renderList({correctScrollToBottom: false});

            resizeRow('item-8', 180);
            expect(scroller.scrollTop).toBe(820);

            rowHeights['item-8'] = 140;
            scroller.scrollTop = totalHeight() - LIST_HEIGHT;
            expect(scroller.scrollTop).toBe(780);

            resizeRow('item-8', 140);

            expect(scroller.scrollTop).toBe(780);
        });

        test('does not compensate when several rows shrink before they are observed', () => {
            const {scroller} = renderList({correctScrollToBottom: false});

            rowHeights['item-8'] = 20;
            rowHeights['item-7'] = 20;
            scroller.scrollTop = totalHeight() - LIST_HEIGHT;
            expect(scroller.scrollTop).toBe(580);

            resizeRow('item-8', 20);
            resizeRow('item-7', 20);

            expect(scroller.scrollTop).toBe(580);
        });
    });

    test('compensates for a row that changed height before an update to the items is rendered', () => {
        const {scroller, setItemData} = renderList();
        userScrollTo(scroller, 440);

        // item-8 finishes loading an image, but the next update to the items is rendered before it's measured
        rowHeights['item-8'] = 250;
        setItemData([...currentItemData, 'item-10']);
        resizeRow('item-8', 250);

        expect(scroller.scrollTop).toBe(590);
    });

    describe('rows', () => {
        let renderedRows: DynamicVirtualizedChildProps[];

        const RecordingRow = (props: DynamicVirtualizedChildProps) => {
            renderedRows.push(props);
            return <Row {...props}/>;
        };

        beforeEach(() => {
            renderedRows = [];
        });

        test('passes each row its neighbors and the previous item that is a post', () => {
            const dateLine = DATE_LINE + 1551711600000;
            const combinedActivity = COMBINED_USER_ACTIVITY + 'joined-1_joined-2';
            currentItemData = ['item-0', dateLine, 'item-1', combinedActivity];
            renderList({children: RecordingRow});

            const rowsById = Object.fromEntries(renderedRows.map((row) => [row.itemId, row]));
            expect(rowsById['item-0']).toEqual({itemId: 'item-0', previousItemId: dateLine, nextItemId: '', previousPostId: 'item-1'});
            expect(rowsById['item-1']).toEqual({itemId: 'item-1', previousItemId: combinedActivity, nextItemId: dateLine, previousPostId: 'joined-1'});
            expect(rowsById[combinedActivity]).toEqual({itemId: combinedActivity, previousItemId: '', nextItemId: 'item-1', previousPostId: ''});
        });

        test('only renders the new row and the one it was added next to when an item is added at the bottom', () => {
            const {setItemData} = renderList({children: RecordingRow});
            expect(renderedRows).toHaveLength(10);
            renderedRows = [];

            setItemData(['item-new', ...currentItemData]);

            expect(renderedRows).toEqual([
                {itemId: 'item-0', previousItemId: 'item-1', nextItemId: 'item-new', previousPostId: 'item-1'},
                {itemId: 'item-new', previousItemId: 'item-0', nextItemId: '', previousPostId: 'item-0'},
            ]);
            expect(screen.getByTestId('item-new')).toBeInTheDocument();
            expect(screen.getByTestId('item-9')).toBeInTheDocument();
        });

        test('renders the row above a removed post again with its new previous post', () => {
            const dateLine = DATE_LINE + 1551711600000;
            currentItemData = ['item-0', dateLine, 'item-1', 'item-2'];
            const {setItemData} = renderList({children: RecordingRow});
            renderedRows = [];

            setItemData(['item-0', dateLine, 'item-2']);

            expect(renderedRows).toContainEqual({itemId: 'item-0', previousItemId: dateLine, nextItemId: '', previousPostId: 'item-2'});
        });

        test('renders the row above a removed separator again with its new previous item', () => {
            const newMessagesLine = START_OF_NEW_MESSAGES + 1551711600000;
            currentItemData = ['item-0', newMessagesLine, 'item-1', 'item-2'];
            const {setItemData} = renderList({children: RecordingRow});
            renderedRows = [];

            setItemData(['item-0', 'item-1', 'item-2']);

            expect(renderedRows).toEqual([
                {itemId: 'item-1', previousItemId: 'item-2', nextItemId: 'item-0', previousPostId: 'item-2'},
                {itemId: 'item-0', previousItemId: 'item-1', nextItemId: '', previousPostId: 'item-1'},
            ]);
        });

        test('renders every row again when the children function changes', () => {
            const {setProps} = renderList({children: RecordingRow});
            renderedRows = [];

            setProps({children: (props) => <RecordingRow {...props}/>});

            expect(renderedRows.map((row) => row.itemId).sort()).toEqual([...currentItemData].sort());
        });

        test('keeps the state of the rows when the children function changes', () => {
            const mounts: string[] = [];
            const StatefulRow = ({itemId}: {itemId: string}) => {
                React.useEffect(() => {
                    mounts.push(itemId);
                }, [itemId]);
                return <div data-testid={itemId}>{itemId}</div>;
            };
            const {setProps} = renderList({children: ({itemId}) => <StatefulRow itemId={itemId}/>});
            const mountedBefore = mounts.length;
            const rowBefore = screen.getByTestId('item-0');

            setProps({children: ({itemId}) => <StatefulRow itemId={itemId}/>});

            expect(mountedBefore).toBeGreaterThan(0);
            expect(mounts).toHaveLength(mountedBefore);
            expect(screen.getByTestId('item-0')).toBe(rowBefore);
        });
    });
});

const rowHeight = 100;
const listHeight = 300;
const itemCount = 11;

// Index 0 is the newest item (rendered at the bottom), the highest index is the oldest (at the top).
const itemData = Array.from({length: itemCount}, (_, i) => `item-${i}`);

// The item that is requested to be centered when the list is mounted.
const targetIndex = 5;

// Offset of the top of an item = total height of the items above it (the ones with a higher index).
// Centering an item of size `size` at `offset` gives round(offset - height / 2 + size / 2).
const centeredOffset = (aboveHeight: number) => Math.round((aboveHeight - (listHeight / 2)) + (rowHeight / 2));

describe('DynamicVirtualizedList: centered item', () => {
    const originalOffsetHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetHeight');
    const originalGetBoundingClientRect = Object.getOwnPropertyDescriptor(Element.prototype, 'getBoundingClientRect');

    beforeAll(() => {
        Object.defineProperty(HTMLElement.prototype, 'offsetHeight', {
            configurable: true,
            value: rowHeight,
        });
        Object.defineProperty(Element.prototype, 'getBoundingClientRect', {
            configurable: true,
            value() {
                const height = this.classList.contains('item_measurer') ? rowHeight : 0;
                return {x: 0, y: 0, top: 0, left: 0, right: 0, bottom: height, width: 0, height, toJSON: () => ({})};
            },
        });
    });

    afterAll(() => {
        if (originalOffsetHeight) {
            Object.defineProperty(HTMLElement.prototype, 'offsetHeight', originalOffsetHeight);
        } else {
            Reflect.deleteProperty(HTMLElement.prototype, 'offsetHeight');
        }
        if (originalGetBoundingClientRect) {
            Object.defineProperty(Element.prototype, 'getBoundingClientRect', originalGetBoundingClientRect);
        } else {
            Reflect.deleteProperty(Element.prototype, 'getBoundingClientRect');
        }
    });

    beforeEach(() => {
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    function setup({centerOffset = 0} = {}) {
        const listRef = createRef<DynamicVirtualizedList>();
        let outer: HTMLDivElement | null = null;

        // Record every write to scrollTop of the scroll container
        const scrollTopWrites: number[] = [];
        let scrollTop = 0;

        const props: DynamicVirtualizedListProps = {
            canLoadMorePosts: jest.fn(() => Promise.resolve()),
            children: ({itemId}) => <div>{itemId}</div>,
            height: listHeight,
            initRangeToRender: [0, itemCount - 1],
            initScrollToIndex: () => ({index: targetIndex, position: 'center', offset: centerOffset}),
            itemData,
            onItemsRendered: jest.fn(),
            onScroll: jest.fn(),
            outerRef: (element: HTMLDivElement | null) => {
                if (element && !outer) {
                    outer = element;
                    Object.defineProperty(element, 'scrollTop', {
                        configurable: true,
                        get: () => scrollTop,
                        set: (value: number) => {
                            scrollTopWrites.push(value);
                            scrollTop = value;
                        },
                    });
                }
            },
            overscanCountBackward: 10,
            overscanCountForward: 30,
            scrollToFailed: jest.fn(),
            style: {},
            width: 400,
            correctScrollToBottom: true,
        };

        const {rerender, unmount} = render(
            <DynamicVirtualizedList
                ref={listRef}
                {...props}
            />,
        );

        // Forget the writes made by the initial scroll
        const initialScrollTop = scrollTop;
        scrollTopWrites.length = 0;

        // Rows above the target change size, e.g. an image finished loading
        const growRowAboveTarget = (newHeight: number) => {
            act(() => {
                listRef.current!._handleNewMeasurements(itemData[targetIndex + 3], newHeight, false);
            });
        };

        // Replace the items of the list, e.g. when a post is deleted
        const setItemData = (newItemData: string[]) => {
            rerender(
                <DynamicVirtualizedList
                    ref={listRef}
                    {...props}
                    itemData={newItemData}
                />,
            );
        };

        return {
            listRef,
            unmount,
            setItemData,
            getOuter: () => outer!,
            getScrollTop: () => scrollTop,
            initialScrollTop,
            scrollTopWrites,
            growRowAboveTarget,
        };
    }

    test('the initial center scroll lands on the requested item', () => {
        const {initialScrollTop} = setup();

        expect(initialScrollTop).toBe(centeredOffset(rowHeight * (itemCount - 1 - targetIndex)));
    });

    test('keeps the item centered when a row above it grows after the initial scroll', () => {
        const {getScrollTop, growRowAboveTarget} = setup();

        // The row above the target gets 300px taller, which moves the target down by 300px
        growRowAboveTarget(rowHeight + 300);
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(getScrollTop()).toBe(centeredOffset((rowHeight * (itemCount - 1 - targetIndex)) + 300));
    });

    test('writes the absolute offset once for a burst of measurements', () => {
        const {scrollTopWrites, growRowAboveTarget} = setup();

        growRowAboveTarget(rowHeight + 100);
        growRowAboveTarget(rowHeight + 200);
        growRowAboveTarget(rowHeight + 300);
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(scrollTopWrites).toEqual([centeredOffset((rowHeight * (itemCount - 1 - targetIndex)) + 300)]);
    });

    test('does not apply the relative correction for rows added above while the item is held', () => {
        const {listRef, getOuter, scrollTopWrites} = setup();
        const outer = getOuter();

        // Rows are rendered above the list: the scroll height grows between the snapshot (first read)
        // and the update (later reads)
        let scrollHeightReads = 0;
        Object.defineProperty(outer, 'scrollHeight', {
            configurable: true,
            get: () => {
                scrollHeightReads += 1;
                return scrollHeightReads === 1 ? 1000 : 1400;
            },
        });
        const scrollBy = jest.fn();
        outer.scrollBy = scrollBy;

        act(() => {
            listRef.current!.setState({localOlderPostsToRender: [0, 3]});
        });
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(scrollBy).not.toHaveBeenCalled();
        expect(scrollTopWrites).toEqual([]);
    });

    test('applies the relative correction for rows added above when no item is held', () => {
        const {listRef, getOuter, scrollTopWrites} = setup();
        const outer = getOuter();

        // Let the hold expire
        act(() => {
            jest.advanceTimersByTime(31000);
        });
        scrollTopWrites.length = 0;

        let scrollHeightReads = 0;
        Object.defineProperty(outer, 'scrollHeight', {
            configurable: true,
            get: () => {
                scrollHeightReads += 1;
                return scrollHeightReads === 1 ? 1000 : 1400;
            },
        });
        outer.scrollBy = jest.fn();

        act(() => {
            listRef.current!.setState({localOlderPostsToRender: [0, 3]});
        });
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(outer.scrollBy).toHaveBeenCalledWith(0, 400);
    });

    test('ignores a relative scrollTo() requested by the parent while the item is held, and applies it afterwards', () => {
        const {listRef, getOuter, scrollTopWrites} = setup();
        const outer = getOuter();
        const scrollBy = jest.fn();
        outer.scrollBy = scrollBy;

        act(() => {
            listRef.current!.scrollTo(900, 400, true);
        });
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(scrollBy).not.toHaveBeenCalled();
        expect(scrollTopWrites).toEqual([]);

        act(() => {
            jest.advanceTimersByTime(31000);
        });
        act(() => {
            listRef.current!.scrollTo(900, 400, true);
        });
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(scrollBy).toHaveBeenCalledWith(0, 400);
    });

    test('keeps the requested offset when re-centering', () => {
        const {getScrollTop, growRowAboveTarget} = setup({centerOffset: 40});

        growRowAboveTarget(rowHeight + 300);
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(getScrollTop()).toBe(centeredOffset((rowHeight * (itemCount - 1 - targetIndex)) + 300) + 40);
    });

    test('releases the hold when the item is no longer in the list', () => {
        const {listRef, setItemData} = setup();
        expect(listRef.current!._isCenteredItemHeld()).toBe(true);

        act(() => {
            setItemData(itemData.filter((id) => id !== itemData[targetIndex]));
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(false);
    });

    test('releases the hold when the owner requests another position', () => {
        const {listRef} = setup();

        act(() => {
            listRef.current!.scrollToItem(2, 'start');
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(false);
    });

    test('releases the hold when the owner requests the bottom, e.g. after sending a message', () => {
        const {listRef} = setup();
        expect(listRef.current!._isCenteredItemHeld()).toBe(true);

        act(() => {
            listRef.current!.scrollToItem(0, 'end');
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(false);
    });

    test('keeps the hold when the list itself keeps the bottom', () => {
        const {listRef} = setup();

        // The list requests the bottom itself whenever it measures that it is at the bottom
        act(() => {
            listRef.current!._heightChange(listHeight, Number.MAX_SAFE_INTEGER);
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(true);
    });

    test('stops re-centering after the user interacts with the list', () => {
        const {listRef, getOuter, getScrollTop, initialScrollTop, growRowAboveTarget} = setup();
        const recenterHeldItem = jest.spyOn(listRef.current!, '_recenterHeldItem');

        fireEvent.wheel(getOuter());
        growRowAboveTarget(rowHeight + 300);
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(recenterHeldItem).not.toHaveBeenCalled();
        expect(getScrollTop()).toBe(initialScrollTop + 300);
    });

    test('stops re-centering after the hold time has passed', () => {
        const {listRef, getScrollTop, initialScrollTop, growRowAboveTarget} = setup();
        const recenterHeldItem = jest.spyOn(listRef.current!, '_recenterHeldItem');

        act(() => {
            jest.advanceTimersByTime(31000);
        });
        growRowAboveTarget(rowHeight + 300);
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(recenterHeldItem).not.toHaveBeenCalled();
        expect(getScrollTop()).toBe(initialScrollTop + 300);
    });

    test('the held item wins over keeping the bottom while it is held', () => {
        const {listRef, getOuter, getScrollTop, growRowAboveTarget} = setup();
        const scrollToBottom = jest.spyOn(listRef.current!, '_scrollToBottom');

        // The list is scrolled to the very bottom, so that a measurement would normally keep the bottom
        getOuter().scrollTop = 100000;
        growRowAboveTarget(rowHeight + 300);
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(scrollToBottom).not.toHaveBeenCalled();
        expect(getScrollTop()).toBe(centeredOffset((rowHeight * (itemCount - 1 - targetIndex)) + 300));
    });

    test('keeps the bottom once the item is no longer held', () => {
        const {listRef, getOuter, growRowAboveTarget} = setup();
        const scrollToBottom = jest.spyOn(listRef.current!, '_scrollToBottom');

        act(() => {
            jest.advanceTimersByTime(31000);
        });
        getOuter().scrollTop = 100000;
        growRowAboveTarget(rowHeight + 300);

        expect(scrollToBottom).toHaveBeenCalled();
    });

    test('re-centers the held item when the height of the list changes', () => {
        const {listRef, getOuter, getScrollTop} = setup();
        const scrollToBottom = jest.spyOn(listRef.current!, '_scrollToBottom');

        // The list was at the bottom before the height changed
        getOuter().scrollTop = 0;
        act(() => {
            listRef.current!._heightChange(listHeight, Number.MAX_SAFE_INTEGER);
            jest.advanceTimersByTime(200);
        });

        expect(scrollToBottom).not.toHaveBeenCalled();
        expect(getScrollTop()).toBe(centeredOffset(rowHeight * (itemCount - 1 - targetIndex)));
    });

    test('re-centers the held item when the width of the list changes', () => {
        const {listRef, getOuter, getScrollTop} = setup();
        const scrollToBottom = jest.spyOn(listRef.current!, '_scrollToBottom');

        getOuter().scrollTop = 0;
        act(() => {
            listRef.current!._widthChange(listHeight, Number.MAX_SAFE_INTEGER);
            jest.advanceTimersByTime(200);
        });

        expect(scrollToBottom).not.toHaveBeenCalled();
        expect(getScrollTop()).toBe(centeredOffset(rowHeight * (itemCount - 1 - targetIndex)));
    });

    test('keeps the item centered when a new message arrives and more than half a screen is below it', () => {
        const {listRef, setItemData} = setup();

        // 200px are below the item, half of the list is 150px
        act(() => {
            listRef.current!.scrollToItem(2, 'center');
        });

        act(() => {
            setItemData(['item-new', ...itemData]);
        });
        act(() => {
            listRef.current!._handleNewMeasurements('item-new', rowHeight, false);
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(true);
    });

    test('follows a new message when the held item can no longer be centered with the new row below it', () => {
        const {listRef, getOuter, getScrollTop, setItemData} = setup();

        // The newest item is 50px high, so it is centered when 125px are below it
        act(() => {
            listRef.current!.scrollToItem(0, 'center');
        });
        act(() => {
            listRef.current!._handleNewMeasurements(itemData[0], rowHeight / 2, false);
        });
        act(() => {
            jest.advanceTimersByTime(100);
        });
        expect(listRef.current!._isCenteredItemHeld()).toBe(true);

        Object.defineProperty(getOuter(), 'scrollHeight', {configurable: true, value: ((itemCount + 1) * rowHeight) - (rowHeight / 2)});

        // The new row (100px) is added and then measured, as it is in the browser. It is counted: 100 < 125
        act(() => {
            setItemData(['item-new', ...itemData]);
        });
        act(() => {
            listRef.current!._handleNewMeasurements('item-new', rowHeight, false);
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(false);
        expect(getScrollTop()).toBe(((itemCount + 1) * rowHeight) - (rowHeight / 2) - listHeight);
    });

    test('keeps the item centered when it is exactly centered with the new row below it', () => {
        const {listRef, setItemData} = setup();

        // 100px of the new row will be below the item, (300 - 100) / 2 = 100px are needed
        act(() => {
            listRef.current!.scrollToItem(0, 'center');
        });
        act(() => {
            setItemData(['item-new', ...itemData]);
        });
        act(() => {
            listRef.current!._handleNewMeasurements('item-new', rowHeight, false);
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(true);
    });

    test('keeps a tall held item centered when a new message arrives', () => {
        const {listRef, setItemData} = setup();

        // The item is higher than the list, so it is held even with nothing below it
        act(() => {
            listRef.current!.scrollToItem(0, 'center');
        });
        act(() => {
            listRef.current!._handleNewMeasurements(itemData[0], listHeight + rowHeight, false);
        });
        act(() => {
            jest.advanceTimersByTime(100);
        });

        act(() => {
            setItemData(['item-new', ...itemData]);
        });
        act(() => {
            listRef.current!._handleNewMeasurements('item-new', rowHeight, false);
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(true);
    });

    test('is not released by a size change after a new message was seen', () => {
        const {listRef, setItemData} = setup();

        act(() => {
            listRef.current!.scrollToItem(0, 'center');
        });
        act(() => {
            setItemData(['item-new', ...itemData]);
        });
        act(() => {
            listRef.current!._handleNewMeasurements('item-new', rowHeight, false);
        });
        expect(listRef.current!._isCenteredItemHeld()).toBe(true);

        // Not a new message: only the held item changes its size, which makes it near the bottom
        act(() => {
            listRef.current!._handleNewMeasurements(itemData[0], rowHeight / 2, false);
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(true);
    });

    test('counts all rows of several new messages that arrive together', () => {
        const {listRef, setItemData} = setup();

        // The newest item is 50px high, 125px must be below it. One new row (100px) would release it
        act(() => {
            listRef.current!.scrollToItem(0, 'center');
        });
        act(() => {
            listRef.current!._handleNewMeasurements(itemData[0], rowHeight / 2, false);
        });
        act(() => {
            jest.advanceTimersByTime(100);
        });

        act(() => {
            setItemData(['item-new2', 'item-new1', ...itemData]);
        });
        act(() => {
            listRef.current!._handleNewMeasurements('item-new2', rowHeight, false);
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(true);
    });

    test('is not released when the newest message is removed', () => {
        const {listRef, setItemData} = setup();

        act(() => {
            listRef.current!.scrollToItem(1, 'center');
        });
        act(() => {
            setItemData(itemData.slice(1));
        });

        expect(listRef.current!._isCenteredItemHeld()).toBe(true);
    });

    test('does not re-center and removes its listeners when the list is unmounted', () => {
        const {getOuter, getScrollTop, unmount, growRowAboveTarget} = setup();
        const removeEventListener = jest.spyOn(getOuter(), 'removeEventListener');
        const scrollTopBefore = getScrollTop();

        // A re-center is pending
        growRowAboveTarget(rowHeight + 300);
        unmount();
        act(() => {
            jest.advanceTimersByTime(200);
        });

        expect(getScrollTop()).toBe(scrollTopBefore);
        expect(jest.getTimerCount()).toBe(0);
        ['wheel', 'touchstart', 'mousedown', 'keydown'].forEach((eventName) => {
            expect(removeEventListener).toHaveBeenCalledWith(eventName, expect.any(Function));
        });
    });
});
