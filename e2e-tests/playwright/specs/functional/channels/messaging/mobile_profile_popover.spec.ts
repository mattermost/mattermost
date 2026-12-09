// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a phone-sized standard post opens the profile popover from the profile picture.
 */
test(
    'MM-T145_1 Mobile view: View profile popover from profile pic (standard mode)',
    {tag: '@messaging'},
    async ({pw}) => {
        const {userClient, user, team} = await pw.initSetup();
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'display_settings', name: 'message_display', value: 'clean'},
        ]);
        await userClient.createPost({
            channel_id: (await userClient.getChannelByName(team.id, 'off-topic')).id,
            message: 'Test message',
        });

        // # Open Off-Topic at a phone size
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await page.setViewportSize({width: 375, height: 667});
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Click the profile picture on the latest post
        const post = await channelsPage.getLastPost();
        await post.avatarImage.click();

        // * Verify the profile popover is shown
        await channelsPage.userProfilePopover.toBeVisible();
        await page.keyboard.press('Escape');
        await expect(channelsPage.userProfilePopover.container).not.toBeVisible();
    },
);

/**
 * @objective Verify a phone-sized compact post opens the profile popover from the username.
 */
test(
    'MM-T145_2 Mobile view: View profile popover from profile pic (compact mode)',
    {tag: '@messaging'},
    async ({pw}) => {
        const {userClient, user, team} = await pw.initSetup();
        const offTopic = await userClient.getChannelByName(team.id, 'off-topic');
        await userClient.createPost({channel_id: offTopic.id, message: 'Test message'});
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'display_settings', name: 'message_display', value: 'compact'},
        ]);

        // # Open Off-Topic at a phone size in compact display
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.page.setViewportSize({width: 375, height: 667});
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Click the username on the latest post
        const post = await channelsPage.getLastPost();
        await post.container.locator('.user-popover').click();

        // * Verify the profile popover is shown
        await channelsPage.userProfilePopover.toBeVisible();
    },
);
