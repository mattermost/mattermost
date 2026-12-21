// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {CustomEmoji} from '@mattermost/types/emojis';

import {CATEGORIES_CONTAINER_HEIGHT, CUSTOM_EMOJIS_PER_PAGE, EMOJI_CONTAINER_HEIGHT} from 'components/emoji_picker/constants';

import {act, renderWithContext} from 'tests/react_testing_utils';
import {WindowSizes} from 'utils/constants';

import EmojiPickerCurrentResults from './emoji_picker_current_results';

let mockLoadMoreItems: () => Promise<void>;

jest.mock('react-window-infinite-loader', () => ({
    __esModule: true,
    default: ({children, loadMoreItems}: {
        children: (childProps: {onItemsRendered: () => void; ref: () => void}) => React.ReactNode;
        loadMoreItems: () => Promise<void>;
    }) => {
        mockLoadMoreItems = loadMoreItems;
        return <>{children({onItemsRendered: () => {}, ref: () => {}})}</>;
    },
}));

describe('EmojiPickerCurrentResults', () => {
    const baseProps = {
        categoryOrEmojisRows: [],
        isFiltering: false,
        activeCategory: 'recent' as any,
        cursorRowIndex: 0,
        cursorEmojiId: '',
        customEmojisEnabled: false,
        customEmojiPage: 0,
        setActiveCategory: jest.fn(),
        onEmojiClick: jest.fn(),
        onEmojiMouseOver: jest.fn(),
        incrementEmojiPickerPage: jest.fn(),
        getCustomEmojis: jest.fn(),
    };

    // The list is the first thing inside the grid. The jest setup measures AutoSizer as 100x100.
    const getListStyle = (container: HTMLElement) => (container.querySelector('[role="grid"]')!.firstElementChild as HTMLElement).style;

    // 4px of padding above and below plus the 1px top border of .emoji-picker__items
    const itemsChrome = 9;

    test('should size the list from the scroll area height on desktop', () => {
        const {container} = renderWithContext(
            <EmojiPickerCurrentResults {...baseProps}/>,
            {views: {browser: {windowSize: WindowSizes.DESKTOP_VIEW}}},
        );

        expect(getListStyle(container).height).toBe(`${EMOJI_CONTAINER_HEIGHT - itemsChrome}px`);
        expect(getListStyle(container).width).toBe('100%');
    });

    test('should include the category bar height while filtering on desktop', () => {
        const {container} = renderWithContext(
            <EmojiPickerCurrentResults
                {...baseProps}
                isFiltering={true}
            />,
            {views: {browser: {windowSize: WindowSizes.DESKTOP_VIEW}}},
        );

        expect(getListStyle(container).height).toBe(`${(EMOJI_CONTAINER_HEIGHT + CATEGORIES_CONTAINER_HEIGHT) - itemsChrome}px`);
    });

    test('should measure the list with AutoSizer on mobile', () => {
        const {container} = renderWithContext(
            <EmojiPickerCurrentResults {...baseProps}/>,
            {views: {browser: {windowSize: WindowSizes.MOBILE_VIEW}}},
        );

        expect(getListStyle(container).height).toBe('100px');
        expect(getListStyle(container).width).toBe('100px');
    });

    describe('loading custom emoji pages', () => {
        const fullPage = () => new Array(CUSTOM_EMOJIS_PER_PAGE).fill({id: 'emojiId'}) as CustomEmoji[];

        test('should request the page once when called again while a page is in flight', async () => {
            const resolvers: Array<(result: {data: CustomEmoji[]}) => void> = [];
            const getCustomEmojis = jest.fn(() => new Promise<{data: CustomEmoji[]}>((resolve) => {
                resolvers.push(resolve);
            }));
            const incrementEmojiPickerPage = jest.fn();

            renderWithContext(
                <EmojiPickerCurrentResults
                    {...baseProps}
                    customEmojisEnabled={true}
                    getCustomEmojis={getCustomEmojis}
                    incrementEmojiPickerPage={incrementEmojiPickerPage}
                />,
            );

            const first = mockLoadMoreItems();
            const second = mockLoadMoreItems();

            resolvers.forEach((resolve) => resolve({data: fullPage()}));
            await Promise.all([first, second]);

            expect(getCustomEmojis).toHaveBeenCalledTimes(1);
            expect(getCustomEmojis).toHaveBeenCalledWith(0, CUSTOM_EMOJIS_PER_PAGE);
            expect(incrementEmojiPickerPage).toHaveBeenCalledTimes(1);
        });

        test('should pick up a skipped call once the page moves on', async () => {
            const resolvers: Array<(result: {data: CustomEmoji[]}) => void> = [];
            const getCustomEmojis = jest.fn(() => new Promise<{data: CustomEmoji[]}>((resolve) => {
                resolvers.push(resolve);
            }));

            const renderAtPage = (customEmojiPage: number) => (
                <EmojiPickerCurrentResults
                    {...baseProps}
                    customEmojisEnabled={true}
                    customEmojiPage={customEmojiPage}
                    getCustomEmojis={getCustomEmojis}
                />
            );

            const {rerender} = renderWithContext(renderAtPage(0));

            const first = mockLoadMoreItems();
            const skipped = mockLoadMoreItems();

            resolvers.forEach((resolve) => resolve({data: fullPage()}));
            await Promise.all([first, skipped]);

            // InfiniteLoader will not ask for the skipped range again, so the next page has to come from the retry
            await act(async () => {
                rerender(renderAtPage(1));
            });

            expect(getCustomEmojis).toHaveBeenCalledTimes(2);
            expect(getCustomEmojis).toHaveBeenNthCalledWith(2, 1, CUSTOM_EMOJIS_PER_PAGE);
        });

        test('should request the next page once the page in flight resolves', async () => {
            const getCustomEmojis = jest.fn().mockResolvedValue({data: fullPage()});

            const {rerender} = renderWithContext(
                <EmojiPickerCurrentResults
                    {...baseProps}
                    customEmojisEnabled={true}
                    getCustomEmojis={getCustomEmojis}
                />,
            );

            await mockLoadMoreItems();

            rerender(
                <EmojiPickerCurrentResults
                    {...baseProps}
                    customEmojisEnabled={true}
                    customEmojiPage={1}
                    getCustomEmojis={getCustomEmojis}
                />,
            );

            await mockLoadMoreItems();

            expect(getCustomEmojis).toHaveBeenCalledTimes(2);
            expect(getCustomEmojis).toHaveBeenNthCalledWith(1, 0, CUSTOM_EMOJIS_PER_PAGE);
            expect(getCustomEmojis).toHaveBeenNthCalledWith(2, 1, CUSTOM_EMOJIS_PER_PAGE);
        });
    });
});
