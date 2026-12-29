// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test, sendIncomingWebhook} from '@mattermost/playwright-lib';

import {setPostOverrides} from './incoming_webhook_post_helpers';

let iconUrl: string;
setupFileServer().then((serverUrl) => {
    iconUrl = `${serverUrl}/mattermost-icon.png`;
});

/**
 * @objective Verify an incoming webhook post with an @-mention, a username and profile picture override and basic
 * formatting renders correctly.
 */
test(
    'MM-T619 Webhook with @-mention, username and profile pic, and basic formatting',
    {tag: ['@channels', '@incoming_webhook']},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const restoreOverrides = await setPostOverrides(adminClient, true, true);

        try {
            const channel = await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: 'basic-formatting', displayName: 'Basic Formatting'}),
            );
            await adminClient.addToChannel(user.id, channel.id);
            const webhook = await adminClient.createIncomingWebhook({
                channel_id: channel.id,
                channel_locked: true,
                description: 'Incoming webhook - basic formatting',
                display_name: 'basic-formatting',
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            await channelsPage.postMessage('Test message');

            // # Post an incoming webhook with username, icon and formatted text
            const payload = {
                channel: channel.name,
                username: 'new_username',
                icon_url: iconUrl,
                text: `The following escaped characters should appear normally
    (ampersand, open angle, close angle): &amp; &lt; &gt;
The following should appear as links:
    <https://mattermost.com/|This is a link to about-dot-mattermost-dot-com>
    [Markdown Link also to About page](https://mattermost.com/)
    Normal Link: https://mattermost.com/
    Mail Link: <mailto:mail@example.com|Email>
The following should be markdown formatted
    (mouse emoji, strawberry emoji, then formatting as indicated): 🐹 :strawberry: **bold** _italic_ \`code\` ~~strike~~ #hashtag
The following should turn into a user mention and clicking it should open profile popover
    @${user.username}
`,
            };
            await sendIncomingWebhook(webhook.id, payload);

            const post = await channelsPage.centerView.getPostByText(
                'The following escaped characters should appear normally',
            );
            const header = post.container.locator('.post__header');
            const message = post.container.locator('.post-message__text');

            // * The username is overridden per the webhook payload
            await expect(header.getByRole('button', {name: payload.username})).toBeVisible();

            // * The user icon is overridden per the webhook payload
            await expect(post.profileIcon.locator('img')).toHaveAttribute('src', payload.icon_url);

            // * The BOT label appears
            await expect(header.getByText('BOT', {exact: true})).toBeVisible();

            // * There is no status indicator
            await expect(post.container.locator('.user-status-badge')).toHaveCount(0);

            // * The text and formatting are rendered as expected
            await expect(message).toContainText('(ampersand, open angle, close angle): & < >');
            await expect(message).toContainText('The following should appear as links:');
            const links = message.locator('.markdown__link');
            await expect(links.nth(0)).toHaveText('This is a link to about-dot-mattermost-dot-com');
            await expect(links.nth(0)).toHaveAttribute('href', 'https://mattermost.com/');
            await expect(links.nth(1)).toHaveText('Markdown Link also to About page');
            await expect(links.nth(1)).toHaveAttribute('href', 'https://mattermost.com/');
            await expect(message).toContainText('Normal Link:');
            await expect(links.nth(2)).toHaveText('https://mattermost.com/');
            await expect(links.nth(2)).toHaveAttribute('href', 'https://mattermost.com/');
            await expect(message).toContainText('Mail Link:');
            await expect(links.nth(3)).toHaveText('Email');
            await expect(links.nth(3)).toHaveAttribute('href', 'mailto:mail@example.com');
            await expect(message).toContainText('(mouse emoji, strawberry emoji, then formatting as indicated):');
            await expect(message.locator('span[data-emoticon="hamster"]')).toBeVisible();
            await expect(message.locator('span[data-emoticon="strawberry"]')).toBeVisible();
            await expect(message.locator('strong')).toHaveText('bold');
            await expect(message.locator('em')).toHaveText('italic');
            await expect(message.locator('.codespan__pre-wrap code')).toHaveText('code');
            await expect(message.locator('del')).toHaveText('strike');
            await expect(message.locator('.mention-link').nth(0)).toHaveText('#hashtag');
            await expect(message.locator('.mention-link').nth(1)).toHaveText(`@${user.username}`);
        } finally {
            await restoreOverrides();
        }
    },
);
