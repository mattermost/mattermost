// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {expiryRegExp, openCustomStatusModal} from '../custom_status_support';

const waitingTimeMinutes = 60;

/**
 * Logs in a user, posts a message, then sets the first suggested custom status ("In a meeting", cleared after an hour).
 * @returns the time the status is expected to expire at
 */
async function setupWithStatusAndPost(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Post a message in the channel
    await channelsPage.postMessage('Hello World!');
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText('Hello World!');

    // # Open the custom status modal, select the first suggestion and set the status
    const modal = await openCustomStatusModal(channelsPage);
    await modal.container.locator('.statusSuggestion__row').first().click();
    await modal.setStatusButton.click();

    // * The modal is closed
    await expect(modal.container).not.toBeVisible();

    // The server's calculation of the expiry time can differ slightly, so the expectation is a range
    const expiresAt = new Date(Date.now() + waitingTimeMinutes * 60 * 1000);

    return {channelsPage, page, lastPost, expiresAt};
}

/**
 * @objective Verify the tooltip of the custom status emoji in the post header shows the expiry time.
 */
test(
    'MM-T4064_6 should show expiry time in the tooltip of custom status emoji in the post header',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {page, lastPost, expiresAt} = await setupWithStatusAndPost(pw);

        // # Hover on the custom status emoji present in the post header
        await lastPost.emoticon.first().hover();

        // * The custom status tooltip is visible and contains the correct expiry time
        const tooltip = page.getByRole('tooltip');
        await expect(tooltip).toBeVisible();
        await expect(tooltip).toContainText(expiryRegExp(expiresAt));
    },
);

/**
 * @objective Verify the profile popover shows the custom status expiry time.
 */
test('MM-T4064_7 should show custom status expiry time in the user popover', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, page, lastPost, expiresAt} = await setupWithStatusAndPost(pw);

    // # Hover on the custom status emoji present in the post header
    await lastPost.emoticon.first().hover();

    // * The custom status tooltip is visible and contains the correct expiry time
    const tooltip = page.getByRole('tooltip');
    await expect(tooltip).toBeVisible();
    await expect(tooltip).toContainText(expiryRegExp(expiresAt));

    // # Open the profile popover from the post header of the last post
    const popover = await channelsPage.openProfilePopover(lastPost);

    // * The profile popover shows the custom status expiry time in the Status heading
    await expect(popover.container.locator('#user-popover-status time')).toHaveText(expiryRegExp(expiresAt));
});
