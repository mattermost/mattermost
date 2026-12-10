// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import throttle from 'lodash/throttle';
import React, {forwardRef, memo, useCallback, useEffect, useMemo, useRef} from 'react';
import {useSelector} from 'react-redux';
import AutoSizer from 'react-virtualized-auto-sizer';
import {FixedSizeList} from 'react-window';
import type {ListItemKeySelector, ListOnScrollProps} from 'react-window';
import InfiniteLoader from 'react-window-infinite-loader';

import type {Emoji, EmojiCategory, CustomEmoji, SystemEmoji} from '@mattermost/types/emojis';

import type {ActionResult} from 'mattermost-redux/types/actions';

import {getIsMobileView} from 'selectors/views/browser';

import EmojiPickerCategoryOrEmojiRow from 'components/emoji_picker/components/emoji_picker_category_or_emoji_row';
import {ITEM_HEIGHT, EMOJI_ROWS_OVERSCAN_COUNT, EMOJI_CONTAINER_HEIGHT, CUSTOM_EMOJIS_PER_PAGE, EMOJI_SCROLL_THROTTLE_DELAY, CATEGORIES_CONTAINER_HEIGHT} from 'components/emoji_picker/constants';
import type {CategoryOrEmojiRow, EmojiCursor} from 'components/emoji_picker/types';
import {isCategoryHeaderRow} from 'components/emoji_picker/utils';

import {EmojiPickerContext} from './emoji_picker_context';

// Space inside .emoji-picker__items that the list can't use: 4px of padding above and below, plus a 1px top border
const EMOJI_ITEMS_VERTICAL_CHROME = 9;

interface Props {
    categoryOrEmojisRows: CategoryOrEmojiRow[];
    isFiltering: boolean;
    activeCategory: EmojiCategory;
    cursorRowIndex: number;
    cursorEmojiId: SystemEmoji['unified'] | CustomEmoji['name'];
    customEmojisEnabled: boolean;
    customEmojiPage: number;
    setActiveCategory: (category: EmojiCategory) => void;
    onEmojiClick: (emoji: Emoji) => void;
    onEmojiMouseOver: (cursor: EmojiCursor) => void;
    incrementEmojiPickerPage: () => void;
    getCustomEmojis: (page?: number, perPage?: number, sort?: string, loadUsers?: boolean) => Promise<ActionResult<CustomEmoji[]>>;
}

const EmojiPickerCurrentResults = forwardRef<InfiniteLoader, Props>(({categoryOrEmojisRows, isFiltering, activeCategory, cursorRowIndex, cursorEmojiId, customEmojisEnabled, customEmojiPage, setActiveCategory, onEmojiClick, onEmojiMouseOver, getCustomEmojis, incrementEmojiPickerPage}: Props, ref) => {
    const isMobileView = useSelector(getIsMobileView);

    // Function to create unique key for each row
    const getItemKey = (index: Parameters<ListItemKeySelector>[0], rowsData: Parameters<ListItemKeySelector<CategoryOrEmojiRow[]>>[1]) => {
        const data = rowsData[index];

        if (isCategoryHeaderRow(data)) {
            const categoryRow = data.items[0];
            return `${categoryRow.categoryIndex}-${categoryRow.categoryName}`;
        }

        const emojisRow = data.items;
        const emojiNamesArray = emojisRow.map((emoji) => `${emoji.categoryIndex}-${emoji.emojiId}`);
        return emojiNamesArray.join('--');
    };

    const handleScroll = (scrollOffset: ListOnScrollProps['scrollOffset'], activeCategory: EmojiCategory, isFiltering: boolean, categoryOrEmojisRows: CategoryOrEmojiRow[]) => {
        if (isFiltering) {
            return;
        }

        const approxRowsFromTop = Math.ceil(scrollOffset / ITEM_HEIGHT);
        const closestCategory = categoryOrEmojisRows?.[approxRowsFromTop]?.items[0]?.categoryName;

        if (closestCategory === activeCategory || !closestCategory) {
            return;
        }

        setActiveCategory(closestCategory);
    };

    const throttledScroll = useCallback(throttle(({scrollOffset}: ListOnScrollProps) => {
        handleScroll(scrollOffset, activeCategory, isFiltering, categoryOrEmojisRows);
    }, EMOJI_SCROLL_THROTTLE_DELAY, {leading: false, trailing: true},
    ), [activeCategory, isFiltering, categoryOrEmojisRows]);

    const handleIsItemLoaded = (index: number): boolean => {
        return index < categoryOrEmojisRows.length;
    };

    // Overlapping calls read the same customEmojiPage and each increment it, which refetches that page and skips the next
    const isLoadingMore = useRef(false);
    const missedLoadMore = useRef(false);

    const handleLoadMoreItems = async () => {
        if (customEmojisEnabled === false) {
            return;
        }

        if (isLoadingMore.current) {
            missedLoadMore.current = true;
            return;
        }

        isLoadingMore.current = true;

        try {
            const {data} = await getCustomEmojis(customEmojiPage, CUSTOM_EMOJIS_PER_PAGE);

            // If data came back empty, or data is less than the perPage, then we know there are no more pages
            if (!data || data.length < CUSTOM_EMOJIS_PER_PAGE) {
                return;
            }

            incrementEmojiPickerPage();
        } finally {
            isLoadingMore.current = false;
        }
    };

    // InfiniteLoader records a range as requested even when the call above returns early, so it will not ask for that
    // range again on its own. Retry once the next page is in props, rather than from the call that was skipped.
    const loadMoreItemsRef = useRef(handleLoadMoreItems);
    loadMoreItemsRef.current = handleLoadMoreItems;

    useEffect(() => {
        if (!missedLoadMore.current || isLoadingMore.current) {
            return;
        }

        missedLoadMore.current = false;
        loadMoreItemsRef.current();
    }, [customEmojiPage]);

    const context = useMemo(() => ({
        cursorRowIndex,
        cursorEmojiId,
        onEmojiClick,
        onEmojiMouseOver,
    }), [cursorEmojiId, cursorRowIndex, onEmojiClick, onEmojiMouseOver]);

    const renderList = ({height, width}: {height: number; width: number | string}) => (
        <InfiniteLoader
            ref={ref}
            itemCount={categoryOrEmojisRows.length + 1} // +1 for the loading row
            isItemLoaded={handleIsItemLoaded}
            loadMoreItems={handleLoadMoreItems}
        >
            {({onItemsRendered, ref}) => (
                <FixedSizeList
                    ref={ref}
                    onItemsRendered={onItemsRendered}
                    height={height}
                    width={width}
                    layout='vertical'
                    overscanCount={EMOJI_ROWS_OVERSCAN_COUNT}
                    itemCount={categoryOrEmojisRows.length}
                    itemData={categoryOrEmojisRows}
                    itemKey={getItemKey}
                    itemSize={ITEM_HEIGHT}
                    onScroll={throttledScroll}
                >
                    {EmojiPickerCategoryOrEmojiRow}
                </FixedSizeList>
            )}
        </InfiniteLoader>
    );

    const itemsHeight = isFiltering ? EMOJI_CONTAINER_HEIGHT + CATEGORIES_CONTAINER_HEIGHT : EMOJI_CONTAINER_HEIGHT;

    return (
        <div
            className='emoji-picker__items'
            style={{height: itemsHeight}}
        >
            <div
                className='emoji-picker__container'
                role='grid'
                aria-labelledby='emojiPickerSearch'
            >
                <EmojiPickerContext.Provider value={context}>
                    {isMobileView ? (

                        // The fullscreen mobile layout stretches the items area to the viewport, so measure it
                        <AutoSizer>
                            {renderList}
                        </AutoSizer>
                    ) : renderList({height: itemsHeight - EMOJI_ITEMS_VERTICAL_CHROME, width: '100%'})}
                </EmojiPickerContext.Provider>
            </div>
        </div>
    );
});

EmojiPickerCurrentResults.displayName = 'EmojiPickerCurrentResults';

export default memo(EmojiPickerCurrentResults);
