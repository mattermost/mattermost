// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a direct message with a bot shows the bot description in a normal channel header.
 */
test('MM-T1837_1 - DM channel with bot displays a normal header', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const description = 'Helps with chores';
    const patched = await adminClient.patchConfig({ServiceSettings: {EnableBotAccountCreation: true}});

    try {
        const bot = await adminClient.createBot({
            username: `bot${pw.random.id()}`,
            display_name: 'Chore bot',
            description,
        });
        await adminClient.addToTeam(team.id, bot.user_id);
        await adminClient.createDirectChannel([user.id, bot.user_id]);

        // # Open the direct message with the bot
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.goto(team.name, `@${bot.username}`);
        await channelsPage.toBeVisible();

        // * The channel header is visible and shows the bot description
        await expect(page.locator('#channelHeaderInfo')).toBeVisible();
        await expect(page.locator('#channelHeaderDescription .header-description__text p')).toHaveText(description);
    } finally {
        await patched.restore();
    }
});
