// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {expect, test} from '@mattermost/playwright-lib';

import {appsModal, closeAppsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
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
    const modal = appsModal(page);
    await expect(modal).toBeVisible();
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
        const {page, modal, dialog} = await setup(pw, request);

        // * Verify header contains the correct title
        await expect(modal.locator('#appsModalLabel')).toHaveText(dialog.title);

        // * Verify single_document form-group renders with its label, button and help text
        const single = modal.locator('.apps-form-file-upload').nth(0);
        await expect(single.locator('label')).toContainText(dialog.elements[0].display_name);
        await expect(single.getByRole('button', {name: 'Choose File', exact: true})).toBeVisible();
        await expect(single.locator('.help-text').first()).toBeVisible();

        // * Verify multiple_files form-group renders with its label, button and help text
        const multiple = modal.locator('.apps-form-file-upload').nth(1);
        await expect(multiple.locator('label')).toContainText(dialog.elements[1].display_name);
        await expect(multiple.getByRole('button', {name: 'Choose Files', exact: true})).toBeVisible();
        await expect(multiple.locator('.help-text').first()).toBeVisible();

        // * Verify footer buttons
        await expect(modal.locator('#appsModalCancel')).toHaveText('Cancel');
        await expect(modal.locator('#appsModalSubmit')).toHaveText(dialog.submit_label);

        await closeAppsModal(page);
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
        await modal.locator('input#single_document').setInputFiles(path.join(assetPath, 'png-image-file.png'));

        // * Verify a completed file preview appears for single_document
        await expect(modal.locator('.apps-form-file-upload').nth(0).locator('.post-image__details')).toHaveCount(1);

        // # Upload a file to the multiple_files field
        await modal.locator('input#multiple_files').setInputFiles(path.join(assetPath, 'small-image.png'));

        // * Verify a completed file preview appears for multiple_files
        await expect(modal.locator('.apps-form-file-upload').nth(1).locator('.post-image__details')).toHaveCount(1);

        // # Submit once uploads settle (the button is disabled while uploading)
        await expect(modal.locator('#appsModalSubmit')).toBeEnabled();
        const submitRequest = page.waitForRequest('**/api/v4/actions/dialogs/submit');
        await modal.locator('#appsModalSubmit').click();

        // * Verify that the apps form modal is closed
        await expect(modal).not.toBeVisible();

        // * Verify the submission carries the file IDs
        const body = (await submitRequest).postDataJSON();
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
        const {page, modal} = await setup(pw, request);
        const single = modal.locator('.apps-form-file-upload').nth(0);
        const multiple = modal.locator('.apps-form-file-upload').nth(1);

        // # Attach a first file to multiple_files
        await modal.locator('input#multiple_files').setInputFiles(path.join(assetPath, 'png-image-file.png'));
        await expect(multiple.locator('.post-image__details')).toHaveCount(1);

        // # Attach a second file to multiple_files
        await modal.locator('input#multiple_files').setInputFiles(path.join(assetPath, 'small-image.png'));

        // * Verify the files are appended, not replaced
        await expect(multiple.locator('.post-image__details')).toHaveCount(2);

        // # Attach a file to single_document, then another
        await modal.locator('input#single_document').setInputFiles(path.join(assetPath, 'png-image-file.png'));
        await expect(single.locator('.post-image__details')).toHaveCount(1);
        await modal.locator('input#single_document').setInputFiles(path.join(assetPath, 'small-image.png'));

        // * Verify only one preview remains (replaced)
        await expect(single.locator('.post-image__details')).toHaveCount(1);

        await closeAppsModal(page);
    },
);

/**
 * @objective Verify submitting with no files selected shows the required error and keeps the dialog open.
 */
test(
    'MM-T6073 - Required validation fires when submitting with no files selected',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, modal} = await setup(pw, request);

        // # Submit without uploading any files
        await expect(modal.locator('#appsModalSubmit')).toBeEnabled();
        await modal.locator('#appsModalSubmit').click();

        // * Verify the modal is still visible and the inline required error renders on the file field
        await expect(modal).toBeVisible();
        await expect(modal.locator('.apps-form-file-upload').nth(0).locator('div.error-text')).toContainText(
            'This field is required',
        );

        await closeAppsModal(page);
    },
);
