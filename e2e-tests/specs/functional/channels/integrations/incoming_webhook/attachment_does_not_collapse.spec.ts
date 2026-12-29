// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, sendIncomingWebhook} from '@mattermost/playwright-lib';

const loremParagraph =
    'Lorem ipsum dolor sit amet, consectetur adipiscing elit. Phasellus vel convallis arcu. Interdum et malesuada fames ac ante ipsum primis in faucibus. Curabitur id convallis lectus. Quisque ut laoreet augue, et suscipit magna. Etiam ut interdum nunc. Nam euismod felis eu ipsum eleifend, eget rhoncus arcu fringilla. Nam id laoreet eros, a bibendum diam. Donec sed augue vel tortor porta pulvinar. Pellentesque habitant morbi tristique senectus et netus et malesuada fames ac turpis egestas. Proin interdum, nunc in tempor molestie, dui erat facilisis tellus, ut faucibus mauris est et felis. Suspendisse pulvinar mauris vel viverra pulvinar. Maecenas iaculis euismod mauris, id pharetra justo rutrum et. ';

/**
 * @objective Verify an incoming webhook attachment with long text can be expanded and stays expanded
 * after the /collapse slash command is run.
 */
test(
    'MM-T642 Attachment does not collapse',
    {tag: ['@channels', '@incoming_webhook', '@integrations']},
    async ({pw}) => {
        // # Render attachments with the legacy attachment components, which these assertions target
        await pw.ensureFeatureFlag('MmBlocksEnabled', false);

        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const webhook = await adminClient.createIncomingWebhook({
            channel_id: channel.id,
            channel_locked: true,
            description: 'Incoming webhook - attachment does not collapse',
            display_name: 'attachment-does-not-collapse',
        });

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Post the incoming webhook with a long text attachment
        await sendIncomingWebhook(webhook.id, {
            channel: channel.name,
            attachments: [
                {
                    fallback: 'testing attachment does not collapse',
                    pretext: 'testing attachment does not collapse',
                    text: loremParagraph.repeat(5),
                },
            ],
        });

        // * The "Show more" button is visible and expands the attachment
        const webhookPost = await channelsPage.centerView.getPostByText('testing attachment does not collapse');
        const showMoreButton = webhookPost.container.locator('#showMoreButton');
        await expect(showMoreButton).toHaveText('Show more');
        await showMoreButton.click();

        // # Run /collapse
        await channelsPage.postMessage('/collapse ');

        // * The webhook post has not collapsed and now offers "Show less"
        await expect(webhookPost.container.locator('#showMoreButton')).toHaveText('Show less');
    },
);
