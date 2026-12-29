// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {disableCollapsedThreads, expect, test, sendIncomingWebhook} from '@mattermost/playwright-lib';

/**
 * @objective Verify that an incoming webhook message with a root_id is stored and rendered as a reply in the thread.
 */
test(
    'posts a webhook message as a reply when root_id references a thread root post',
    {tag: ['@integrations', '@incoming_webhook']},
    async ({pw}) => {
        const {adminClient, team, user, userClient} = await pw.initSetup();

        // # Show replies in the center channel by turning collapsed reply threads off
        await disableCollapsedThreads(adminClient);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const hook = await adminClient.createIncomingWebhook({
            channel_id: channel.id,
            channel_locked: true,
            description: 'Incoming webhook - thread reply',
            display_name: 'thread-reply',
        });

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Post a root message to open a thread
        const rootMessage = `Root for webhook thread ${pw.random.id()}`;
        const rootPost = await userClient.createPost({channel_id: channel.id, message: rootMessage});
        await channelsPage.centerView.getPostByText(rootMessage);

        // # Post to the incoming webhook with root_id set to the thread root
        const replyText = `Webhook thread reply ${pw.random.id()}`;
        await sendIncomingWebhook(hook.id, {text: replyText, root_id: rootPost.id});

        // * The reply is stored as part of the thread
        const reply = await channelsPage.centerView.getPostByText(replyText);
        const replyId = await reply.getId();
        const stored = await adminClient.getPost(replyId);
        expect(stored.root_id).toBe(rootPost.id);

        // * The reply has the threaded post styling and text
        await expect(reply.container).toHaveClass(/post--comment/);
        await expect(reply.container.getByTestId('post-message-text')).toHaveText(replyText);
    },
);
