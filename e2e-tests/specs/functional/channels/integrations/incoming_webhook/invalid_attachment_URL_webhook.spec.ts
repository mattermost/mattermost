// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test, sendIncomingWebhook} from '@mattermost/playwright-lib';

let iconUrl: string;
setupFileServer().then((serverUrl) => {
    iconUrl = `${serverUrl}/mattermost-icon.png`;
});

/**
 * @objective Verify that an incoming webhook attachment with an invalid image URL is posted and does not crash the app.
 */
test(
    'MM-T624 Viewing attachments with invalid URL does not cause the application to crash',
    {tag: ['@integrations', '@incoming_webhook']},
    async ({pw}) => {
        // # Render attachments with the legacy attachment components, which these assertions target
        await pw.ensureFeatureFlag('MmBlocksEnabled', false);

        const {adminClient, team, user} = await pw.initSetup();
        const {restore} = await adminClient.patchConfig({ServiceSettings: {EnablePostIconOverride: true}});

        try {
            const channel = await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: 'invalid-url', displayName: 'Invalid URL', unique: true}),
            );
            await adminClient.addToChannel(user.id, channel.id);
            const hook = await adminClient.createIncomingWebhook({
                channel_id: channel.id,
                channel_locked: true,
                description:
                    'Incoming webhook - Viewing attachments with invalid URL does not cause the application to crash',
                display_name: 'invalid_attachment_URL_webhook',
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // # Post the incoming webhook with a bad image URL
            const text = 'The image below should be broken due to the invalid URL in the payload text you just sent.';
            await sendIncomingWebhook(hook.id, {
                channel: channel.name,
                text,
                attachments: [
                    {
                        fallback:
                            'Testing viewing attachments with invalid URL does not cause the application to crash.',
                        pretext:
                            'Testing viewing attachments with invalid URL does not cause the application to crash.',
                        image_url: 'https://example.com',
                    },
                ],
                icon_url: iconUrl,
            });

            // * The message is posted and its body is viewable with the attachment image element
            const lastPost = await channelsPage.centerView.getPostByText(text);
            await expect(lastPost.container.locator('.attachment__image')).toBeVisible();
        } finally {
            await restore();
        }
    },
);
