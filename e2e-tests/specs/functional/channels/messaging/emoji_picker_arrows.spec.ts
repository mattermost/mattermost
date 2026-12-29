// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type ChannelsPage, type PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify the right arrow selects the first emoji when nothing in the picker is selected yet.
 */
test('MM-T154 Right arrow selects the first emoji', {tag: '@messaging'}, async ({pw}) => {
    const channelsPage = await openChannel(pw);

    // # Open the emoji picker and press Right
    const picker = await openPicker(channelsPage);
    await picker.emojiSearchInput.press('ArrowRight');

    // * Verify an emoji is selected
    await expect(picker.container.locator('.emoji-picker__item.selected')).toHaveCount(1);

    // # Press Escape
    await picker.emojiSearchInput.press('Escape');

    // * Verify the picker closed
    await picker.notToBeVisible();
});

/**
 * @objective Verify the down arrow selects the first emoji when nothing in the picker is selected yet.
 */
test('MM-T154 Down arrow selects the first emoji', {tag: '@messaging'}, async ({pw}) => {
    const channelsPage = await openChannel(pw);

    // # Open the emoji picker and press Down
    const picker = await openPicker(channelsPage);
    await picker.emojiSearchInput.press('ArrowDown');

    // * Verify an emoji is selected
    await expect(picker.container.locator('.emoji-picker__item.selected')).toHaveCount(1);

    // # Press Escape
    await picker.emojiSearchInput.press('Escape');

    // * Verify the picker closed
    await picker.notToBeVisible();
});

/**
 * @objective Verify the left arrow does not select an emoji when nothing is selected yet.
 */
test('MM-T154 Left arrow selects nothing at the start', {tag: '@messaging'}, async ({pw}) => {
    const channelsPage = await openChannel(pw);

    // # Open the emoji picker and press Left
    const picker = await openPicker(channelsPage);
    await picker.emojiSearchInput.press('ArrowLeft');

    // * Verify nothing is selected
    await expect(picker.container.locator('.emoji-picker__item.selected')).toHaveCount(0);

    // # Press Escape
    await picker.emojiSearchInput.press('Escape');

    // * Verify the picker closed
    await picker.notToBeVisible();
});

/**
 * @objective Verify the up arrow does not select an emoji when nothing is selected yet.
 */
test('MM-T154 Up arrow selects nothing at the start', {tag: '@messaging'}, async ({pw}) => {
    const channelsPage = await openChannel(pw);

    // # Open the emoji picker and press Up
    const picker = await openPicker(channelsPage);
    await picker.emojiSearchInput.press('ArrowUp');

    // * Verify nothing is selected
    await expect(picker.container.locator('.emoji-picker__item.selected')).toHaveCount(0);

    // # Press Escape
    await picker.emojiSearchInput.press('Escape');

    // * Verify the picker closed
    await picker.notToBeVisible();
});

/**
 * @objective Verify holding the arrow keys moves the emoji selection, and the preview follows it.
 */
test('MM-T154 Arrow keys move the emoji selection', {tag: '@messaging'}, async ({pw}) => {
    const channelsPage = await openChannel(pw);
    const picker = await openPicker(channelsPage);
    const presses = {ArrowRight: 5, ArrowDown: 5, ArrowLeft: 4, ArrowUp: 5};
    let previous = '';

    for (const [key, count] of Object.entries(presses)) {
        for (let i = 0; i < count; i++) {
            // # Press the arrow key
            await picker.emojiSearchInput.press(key);

            // * Verify the selection changed and the preview shows that emoji
            const selected = picker.container.locator('.emoji-picker__item.selected img');
            await expect(selected).toBeVisible();
            const id = (await selected.getAttribute('data-testid')) ?? '';
            expect(id).not.toBe('');
            expect(id).not.toBe(previous);
            previous = id;

            // The image test id lists every short name. The preview shows each one.
            const shortName = id.split(',')[0];
            await expect(picker.container.getByTestId('emoji_picker_preview')).toContainText(`:${shortName}:`);
        }
    }

    // # Close the picker
    await picker.emojiSearchInput.press('Escape');

    // * Verify the picker closed
    await picker.notToBeVisible();
});

/**
 * @objective Verify pressing Enter on the selected emoji inserts it into the post.
 */
test('MM-T154 Enter posts the selected emoji', {tag: '@messaging'}, async ({pw}) => {
    const channelsPage = await openChannel(pw);

    // # Select an emoji with the arrow keys
    const picker = await openPicker(channelsPage);
    await picker.emojiSearchInput.press('ArrowRight');
    await picker.emojiSearchInput.press('ArrowDown');
    const preview = (await picker.container.getByTestId('emoji_picker_preview').innerText()).trim();

    // # Insert it and post
    await picker.emojiSearchInput.press('Enter');
    await channelsPage.centerView.postCreate.input.press('Enter');

    // * Verify the posted emoji matches the preview
    const post = await channelsPage.getLastPost();
    await expect(post.emoticon.first()).toHaveAttribute('aria-label', preview);
});

async function openChannel(pw: PlaywrightExtended) {
    const {user, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    return channelsPage;
}

async function openPicker(channelsPage: ChannelsPage) {
    await channelsPage.centerView.postCreate.openEmojiPicker();
    await channelsPage.emojiGifPickerPopup.toBeVisible();
    return channelsPage.emojiGifPickerPopup;
}
