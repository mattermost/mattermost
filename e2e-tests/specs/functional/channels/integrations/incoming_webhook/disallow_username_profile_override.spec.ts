// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test, testConfig, sendIncomingWebhook} from '@mattermost/playwright-lib';

import {setPostOverrides} from './incoming_webhook_post_helpers';

let iconUrl: string;
setupFileServer().then((serverUrl) => {
    iconUrl = `${serverUrl}/mattermost-icon.png`;
});

/**
 * @objective Verify that disabling the username and profile picture override makes webhook posts, including
 * earlier ones, show the webhook creator's identity instead of the payload's.
 */
test(
    'MM-T622 Disallow override of username and profile picture',
    {tag: ['@channels', '@incoming_webhook']},
    async ({pw}) => {
        const {adminClient, adminUser, team, user} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'override-channel', displayName: 'Override', unique: true}),
        );
        await adminClient.addToChannel(user.id, channel.id);
        const hook = await adminClient.createIncomingWebhook({
            channel_id: channel.id,
            channel_locked: true,
            description: 'Incoming webhook - override',
            display_name: `incoming-override-${pw.random.id()}`,
        });

        // # Enable username and icon override, and store the icon on the hook
        const restoreOverrides = await setPostOverrides(adminClient, true, true);

        try {
            await adminClient.updateIncomingWebhook({...hook, icon_url: iconUrl});
            expect((await adminClient.getIncomingWebhook(hook.id)).icon_url).toBe(iconUrl);

            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            await channelsPage.postMessage('a');

            const getPayload = () => ({
                channel: channel.name,
                username: 'user-overriden',
                icon_url: iconUrl,
                text: `${pw.random.id()} - this is from incoming webhook.`,
            });

            // # Post an incoming webhook
            const payload1 = getPayload();
            await sendIncomingWebhook(hook.id, payload1);

            const post1 = await channelsPage.centerView.getPostByText(payload1.text);

            // * The username and icon are overridden per the payload
            await expect(
                post1.container.locator('.post__header').getByRole('button', {name: payload1.username}),
            ).toBeVisible();
            await expect(post1.profileIcon.locator('img')).toHaveAttribute('src', iconUrl);

            // # Disable username and icon override and reload the channel
            await setPostOverrides(adminClient, false, false);
            await page.reload();
            await channelsPage.toBeVisible();
            await channelsPage.postMessage('b');

            // # Post another incoming webhook
            const payload2 = getPayload();
            await sendIncomingWebhook(hook.id, payload2);

            // * The username and icon are the webhook creator's
            const creatorIcon = `${testConfig.baseURL}/api/v4/users/${adminUser.id}/image?_=0`;
            const post2 = await channelsPage.centerView.getPostByText(payload2.text);
            await expect(
                post2.container.locator('.post__header').getByRole('button', {name: adminUser.username}),
            ).toBeVisible();
            await expect(post2.profileIcon.locator('img')).toHaveAttribute('src', creatorIcon);

            // * The earlier webhook post also respects the new setting
            const post1Again = await channelsPage.centerView.getPostByText(payload1.text);
            await expect(
                post1Again.container.locator('.post__header').getByRole('button', {name: adminUser.username}),
            ).toBeVisible();
            await expect(post1Again.profileIcon.locator('img')).toHaveAttribute('src', creatorIcon);
        } finally {
            await restoreOverrides();
        }
    },
);
