// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, setupFileServer, test, sendIncomingWebhook} from '@mattermost/playwright-lib';

import {setPostOverrides} from './incoming_webhook_post_helpers';

const inAppUsername = 'in-app';

let inAppIconURL: string;
let payloadIconURL: string;
setupFileServer().then((serverUrl) => {
    inAppIconURL = `${serverUrl}/image-50x50.jpg`;
    payloadIconURL = `${serverUrl}/mattermost-icon.png`;
});

async function verifyLastPost(
    channelsPage: ChannelsPage,
    text: string,
    owner: string,
    username: string,
    iconUrl: string,
) {
    const post = await channelsPage.centerView.getPostByText(text);
    const authorButton = post.container.locator('.post__header').getByRole('button', {name: username});
    const profileIcon = post.profileIcon.locator('img');

    // * The username and profile icon are overridden
    await expect(authorButton).toBeVisible();
    await expect(profileIcon).toHaveAttribute('src', iconUrl);

    // * The BOT label appears and there is no status indicator
    await expect(post.container.locator('.post__header').getByText('BOT', {exact: true})).toBeVisible();
    await expect(post.container.locator('.user-status-badge')).toHaveCount(0);

    // # Click on the username and verify the profile popover
    const popover = channelsPage.userProfilePopover;
    await authorButton.click();
    await verifyProfilePopover(popover.container, owner, username, iconUrl);

    // # Close it and open the popover from the profile icon
    await channelsPage.page.keyboard.press('Escape');
    await expect(popover.container).not.toBeVisible();
    await post.profileIcon.click();
    await verifyProfilePopover(popover.container, owner, username, iconUrl);
}

async function verifyProfilePopover(
    popover: ChannelsPage['userProfilePopover']['container'],
    owner: string,
    username: string,
    iconUrl: string,
) {
    // * The popover shows the override username, icon and integration disclaimer
    await expect(popover).toBeVisible();
    await expect(popover).toContainText(username);
    await expect(popover.locator('#userAvatar')).toHaveAttribute('src', iconUrl);
    await expect(popover.getByTestId('user-profile-popover-bottom-row')).toHaveText(
        `This post was created by an integration from @${owner}`,
    );
}

test.describe('Incoming webhook in-app username and profile picture override', () => {
    async function setup(pw: PlaywrightExtended) {
        const {adminClient, adminUser, team, user} = await pw.initSetup();
        const restoreOverrides = await setPostOverrides(adminClient, true, true);
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'in-app-override', displayName: 'In App Override', unique: true}),
        );
        await adminClient.addToChannel(user.id, channel.id);
        const hook = await adminClient.createIncomingWebhook({
            channel_id: channel.id,
            channel_locked: true,
            description: 'Incoming webhook - in-app override',
            display_name: 'in-app-override',
        });

        // # Set the in-app username and profile picture on the webhook
        await adminClient.updateIncomingWebhook({...hook, username: inAppUsername, icon_url: inAppIconURL});

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        return {channel, hook, adminUser, channelsPage, restoreOverrides};
    }

    /**
     * @objective Verify the payload's username and profile picture override the webhook's in-app settings.
     */
    test(
        'MM-T620 Payload username and profile picture override in-app settings',
        {tag: ['@channels', '@incoming_webhook']},
        async ({pw}) => {
            const {channel, hook, adminUser, channelsPage, restoreOverrides} = await setup(pw);
            try {
                // # Post an incoming webhook with username and profile icon URL
                const payload = {
                    channel: channel.name,
                    text: `${pw.random.id()} - this is from incoming webhook`,
                    username: 'payload_username',
                    icon_url: payloadIconURL,
                };
                await sendIncomingWebhook(hook.id, payload);

                // # Open the test channel
                await channelsPage.sidebarLeft.goToItem(channel.name);

                // * The payload's username and icon are used
                await verifyLastPost(
                    channelsPage,
                    payload.text,
                    adminUser.username,
                    payload.username,
                    payload.icon_url,
                );
            } finally {
                await restoreOverrides();
            }
        },
    );

    /**
     * @objective Verify that without payload overrides the webhook's in-app username and profile picture are used.
     */
    test(
        'MM-T621 Override username and profile picture - remove overrides from payload',
        {tag: ['@channels', '@incoming_webhook']},
        async ({pw}) => {
            const {channel, hook, adminUser, channelsPage, restoreOverrides} = await setup(pw);
            try {
                // # Post an incoming webhook without username and profile icon URL
                const payload = {channel: channel.name, text: `${pw.random.id()} - this is from incoming webhook`};
                await sendIncomingWebhook(hook.id, payload);

                // # Open the test channel
                await channelsPage.sidebarLeft.goToItem(channel.name);

                // * The webhook's in-app username and icon are used
                await verifyLastPost(channelsPage, payload.text, adminUser.username, inAppUsername, inAppIconURL);
            } finally {
                await restoreOverrides();
            }
        },
    );
});
