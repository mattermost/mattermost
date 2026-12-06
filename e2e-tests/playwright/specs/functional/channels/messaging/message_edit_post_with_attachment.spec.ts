// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify text inserted in the middle of an edited post is saved and the file attachment stays.
 */
test('MM-T99 Edit Post with attachment, paste text in middle', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const fileName = 'mattermost-icon_128x128.png';

    // # Open Off-Topic and post a message with a file attachment
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('This is sample text', [fileName]);
    const post = await channelsPage.getLastPost();
    await post.toContainText('This is sample text');

    // # Edit the post and insert text in front of the last word
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    const edit = channelsPage.centerView.postEdit;
    await edit.toBeVisible();
    await edit.input.press('End');
    for (let i = 0; i < 4; i++) {
        await edit.input.press('ArrowLeft');
    }
    await edit.input.pressSequentially('add ');
    await edit.input.press('Enter');

    // * Verify the edited text and that the attachment is still on the post
    await post.toContainText('This is sample add text');
    await post.toBeEdited();
    await expect(post.getFileAttachmentThumbnail(fileName)).toBeVisible();
});
