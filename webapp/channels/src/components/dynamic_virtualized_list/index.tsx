// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable no-underscore-dangle */

import memoizeOne from 'memoize-one';
import {createElement, PureComponent, type JSX} from 'react';

import {getPreviousPostId} from 'utils/post_utils';

import {roundItemHeight} from './item_height';
import ListItem from './list_item';

const atBottomMargin = 10;

// After a "center" scroll request (e.g. opening a permalink) the requested item is kept centered
// while rows above it finish measuring (images, link previews, attachments). The hold ends on user
// input or after this time.
const centeredItemHoldMs = 30000;

// Wait for the burst of row measurements (and any pending relative scroll correction) to settle
// before re-centering.
const recenterDebounceMs = 80;

const userInteractionEvents = ['wheel', 'touchstart', 'mousedown', 'keydown'] as const;

export type InitialScrollIndex = {
    index: number;
    position: 'start' | 'center' | 'end';
    offset?: number;
};

export type OnScrollArgs = {
    scrollDirection: 'backward' | 'forward';
    scrollOffset: number;
    scrollUpdateWasRequested: boolean;
    clientHeight: number;
    scrollHeight: number;
};

export type OnItemsRenderedArgs = {
    overscanStartIndex: number;
    overscanStopIndex: number;
    visibleStartIndex: number;
    visibleStopIndex: number;
};

// A row is only re-rendered when these or the children function change, so children must not read anything else
// that can change. children is called as a function rather than rendered as a component, so it must not use hooks.
// itemData is ordered newest first, so the previous item is the older one.
export interface DynamicVirtualizedChildProps {
    itemId: string;
    previousItemId: string;
    nextItemId: string;
    previousPostId: string;
}

interface RenderedItem extends DynamicVirtualizedChildProps {
    children: DynamicVirtualizedListProps['children'];
    element: JSX.Element;
}

export interface DynamicVirtualizedListProps {
    canLoadMorePosts: (id: 'BEFORE_ID' | 'AFTER_ID' | undefined) => Promise<void>;
    children: (childProps: DynamicVirtualizedChildProps) => JSX.Element;
    height: number;
    initRangeToRender: number[];
    initScrollToIndex: () => InitialScrollIndex;
    innerRef?: React.MutableRefObject<HTMLDivElement | null> | React.RefCallback<HTMLDivElement>;
    itemData: string[];
    onItemsRendered: (args: OnItemsRenderedArgs) => void;
    onScroll: (scrollArgs: OnScrollArgs) => void;
    outerRef?: React.MutableRefObject<HTMLDivElement | null> | React.RefCallback<HTMLDivElement>;
    overscanCountBackward: number;
    overscanCountForward: number;
    scrollToFailed: (index: number) => void;
    style: React.CSSProperties;
    width: number;

    id?: string;
    className?: string;
    correctScrollToBottom?: boolean;
    innerListStyle?: React.CSSProperties;
    loaderId?: string;
}

// The item that was last requested with align 'center' and is kept centered, see _recenterHeldItem.
interface HeldItem {
    id: string;
    index: number;
    offset: number;
    since: number;
    newestId: string;
}

interface State {
    scrollDirection: 'backward' | 'forward';
    scrolledToInitIndex: boolean;
    scrollOffset: number;
    scrollUpdateWasRequested: boolean;
    scrollDelta: number;
    scrollHeight: number;
    localOlderPostsToRender: unknown[];
}

interface ListMetadata {
    itemOffsetMap: Partial<Record<string, number>>;
    itemSizeMap: Partial<Record<string, number>>;
    totalMeasuredSize: number;
    atBottom: boolean;
}

interface RenderedRow {
    height: number;
    startsAboveViewport: boolean;
}

interface DynamicVirtualizedListSnapshot {
    previousScrollTop: number;
    previousScrollHeight: number;
    renderedRows?: Map<string, RenderedRow>;
    wasAtBottom: boolean;
}

export class DynamicVirtualizedList extends PureComponent<DynamicVirtualizedListProps, State> {
    private _listMetaData: ListMetadata = {
        itemOffsetMap: {},
        itemSizeMap: {},
        totalMeasuredSize: 0,
        atBottom: true,
    };

    private _itemStyleCache: Partial<Record<string, unknown>> = {};
    private _renderedItems = new Map<string, RenderedItem>();
    private _innerRef: HTMLDivElement | null = null;
    private _outerRef: HTMLDivElement | null = null;
    private _scrollCorrectionInProgress = false;
    private _scrollByCorrection: number | null = null;
    private _keepScrollPosition = false;
    private _keepScrollToBottom = false;
    private _scrollTopAfterResizeCorrection: number | null = null;

    // Unrounded row heights and the part of the resize corrections that couldn't be applied to the whole pixel
    // scroll position yet. Rows can have fractional heights (e.g. images scaled to the list width), so compensating
    // with the rounded up sizes would be off by up to a pixel per resize, and that adds up over several resizes.
    private _exactItemSizeMap: Partial<Record<string, number>> = {};
    private _resizeCorrectionRemainder = 0;
    private _mountingCorrections = 0;
    private _correctedInstances = 0;
    private _heldItem: HeldItem | null = null;
    private _recenterTimer: ReturnType<typeof setTimeout> | null = null;

    static defaultProps = {
        itemData: undefined,
        overscanCountForward: 30,
        overscanCountBackward: 10,
    };

    state = {
        scrollDirection: 'backward' as State['scrollDirection'],
        scrolledToInitIndex: false,
        scrollOffset: 0,
        scrollUpdateWasRequested: false,
        scrollDelta: 0,
        scrollHeight: 0,
        localOlderPostsToRender: [],
    };

    // Always use explicit constructor for React components.
    // It produces less code after transpilation. (#26)
    // eslint-disable-next-line no-useless-constructor
    constructor(props: DynamicVirtualizedListProps) {
        super(props);
    }

    private scrollBy = (scrollOffset: number, scrollBy: number | undefined) => () => {
        const element = this._outerRef;
        if (element) {
            if (typeof element.scrollBy === 'function' && scrollBy) {
                element.scrollBy(0, scrollBy);
            } else if (scrollOffset) {
                element.scrollTop = scrollOffset;
            }
            this._scrollTopAfterResizeCorrection = null;
        }

        this._scrollCorrectionInProgress = false;
    };

    public scrollTo(scrollOffset: number, scrollByValue?: number, useAnimationFrame = false) {
        this._syncHeldItem();

        if (scrollByValue !== undefined && this._isCenteredItemHeld()) {
            // A relative correction (e.g. for rows that were added above, requested by this list or by
            // its parent) is applied in an animation frame, i.e. after the held item has been re-centered,
            // and would move the list away from it again. The held item is re-centered instead.
            this._recenterHeldItem();
            return;
        }

        this._scrollCorrectionInProgress = true;
        this.setState(
            (prevState) => ({
                scrollDirection: prevState.scrollOffset >= scrollOffset ? 'backward' : 'forward',
                scrollOffset,
                scrollUpdateWasRequested: true,
            }),
            () => {
                if (useAnimationFrame) {
                    this._scrollByCorrection = window.requestAnimationFrame(
                        this.scrollBy(
                            this.state.scrollOffset,
                            scrollByValue,
                        ),
                    );
                } else {
                    this.scrollBy(
                        this.state.scrollOffset,
                        scrollByValue,
                    )();
                }
            },
        );

        this.forceUpdate();
    }

    scrollToItem(index: number, align: string, offset = 0) {
        this._scrollToItem(index, align, offset, false);
    }

    // Requests made by the list itself to keep the bottom (see _scrollToBottom) are internal. Unlike the
    // requests made by the owner of the list, they do not end the hold of a centered item.
    _scrollToItem(index: number, align: string, offset: number, internal: boolean) {
        const {scrollOffset} = this.state;

        //Ideally the below scrollTo works fine but firefox has 6px issue and stays 6px from bottom when corrected
        //so manually keeping scroll position bottom for now
        const element = this._outerRef;
        if (!element) {
            return;
        }

        if (align === 'center' && index >= 0) {
            this._heldItem = {id: this.props.itemData[index], index, offset, since: Date.now(), newestId: this.props.itemData[0]};
        } else if (!(internal && align === 'end')) {
            // A newer request from the owner replaces the centered one. The list itself requests 'end'
            // whenever it measures that it is at the bottom, which must not end the hold.
            this._releaseCenteredItem();
        }

        if (index === 0 && align === 'end') {
            this.scrollTo(element.scrollHeight - this.props.height);
            return;
        }

        const offsetOfItem = getOffsetForIndexAndAlignment(
            this.props,
            index,
            align,
            scrollOffset,
            this._listMetaData,
        );
        if (!offsetOfItem) {
            const itemSize = getItemSize(this.props, index, this._listMetaData);
            if (!itemSize && this.props.scrollToFailed) {
                if (this.state.scrolledToInitIndex) {
                    this.props.scrollToFailed(index);
                }
            }
        }

        this.scrollTo(offsetOfItem + offset);
    }

    componentDidMount() {
        userInteractionEvents.forEach((eventName) => {
            this._outerRef?.addEventListener(eventName, this._markUserInteracted, {passive: true});
        });

        this._commitHook();
    }

    getSnapshotBeforeUpdate(
        prevProps: DynamicVirtualizedListProps,
        prevState: State,
    ): DynamicVirtualizedListSnapshot | null {
        const element = this._outerRef;
        if (!element) {
            return null;
        }

        const localOlderPostsToRenderChanged = prevState.localOlderPostsToRender[0] !== this.state.localOlderPostsToRender[0] ||
            prevState.localOlderPostsToRender[1] !== this.state.localOlderPostsToRender[1];
        const itemDataChanged = prevProps.itemData !== this.props.itemData && prevState.scrolledToInitIndex;
        if (!localOlderPostsToRenderChanged && !itemDataChanged) {
            return null;
        }

        // Only rows added or removed at the top change the size of rendered rows in the same commit (e.g. a post losing
        // its header), and that's when the parent compensates for the change in scroll height
        const rowsChangedAtTop = itemDataChanged &&
            prevProps.itemData[0] === this.props.itemData[0] &&
            (prevProps.itemData.length !== this.props.itemData.length || prevProps.itemData[prevProps.itemData.length - 1] !== this.props.itemData[this.props.itemData.length - 1]);

        return {
            previousScrollTop: element.scrollTop,
            previousScrollHeight: element.scrollHeight,
            renderedRows: rowsChangedAtTop ? this._getRenderedRows(prevProps.itemData, this._getScrollTopBeforeResize(element)) : undefined,
            wasAtBottom: prevProps.height + element.scrollTop >= this._listMetaData.totalMeasuredSize - atBottomMargin,
        };
    }

    componentDidUpdate(
        prevProps: DynamicVirtualizedListProps,
        prevState: State,
        snapshot: DynamicVirtualizedListSnapshot | null,
    ) {
        if (this.state.scrolledToInitIndex) {
            const {
                scrollDirection,
                scrollOffset,
                scrollUpdateWasRequested,
                scrollHeight,
            } = this.state;

            const {
                scrollDirection: prevScrollDirection,
                scrollOffset: prevScrollOffset,
                scrollUpdateWasRequested: prevScrollUpdateWasRequested,
                scrollHeight: previousScrollHeight,
            } = prevState;

            if (
                scrollDirection !== prevScrollDirection ||
                scrollOffset !== prevScrollOffset ||
                scrollUpdateWasRequested !== prevScrollUpdateWasRequested ||
                scrollHeight !== previousScrollHeight
            ) {
                this._callPropsCallbacks();
            }
            if (!prevState.scrolledToInitIndex) {
                this._keepScrollPosition = false;
                this._keepScrollToBottom = false;
            }
        }

        this._commitHook();
        if (prevProps.itemData !== this.props.itemData) {
            if (snapshot?.renderedRows) {
                this._applyResizesFromDataChange(snapshot.renderedRows, snapshot.wasAtBottom);
            }
            this._dataChange();
            this._syncHeldItem();
        }

        if (prevProps.height !== this.props.height) {
            this._heightChange(prevProps.height, prevState.scrollOffset);
        }

        if (prevState.scrolledToInitIndex !== this.state.scrolledToInitIndex) {
            this._dataChange(); // though this is not data change we are checking for first load change
        }

        if (prevProps.width !== this.props.width) {
            this._widthChange(prevProps.height, prevState.scrollOffset);
        }

        if (prevState.localOlderPostsToRender[0] !== this.state.localOlderPostsToRender[0] ||
            prevState.localOlderPostsToRender[1] !== this.state.localOlderPostsToRender[1]
        ) {
            if (this._outerRef && snapshot) {
                const postlistScrollHeight = this._outerRef.scrollHeight;

                const scrollValue = snapshot.previousScrollTop + (postlistScrollHeight - snapshot.previousScrollHeight);

                this.scrollTo(
                    scrollValue,
                    scrollValue - snapshot.previousScrollTop,
                    true,
                );
            }
        }
    }

    componentWillUnmount() {
        if (this._scrollByCorrection) {
            window.cancelAnimationFrame(this._scrollByCorrection);
        }

        if (this._recenterTimer) {
            clearTimeout(this._recenterTimer);
            this._recenterTimer = null;
        }

        userInteractionEvents.forEach((eventName) => {
            this._outerRef?.removeEventListener(eventName, this._markUserInteracted);
        });
    }

    _callOnItemsRendered = memoizeOne((overscanStartIndex, overscanStopIndex, visibleStartIndex, visibleStopIndex) =>
        this.props.onItemsRendered({
            overscanStartIndex,
            overscanStopIndex,
            visibleStartIndex,
            visibleStopIndex,
        }),
    );

    _callOnScroll = memoizeOne((scrollDirection, scrollOffset, scrollUpdateWasRequested, scrollHeight, clientHeight) =>
        this.props.onScroll({
            scrollDirection,
            scrollOffset,
            scrollUpdateWasRequested,
            scrollHeight,
            clientHeight,
        }),
    );

    _callPropsCallbacks() {
        const {itemData, height} = this.props;
        const {
            scrollDirection,
            scrollOffset,
            scrollUpdateWasRequested,
            scrollHeight,
        } = this.state;
        const itemCount = itemData.length;

        if (typeof this.props.onItemsRendered === 'function') {
            if (itemCount > 0) {
                const [
                    overscanStartIndex,
                    overscanStopIndex,
                    visibleStartIndex,
                    visibleStopIndex,
                ] = this._getRangeToRender();

                this._callOnItemsRendered(
                    overscanStartIndex,
                    overscanStopIndex,
                    visibleStartIndex,
                    visibleStopIndex,
                );

                if (
                    scrollDirection === 'backward' &&
                    scrollOffset < 1000 &&
                    overscanStopIndex !== itemCount - 1
                ) {
                    const sizeOfNextElement = getItemSize(
                        this.props,
                        overscanStopIndex + 1,
                        this._listMetaData,

                        // @ts-expect-error This is a pre-existing issue that's been around since the initial commit
                        // of mattermost/dynamic-virtualized-list
                    ).size;

                    if (!sizeOfNextElement && this.state.scrolledToInitIndex) {
                        this.setState((prevState) => {
                            if (
                                prevState.localOlderPostsToRender[0] !==
                                overscanStopIndex + 1
                            ) {
                                return {
                                    localOlderPostsToRender: [
                                        overscanStopIndex + 1,
                                        overscanStopIndex + 50,
                                    ],
                                };
                            }
                            return null;
                        });
                    }
                }
            }
        }

        if (typeof this.props.onScroll === 'function') {
            this._callOnScroll(
                scrollDirection,
                scrollOffset,
                scrollUpdateWasRequested,
                scrollHeight,
                height,
            );
        }
    }

    // This method is called after mount and update.
    // List implementations can override this method to be notified.
    _commitHook = () => {
        if (
            !this.state.scrolledToInitIndex &&
            Object.keys(this._listMetaData.itemOffsetMap).length
        ) {
            const {index, position, offset} = this.props.initScrollToIndex();
            this.scrollToItem(index, position, offset);
            this.setState({
                scrolledToInitIndex: true,
            });

            if (index === 0) {
                this._keepScrollToBottom = true;
            } else {
                this._keepScrollPosition = true;
            }
        }
    };

    // This method is called when data changes
    // List implementations can override this method to be notified.
    _dataChange = () => {
        if (this._listMetaData.totalMeasuredSize < this.props.height) {
            this.props.canLoadMorePosts(undefined);
        }
    };

    _getRenderedRows = (itemData: string[], scrollTop: number) => {
        const renderedRows = new Map<string, RenderedRow>();
        const rows = this._innerRef?.children;
        if (!rows || rows.length !== itemData.length) {
            return renderedRows;
        }

        const {itemOffsetMap} = this._listMetaData;

        // Rows are rendered in reverse order and only rendered items are list items, the rest are spacers
        for (let i = 0; i < rows.length; i++) {
            if (rows[i].getAttribute('role') === 'listitem') {
                const key = itemData[itemData.length - 1 - i];
                const offset = itemOffsetMap[key];
                renderedRows.set(key, {
                    height: rows[i].getBoundingClientRect().height,
                    startsAboveViewport: offset !== undefined && offset < scrollTop,
                });
            }
        }
        return renderedRows;
    };

    // Rows can resize in the same commit that changes the data (e.g. a post losing its header when older posts are
    // prepended). That resize is already included in the scroll position compensation done for the data change, so
    // the row's final size is recorded here to keep _handleNewMeasurements from compensating for it a second time.
    // A resize from before the commit that wasn't observed yet isn't part of that compensation, and since the
    // observer may never report it once the row is back at its measured size, it's compensated for here.
    _applyResizesFromDataChange = (rowsBeforeChange: Map<string, RenderedRow>, wasAtBottom: boolean) => {
        const {itemSizeMap} = this._listMetaData;
        const rowsAfterChange = this._getRenderedRows(this.props.itemData, 0);
        let resized = false;
        let unobservedResizeAbove = 0;

        for (const [key, rowAfterChange] of rowsAfterChange) {
            const rowBeforeChange = rowsBeforeChange.get(key);
            const measuredSize = itemSizeMap[key];
            if (!rowBeforeChange || !measuredSize || rowAfterChange.height === rowBeforeChange.height) {
                continue;
            }

            if (rowBeforeChange.startsAboveViewport) {
                unobservedResizeAbove += rowBeforeChange.height - (this._exactItemSizeMap[key] ?? measuredSize);
            }

            this._exactItemSizeMap[key] = rowAfterChange.height;

            const sizeAfterChange = roundItemHeight(rowAfterChange.height);
            if (sizeAfterChange !== measuredSize) {
                itemSizeMap[key] = sizeAfterChange;
                resized = true;
            }
        }

        this._generateOffsetMeasurements();

        if (wasAtBottom && this.props.correctScrollToBottom) {
            if (resized || unobservedResizeAbove) {
                this.scrollToItem(0, 'end');
            }
            return;
        }

        const element = this._outerRef;
        if (unobservedResizeAbove && element) {
            this._compensateResizeAbove(element, this._getScrollTopBeforeResize(element), unobservedResizeAbove);
        }
    };

    _heightChange = (prevHeight: number, prevOffset: number) => {
        const wasAtBottom =
            prevOffset + prevHeight >=
            this._listMetaData.totalMeasuredSize - atBottomMargin;

        this._keepBottomOrHeldItem(wasAtBottom);
    };

    _widthChange = (prevHeight: number, prevOffset: number) => {
        const wasAtBottom =
            prevOffset + prevHeight >=
            this._listMetaData.totalMeasuredSize - atBottomMargin;

        this._keepBottomOrHeldItem(wasAtBottom);
    };

    // Lazily create and cache item styles while scrolling,
    // So that pure component sCU will prevent re-renders.
    // We maintain this cache, and pass a style prop rather than index,
    // So that List can clear cached styles and force item re-render if necessary.
    _getItemStyle = (index: number) => {
        const {itemData} = this.props;

        const itemStyleCache = this._itemStyleCache;

        let style;
        if (Object.hasOwn(itemStyleCache, itemData[index])) {
            style = itemStyleCache[itemData[index]];
        } else {
            style = {
                left: 0,
                top: getItemOffset(this.props, index, this._listMetaData),
                height: getItemSize(this.props, index, this._listMetaData),
                width: '100%',
            };
            itemStyleCache[itemData[index]] = style;
        }

        return style;
    };

    _getRangeToRender(scrollTop = -1) {
        const {itemData, overscanCountForward, overscanCountBackward} =
            this.props;
        const {scrollDirection, scrollOffset} = this.state;
        const itemCount = itemData.length;

        if (itemCount === 0) {
            return [0, 0, 0, 0];
        }
        const scrollOffsetValue = scrollTop >= 0 ? scrollTop : scrollOffset;
        const startIndex = getStartIndexForOffset(
            this.props,
            scrollOffsetValue,
            this._listMetaData,
        );
        const stopIndex = getStopIndexForStartIndex(
            this.props,
            startIndex,
            scrollOffsetValue,
            this._listMetaData,
        );

        // Overscan by one item in each direction so that tab/focus works.
        // If there isn't at least one extra item, tab loops back around.
        const overscanBackward = scrollDirection === 'backward' ? overscanCountBackward : Math.max(1, overscanCountForward);

        const overscanForward = scrollDirection === 'forward' ? overscanCountBackward : Math.max(1, overscanCountForward);

        const minValue = Math.max(0, stopIndex - overscanBackward);
        let maxValue = Math.max(0, Math.min(itemCount - 1, startIndex + overscanForward));

        while (
            !getItemSize(this.props, maxValue, this._listMetaData) &&
            maxValue > 0 &&
            this._listMetaData.totalMeasuredSize > this.props.height
        ) {
            maxValue--;
        }

        if (
            !this.state.scrolledToInitIndex &&
            this.props.initRangeToRender.length
        ) {
            return this.props.initRangeToRender;
        }

        return [minValue, maxValue, startIndex, stopIndex];
    }

    _correctScroll = () => {
        const {scrollOffset} = this.state;
        const element = this._outerRef;
        if (element) {
            element.scrollTop = scrollOffset;
            this._scrollTopAfterResizeCorrection = null;
            this._scrollCorrectionInProgress = false;
            this._correctedInstances = 0;
            this._mountingCorrections = 0;
        }
    };

    _generateOffsetMeasurements = () => {
        const {itemOffsetMap, itemSizeMap} = this._listMetaData;
        const {itemData} = this.props;
        this._listMetaData.totalMeasuredSize = 0;

        for (let i = itemData.length - 1; i >= 0; i--) {
            const prevOffset = itemOffsetMap[itemData[i + 1]] || 0;

            // In some browsers (e.g. Firefox) fast scrolling may skip rows.
            // In this case, our assumptions about last measured indices may be incorrect.
            // Handle this edge case to prevent NaN values from breaking styles.
            // Slow scrolling back over these skipped rows will adjust their sizes.
            const prevSize = itemSizeMap[itemData[i + 1]] || 0;

            itemOffsetMap[itemData[i]] = prevOffset + prevSize;
            this._listMetaData.totalMeasuredSize += itemSizeMap[itemData[i]] || 0;

            // Reset cached style to clear stale position.
            delete this._itemStyleCache[itemData[i]];
        }
    };

    _handleNewMeasurements = (key: string, newSize: number, forceScrollCorrection: boolean, exactNewSize = newSize) => {
        const {itemSizeMap} = this._listMetaData;
        const {itemData} = this.props;
        const index = itemData.findIndex((item) => item === key);

        // In some browsers (e.g. Firefox) fast scrolling may skip rows.
        // In this case, our assumptions about last measured indices may be incorrect.
        // Handle this edge case to prevent NaN values from breaking styles.
        // Slow scrolling back over these skipped rows will adjust their sizes.
        const oldSize = itemSizeMap[key] || 0;
        const exactOldSize = this._exactItemSizeMap[key] ?? oldSize;
        this._exactItemSizeMap[key] = exactNewSize;
        if (oldSize === newSize) {
            return;
        }

        itemSizeMap[key] = newSize;

        if (!this.state.scrolledToInitIndex) {
            this._generateOffsetMeasurements();
            return;
        }

        const element = this._outerRef;
        if (!element) {
            return;
        }

        const previousScrollTop = this._getScrollTopBeforeResize(element);

        // This also releases the hold when the row that is measured is a new message below the held item.
        this._syncHeldItem();
        if (this._isCenteredItemHeld()) {
            // A "center" request is still being honored: keep the item centered instead of
            // applying the keep-at-bottom or relative corrections below.
            this._generateOffsetMeasurements();
            this._recenterHeldItem();
            return;
        }

        const wasAtBottom =
            this.props.height + previousScrollTop >=
            this._listMetaData.totalMeasuredSize - atBottomMargin;

        if (
            (wasAtBottom || this._keepScrollToBottom) &&
            this.props.correctScrollToBottom
        ) {
            this._generateOffsetMeasurements();
            this._scrollToBottom();

            // scrollToItem only scrolls once the state update is applied, which some browsers (e.g. Safari) do after
            // the next frame. Rows resizing before that must still see the list at the bottom, otherwise they're
            // compensated for from the old position and the list ends up above the bottom.
            this._scrollTopAfterResizeCorrection = Math.max(0, element.scrollHeight - this.props.height);
            this.forceUpdate();
            return;
        }

        if (forceScrollCorrection || this._keepScrollPosition) {
            const delta = newSize - oldSize;
            const [, , visibleStartIndex] = this._getRangeToRender(this.state.scrollOffset);
            this._generateOffsetMeasurements();
            if (index < visibleStartIndex + 1) {
                return;
            }

            this._scrollCorrectionInProgress = true;

            this.setState(
                (prevState) => {
                    let deltaValue;
                    if (this._mountingCorrections === 0) {
                        deltaValue = delta;
                    } else {
                        deltaValue = prevState.scrollDelta + delta;
                    }
                    this._mountingCorrections++;
                    const newOffset = prevState.scrollOffset + delta;
                    return {
                        scrollOffset: newOffset,
                        scrollDelta: deltaValue,
                    };
                },
                () => {
                    this._correctedInstances++;
                    if (
                        this._mountingCorrections === this._correctedInstances
                    ) {
                        this._correctScroll();
                    }
                },
            );
            return;
        }

        const [, , visibleStartIndex] = this._getRangeToRender(previousScrollTop);
        this._generateOffsetMeasurements();

        // Rows are in normal flow and overflow-anchor is disabled, so when an already measured row above
        // the viewport resizes (e.g. an image finishes loading), the visible rows have to be held in place.
        // Rows measured for the first time are skipped since prepended rows are compensated for separately.
        if (oldSize && index > visibleStartIndex) {
            this._compensateResizeAbove(element, previousScrollTop, exactNewSize - exactOldSize);
        }
    };

    _compensateResizeAbove = (element: HTMLDivElement, previousScrollTop: number, exactSizeChange: number) => {
        const correction = exactSizeChange + this._resizeCorrectionRemainder;
        const roundedCorrection = Math.round(correction);
        this._resizeCorrectionRemainder = correction - roundedCorrection;

        const scrollTop = Math.max(0, previousScrollTop + roundedCorrection);
        element.scrollTop = scrollTop;
        this._scrollTopAfterResizeCorrection = scrollTop;
    };

    // The browser clamps scrollTop when the content shrinks, before resizes are observed. In that case and when
    // an earlier correction hasn't been reported by a scroll event yet, element.scrollTop is not the position the
    // user was at before the resize.
    _getScrollTopBeforeResize = (element: HTMLDivElement) => {
        if (this._scrollTopAfterResizeCorrection !== null) {
            return this._scrollTopAfterResizeCorrection;
        }

        const clampedToBottom = element.scrollHeight - this.props.height - element.scrollTop <= 1;
        if (clampedToBottom && this.state.scrollOffset > element.scrollTop) {
            return this.state.scrollOffset;
        }

        return element.scrollTop;
    };

    _markUserInteracted = () => {
        this._releaseCenteredItem();
    };

    _scrollToBottom = () => {
        this._scrollToItem(0, 'end', 0, true);
    };

    // All the state of the held item lives in _heldItem, and clearing it also cancels the pending re-center.
    _releaseCenteredItem = () => {
        this._heldItem = null;

        if (this._recenterTimer) {
            clearTimeout(this._recenterTimer);
            this._recenterTimer = null;
        }
    };

    // Called once at each entry point (scrollTo, measurements, size and data changes) before the hold is read:
    // refreshes the remembered index and releases the hold if it has expired, if the item is no longer in the
    // list, or if a new message arrived and the item is too close to the bottom to be centered anyway.
    // The other helpers only read the hold.
    _syncHeldItem = () => {
        const held = this._heldItem;
        if (!held) {
            return;
        }

        if ((Date.now() - held.since) >= centeredItemHoldMs) {
            this._releaseCenteredItem();
            return;
        }

        // The remembered index is checked first so that the list is only searched when rows were added or removed.
        const {itemData} = this.props;
        if (itemData[held.index] !== held.id) {
            held.index = itemData.indexOf(held.id);
            if (held.index < 0) {
                this._releaseCenteredItem();
                return;
            }
        }

        // Only a change of the newest message is looked at. It is remembered after each check, so the next
        // check is only triggered by the next new message. A row that is not measured yet is waited for: new
        // rows are measured from the oldest to the newest, so once the newest is measured all of them are.
        const newestId = itemData[0];
        if (newestId === held.newestId || !this._listMetaData.itemSizeMap[newestId]) {
            return;
        }

        // The previous newest message must still be in the list below the new one. If it was removed, nothing
        // new arrived below the held item.
        if (itemData.indexOf(held.newestId) > 0 && this._isHeldItemNearBottom()) {
            this._releaseCenteredItem();
            return;
        }

        held.newestId = newestId;
    };

    _isCenteredItemHeld = () => {
        return this._heldItem !== null;
    };

    // True if the held item can no longer be centered: less than (list height - item height) / 2 is below it.
    // The size below is summed from the measured row sizes instead of totalMeasuredSize, because that total
    // does not include a new row until the offsets are generated again.
    _isHeldItemNearBottom = () => {
        const held = this._heldItem;
        if (!held) {
            return false;
        }

        const {itemSizeMap} = this._listMetaData;
        const {itemData, height} = this.props;

        let sizeBelow = 0;
        for (let i = 0; i < held.index; i++) {
            sizeBelow += itemSizeMap[itemData[i]] || 0;
        }

        return sizeBelow < ((height - (itemSizeMap[held.id] || 0)) / 2) + held.offset;
    };

    // The one place that decides between keeping the held item centered and keeping the bottom.
    _keepBottomOrHeldItem = (atBottom: boolean) => {
        this._syncHeldItem();

        if (this._isCenteredItemHeld()) {
            this._recenterHeldItem();
        } else if (atBottom) {
            this._scrollToBottom();
        }
    };

    // Re-centers the held item once the measurements have settled.
    // This intentionally writes the absolute offset to scrollTop instead of going through scrollTo():
    // scrollTo() is also used for relative corrections (scrollBy), and several queued calls would
    // be applied on top of each other.
    _recenterHeldItem = () => {
        if (!this._isCenteredItemHeld()) {
            return;
        }

        if (this._recenterTimer) {
            clearTimeout(this._recenterTimer);
        }

        this._recenterTimer = setTimeout(() => {
            this._recenterTimer = null;

            this._syncHeldItem();

            const element = this._outerRef;
            const held = this._heldItem;
            if (!element || !held) {
                return;
            }

            const offset = getOffsetForIndexAndAlignment(this.props, held.index, 'center', element.scrollTop, this._listMetaData) + held.offset;
            if (Number.isFinite(offset) && Math.abs(element.scrollTop - offset) > 1) {
                element.scrollTop = offset;
            }
        }, recenterDebounceMs);
    };

    _onItemRowUnmount = (itemId: string) => {
        const doesItemExist = this.props.itemData.includes(itemId);
        if (!doesItemExist) {
            delete this._listMetaData.itemSizeMap[itemId];
            delete this._listMetaData.itemOffsetMap[itemId];
            delete this._exactItemSizeMap[itemId];
            const element = this._outerRef;
            if (!element) {
                return;
            }

            const atBottom =
                element.offsetHeight + element.scrollTop >=
                this._listMetaData.totalMeasuredSize - atBottomMargin;

            this._generateOffsetMeasurements();

            this._keepBottomOrHeldItem(atBottom);

            this.forceUpdate();
        }
    };

    _onScrollVertical = (event: React.UIEvent<HTMLDivElement>) => {
        if (!this.state.scrolledToInitIndex) {
            return;
        }
        const {scrollTop, scrollHeight} = event.currentTarget;
        this._scrollTopAfterResizeCorrection = null;
        if (this._scrollCorrectionInProgress) {
            if (this.state.scrollUpdateWasRequested) {
                this.setState(() => ({
                    scrollUpdateWasRequested: false,
                }));
            }
            return;
        }

        if (scrollHeight !== this.state.scrollHeight) {
            this.setState({
                scrollHeight,
            });
        }

        this.setState((prevState: State) => {
            if (prevState.scrollOffset === scrollTop) {
                // Scroll position may have been updated by cDM/cDU,
                // In which case we don't need to trigger another render,
                return null;
            }

            return {
                ...prevState,
                scrollDirection:
                    prevState.scrollOffset < scrollTop ? 'forward' : 'backward',
                scrollOffset: scrollTop,
                scrollUpdateWasRequested: false,
                scrollHeight,
                scrollTop,
                scrollDelta: 0,
            };
        });
    };

    _innerRefSetter = (ref: HTMLDivElement | null) => {
        const {innerRef} = this.props;
        this._innerRef = ref;

        if (typeof innerRef === 'function') {
            innerRef(ref);
        } else if (innerRef != null && typeof innerRef === 'object' && Object.hasOwn(innerRef, 'current')) {
            innerRef.current = ref;
        }
    };

    _outerRefSetter = (ref: HTMLDivElement | null) => {
        const {outerRef} = this.props;
        this._outerRef = ref;

        if (typeof outerRef === 'function') {
            outerRef(ref);
        } else if (outerRef != null && typeof outerRef === 'object' && Object.hasOwn(outerRef, 'current')) {
            outerRef.current = ref;
        }
    };

    _renderItem = (index: number, renderedItems: Map<string, RenderedItem>) => {
        const {children, itemData} = this.props;
        const itemId = itemData[index];
        const previousItemId = itemData[index + 1] ?? '';
        const nextItemId = index > 0 ? itemData[index - 1] : '';
        const previousPostId = getPreviousPostId(itemData, index);

        let renderedItem = this._renderedItems.get(itemId);
        if (
            renderedItem?.children !== children ||
            renderedItem.previousItemId !== previousItemId ||
            renderedItem.nextItemId !== nextItemId ||
            renderedItem.previousPostId !== previousPostId
        ) {
            const childProps = {itemId, previousItemId, nextItemId, previousPostId};
            renderedItem = {...childProps, children, element: children(childProps)};
        }

        renderedItems.set(itemId, renderedItem);
        return renderedItem.element;
    };

    _renderItems = () => {
        const width = this._innerRef?.clientWidth;
        const [startIndex, stopIndex] = this._getRangeToRender();
        const itemCount = this.props.itemData.length;
        const items = [];
        const renderedItems = new Map<string, RenderedItem>();
        if (itemCount > 0) {
            for (let index = itemCount - 1; index >= 0; index--) {
                const {size} = getItemMetadata(
                    this.props,
                    index,
                    this._listMetaData,
                );

                const [
                    localOlderPostsToRenderStartIndex,
                    localOlderPostsToRenderStopIndex,
                ] = this.state.localOlderPostsToRender;

                const isItemInLocalPosts =
                    index >= localOlderPostsToRenderStartIndex &&
                    index < localOlderPostsToRenderStopIndex + 1 &&
                    localOlderPostsToRenderStartIndex === stopIndex + 1;

                const isLoader = this.props.itemData[index] === this.props.loaderId;
                const itemId = this.props.itemData[index];

                // It's important to read style after fetching item metadata.
                // getItemMetadata() will clear stale styles.
                const style = this._getItemStyle(index);
                if (
                    (index >= startIndex && index < stopIndex + 1) ||
                    isItemInLocalPosts ||
                    isLoader
                ) {
                    const item = this._renderItem(index, renderedItems);

                    // Always wrap children in a ItemRow to detect changes in size.
                    items.push(
                        createElement(ListItem, {
                            key: itemId,
                            item,
                            itemId,
                            height: size,
                            width,
                            onHeightChange: this._handleNewMeasurements,
                            onUnmount: this._onItemRowUnmount,
                        }),
                    );
                } else {
                    items.push(
                        createElement('div', {
                            key: itemId,
                            style,
                        }),
                    );
                }
            }
        }
        this._renderedItems = renderedItems;
        return items;
    };

    render() {
        const {
            className,
            id,
            style,
            innerListStyle,
        } = this.props;

        const onScroll = this._onScrollVertical;

        const items = this._renderItems();

        return createElement(
            'div',
            {
                className,
                id,
                onScroll,
                ref: this._outerRefSetter,
                style: {
                    WebkitOverflowScrolling: 'touch',
                    overflowY: 'auto',
                    overflowAnchor: 'none',
                    willChange: 'transform',
                    width: '100%',
                    ...style,
                },
            },
            createElement(
                'div',
                {
                    ref: this._innerRefSetter,
                    role: 'list',
                    className: 'innerList',
                    style: innerListStyle,
                },
                items,
            ),
        );
    }
}

const getItemMetadata = (props: DynamicVirtualizedListProps, index: number, listMetaData: ListMetadata) => {
    const {itemOffsetMap, itemSizeMap} = listMetaData;
    const {itemData} = props;

    // If the specified item has not yet been measured,
    // Just return an estimated size for now.
    if (!itemSizeMap[itemData[index]]) {
        return {
            offset: 0,
            size: 0,
        };
    }

    const offset = itemOffsetMap[itemData[index]] || 0;
    const size = itemSizeMap[itemData[index]] || 0;

    return {offset, size};
};

const getItemOffset = (props: DynamicVirtualizedListProps, index: number, listMetaData: ListMetadata) => {
    return getItemMetadata(props, index, listMetaData).offset;
};

const getOffsetForIndexAndAlignment = (
    props: DynamicVirtualizedListProps,
    index: number,
    align: string,
    scrollOffset: number,
    listMetaData: ListMetadata,
) => {
    const {height} = props;
    const itemMetadata = getItemMetadata(props, index, listMetaData);

    // Get estimated total size after ItemMetadata is computed,
    // To ensure it reflects actual measurements instead of just estimates.
    const estimatedTotalSize = listMetaData.totalMeasuredSize;

    const maxOffset = Math.max(0, (itemMetadata.offset + itemMetadata.size) - height);
    const minOffset = Math.max(0, itemMetadata.offset);

    switch (align) {
    case 'start':
        return minOffset;
    case 'end':
        return maxOffset;
    case 'center':
        return Math.round(((minOffset - (height / 2)) + (itemMetadata.size / 2)));
    case 'auto':
    default:
        if (scrollOffset >= minOffset && scrollOffset <= maxOffset) {
            return estimatedTotalSize - (scrollOffset + height);
        } else if (scrollOffset - minOffset < maxOffset - scrollOffset) {
            return minOffset;
        }
        return maxOffset;
    }
};

const findNearestItem = (
    props: DynamicVirtualizedListProps,
    listMetaData: ListMetadata,
    high: number,
    low: number,
    scrollOffset: number,
) => {
    let index = low;
    while (low <= high) {
        var currentOffset = getItemMetadata(props, low, listMetaData).offset;
        if (scrollOffset - currentOffset <= 0) {
            index = low;
        }

        // eslint-disable-next-line no-param-reassign
        low++;
    }
    return index;
};

const getStartIndexForOffset = (props: DynamicVirtualizedListProps, offset: number, listMetaData: ListMetadata) => {
    const {totalMeasuredSize} = listMetaData;
    const {itemData} = props;

    // If we've already positioned and measured past this point,
    // Use a binary search to find the closets cell.
    if (offset <= totalMeasuredSize) {
        return findNearestItem(props, listMetaData, itemData.length, 0, offset);
    }

    // Otherwise render a new batch of items starting from where 0.
    return 0;
};

const getStopIndexForStartIndex = (
    props: DynamicVirtualizedListProps,
    startIndex: number,
    scrollOffset: number,
    listMetaData: ListMetadata,
) => {
    const {itemData} = props;

    let stopIndex = startIndex;
    const maxOffset = scrollOffset + props.height;
    const itemMetadata = getItemMetadata(props, stopIndex, listMetaData);
    let offset = itemMetadata.offset + (itemMetadata.size || 0);

    while (stopIndex > 0 && offset <= maxOffset) {
        const itemMetadata = getItemMetadata(props, stopIndex, listMetaData);
        offset = itemMetadata.offset + itemMetadata.size;
        stopIndex--;
    }

    if (stopIndex >= itemData.length) {
        return 0;
    }

    return stopIndex;
};

const getItemSize = (props: DynamicVirtualizedListProps, index: number, listMetaData: ListMetadata) => {
    // Do not hard-code item dimensions.
    // We don't know them initially.
    // Even once we do, changes in item content or list size should reflow.
    return getItemMetadata(props, index, listMetaData).size;
};

export default DynamicVirtualizedList;
