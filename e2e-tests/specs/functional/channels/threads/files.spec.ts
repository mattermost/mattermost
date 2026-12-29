// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {postAs} from '../mark_as_unread/helpers';

import {setupCrt} from './crt_helpers';

const files = [
    {testCase: 'MM-T4777_2', filename: 'word-file.doc', extension: 'DOC', icon: 'icon-file-word-outline'},
    {testCase: 'MM-T4777_3', filename: 'wordx-file.docx', extension: 'DOCX', icon: 'icon-file-word-outline'},
    {testCase: 'MM-T4777_4', filename: 'powerpoint-file.ppt', extension: 'PPT', icon: 'icon-file-powerpoint-outline'},
    {
        testCase: 'MM-T4777_5',
        filename: 'powerpointx-file.pptx',
        extension: 'PPTX',
        icon: 'icon-file-powerpoint-outline',
    },
    {testCase: 'MM-T4777_6', filename: 'mp3-audio-file.mp3', extension: 'MP3', icon: 'icon-file-audio-outline'},
    {testCase: 'MM-T4777_7', filename: 'mp4-video-file.mp4', extension: 'MP4', icon: 'icon-file-video-outline'},
    {testCase: 'MM-T4777_8', filename: 'theme.json', extension: 'JSON', icon: 'icon-file-code-outline'},
];

/**
 * @objective Verify an image thumbnail is shown in the thread list item of a thread whose root post has an image.
 */
test('MM-T4777_1 should show image thumbnail in thread list item', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {team, user, channel} = await setupCrt(pw, {otherUsers: 0});
    const image = 'jpg-image-file.jpg';

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Post an image
    await channelsPage.postMessage('', [image]);
    const rootId = await channelsPage.centerView.getLastPostID();

    // # Post a reply to create a thread and follow it
    await postAs(pw, user, channel, 'a reply from the author', rootId);

    // # Visit Global Threads
    await channelsPage.sidebarLeft.goToItem('threads');

    // * Verify the file name is shown
    await expect(page.locator('.file_card__name')).toHaveText(image);

    // * Verify the image is shown
    await expect(page.locator('.file_card__image.post-image.small')).toBeVisible();
});

for (const file of files) {
    /**
     * @objective Verify the thread list item shows the right file icon and name for the file type of the root post.
     */
    test(
        `${file.testCase} should display correct icon for ${file.extension} on threads list`,
        {tag: '@collapsed_reply_threads'},
        async ({pw}) => {
            const {team, user, channel} = await setupCrt(pw, {otherUsers: 0});

            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // # Post a file
            await channelsPage.postMessage('', [file.filename]);
            const rootId = await channelsPage.centerView.getLastPostID();

            // # Post a reply to create a thread and follow
            await postAs(pw, user, channel, 'a reply from the author', rootId);

            // # Visit Global Threads
            await channelsPage.sidebarLeft.goToItem('threads');

            // * Verify the thread item displays the correct icon
            await expect(page.locator('.file_card__attachment')).toHaveClass(new RegExp(file.icon));

            // * Verify the thread item displays the file name
            await expect(page.locator('.file_card__name')).toHaveText(file.filename);
        },
    );
}
