// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {appsModal, closeAppsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {getSimpleDialog} from './dialog_payloads';

async function setup(pw: Parameters<typeof setupDialogCommand>[0], request: Parameters<typeof setupDialogCommand>[1]) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'simple_dialog',
        requestPath: '/simple_dialog_request',
        description: 'Test for simple dialog - no element',
        displayName: 'Simple Dialog without element',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    return {channelsPage, page, command, dialog: getSimpleDialog(command.id, '').dialog};
}

/**
 * @objective Verify a dialog without form elements renders header, empty body and footer buttons.
 */
test('MM-T2500_1 UI check', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, page, command, dialog} = await setup(pw, request);

    // # Post a slash command
    await postSlashCommand(channelsPage, `/${command.trigger} `);

    // * Verify that the apps form modal opens up
    const modal = appsModal(page);
    await expect(modal).toBeVisible();

    // * Verify the header contains icon, title and close button
    await expect(modal.locator('#appsModalIconUrl')).toHaveAttribute('src', /.+/);
    await expect(modal.locator('#appsModalLabel')).toHaveText(dialog.title);
    await expect(modal.getByRole('button', {name: 'Close'}).first()).toBeVisible();

    // * Verify the body exists but has no form fields
    await expect(modal.locator('.modal-body')).toBeVisible();
    await expect(modal.locator('.modal-body .form-group')).toHaveCount(0);

    // * Verify the footer contains cancel and submit buttons
    await expect(modal.locator('#appsModalCancel')).toHaveText('Cancel');
    await expect(modal.locator('#appsModalSubmit')).toHaveText(dialog.submit_label);

    await closeAppsModal(page);
});

/**
 * @objective Verify the header close button closes the dialog and notifies the integration of the cancel.
 */
test('MM-T2500_2 X closes the dialog', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, page, command} = await setup(pw, request);

    // # Post a slash command
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = appsModal(page);
    await expect(modal).toBeVisible();

    // # Click "X" button from the modal
    await modal.getByRole('button', {name: 'Close'}).first().click();

    // * Verify that the apps form modal is closed
    await expect(modal).not.toBeVisible();

    // * Verify that the last post states that the dialog is cancelled
    await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog cancelled');
});

/**
 * @objective Verify the Cancel button closes the dialog and notifies the integration of the cancel.
 */
test('MM-T2500_3 Cancel button works', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, page, command} = await setup(pw, request);

    // # Post a slash command
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = appsModal(page);
    await expect(modal).toBeVisible();

    // # Click cancel from the modal
    await modal.locator('#appsModalCancel').click();

    // * Verify that the apps form modal is closed
    await expect(modal).not.toBeVisible();

    // * Verify that the last post states that the dialog is cancelled
    await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog cancelled');
});

/**
 * @objective Verify the Submit button closes the dialog and reports the submission.
 */
test('MM-T2500_4 Submit button works', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, page, command} = await setup(pw, request);

    // # Post a slash command
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = appsModal(page);
    await expect(modal).toBeVisible();

    // # Click submit from the modal
    await modal.locator('#appsModalSubmit').click();

    // * Verify that the apps form modal is closed
    await expect(modal).not.toBeVisible();

    // * Verify that the last post states that the dialog is submitted
    await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog submitted');
});
