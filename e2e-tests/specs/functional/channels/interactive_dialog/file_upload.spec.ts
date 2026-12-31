// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {expect, test} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {waitForDialogSubmit} from './dialog_network';
import {getFileUploadDialog} from './dialog_payloads_fields';

const assetPath = path.resolve(__dirname, '../../../../asset');

async function setup(pw: Parameters<typeof setupDialogCommand>[0], request: Parameters<typeof setupDialogCommand>[1]) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'file_upload_dialog',
        requestPath: '/file_upload_dialog_request',
        description: 'Test for file upload dialog elements',
        displayName: 'File Upload Dialog Test',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = channelsPage.appsModal;
    await expect(modal.container).toBeVisible();
    return {channelsPage, page, modal, dialog: getFileUploadDialog(command.id, '').dialog};
}

/**
 * @objective Verify the file upload dialog renders labels, choose-file buttons, help text and footer buttons.
 */
test(
    'MM-T6070 - Renders file upload dialog with correct labels and buttons',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the file upload dialog
        const {modal, dialog} = await setup(pw, request);

        // * Verify header contains the correct title
        await expect(modal.title).toHaveText(dialog.title);

        // * Verify single_document form-group renders with its label, button and help text
        const single = modal.fileUploadAt(0);
        await expect(single.label).toContainText(dialog.elements[0].display_name);
        await expect(single.fileChooseButton('Choose File')).toBeVisible();
        await expect(single.helpText.first()).toBeVisible();

        // * Verify multiple_files form-group renders with its label, button and help text
        const multiple = modal.fileUploadAt(1);
        await expect(multiple.label).toContainText(dialog.elements[1].display_name);
        await expect(multiple.fileChooseButton('Choose Files')).toBeVisible();
        await expect(multiple.helpText.first()).toBeVisible();

        // * Verify footer buttons
        await expect(modal.cancelButton).toHaveText('Cancel');
        await expect(modal.submitButton).toHaveText(dialog.submit_label);

        await modal.close();
    },
);

/**
 * @objective Verify uploading files to both required fields submits file IDs and posts the success message.
 */
test(
    'MM-T6071 - Uploads files to both required fields and submits successfully',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, modal} = await setup(pw, request);

        // # Upload a file to the single_document field
        await modal.fileInput('single_document').setInputFiles(path.join(assetPath, 'png-image-file.png'));

        // * Verify a completed file preview appears for single_document
        await expect(modal.fileUploadAt(0).filePreviews).toHaveCount(1);

        // # Upload a file to the multiple_files field
        await modal.fileInput('multiple_files').setInputFiles(path.join(assetPath, 'small-image.png'));

        // * Verify a completed file preview appears for multiple_files
        await expect(modal.fileUploadAt(1).filePreviews).toHaveCount(1);

        // # Submit once uploads settle (the button is disabled while uploading)
        await expect(modal.submitButton).toBeEnabled();
        const submitRequest = waitForDialogSubmit(page);
        await modal.submit();

        // * Verify that the apps form modal is closed
        await expect(modal.container).not.toBeVisible();

        // * Verify the submission carries the file IDs
        const body = (await submitRequest).request().postDataJSON();
        const {submission} = body;
        expect(typeof submission.single_document).toBe('string');
        expect(submission.single_document.length).toBeGreaterThan(0);
        expect(typeof submission.multiple_files).toBe('string');
        expect(submission.multiple_files.length).toBeGreaterThan(0);
        expect(Array.isArray(body.file_ids)).toBe(true);
        const multipleIds = submission.multiple_files.split(',').filter(Boolean);
        expect(body.file_ids).toEqual(expect.arrayContaining([submission.single_document, ...multipleIds]));

        // * Verify the success post appears in the channel
        await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog submitted successfully!');
    },
);

/**
 * @objective Verify allow_multiple appends files while a single file field replaces its selection.
 */
test(
    'MM-T6072 - allow_multiple appends files; single replaces on second selection',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {modal} = await setup(pw, request);
        const single = modal.fileUploadAt(0);
        const multiple = modal.fileUploadAt(1);

        // # Attach a first file to multiple_files
        await modal.fileInput('multiple_files').setInputFiles(path.join(assetPath, 'png-image-file.png'));
        await expect(multiple.filePreviews).toHaveCount(1);

        // # Attach a second file to multiple_files
        await modal.fileInput('multiple_files').setInputFiles(path.join(assetPath, 'small-image.png'));

        // * Verify the files are appended, not replaced
        await expect(multiple.filePreviews).toHaveCount(2);

        // # Attach a file to single_document, then another
        await modal.fileInput('single_document').setInputFiles(path.join(assetPath, 'png-image-file.png'));
        await expect(single.filePreviews).toHaveCount(1);
        await modal.fileInput('single_document').setInputFiles(path.join(assetPath, 'small-image.png'));

        // * Verify only one preview remains (replaced)
        await expect(single.filePreviews).toHaveCount(1);

        await modal.close();
    },
);

/**
 * @objective Verify submitting with no files selected shows the required error and keeps the dialog open.
 */
test(
    'MM-T6073 - Required validation fires when submitting with no files selected',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {modal} = await setup(pw, request);

        // # Submit without uploading any files
        await expect(modal.submitButton).toBeEnabled();
        await modal.submit();

        // * Verify the modal is still visible and the inline required error renders on the file field
        await expect(modal.container).toBeVisible();
        await expect(modal.fileUploadAt(0).errorText).toContainText('This field is required');

        await modal.close();
    },
);
