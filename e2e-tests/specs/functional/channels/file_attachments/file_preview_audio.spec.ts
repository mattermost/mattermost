// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {expectPreviewDownloadAndClose, getFilePreviewModal, postFileAndOpenPreview} from './helpers';
import type {FileToPreview} from './helpers';

async function testAudioFile(pw: PlaywrightExtended, file: FileToPreview, shouldPreview: boolean) {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    await postFileAndOpenPreview(channelsPage, file);

    // * Verify the video element exists for the formats the browser can play (audio is also played by it)
    const modal = getFilePreviewModal(page);
    if (shouldPreview) {
        await expect(modal.container.locator('video')).toBeAttached();
    }

    // * Verify the file name is shown in the preview modal
    await expect(modal.fileName).toHaveText(file.name);

    await expectPreviewDownloadAndClose(channelsPage, file.name);
}

/**
 * @objective Verify a MP3 audio file can be posted, previewed and downloaded.
 */
test('MM-T3825_1 - MP3', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the audio file and open its preview, then download it and close the preview
    // * Verify the audio preview renders as expected for the file format, and the file can be downloaded
    await testAudioFile(pw, {file: 'mm_file_testing/Audio/MP3.mp3', name: 'MP3.mp3', mimeType: 'audio/mpeg'}, true);
});

/**
 * @objective Verify a M4A audio file can be posted, previewed (as a generic file) and downloaded.
 */
test('MM-T3825_2 - M4A', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the audio file and open its preview, then download it and close the preview
    // * Verify the audio preview renders as expected for the file format, and the file can be downloaded
    await testAudioFile(pw, {file: 'mm_file_testing/Audio/M4A.m4a', name: 'M4A.m4a', mimeType: 'audio/mp4'}, false);
});

/**
 * @objective Verify a AAC audio file can be posted, previewed (as a generic file) and downloaded.
 */
test('MM-T3825_3 - AAC', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the audio file and open its preview, then download it and close the preview
    // * Verify the audio preview renders as expected for the file format, and the file can be downloaded
    await testAudioFile(pw, {file: 'mm_file_testing/Audio/AAC.aac', name: 'AAC.aac', mimeType: 'audio/aac'}, false);
});

/**
 * @objective Verify a FLAC audio file can be posted, previewed (as a generic file) and downloaded.
 */
test('MM-T3825_4 - FLAC', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the audio file and open its preview, then download it and close the preview
    // * Verify the audio preview renders as expected for the file format, and the file can be downloaded
    await testAudioFile(
        pw,
        {file: 'mm_file_testing/Audio/FLAC.flac', name: 'FLAC.flac', mimeType: 'audio/flac'},
        false,
    );
});

/**
 * @objective Verify a OGG audio file can be posted, previewed and downloaded.
 */
test('MM-T3825_5 - OGG', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the audio file and open its preview, then download it and close the preview
    // * Verify the audio preview renders as expected for the file format, and the file can be downloaded
    await testAudioFile(pw, {file: 'mm_file_testing/Audio/OGG.ogg', name: 'OGG.ogg', mimeType: 'audio/ogg'}, true);
});

/**
 * @objective Verify a WAV audio file can be posted, previewed and downloaded.
 */
test('MM-T3825_6 - WAV', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the audio file and open its preview, then download it and close the preview
    // * Verify the audio preview renders as expected for the file format, and the file can be downloaded
    await testAudioFile(pw, {file: 'mm_file_testing/Audio/WAV.wav', name: 'WAV.wav', mimeType: 'audio/wav'}, true);
});

/**
 * @objective Verify a WMA audio file can be posted, previewed (as a generic file) and downloaded.
 */
test('MM-T3825_7 - WMA', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the audio file and open its preview, then download it and close the preview
    // * Verify the audio preview renders as expected for the file format, and the file can be downloaded
    await testAudioFile(
        pw,
        {file: 'mm_file_testing/Audio/WMA.wma', name: 'WMA.wma', mimeType: 'audio/x-ms-wma'},
        false,
    );
});
