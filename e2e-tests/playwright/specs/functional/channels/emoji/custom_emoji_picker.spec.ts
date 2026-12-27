// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {emojiName, openTownSquare} from './helpers';

/**
 * @objective Verify an animated GIF can be saved and found in the emoji picker.
 */
test('MM-T2182 Custom emoji - animated gif', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);

    // # Add an animated GIF custom emoji and post it
    await customEmojiPage.goto(team.name);
    await customEmojiPage.addEmoji(team.name, `:${name}:`, 'animated-gif-image-file.gif');
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(`:${name}:`);

    // # Search the picker for the new emoji
    await channelsPage.centerView.postCreate.openEmojiPicker();
    const picker = channelsPage.emojiGifPickerPopup;
    await picker.toBeVisible();
    await picker.searchEmoji(`:${name}:`);

    // * Verify the animated emoji is the only custom match
    await expect(picker.emojiItems).toHaveCount(1);
    await picker.toHaveCustomEmoji(name);
});

/**
 * @objective Verify emoji picker search misses an unknown name and finds a custom emoji.
 */
test('MM-T2184 Custom emoji - filter list', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);

    // # Add a custom emoji
    await customEmojiPage.goto(team.name);
    await customEmojiPage.addEmoji(team.name, `:${name}:`, 'small-image.png');
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Search for a name that does not exist
    await channelsPage.centerView.postCreate.openEmojiPicker();
    const picker = channelsPage.emojiGifPickerPopup;
    await picker.toBeVisible();
    await picker.searchEmoji('alabala');

    // * Verify there are no matches
    await picker.toHaveNoResults('alabala');

    // # Search for the custom emoji
    await picker.searchEmoji(`:${name}:`);

    // * Verify the custom emoji is the only match
    await expect(picker.emojiItems).toHaveCount(1);
    await picker.toHaveCustomEmoji(name);
});
