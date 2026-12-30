// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {waitForDialogExecute} from './dialog_network';

async function setup(pw: Parameters<typeof setupDialogCommand>[0], request: Parameters<typeof setupDialogCommand>[1]) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'action_button_dialog',
        requestPath: '/dialog/action_button_request',
        description: 'Test for stacked dialogs via action_button elements',
        displayName: 'Action Button Dialog Test',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const dialog = channelsPage.appsModal;
    await expect(dialog.container).toBeVisible();
    await expect(dialog.title).toContainText('Parent Dialog with Action Button');
    return {page, dialog};
}

/**
 * @objective Verify the parent dialog renders two distinct action buttons plus the standard footer buttons.
 */
test(
    'MM-T2560A - Parent dialog renders two distinct action_button elements',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the parent dialog with action buttons
        const {dialog} = await setup(pw, request);

        // * Verify the text field and both action buttons render
        await expect(dialog.bodyText('Your Name')).toBeVisible();
        await expect(dialog.bodyButton('Open Details')).toBeVisible();
        await expect(dialog.bodyButton('Open Summary')).toBeVisible();

        // * Verify the standard submit and cancel buttons are present
        await expect(dialog.submitButton).toBeVisible();
        await expect(dialog.cancelButton).toBeVisible();
    },
);

/**
 * @objective Verify "Open Details" stacks a child dialog that reflects the Details source.
 */
test(
    'MM-T2560B - Open Details button stacks a child dialog that reflects the Details source',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, dialog} = await setup(pw, request);

        // # Click the "Open Details" action button
        const execute = waitForDialogExecute(page);
        await dialog.button('Open Details').click();
        expect((await execute).status()).toBe(200);

        // * The child dialog reflects where it was pressed
        await expect(dialog.titleWithText('Details Dialog')).toBeVisible();
        await expect(dialog.anyText('This child dialog was opened from the "Details" action button.')).toBeVisible();

        // * The child stacks on top while the parent stays open
        await expect(dialog.modals).toHaveCount(2);
        await expect(dialog.modalTitle('Summary Dialog')).toHaveCount(0);
        await expect(dialog.modalTitle('Parent Dialog with Action Button')).toHaveCount(1);
    },
);

/**
 * @objective Verify "Open Summary" stacks a child dialog that reflects the Summary source.
 */
test(
    'MM-T2560C - Open Summary button stacks a child dialog that reflects the Summary source',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, dialog} = await setup(pw, request);

        // # Click the "Open Summary" action button
        const execute = waitForDialogExecute(page);
        await dialog.button('Open Summary').click();
        expect((await execute).status()).toBe(200);

        // * The child dialog reflects the Summary source
        await expect(dialog.titleWithText('Summary Dialog')).toBeVisible();
        await expect(dialog.anyText('This child dialog was opened from the "Summary" action button.')).toBeVisible();

        // * The child stacks on top while the parent stays open
        await expect(dialog.modals).toHaveCount(2);
        await expect(dialog.modalTitle('Details Dialog')).toHaveCount(0);
        await expect(dialog.modalTitle('Parent Dialog with Action Button')).toHaveCount(1);
    },
);

/**
 * @objective Verify submitting the child dialog dismisses it and returns to the parent dialog.
 */
test(
    'MM-T2560D - Submitting the child dialog returns to the parent dialog',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, dialog} = await setup(pw, request);

        // # Click an action button
        const execute = waitForDialogExecute(page);
        await dialog.button('Open Details').click();
        expect((await execute).status()).toBe(200);

        // * Both dialogs are stacked
        await expect(dialog.titleWithText('Details Dialog')).toBeVisible();
        await expect(dialog.modals).toHaveCount(2);

        // # Submit the child dialog
        await dialog.submitButtonOfModalTitled('Details Dialog').click();

        // * The child dialog is dismissed and only the parent remains
        await expect(dialog.modals).toHaveCount(1);
        await expect(dialog.title).toContainText('Parent Dialog with Action Button');
    },
);
