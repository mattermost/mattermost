// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig, sendIncomingWebhook} from '@mattermost/playwright-lib';

/**
 * @objective Verify that an incoming webhook post with a very long embedded image URL renders the image through the
 * image proxy and supports Show more / Show less.
 */
test(
    'MM-T643 Incoming webhook:Long URL for embedded image',
    {tag: ['@integrations', '@incoming_webhook']},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();

        // # Raise the maximum URL length so the long image proxy URL is not rejected by the server
        const {restore} = await adminClient.patchConfig({ServiceSettings: {MaximumURLLength: 8192}});

        try {
            const channel = await adminClient.createChannel(
                pw.random.channel({
                    teamId: team.id,
                    name: 'test-channel',
                    displayName: 'Testers Channel',
                    unique: true,
                }),
            );
            await adminClient.addToChannel(user.id, channel.id);
            const hook = await adminClient.createIncomingWebhook({
                channel_id: channel.id,
                channel_locked: true,
                description: 'Test Webhook Description',
                display_name: 'Test Webhook Name',
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            const letters = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ';
            const queries = letters.split('').reduce((acc, letter) => acc + `&${letter}=${letters}`, '');

            // Point at an image served by the Mattermost server itself, keeping the URL long
            const url = `${testConfig.baseURL}/static/icon_152x152.png?expires=213134234234234234234234${queries}`;
            const text = `Hey attachments ![graph](${url}).${'Lorem ipsum dolor '.repeat(500)}.`;

            // # Post the webhook message
            await sendIncomingWebhook(hook.id, {channel: channel.name, text});

            // * The message was posted
            const post = await channelsPage.centerView.getPostByText('Hey attachments');

            // * The embedded image renders from its full long URL and actually loads
            const image = post.container.getByLabel('file thumbnail');
            await expect(image).toBeVisible();
            await expect(image).toHaveAttribute('src', url);
            await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);

            // # Expand the post with the Show more button
            const showMore = post.container.locator('#showMoreButton');
            await showMore.scrollIntoViewIfNeeded();
            await expect(showMore).toContainText('Show more');
            await showMore.click();

            // * The button now shows Show less
            await showMore.scrollIntoViewIfNeeded();
            await expect(showMore).toContainText('Show less');
        } finally {
            await restore();
        }
    },
);
