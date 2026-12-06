// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify clearing every character from a text-only post and confirming deletion removes the post.
 */
test('MM-T2146 Remove all text from a post (no attachment)', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = 'This is sample text';

    // # Open Off-Topic and post a text-only message
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();

    // # Open the post editor, clear the text, and submit
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    await channelsPage.centerView.postEdit.toBeVisible();
    await channelsPage.centerView.postEdit.input.fill('');
    await channelsPage.centerView.postEdit.input.press('Enter');

    // # Confirm deletion
    await channelsPage.centerView.postEdit.deleteConfirmationDialog.toBeVisible();
    await channelsPage.centerView.postEdit.deleteConfirmationDialog.confirmDeletion();

    // * Verify the post is gone
    await expect(channelsPage.centerView.postById(postId)).toHaveCount(0);
    await expect(channelsPage.centerView.container).not.toContainText(message);
});
