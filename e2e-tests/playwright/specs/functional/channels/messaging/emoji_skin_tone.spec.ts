// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const gestures = [':wave', ':point_up', ':clap', ':+1'];
const skinTones = [
    '_light_skin_tone:',
    '_medium_light_skin_tone:',
    '_medium_skin_tone:',
    '_medium_dark_skin_tone:',
    '_dark_skin_tone:',
];

/**
 * @objective Verify gesture emojis with each skin tone render on desktop and mobile.
 */
test('MM-T3014 Skin tone emoji', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const codes = gestures.flatMap((gesture) => skinTones.map((skinTone) => gesture + skinTone));

    // # Log in on a desktop viewport and post every gesture with every skin tone
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.setViewportSize({width: 1280, height: 800});
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(codes.join(' '));
    const post = await channelsPage.getLastPost();

    // * Each skin-tone emoji is visible and labeled with its shortcode
    for (const code of codes) {
        const emoji = post.container.getByTestId(`postEmoji.${code}`);
        await expect(emoji).toBeVisible();
        await expect(emoji).toHaveAttribute('aria-label', code);
    }

    // # Switch to a phone viewport
    await page.setViewportSize({width: 375, height: 667});

    // * The same emojis stay visible
    for (const code of codes) {
        await expect(post.container.getByTestId(`postEmoji.${code}`)).toBeVisible();
    }
});
