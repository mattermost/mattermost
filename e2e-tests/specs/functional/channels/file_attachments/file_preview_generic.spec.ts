// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {expectPreviewDownloadAndClose, getFilePreviewModal, postFileAndOpenPreview} from './helpers';
import type {FileToPreview} from './helpers';

async function testGenericFile(pw: PlaywrightExtended, file: FileToPreview, type: string) {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    await postFileAndOpenPreview(channelsPage, file);

    // * Verify the preview content matches the file type
    const modal = getFilePreviewModal(page);
    if (type === 'text' || type === 'xml') {
        await expect(modal.container.locator('code')).toBeAttached();
    } else if (type === 'pdf') {
        await expect(modal.container.locator('canvas')).toHaveCount(10);
    }

    await expectPreviewDownloadAndClose(channelsPage, file.name);
}

/**
 * @objective Verify a PDF file can be posted, previewed and downloaded.
 */
test('MM-T3824_1 - PDF', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the document file and open its preview, then download it and close the preview
    // * Verify the preview content matches the file type and the file can be downloaded
    await testGenericFile(
        pw,
        {file: 'mm_file_testing/Documents/PDF.pdf', name: 'PDF.pdf', mimeType: 'application/pdf'},
        'pdf',
    );
});

/**
 * @objective Verify a Excel file can be posted, previewed and downloaded.
 */
test('MM-T3824_2 - Excel', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the document file and open its preview, then download it and close the preview
    // * Verify the preview content matches the file type and the file can be downloaded
    await testGenericFile(
        pw,
        {
            file: 'mm_file_testing/Documents/Excel.xlsx',
            name: 'Excel.xlsx',
            mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        },
        'excel',
    );
});

/**
 * @objective Verify a PPT file can be posted, previewed and downloaded.
 */
test('MM-T3824_3 - PPT', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the document file and open its preview, then download it and close the preview
    // * Verify the preview content matches the file type and the file can be downloaded
    await testGenericFile(
        pw,
        {
            file: 'mm_file_testing/Documents/PPT.pptx',
            name: 'PPT.pptx',
            mimeType: 'application/vnd.openxmlformats-officedocument.presentationml.presentation',
        },
        'ppt',
    );
});

/**
 * @objective Verify a Word file can be posted, previewed and downloaded.
 */
test('MM-T3824_4 - Word', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the document file and open its preview, then download it and close the preview
    // * Verify the preview content matches the file type and the file can be downloaded
    await testGenericFile(
        pw,
        {
            file: 'mm_file_testing/Documents/Word.docx',
            name: 'Word.docx',
            mimeType: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        },
        'word',
    );
});

/**
 * @objective Verify a Text file can be posted, previewed and downloaded.
 */
test('MM-T3824_5 - Text', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the document file and open its preview, then download it and close the preview
    // * Verify the preview content matches the file type and the file can be downloaded
    await testGenericFile(
        pw,
        {file: 'mm_file_testing/Documents/Text.txt', name: 'Text.txt', mimeType: 'txt/plain'},
        'text',
    );
});

/**
 * @objective Verify a XML file can be posted, previewed and downloaded.
 */
test('MM-T3824_6 - XML', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the document file and open its preview, then download it and close the preview
    // * Verify the preview content matches the file type and the file can be downloaded
    await testGenericFile(
        pw,
        {file: 'mm_file_testing/Documents/XML.xml', name: 'XML.xml', mimeType: 'application/xml'},
        'xml',
    );
});
