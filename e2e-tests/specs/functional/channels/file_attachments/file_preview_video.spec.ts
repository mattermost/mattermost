// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {expectPreviewDownloadAndClose, getFilePreviewModal, postFileAndOpenPreview} from './helpers';
import type {FileToPreview} from './helpers';

async function testVideoFile(pw: PlaywrightExtended, file: FileToPreview, shouldPreview: boolean) {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    await postFileAndOpenPreview(channelsPage, file);

    // * Verify the video element exists for the formats the browser can play
    if (shouldPreview) {
        await expect(getFilePreviewModal(page).container.locator('video')).toBeAttached();
    }

    await expectPreviewDownloadAndClose(channelsPage, file.name);
}

/**
 * @objective Verify a MP4 video file can be posted, previewed and downloaded.
 */
test('MM-T3826_1 - MP4', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the video file and open its preview, then download it and close the preview
    // * Verify the video preview renders as expected for the file format, and the file can be downloaded
    await testVideoFile(pw, {file: 'mm_file_testing/Video/MP4.mp4', name: 'MP4.mp4', mimeType: 'video/mp4'}, true);
});

/**
 * @objective Verify a AVI video file can be posted, previewed (as a generic file) and downloaded.
 */
test('MM-T3826_2 - AVI', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the video file and open its preview, then download it and close the preview
    // * Verify the video preview renders as expected for the file format, and the file can be downloaded
    await testVideoFile(
        pw,
        {file: 'mm_file_testing/Video/AVI.avi', name: 'AVI.avi', mimeType: 'video/x-msvideo'},
        false,
    );
});

/**
 * @objective Verify a MKV video file can be posted, previewed (as a generic file) and downloaded.
 */
test('MM-T3826_3 - MKV', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the video file and open its preview, then download it and close the preview
    // * Verify the video preview renders as expected for the file format, and the file can be downloaded
    await testVideoFile(
        pw,
        {file: 'mm_file_testing/Video/MKV.mkv', name: 'MKV.mkv', mimeType: 'video/x-matroska'},
        false,
    );
});

/**
 * @objective Verify a MOV video file can be posted, previewed (as a generic file) and downloaded.
 */
test('MM-T3826_4 - MOV', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the video file and open its preview, then download it and close the preview
    // * Verify the video preview renders as expected for the file format, and the file can be downloaded
    await testVideoFile(
        pw,
        {file: 'mm_file_testing/Video/MOV.mov', name: 'MOV.mov', mimeType: 'video/quicktime'},
        false,
    );
});

/**
 * @objective Verify a MPG video file can be posted, previewed (as a generic file) and downloaded.
 */
test('MM-T3826_5 - MPG', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the video file and open its preview, then download it and close the preview
    // * Verify the video preview renders as expected for the file format, and the file can be downloaded
    await testVideoFile(pw, {file: 'mm_file_testing/Video/MPG.mpg', name: 'MPG.mpg', mimeType: 'video/mpeg'}, false);
});

/**
 * @objective Verify a WEBM video file can be posted, previewed and downloaded.
 */
test('MM-T3826_6 - WEBM', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the video file and open its preview, then download it and close the preview
    // * Verify the video preview renders as expected for the file format, and the file can be downloaded
    await testVideoFile(pw, {file: 'mm_file_testing/Video/WEBM.webm', name: 'WEBM.webm', mimeType: 'video/webm'}, true);
});

/**
 * @objective Verify a WMV video file can be posted, previewed (as a generic file) and downloaded.
 */
test('MM-T3826_7 - WMV', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the video file and open its preview, then download it and close the preview
    // * Verify the video preview renders as expected for the file format, and the file can be downloaded
    await testVideoFile(
        pw,
        {file: 'mm_file_testing/Video/WMV.wmv', name: 'WMV.wmv', mimeType: 'video/x-ms-wmv'},
        false,
    );
});
