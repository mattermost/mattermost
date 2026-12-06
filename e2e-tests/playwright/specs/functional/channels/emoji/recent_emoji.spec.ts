// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {openTownSquare} from './helpers';

/**
 * @objective Verify recently used emoji reactions are listed with the newest first.
 */
test('MM-T155 Recently used emoji reactions are shown first', {tag: '@emoji'}, async ({pw}) => {
    const {channelsPage} = await openTownSquare(pw);

    // # Insert a joy emoji from the picker and post it
    await channelsPage.centerView.postCreate.openEmojiPicker();
    const picker = channelsPage.emojiGifPickerPopup;
    await picker.toBeVisible();
    await picker.clickEmoji('joy');
    await channelsPage.centerView.postCreate.typeMessage('hi');
    await channelsPage.centerView.postCreate.sendMessage();

    // # React to that post with grin
    const post = await channelsPage.getLastPost();
    await post.toContainText('hi');
    await post.openReactionPicker();
    await channelsPage.reactionEmojiPicker.toBeVisible();
    await channelsPage.reactionEmojiPicker.clickEmoji('grin');

    // # Open the emoji picker again
    await channelsPage.centerView.postCreate.openEmojiPicker();
    await picker.toBeVisible();

    // * Verify recently used lists grin before joy
    await expect(picker.container.getByText('Recently Used')).toBeVisible();
    const labels = await picker.emojiItems.evaluateAll((items: HTMLElement[]) => {
        return items.map((item) => item.getAttribute('aria-label'));
    });
    const grinIdx = labels.indexOf('grin emoji');
    const joyIdx = labels.indexOf('joy emoji');
    expect(grinIdx).toBeGreaterThan(-1);
    expect(joyIdx).toBeGreaterThan(-1);
    expect(grinIdx).toBeLessThan(joyIdx);
});
