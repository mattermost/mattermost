// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Client4} from '@mattermost/client';

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify the bot display name shown in the profile popover follows later changes to the bot display name.
 */
test('MM-T1813 Display name for bots stays current', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // # Disable user access tokens, as the original suite did
    const originalSetting = (await adminClient.getConfig()).ServiceSettings.EnableUserAccessTokens;
    await adminClient.patchConfig({ServiceSettings: {EnableUserAccessTokens: false}});

    try {
        const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');

        // # Create a bot, a token for it and add it to the team
        const bot = await adminClient.createBot({
            username: `bot-${pw.random.id()}`,
            display_name: `Test Bot ${pw.random.id()}`,
        });
        const token = (await adminClient.createUserAccessToken(bot.user_id, 'Create token')).token;
        await adminClient.addToTeam(team.id, bot.user_id);

        const firstMessage = 'This is the first message from a bot that will change its name';
        const secondMessage = 'This is the second message from a bot that has changed its name';
        const props = {attachments: [{pretext: 'Some Pretext', text: 'Some Text'}]};
        const botClient = new Client4();
        botClient.setUrl(testConfig.baseURL);
        botClient.setToken(token!);

        // # Go to the channel and post a message as the bot through the API
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await botClient.createPost({channel_id: offTopic.id, message: firstMessage, props});
        const firstPost = await channelsPage.centerView.getPostByText(firstMessage);

        // # Open the bot profile popover
        await firstPost.container.locator('button.user-popover').click();

        // * Verify the bot display name
        await expect(page.locator('div.user-profile-popover')).toBeVisible();
        await expect(page.getByTestId(`popover-fullname-${bot.username}`)).toHaveText(bot.display_name!);
        await page.keyboard.press('Escape');
        await expect(page.locator('div.user-profile-popover')).not.toBeVisible();

        // # Change the display name and post another message as the bot
        const newDisplayName = `NEW ${bot.display_name}`;
        await adminClient.patchBot(bot.user_id, {display_name: newDisplayName});

        // # Post as another user in between, so the bot's next post shows its header instead of collapsing into the first
        await adminClient.createPost(pw.random.post({channel_id: offTopic.id, user_id: user.id}));
        await botClient.createPost({channel_id: offTopic.id, message: secondMessage, props});
        const secondPost = await channelsPage.centerView.getPostByText(secondMessage);

        // # Open the bot profile popover again
        await secondPost.container.locator('button.user-popover').click();

        // * Verify the changed display name
        await expect(page.locator('div.user-profile-popover')).toBeVisible();
        await expect(page.getByTestId(`popover-fullname-${bot.username}`)).toHaveText(newDisplayName);
    } finally {
        await adminClient.patchConfig({ServiceSettings: {EnableUserAccessTokens: originalSetting}});
    }
});
