// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {attachFiles, postAttachedFiles} from './helpers';

/**
 * @objective Verify the files of a channel are listed from the channel files icon, newest first, and can be filtered by file type.
 */
test('MM-T4418 Channel files search', {tag: ['@file_attachments', '@filesearch']}, async ({pw}) => {
    const wordFile = 'word-file.doc';
    const wordxFile = 'wordx-file.docx';
    const imageFile = 'jpg-image-file.jpg';
    const {team, user} = await pw.initSetup();

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post each of the word and image files
    const filesToPost = [wordFile, wordxFile, imageFile];
    for (const file of filesToPost) {
        await attachFiles(channelsPage, [file]);
        await expect(channelsPage.centerView.postCreate.filePreview.locator('.post-image__thumbnail')).toBeVisible();
        await postAttachedFiles(channelsPage);
        // * The file is in the posted message, as a name for documents and as a thumbnail for images
        await expect(
            page
                .getByTestId('fileAttachmentList')
                .getByText(file)
                .or(page.getByRole('img', {name: `file thumbnail ${file}`})),
        ).toBeVisible();
    }

    // # Click the channel files icon
    const filesButton = page.locator('#channelHeaderFilesButton');
    await expect(filesButton).toBeVisible();
    await filesButton.click();

    const results = channelsPage.sidebarRight.container.locator('#search-items-container');
    const fileNames = results.locator('.fileDataName');

    // * Verify all files are shown by default, newest first
    await expect(results).toBeVisible();
    await expect(fileNames).toHaveText([imageFile, wordxFile, wordFile]);

    const filters = [
        {option: 'Documents', returnedFiles: [wordxFile, wordFile]},
        {option: 'Spreadsheets', returnedFiles: null},
        {option: 'Presentations', returnedFiles: null},
        {option: 'Code', returnedFiles: null},
        {option: 'Images', returnedFiles: [imageFile]},
        {option: 'Audio', returnedFiles: null},
        {option: 'Videos', returnedFiles: null},
    ];

    for (const {option, returnedFiles} of filters) {
        // # Filter by the file type
        await channelsPage.sidebarRight.container.getByRole('button', {name: 'Filter'}).click();
        await page.getByRole('menuitem', {name: option, exact: true}).click();

        // * Verify only the files of that type are listed
        if (returnedFiles) {
            await expect(fileNames).toHaveText(returnedFiles);
        } else {
            await expect(results.getByText('No files found')).toBeVisible();
        }
    }
});
