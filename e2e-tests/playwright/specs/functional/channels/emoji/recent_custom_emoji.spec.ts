// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {emojiName, openTownSquare} from './helpers';

/**
 * @objective Verify a deleted custom emoji leaves the recent list and quick reactions.
 */
test(
    'MM-T4463 Recently used custom emoji, when is deleted should be removed from recent emoji category and quick reactions',
    {tag: '@emoji'},
    async ({pw}) => {
        const name = emojiName(pw);
        const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);
        const postCreate = channelsPage.centerView.postCreate;

        // # Add a custom emoji, then post a system emoji and the custom emoji
        await customEmojiPage.goto(team.name);
        await customEmojiPage.addEmoji(team.name, `:${name}:`, 'small-image.png');
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('Hello-second :lemon:');
        await postCreate.typeMessage(`Hello-recent :${name}`);
        await expect(postCreate.suggestionList.getByText(`:${name}:`)).toBeVisible();
        await postCreate.input.press('Enter');
        await postCreate.input.press('Enter');

        // # Hover the last post to show quick reactions
        const post = await channelsPage.getLastPost();
        await post.container.hover();
        const newest = channelsPage.page.locator('#recent_reaction_0 .emoticon--post-menu');
        const older = channelsPage.page.locator('#recent_reaction_1 .emoticon--post-menu');
        await expect(newest).toBeVisible();

        // * Verify the custom emoji is the newest quick reaction and lemon is next
        await expect(newest).toHaveCSS('background-image', /api\/v4\/emoji/);
        await expect(older).toHaveCSS('background-image', /static\/emoji/);

        // # Open the picker
        await postCreate.openEmojiPicker();
        const picker = channelsPage.emojiGifPickerPopup;
        await picker.toBeVisible();

        // * Verify the same order in Recently Used
        await expect(picker.container.getByText('Recently Used')).toBeVisible();
        await expect(picker.emojiItems.nth(0).locator('img')).toHaveClass(/emoji-category--custom/);
        await expect(picker.emojiItems.nth(1)).toHaveAttribute('aria-label', 'lemon emoji');

        // # Delete the custom emoji
        await picker.customEmojiLink.click();
        await customEmojiPage.toBeOnList(team.name);
        await customEmojiPage.deleteEmoji(name);

        // # Reload and hover the last post again
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.page.reload();
        await channelsPage.toBeVisible();
        const reloaded = await channelsPage.getLastPost();
        await reloaded.container.hover();

        // * Verify the system emoji replaced the deleted custom emoji
        await expect(newest).toHaveCSS('background-image', /static\/emoji/);
        await postCreate.openEmojiPicker();
        await picker.toBeVisible();
        await expect(picker.container.getByText('Recently Used')).toBeVisible();
        await expect(picker.emojiItems.nth(0)).toHaveAttribute('aria-label', 'lemon emoji');
        await expect(picker.getEmoji(name)).toHaveCount(0);
    },
);
