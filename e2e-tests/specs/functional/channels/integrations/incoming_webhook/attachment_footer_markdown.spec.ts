// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test, sendIncomingWebhook} from '@mattermost/playwright-lib';

const tags = ['@channels', '@incoming_webhook', '@integrations'];

async function setup(pw: PlaywrightExtended) {
    // # Render attachments with the legacy attachment components, which these assertions target
    await pw.ensureFeatureFlag('MmBlocksEnabled', false);

    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.getChannelByName(team.id, 'town-square');
    const webhook = await adminClient.createIncomingWebhook({
        channel_id: channel.id,
        channel_locked: true,
        description: 'Incoming webhook - attachment footer markdown',
        display_name: 'attachment-footer-markdown',
    });
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    return {channel, webhook, channelsPage};
}

/**
 * @objective Verify bold and italic markdown in an attachment footer is rendered.
 */
test('Attachment footer renders bold and italic markdown', {tag: tags}, async ({pw}) => {
    const {channel, webhook, channelsPage} = await setup(pw);

    // # Post an attachment whose footer contains bold and italic markdown
    await sendIncomingWebhook(webhook.id, {
        channel: channel.name,
        attachments: [{text: 'Attachment with markdown footer', footer: 'Footer with **bold** and _italic_ text'}],
    });

    // * The footer renders the bold and italic text
    const post = await channelsPage.centerView.getPostByText('Attachment with markdown footer');
    const footer = post.container.locator('.attachment__footer-container');
    await expect(footer.locator('strong')).toHaveText('bold');
    await expect(footer.locator('em')).toHaveText('italic');
});

/**
 * @objective Verify links in markdown in an attachment footer are rendered as links.
 */
test('Attachment footer renders links in markdown', {tag: tags}, async ({pw}) => {
    const {channel, webhook, channelsPage} = await setup(pw);

    // # Post an attachment whose footer contains a markdown link
    await sendIncomingWebhook(webhook.id, {
        channel: channel.name,
        attachments: [
            {
                text: 'Attachment with link in footer',
                footer: 'Visit [Mattermost](https://mattermost.com) for more info',
            },
        ],
    });

    // * The footer renders the link
    const post = await channelsPage.centerView.getPostByText('Attachment with link in footer');
    const link = post.container.locator('.attachment__footer-container').getByRole('link', {name: 'Mattermost'});
    await expect(link).toHaveAttribute('href', 'https://mattermost.com');
});

/**
 * @objective Verify emoji in an attachment footer are rendered.
 */
test('Attachment footer renders emoji in markdown', {tag: tags}, async ({pw}) => {
    const {channel, webhook, channelsPage} = await setup(pw);

    // # Post an attachment whose footer contains an emoji
    await sendIncomingWebhook(webhook.id, {
        channel: channel.name,
        attachments: [{text: 'Attachment with emoji in footer', footer: 'All good :white_check_mark:'}],
    });

    // * The footer renders the emoji
    const post = await channelsPage.centerView.getPostByText('Attachment with emoji in footer');
    await expect(
        post.container.locator('.attachment__footer-container span[data-emoticon="white_check_mark"]'),
    ).toBeVisible();
});
