// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {emojiName, openTownSquare} from './helpers';

/**
 * @objective Verify custom emojis in the picker are both visible and do not overlap.
 */
test('MM-T4436 Emoji picker should show all custom emojis without overlaps', {tag: '@emoji'}, async ({pw}) => {
    const first = emojiName(pw);
    const second = emojiName(pw);
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);

    // # Add two custom emojis
    await customEmojiPage.goto(team.name);
    await customEmojiPage.addEmoji(team.name, `:${first}:`, 'small-image.png');
    await customEmojiPage.addEmoji(team.name, `:${second}:`, 'small-image.png');

    // # Open the custom section of the emoji picker
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.page.reload();
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.openEmojiPicker();
    const picker = channelsPage.emojiGifPickerPopup;
    await picker.toBeVisible();
    await picker.openCategory('Custom');

    // * Verify two custom emojis are visible and their boxes do not overlap
    const images = picker.container.getByAltText('custom emoji');
    await expect(images.nth(0)).toBeVisible();
    await expect(images.nth(1)).toBeVisible();
    const firstBox = await images.nth(0).boundingBox();
    const secondBox = await images.nth(1).boundingBox();
    expect(firstBox).toBeTruthy();
    expect(secondBox).toBeTruthy();
    const overlaps =
        firstBox!.x < secondBox!.x + secondBox!.width &&
        firstBox!.x + firstBox!.width > secondBox!.x &&
        firstBox!.y < secondBox!.y + secondBox!.height &&
        firstBox!.y + firstBox!.height > secondBox!.y;
    expect(overlaps).toBe(false);
});
