// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {attachFiles, postAttachedFiles, setMessageDisplay} from './helpers';

const fileName = 'word-file.doc';

/**
 * @objective Verify that in compact display the file attachment icon and file name are vertically aligned.
 */
test(
    'should vertically center the attachment icon and filename in compact display',
    {tag: '@file_attachments'},
    async ({pw}) => {
        const {team, user, userClient} = await pw.initSetup();

        // # Set the display mode to compact
        await setMessageDisplay(userClient, user, 'compact');

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Upload a non-image file so it renders as a file attachment bar and post it
        await attachFiles(channelsPage, [fileName]);
        await postAttachedFiles(channelsPage);

        // # Reload to apply the compact display preference
        await channelsPage.page.reload();
        await channelsPage.toBeVisible();

        // * Verify the compact file attachment link uses a flex layout for alignment
        const post = await channelsPage.getLastPost();
        const attachmentName = post.container.locator('a.post-image__name');
        await expect(attachmentName).toBeVisible();
        await expect(attachmentName).toHaveCSS('display', 'flex');
        await expect(attachmentName).toHaveCSS('align-items', 'center');

        // * Verify the attachment icon and the file name are present inside the link
        await expect(attachmentName.locator('.icon')).toBeVisible();
        await expect(attachmentName).toContainText(fileName);
    },
);

/**
 * @objective Verify that in standard display the file attachment name uses block layout.
 */
test(
    'should use block display for file attachment name in standard display',
    {tag: '@file_attachments'},
    async ({pw}) => {
        const {team, user, userClient} = await pw.initSetup();

        // # Set the display mode to standard
        await setMessageDisplay(userClient, user, 'clean');

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Upload a non-image file so it renders as a file attachment bar and post it
        await attachFiles(channelsPage, [fileName]);
        await postAttachedFiles(channelsPage);

        // * Verify the file attachment name uses block layout and shows the file name
        const post = await channelsPage.getLastPost();
        const attachmentName = post.container.locator('.post-image__name');
        await expect(attachmentName).toBeVisible();
        await expect(attachmentName).toHaveCSS('display', 'block');
        await expect(attachmentName).toContainText(fileName);
    },
);
