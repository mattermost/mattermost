// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import EmojiList from './emoji_list';

describe('components/emoji/EmojiList', () => {
    const baseProps = {
        emojiIds: [],
        scrollToTop: jest.fn(),
        actions: {
            getCustomEmojis: jest.fn().mockResolvedValue({data: []}),
            searchCustomEmojis: jest.fn().mockResolvedValue({data: []}),
        },
    };

    test('focuses the search field and selects its text on Ctrl+Shift+F', async () => {
        renderWithContext(<EmojiList {...baseProps}/>);
        const search = screen.getByRole<HTMLInputElement>('searchbox');
        await userEvent.type(search, 'zzz');
        search.blur();

        await userEvent.keyboard('{Control>}{Shift>}f{/Shift}{/Control}');

        expect(search).toHaveFocus();
        expect([search.selectionStart, search.selectionEnd]).toEqual([0, 3]);
    });

    test('leaves plain Ctrl+F to the browser', async () => {
        renderWithContext(<EmojiList {...baseProps}/>);

        await userEvent.keyboard('{Control>}f{/Control}');

        expect(screen.getByRole('searchbox')).not.toHaveFocus();
    });

    test('stops handling the shortcut once unmounted', async () => {
        const {unmount} = renderWithContext(<EmojiList {...baseProps}/>);
        unmount();
        const event = new KeyboardEvent('keydown', {key: 'f', keyCode: 70, ctrlKey: true, shiftKey: true, cancelable: true});

        document.dispatchEvent(event);

        expect(event.defaultPrevented).toBe(false);
    });
});
