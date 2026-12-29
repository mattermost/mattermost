// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, sendMessageToChannelUrl} from '@mattermost/playwright-lib';

/**
 * @objective Verify a slash command response of type system_message that cannot be posted shows an error to the user
 * while its extra response still lands in the target channel.
 */
test('MM-T706 Error Handling for Slash Commands', {tag: '@integrations'}, async ({pw, request}) => {
    await pw.requireWebhook(request);
    const {adminClient, adminUser, team} = await pw.initSetup();
    const offTopic = (await adminClient.getMyChannels(team.id)).find((ch) => ch.name === 'off-topic')!;

    // # Create a slash command that sends a message to the off-topic channel as a system message
    const command = await adminClient.addCommand({
        auto_complete: false,
        description: 'Test for Slash Command',
        display_name: 'Send message to different channel via slash command',
        icon_url: '',
        method: 'P',
        team_id: team.id,
        trigger: `error_handling${pw.random.id()}`.toLowerCase(),
        url: sendMessageToChannelUrl(offTopic.id, {type: 'system_message'}),
        username: '',
    } as any);

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * The off-topic channel is read
    await channelsPage.sidebarLeft.assertItemRead('off-topic');

    // # Post the slash command
    await channelsPage.postMessage(`/${command.trigger} `);

    // * The slash command error is shown
    await expect(
        channelsPage.page.getByText(
            `Command '${command.trigger}' failed to post response. Please contact your System Administrator.`,
        ),
    ).toBeVisible();

    // * The off-topic channel is unread
    await channelsPage.sidebarLeft.assertItemUnread('off-topic');
    await channelsPage.sidebarLeft.goToItem('off-topic');

    // * Only "Hello World" is posted in off-topic
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByTestId('post-message-text')).toHaveText('Hello World');
    await expect(channelsPage.page.getByText('Extra response 2')).toHaveCount(0);
});

/**
 * @objective Verify a slash command can post messages to a different channel than the one it was issued from.
 */
test(
    'MM-T707 Send a message to a different channel than where the slash command was issued from',
    {tag: '@integrations'},
    async ({pw, request}) => {
        await pw.requireWebhook(request);
        const {adminClient, adminUser, team} = await pw.initSetup();
        const offTopic = (await adminClient.getMyChannels(team.id)).find((ch) => ch.name === 'off-topic')!;

        // # Create a slash command that sends messages to the off-topic channel
        const command = await adminClient.addCommand({
            auto_complete: false,
            description: 'Test for Slash Command',
            display_name: 'Send message to different channel via slash command',
            icon_url: '',
            method: 'P',
            team_id: team.id,
            trigger: `send_message_from_different_channel${pw.random.id()}`.toLowerCase(),
            url: sendMessageToChannelUrl(offTopic.id),
            username: '',
        } as any);

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * The off-topic channel is read
        await channelsPage.sidebarLeft.assertItemRead('off-topic');

        // # Post the slash command
        await channelsPage.postMessage(`/${command.trigger} `);

        // * The off-topic channel becomes unread, then open it
        await channelsPage.sidebarLeft.assertItemUnread('off-topic');
        await channelsPage.sidebarLeft.goToItem('off-topic');

        // * Both messages are posted in off-topic
        const posts = channelsPage.centerView.postViews;
        await expect(posts.last().getByTestId('post-message-text')).toHaveText('Hello World');
        await expect(posts.nth(-2).getByTestId('post-message-text')).toHaveText('Extra response 2');
    },
);
