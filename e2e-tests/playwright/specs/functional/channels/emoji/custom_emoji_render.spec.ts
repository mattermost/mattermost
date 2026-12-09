// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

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

    // * Verify the emoji image renders, including after reload
    const post = await channelsPage.getLastPost();
    await expectCustomEmojiImage(post, name);
    await channelsPage.page.reload();
    await channelsPage.toBeVisible();
    const reloaded = await channelsPage.getLastPost();
    await expectCustomEmojiImage(reloaded, name);
});

/**
 * @objective Verify a custom emoji in a post renders for another member and again after the author logs back in.
 */
test('MM-T2185 Custom emoji renders for another user and after logging back in', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {adminClient, user, team} = await pw.initSetup();
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'emoji'});
    await adminClient.addToTeam(team.id, other.id);

    // # Add the emoji and post it in Town Square
    const author = await pw.testBrowser.login(user);
    await author.customEmojiPage.goto(team.name);
    await author.customEmojiPage.addEmoji(team.name, `:${name}:`, 'gif-image-file.gif');
    await author.channelsPage.goto(team.name, 'town-square');
    await author.channelsPage.toBeVisible();
    await author.channelsPage.centerView.postCreate.postMessage(`:${name}:`);

    // * The other member sees the emoji image, not the shortcode
    await expectRenderedEmoji(pw, other, team.name, name);

    // * The author sees the same image after logging in again
    await expectRenderedEmoji(pw, user, team.name, name);
});

async function expectCustomEmojiImage(post: Awaited<ReturnType<ChannelsPage['getLastPost']>>, name: string) {
    const emoji = post.container.getByTestId(`postEmoji.:${name}:`);
    await expect(emoji).toBeVisible();
    await expect
        .poll(async () => emoji.evaluate((element: HTMLElement) => getComputedStyle(element).backgroundImage))
        .toMatch(/\/api\/v4\/emoji\/[^)"']+\/image/);
}

async function expectRenderedEmoji(pw: PlaywrightExtended, who: UserProfile, teamName: string, name: string) {
    const {channelsPage} = await pw.testBrowser.login(who);
    await channelsPage.goto(teamName, 'town-square');
    await channelsPage.toBeVisible();
    const emoji = (await channelsPage.getLastPost()).container.getByTestId(`postEmoji.:${name}:`);
    await expect(emoji).toBeVisible();
    await expect(emoji).toHaveAttribute('aria-label', `:${name}:`);
    await expect
        .poll(async () => emoji.evaluate((element: HTMLElement) => getComputedStyle(element).backgroundImage))
        .toMatch(/\/api\/v4\/emoji\/[^)"']+\/image/);
}
