// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {emojiName, openTownSquare} from './helpers';

/**
 * @objective Verify deleting a custom emoji removes it from the picker and the post.
 */
test('MM-T2188 Custom emoji - delete emoji after using in post', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);

    // # Add the emoji and post it
    await customEmojiPage.goto(team.name);
    await customEmojiPage.addEmoji(team.name, `:${name}:`, 'small-image.png');
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(`:${name}:`);

    // # Delete the emoji
    await customEmojiPage.goto(team.name);
    await customEmojiPage.deleteEmoji(name);

    // # Reload the channel and search the picker
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.page.reload();
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.openEmojiPicker();
    const picker = channelsPage.emojiGifPickerPopup;
    await picker.toBeVisible();
    await picker.searchEmoji(`:${name}:`);

    // * Verify the emoji is gone from the picker and the post falls back to the shortcode
    await picker.toHaveNoResults(name);
    await channelsPage.page.keyboard.press('Escape');
    const post = await channelsPage.getLastPost();
    await expect(post.container.locator(`[data-emoticon="${name}"]`)).toHaveText(`:${name}:`);
});

/**
 * @objective Verify deleting a custom emoji removes it from a reaction.
 */
test('MM-T4437 Custom emoji - delete emoji after reacting with it to a post', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);

    // # Add the emoji, post a message, and react with it
    await customEmojiPage.goto(team.name);
    await customEmojiPage.addEmoji(team.name, `:${name}:`, 'small-image.png');
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello');
    const post = await channelsPage.getLastPost();
    await post.openReactionPicker();
    const picker = channelsPage.reactionEmojiPicker;
    await picker.toBeVisible();
    await picker.searchEmoji(`:${name}:`);
    await expect(picker.emojiItems).toHaveCount(1);
    await picker.toHaveCustomEmoji(name);
    await picker.clickEmoji(name);

    // * Verify the reaction is present
    await post.toHaveReaction(name, 1);

    // # Delete the emoji and reload
    await customEmojiPage.goto(team.name);
    await customEmojiPage.deleteEmoji(name);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.page.reload();
    await channelsPage.toBeVisible();

    // # Search the picker for the deleted emoji
    await channelsPage.centerView.postCreate.openEmojiPicker();
    const composerPicker = channelsPage.emojiGifPickerPopup;
    await composerPicker.toBeVisible();
    await composerPicker.searchEmoji(`:${name}:`);

    // * Verify the emoji and its reaction are gone
    await composerPicker.toHaveNoResults(name);
    await channelsPage.page.keyboard.press('Escape');
    const reloaded = await channelsPage.getLastPost();
    await expect(reloaded.container.getByLabel('reactions')).toHaveCount(0);
});
