// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import {CustomStatusDuration} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';

// A paused GIF or custom emoji shows a still PNG copy of its first frame.
const STILL_IMAGE_SRC = /^data:image\/png/;
const STILL_IMAGE_BACKGROUND = /url\("data:image\/png/;

const ANIMATED_GIF = 'animated-gif-image-file.gif';

async function turnOffAutoplay(userClient: Client4, userId: string) {
    await userClient.savePreferences(userId, [
        {
            user_id: userId,
            category: 'display_settings',
            name: 'autoplay_gifs_and_emojis',
            value: 'false',
        },
    ]);
}

/**
 * @objective Verify the user can turn off autoplay of GIFs and animated emojis in Settings > Display.
 */
test(
    'Autoplay GIFs and animated emojis can be turned off in Display settings',
    {tag: '@display_settings'},
    async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Settings > Display
        const modal = await channelsPage.openSettings();
        const display = await modal.openDisplayTab();
        const section = display.container
            .getByTestId('section-min')
            .filter({hasText: 'Autoplay GIFs and animated emojis'});

        // * Verify the setting is on by default
        await expect(section).toContainText('On');

        // # Turn the setting off and save
        await display.autoplayGifsAndEmojisEditButton.click();
        await display.verifySectionIsExpanded('autoplayGifsAndEmojis');
        await display.container.getByRole('radio', {name: 'Off'}).check();
        await display.container.getByRole('button', {name: 'Save', exact: true}).click();

        // * Verify the setting shows Off and is saved
        await expect(display.autoplayGifsAndEmojisEditButton).toBeVisible();
        await expect(section).toContainText('Off');
        await expect
            .poll(async () => {
                const preferences = await userClient.getUserPreferences(user.id);
                return preferences.find(
                    (preference) =>
                        preference.category === 'display_settings' && preference.name === 'autoplay_gifs_and_emojis',
                )?.value;
            })
            .toBe('false');
    },
);

/**
 * @objective Verify a GIF plays by default and can be paused with a button that shows on hover.
 */
test('An uploaded GIF plays by default and can be paused', {tag: '@display_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Post an animated GIF
    await channelsPage.postMessage('Animated GIF', [ANIMATED_GIF]);
    const post = await channelsPage.getLastPost();
    const gif = post.container.locator('img[data-gif-playing]');

    // * Verify the GIF plays and the pause button is hidden until hover
    await expect(gif).toHaveAttribute('data-gif-playing', 'true');
    await expect(gif).not.toHaveAttribute('src', STILL_IMAGE_SRC);
    // The pause button stays in the tab order, so it is hidden with opacity instead of display: none.
    const pauseButton = post.container.getByRole('button', {name: 'Pause GIF'});
    await expect(pauseButton).toHaveCSS('opacity', '0');

    // # Hover over the GIF and pause it. The pause button shows in the middle and the image header at the top,
    // # so hover near the bottom left corner.
    const box = await gif.boundingBox();
    expect(box).not.toBeNull();
    await gif.hover({position: {x: 5, y: box!.height - 5}});
    await expect(pauseButton).toHaveCSS('opacity', '1');
    await pauseButton.click();

    // * Verify the GIF shows a still image with a play button
    await expect(gif).toHaveAttribute('data-gif-playing', 'false');
    await expect(gif).toHaveAttribute('src', STILL_IMAGE_SRC);
    await expect(post.container.getByRole('button', {name: 'Play GIF'})).toBeVisible();
});

/**
 * @objective Verify a GIF shows a still image with a play button when autoplay is off.
 */
test('An uploaded GIF does not play when autoplay is off', {tag: '@display_settings'}, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup();
    await turnOffAutoplay(userClient, user.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Post an animated GIF
    await channelsPage.postMessage('Animated GIF', [ANIMATED_GIF]);
    const post = await channelsPage.getLastPost();
    const gif = post.container.locator('img[data-gif-playing]');

    // * Verify the GIF shows a still image with a play button
    await expect(gif).toHaveAttribute('data-gif-playing', 'false');
    await expect(gif).toHaveAttribute('src', STILL_IMAGE_SRC);
    const playButton = post.container.getByRole('button', {name: 'Play GIF'});
    await expect(playButton).toBeVisible();

    // # Play the GIF
    await playButton.click();

    // * Verify the GIF plays
    await expect(gif).toHaveAttribute('data-gif-playing', 'true');
    await expect(gif).not.toHaveAttribute('src', STILL_IMAGE_SRC);
});

/**
 * @objective Verify an animated custom emoji is a still image in a message, a reaction and a custom status when
 * autoplay is off.
 */
test(
    'Animated custom emojis do not play when autoplay is off',
    {tag: ['@display_settings', '@emoji']},
    async ({pw}) => {
        const name = `emoji${pw.random.id()}`;
        const {user, userClient, team} = await pw.initSetup();
        await turnOffAutoplay(userClient, user.id);
        const {channelsPage, customEmojiPage} = await pw.testBrowser.login(user);

        // # Add an animated custom emoji and use it as the custom status
        await customEmojiPage.goto(team.name);
        await customEmojiPage.addEmoji(team.name, `:${name}:`, ANIMATED_GIF);
        await userClient.updateCustomStatus({
            emoji: name,
            text: 'Animated status',
            duration: CustomStatusDuration.DONT_CLEAR,
        });

        // # Post a message with the emoji
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(`:${name}:`);
        const post = await channelsPage.getLastPost();

        // * Verify the emoji in the message is a still image
        await expect(post.container.getByTestId(`postEmoji.:${name}:`)).toHaveCSS(
            'background-image',
            STILL_IMAGE_BACKGROUND,
        );

        // * Verify the custom status emoji next to the user name is a still image
        await expect(post.container.locator(`[data-emoticon="${name}"]`).first()).toHaveCSS(
            'background-image',
            STILL_IMAGE_BACKGROUND,
        );

        // # React to the message with the emoji
        await post.openReactionPicker();
        const picker = channelsPage.reactionEmojiPicker;
        await picker.toBeVisible();
        await picker.searchEmoji(name);
        await picker.clickEmoji(name);
        await post.toHaveReaction(name, 1);

        // * Verify the reaction is a still image
        await expect(post.container.locator('.Reaction__emoji')).toHaveAttribute('src', STILL_IMAGE_SRC);
    },
);
