// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {backdateUser, getCustomStatusModal} from './custom_status_support';

/**
 * Logs in a user whose account the webapp sees as older than 7 days and posts a message.
 */
async function setupOldUserWithPost(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});

    // # Log in, make the account look 8 days old and visit the channel
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await backdateUser(page, user.id, 8);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Post a message in the channel
    await channelsPage.postMessage('Hello World!');
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText('Hello World!');

    // # Reload so the webapp loads the post author through the rewritten response
    await page.reload();
    await channelsPage.toBeVisible();
    const reloadedPost = await channelsPage.getLastPost();
    await expect(reloadedPost.container).toContainText('Hello World!');

    return {channelsPage, page, lastPost: reloadedPost};
}

/**
 * @objective Verify the "Update your status" call to action shows in the post header of users older than 7 days.
 */
test('MM-T3851_1 should show Update your status in the post header', {tag: '@custom_status'}, async ({pw}) => {
    // # Log in as a user older than 7 days and post a message
    const {lastPost} = await setupOldUserWithPost(pw);

    // * The post header contains the "Update your status" button
    await expect(lastPost.container.getByRole('button', {name: 'Update your status'})).toBeVisible();
});

/**
 * @objective Verify clicking "Update your status" in the post header opens the status dropdown with the custom status item.
 */
test(
    'MM-T3851_2 should open status dropdown when clicked on Update your status post header',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, lastPost} = await setupOldUserWithPost(pw);

        // # Click the "Update your status" button
        await lastPost.container.getByRole('button', {name: 'Update your status'}).click();

        // * The status dropdown opens with the custom status item. The webapp no longer renders the pulsating dot on it
        await expect(channelsPage.userAccountMenu.container).toBeVisible();
        await expect(channelsPage.userAccountMenu.setCustomStatus).toBeVisible();
    },
);

/**
 * @objective Verify the "Update your status" post header is gone after the custom status modal has been opened.
 */
test(
    'MM-T3851_3 should remove Update your status post header after opening modal',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page, lastPost} = await setupOldUserWithPost(pw);

        // # Open the status dropdown from the post header, then open the custom status modal from its item and close it
        await lastPost.container.getByRole('button', {name: 'Update your status'}).click();
        await channelsPage.userAccountMenu.setCustomStatus.click();
        const modal = getCustomStatusModal(page);
        await expect(modal.container).toBeVisible();
        await modal.closeButton.click();
        await expect(modal.container).not.toBeVisible();

        // * The post header no longer contains the "Update your status" button
        await expect(lastPost.container.getByRole('button', {name: 'Update your status'})).toHaveCount(0);
    },
);
