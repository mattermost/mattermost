// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, sendIncomingWebhook} from '@mattermost/playwright-lib';

import {setPostOverrides} from './incoming_webhook_post_helpers';

/**
 * @objective Verify an incoming webhook posting to a user's @-handle creates a direct message channel with an unread
 * message from the webhook.
 */
test('MM-T639 incoming Webhook creates DM', {tag: ['@channels', '@incoming_webhook']}, async ({pw}) => {
    const incomingWebhookText = 'This is a message to a newly created direct message channel';
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'dm-webhook', displayName: 'DM Webhook', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    // # Enable username override
    const restoreOverrides = await setPostOverrides(adminClient, true, false);

    try {
        // # Create a webhook and send a notification to the user's DM
        const hook = await adminClient.createIncomingWebhook({
            channel_id: channel.id,
            channel_locked: false,
            display_name: 'webhook',
        });
        await sendIncomingWebhook(hook.id, {channel: `@${user.username}`, text: incomingWebhookText});

        // # Open any page to get to the sidebar
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * The DM channel with the webhook creator (the admin) exists with an unread message, open it
        const dmItem = channelsPage.sidebarLeft.item(adminUser!.username);
        await expect(dmItem).toHaveClass(/unread-title/);
        await dmItem.click();

        // * The last post shows the webhook name, the BOT tag and the text
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container.getByText('webhook', {exact: true})).toBeVisible();
        await expect(lastPost.container.getByText('BOT', {exact: true})).toBeVisible();
        await expect(lastPost.container.getByText(incomingWebhookText)).toBeVisible();
    } finally {
        await restoreOverrides();
    }
});
