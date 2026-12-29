// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createBot, createBotToken, postAsBot} from './bot_helpers2';

/**
 * @objective Verify a bot can post an attachment message through the API with its token while personal access tokens are disabled.
 */
test('MM-T1812 Post as a bot when personal access tokens are false', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    const message = 'This is a message from a bot.';

    // # Create a bot with a token while tokens are enabled, then disable personal access tokens
    const found = await adminClient.getConfig();
    const patched = await adminClient.patchConfig({ServiceSettings: {EnableUserAccessTokens: true}});
    try {
        const bot = await createBot(adminClient, pw.random.id());
        const {token} = await createBotToken(adminClient, bot.user_id);
        await adminClient.addToTeam(team.id, bot.user_id);
        await adminClient.addToChannel(bot.user_id, offTopic.id);
        await adminClient.patchConfig({
            ServiceSettings: {EnableUserAccessTokens: found.ServiceSettings.EnableUserAccessTokens},
        });

        // # Post message as bot through the API with the auth token
        const props = {attachments: [{pretext: 'Some Pretext', text: 'Some Text'}]};
        const {status, data} = await postAsBot(token, offTopic.id, message, props);
        expect(status).toBe(201);

        // * Verify the bot message is shown
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const post = await channelsPage.centerView.getPostById(data.id);
        await expect(post.container.locator(`#postMessageText_${data.id}`)).toHaveText(message);
    } finally {
        await patched.restore();
    }
});
