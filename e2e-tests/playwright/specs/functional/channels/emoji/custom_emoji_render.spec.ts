// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {emojiName, openTownSquare} from './helpers';

/**
 * @objective Verify a large custom emoji can be added, suggested, and rendered in a post.
 */
test('MM-T2181 Custom emoji - add large', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);
    const postCreate = channelsPage.centerView.postCreate;

    // # Add a large GIF custom emoji
    await customEmojiPage.goto(team.name);
    await customEmojiPage.addEmoji(team.name, `:${name}:`, 'gif-image-file.gif');

    // # Confirm it is in the picker, then insert it from autocomplete
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await postCreate.openEmojiPicker();
    const picker = channelsPage.emojiGifPickerPopup;
    await picker.toBeVisible();
    await picker.searchEmoji(`:${name}:`);
    await expect(picker.emojiItems).toHaveCount(1);
    await picker.toHaveCustomEmoji(name);
    await channelsPage.page.keyboard.press('Escape');

    await postCreate.typeMessage(`:${name}:`.slice(0, 10));
    await expect(postCreate.suggestionList.getByText(`:${name}:`)).toBeVisible();
    await postCreate.input.press('Enter');
    await postCreate.input.press('Enter');

    // * Verify the emoji renders, including after reload
    const post = await channelsPage.getLastPost();
    await expect(post.container.locator(`[data-emoticon="${name}"]`)).toBeVisible();
    await channelsPage.page.reload();
    await channelsPage.toBeVisible();
    const reloaded = await channelsPage.getLastPost();
    await expect(reloaded.container.locator(`[data-emoticon="${name}"]`)).toBeVisible();
});
