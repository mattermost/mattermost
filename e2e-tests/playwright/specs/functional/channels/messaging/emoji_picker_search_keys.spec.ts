// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify the left arrow moves the caret inside the emoji picker search box.
 */
test('MM-13064 Left arrow moves the caret in the emoji search box', {tag: '@messaging'}, async ({pw}) => {
    const picker = await openPicker(pw);

    // # Type into the search box. The first result is selected, so the first Left returns to the text.
    await picker.emojiSearchInput.pressSequentially('si');
    await expect(picker.emojiSearchInput).toHaveValue('si');
    await picker.emojiSearchInput.press('ArrowLeft');
    await picker.emojiSearchInput.press('ArrowLeft');
    await picker.emojiSearchInput.pressSequentially('m');

    // * Verify the character was inserted where the caret moved
    await expect(picker.emojiSearchInput).toHaveValue('smi');
});

/**
 * @objective Verify the right arrow moves the caret until it reaches the end of the search text, then moves the emoji selection.
 */
test(
    'MM-13064 Right arrow moves the caret, then the emoji selection at the end of the text',
    {tag: '@messaging'},
    async ({pw}) => {
        const picker = await openPicker(pw);

        // # Build "smil" with the caret moving through the text
        await picker.emojiSearchInput.pressSequentially('smi');
        await picker.emojiSearchInput.press('ArrowLeft');
        await picker.emojiSearchInput.press('ArrowLeft');
        await picker.emojiSearchInput.press('ArrowRight');
        await picker.emojiSearchInput.pressSequentially('l');

        // * Verify the text is "smil" and the first match is selected
        await expect(picker.emojiSearchInput).toHaveValue('smil');
        await expect(picker.container.locator('.emoji-picker__item.selected')).toBeVisible();
        await expect(picker.container.getByTestId('emoji_picker_preview')).toContainText(':smile:');

        // # Press Right again at the end of the text
        await picker.emojiSearchInput.press('ArrowRight');

        // * Verify the selection moved to the next emoji and the text did not change
        await expect(picker.emojiSearchInput).toHaveValue('smil');
        await expect(picker.container.getByTestId('emoji_picker_preview')).toContainText(':smile_cat:');
    },
);

/**
 * @objective Verify the down arrow selects an emoji and the up arrow returns to the search box.
 */
test('MM-13064 Up and down arrows move the emoji selection', {tag: '@messaging'}, async ({pw}) => {
    const picker = await openPicker(pw);

    // * Verify the picker opens with the first emoji previewed
    await expect(picker.container.getByTestId('emoji_picker_preview')).toContainText(':grinning:');

    // # Press Down, then Up, then Up again
    await picker.emojiSearchInput.press('ArrowDown');
    await expect(picker.container.getByTestId('emoji_picker_preview')).toContainText(':upside_down_face:');
    await picker.emojiSearchInput.press('ArrowUp');
    await expect(picker.container.getByTestId('emoji_picker_preview')).toContainText(':grinning:');
    await picker.emojiSearchInput.press('ArrowUp');

    // * Verify the selection returned to the search box
    await expect(picker.container).toContainText('Select an Emoji');
});

/**
 * @objective Verify the up arrow moves the search caret, and Shift+Up selects the search text.
 */
test('MM-13064 Up arrow moves and selects text in the emoji search box', {tag: '@messaging'}, async ({pw}) => {
    const picker = await openPicker(pw);

    // # Type "mi". Two Up presses leave the selected emoji, then move the caret to the start.
    await picker.emojiSearchInput.pressSequentially('mi');
    await expect(picker.emojiSearchInput).toHaveValue('mi');
    await picker.emojiSearchInput.press('ArrowUp');
    await picker.emojiSearchInput.press('ArrowUp');
    await picker.emojiSearchInput.pressSequentially('s');

    // * Verify the character was inserted at the start
    await expect(picker.emojiSearchInput).toHaveValue('smi');

    // # Move back to the end, then select the whole query with Shift+Up
    await picker.emojiSearchInput.press('ArrowUp');
    await expect.poll(() => selectedText(picker.emojiSearchInput)).toBe('');
    await picker.emojiSearchInput.press('Shift+ArrowUp');

    // * Verify the whole query is selected
    await expect.poll(() => selectedText(picker.emojiSearchInput)).toBe('smi');
});

/**
 * @objective Verify the down arrow moves the caret through the search text, and Shift+Down selects it.
 */
test('MM-13064 Down arrow moves and selects text in the emoji search box', {tag: '@messaging'}, async ({pw}) => {
    const picker = await openPicker(pw);

    // # Type "sm", move to the start with two Up presses, then Down to the end and type
    await picker.emojiSearchInput.pressSequentially('sm');
    await expect(picker.emojiSearchInput).toHaveValue('sm');
    await picker.emojiSearchInput.press('ArrowUp');
    await picker.emojiSearchInput.press('ArrowUp');
    await picker.emojiSearchInput.press('ArrowDown');
    await picker.emojiSearchInput.pressSequentially('i');

    // * Verify the character was appended
    await expect(picker.emojiSearchInput).toHaveValue('smi');

    // # Move to the start and Shift+Down
    await picker.emojiSearchInput.press('ArrowUp');
    await picker.emojiSearchInput.press('ArrowUp');
    await expect.poll(() => selectedText(picker.emojiSearchInput)).toBe('');
    await picker.emojiSearchInput.press('Shift+ArrowDown');

    // * Verify the whole query is selected
    await expect.poll(() => selectedText(picker.emojiSearchInput)).toBe('smi');
});

async function openPicker(pw: PlaywrightExtended) {
    const {user, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.openEmojiPicker();
    await channelsPage.emojiGifPickerPopup.toBeVisible();
    return channelsPage.emojiGifPickerPopup;
}

async function selectedText(input: Locator) {
    return input.evaluate((element: HTMLElement) => {
        const field = element as HTMLInputElement;
        return field.value.slice(field.selectionStart ?? 0, field.selectionEnd ?? 0);
    });
}
