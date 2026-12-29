// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, sendIncomingWebhook} from '@mattermost/playwright-lib';

/**
 * @objective Verify that an incoming webhook still posts after its creator has been removed from the team and channel.
 */
test(
    'MM-T638 Webhook posts when webhook creator is not a member of the channel',
    {tag: ['@integrations', '@incoming_webhook']},
    async ({pw}) => {
        const {adminClient, team, user, userClient} = await pw.initSetup();
        const {user: secondUser} = await pw.initSetup({
            userOptions: {prefix: 'second', disableTutorial: true, disableOnboarding: true},
        });
        await adminClient.addToTeam(team.id, secondUser.id);

        // # Let the first user manage their own incoming webhooks (roles are reset before the next test)
        const memberRole = await adminClient.getRoleByName('system_user');
        await adminClient.patchRole(memberRole.id, {
            permissions: [...new Set([...memberRole.permissions, 'manage_own_incoming_webhooks'])],
        });

        // # The first user creates a channel and a locked webhook, and the second user joins the channel
        const channel = await userClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'test-channel', displayName: 'Testers Channel', unique: true}),
        );
        const hook = await userClient.createIncomingWebhook({
            channel_id: channel.id,
            channel_locked: true,
            description: 'Test Webhook Description',
            display_name: 'Test Webhook Name',
        });
        await adminClient.addToChannel(secondUser.id, channel.id);

        // # Remove the webhook creator from the team
        await adminClient.removeFromTeam(team.id, user.id);

        const {channelsPage} = await pw.testBrowser.login(secondUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Post the webhook message
        const text = `${pw.random.id()} - this webhook was set up by a user that is no longer in this channel`;
        await sendIncomingWebhook(hook.id, {channel: channel.name, text});

        // * The message is posted even though the webhook creator has been removed
        const post = await channelsPage.centerView.getPostByText(text);
        await expect(post.container.getByTestId('post-message-text')).toHaveText(text);
    },
);
