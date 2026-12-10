// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {CATEGORIES_CONTAINER_HEIGHT, EMOJI_CONTAINER_HEIGHT} from 'components/emoji_picker/constants';

import {renderWithContext} from 'tests/react_testing_utils';
import {WindowSizes} from 'utils/constants';

import EmojiPickerCurrentResults from './emoji_picker_current_results';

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
});
