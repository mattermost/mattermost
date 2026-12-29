// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test, sendIncomingWebhook} from '@mattermost/playwright-lib';

let iconUrl: string;
setupFileServer().then((serverUrl) => {
    iconUrl = `${serverUrl}/mattermost-icon.png`;
});

/**
 * @objective Verify an incoming webhook's channel can be edited and that the webhook then posts a rich attachment
 * to the new channel.
 */
test(
    'MM-T641 Edit incoming webhook, webhook posts attachment',
    {tag: ['@channels', '@incoming_webhook']},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
        const hook = await adminClient.createIncomingWebhook({
            channel_id: offTopic.id,
            channel_locked: true,
            description: 'Incoming webhook - Event: Editing Webhook',
            display_name: 'editing-webhook',
        });

        const {channelsPage, page} = await pw.testBrowser.login(adminUser);

        // # Go to Town Square, open the product menu and click "Integrations"
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const productMenu = await channelsPage.globalHeader.openSwitchProductMenu();
        await productMenu.openIntegrations();

        // * It redirects to integrations. Click "Incoming Webhooks"
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations`));
        await page.locator('.backstage-sidebar').getByText('Incoming Webhooks').click();

        // # Edit the webhook and change its channel to Town Square
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));
        await page.getByRole('link', {name: 'Edit'}).click();
        const form = page.locator('.backstage-form');
        await form.locator('#channelSelect').selectOption({label: 'Town Square'});
        await form.getByRole('button', {name: 'Update'}).click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks$`));

        // # Go back to Town Square
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Post an incoming webhook with a rich attachment
        await sendIncomingWebhook(hook.id, {
            channel: 'town-square',
            username: 'new-username',
            attachments: [
                {
                    fallback: 'fallback text',
                    pretext: 'Optional text that appears above the attachment block',
                    author_name: 'Authors Name',
                    author_link: 'http://mattermost.org',
                    author_icon: iconUrl,
                    text: 'This is the text of the attachment. It should appear just above the image. \nIts very long, so it makes the text collapse behind a \\"Show More\\" button. If you click \\"Show More\\" the text should expand, and then if you click "Show Less" it should collapse again. The rest of the attachment should include one image of a graph and one thumbnail image of the Mattermost logo on the right hand side of the attachment. It should also include additional fields below the image that are formatted more like a table, in two columns. The left border of the attachment should be colored green. At the top of the attachment, there should be an author name followed by a bolded title. Both the author name and the title should be hyperlinks.',
                    thumb_url: iconUrl,
                    title: 'Testing Integration Attachments',
                    title_link: 'https://www.google.com',
                    color: '#00ff00',
                    image_url: iconUrl,
                    fields: [
                        {
                            short: false,
                            title: 'Area',
                            value: 'Testing with a very long piece of text that will take up the whole width of the table. And then some more space even because it is really not a short field.',
                        },
                        {short: true, title: 'Iteration', value: 'Testing'},
                        {short: true, title: 'State', value: 'New'},
                        {short: false, title: 'Reason', value: 'New defect reported'},
                    ],
                },
            ],
        });

        // * The attachment is rendered in the last post
        const post = await channelsPage.centerView.getPostByText(
            'Optional text that appears above the attachment block',
        );
        await expect(post.container.getByRole('link', {name: 'Testing Integration Attachments'})).toBeVisible();
        await expect(post.container.locator('.mm-blocks-image').first()).toBeVisible();
        for (const label of ['Area', 'Iteration', 'State', 'Reason']) {
            await expect(post.container.locator('.mm-blocks-field__label', {hasText: label})).toBeVisible();
        }
    },
);
