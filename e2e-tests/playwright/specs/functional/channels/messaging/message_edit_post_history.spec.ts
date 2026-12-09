// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const original = 'This is a sample message';
const edited = 'This is an edited sample message';
const finalVersion = 'This is the final version of the sample message';

async function postAndEditTwice(pw: PlaywrightExtended) {
    const {adminClient, user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a message and edit it twice
    await channelsPage.postMessage(original);
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    for (const message of [edited, finalVersion]) {
        await post.hover();
        await post.postMenu.openDotMenu();
        await channelsPage.postDotMenu.editMenuItem.click();
        await channelsPage.centerView.postEdit.toBeVisible();
        await channelsPage.centerView.postEdit.postMessage(message);
        await post.toContainText(message);
    }

    return {adminClient, channelsPage, page, post, postId, team, user};
}

/**
 * @objective Verify edit history lists each saved version and restoring one replaces the current message.
 */
test('MM-T5381_1 Show and restore older versions of a message', {tag: '@messaging'}, async ({pw}) => {
    const {channelsPage, post, postId} = await postAndEditTwice(pw);

    // # Open edit history
    await post.openEditHistory();
    await channelsPage.sidebarRight.toBeVisible();

    // * Verify the current version and both older versions
    await channelsPage.sidebarRight.verifyCurrentVersionPostMessage(postId, finalVersion);
    const history = channelsPage.sidebarRight.container.locator('.edit-post-history__container');
    await expect(history).toHaveCount(3);
    await history.nth(1).click();
    await expect(history.nth(1).locator('.post-message__text')).toHaveText(edited);
    await history.nth(2).click();
    await expect(history.nth(2).locator('.post-message__text')).toHaveText(original);

    // # Restore the most recent previous version
    await channelsPage.sidebarRight.restorePreviousPostVersionIcon.first().click();
    const restoreModal = channelsPage.centerView.postEdit.restorePostConfirmationDialog;
    await restoreModal.toBeVisible();
    await restoreModal.confirmRestore();

    // * Verify the post shows the restored version
    await post.toContainText(edited);
    await post.toNotContainText(finalVersion);
});

/**
 * @objective Verify undoing a restored edit puts the message back to the version from before the restore.
 */
test(
    'MM-T5381_2 Show, restore older versions of a message and click undo in toast',
    {tag: '@messaging'},
    async ({pw}) => {
        const {channelsPage, page, post} = await postAndEditTwice(pw);

        // # Open edit history and restore the previous version
        await post.openEditHistory();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.restorePreviousPostVersionIcon.first().click();
        const restoreModal = channelsPage.centerView.postEdit.restorePostConfirmationDialog;
        await restoreModal.toBeVisible();
        await restoreModal.confirmRestore();
        await post.toContainText(edited);

        // # Undo the restore from the toast
        await page.locator('.info-toast__undo').click();

        // * Verify the message returns to the version from before the restore
        await post.toContainText(finalVersion);
        await post.toNotContainText(edited);
    },
);

/**
 * @objective Verify edit history stays closed when the author no longer has permission to edit their own posts.
 */
test(
    'MM-T5381_3 Edit history should not be available when user lacks edit own posts permissions',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, channelsPage, page, post} = await postAndEditTwice(pw);
        const role = await adminClient.getRoleByName('channel_user');
        const originalPermissions = role.permissions;

        // # Remove permission to edit one's own posts
        await adminClient.patchRole(role.id, {
            permissions: originalPermissions.filter((permission) => permission !== 'edit_post'),
        });

        try {
            // # Reload so the session picks up the role change, then activate the Edited indicator
            await page.reload();
            await channelsPage.toBeVisible();
            await expect(post.editedIndicator).toBeVisible();
            await post.editedIndicator.click();

            // * Verify edit history does not open
            await expect(page.getByText('Edit History', {exact: true})).toHaveCount(0);
        } finally {
            await adminClient.patchRole(role.id, {permissions: originalPermissions});
        }
    },
);
