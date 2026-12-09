// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {emojiName, openTownSquare} from './helpers';

/**
 * @objective Verify reaction search is case-insensitive for system and custom emoji.
 */
test('MM-T2186 Emoji picker - default and custom emoji reaction, case-insensitive', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);

    // # Add a custom emoji and post a message
    await customEmojiPage.goto(team.name);
    await customEmojiPage.addEmoji(team.name, `:${name}:`, 'small-image.png');
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('test message');
    const post = await channelsPage.getLastPost();

    // # Search the reaction picker with mixed-case system emoji text
    await post.openReactionPicker();
    const picker = channelsPage.reactionEmojiPicker;
    await picker.toBeVisible();
    await picker.searchEmoji(':TAco:');

    // * Verify the system emoji is the only match, then react with it
    await expect(picker.emojiItems).toHaveCount(1);
    await picker.clickEmoji('taco');

    // # Search the reaction picker with the start of the custom emoji name
    await post.openReactionPicker();
    await picker.toBeVisible();
    await picker.searchEmoji(name.substring(0, 10).toUpperCase());

    // * Verify the custom emoji is the only match, then react with it
    await expect(picker.emojiItems).toHaveCount(1);
    await picker.toHaveCustomEmoji(name);
    await picker.clickEmoji(name);
    await post.toHaveReaction('taco', 1);
    await post.toHaveReaction(name, 1);

    // * Verify both reactions remain after reload
    await channelsPage.page.reload();
    await channelsPage.toBeVisible();
    const reloaded = await channelsPage.getLastPost();
    await reloaded.toHaveReaction('taco', 1);
    await reloaded.toHaveReaction(name, 1);
});

/**
 * @objective Verify a custom emoji can be added as a reaction from picker search.
 */
test('MM-T2187 Custom emoji reaction', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);

    // # Add a custom emoji and post a message
    await customEmojiPage.goto(team.name);
    await customEmojiPage.addEmoji(team.name, `:${name}:`, 'small-image.png');
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('test message');
    const post = await channelsPage.getLastPost();

    // # Search the reaction picker for the custom emoji
    await post.openReactionPicker();
    const picker = channelsPage.reactionEmojiPicker;
    await picker.toBeVisible();
    await picker.searchEmoji(name);

    // * Verify it is the only match and the reaction is added
    await expect(picker.emojiItems).toHaveCount(1);
    await picker.toHaveCustomEmoji(name);
    await picker.clickEmoji(name);
    await post.toHaveReaction(name, 1);
});
