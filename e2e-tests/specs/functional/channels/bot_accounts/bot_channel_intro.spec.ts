// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'fs';
import path from 'path';

import {assetPath, expect, test} from '@mattermost/playwright-lib';

import {createBot} from './bot_helpers2';

/**
 * @objective Verify a bot shows the default profile image in its DM channel intro and posts.
 */
test('MM-T1839 Bots have default profile image visible', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const bot = await createBot(adminClient, pw.random.id());
    await adminClient.addToTeam(team.id, bot.user_id);

    // # Open the bot DM channel
    const {page, channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await page.goto(`/${team.name}/messages/@${bot.username}`);

    // # Get the channel intro avatar and the bot avatars
    const avatars = page.locator(
        `#channelIntro .profile-icon > img.Avatar, img.Avatar[alt="${bot.username} profile image"]`,
    );
    await expect(avatars.first()).toBeVisible();
    const expected = fs.readFileSync(path.join(assetPath, 'bot-default-avatar.png'));

    // * Verify every avatar is downloaded, visible, and matches the default bot avatar
    const count = await avatars.count();
    expect(count).toBeGreaterThan(0);
    for (let i = 0; i < count; i++) {
        const img = avatars.nth(i);
        await expect(img).toBeVisible();
        await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);

        const src = await img.getAttribute('src');
        expect(src).toBeTruthy();
        const response = await page.request.get(src!);
        expect(response.ok()).toBe(true);
        expect(Buffer.compare(await response.body(), expected)).toBe(0);
    }
});
