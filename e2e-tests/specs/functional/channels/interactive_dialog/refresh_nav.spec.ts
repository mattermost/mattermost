// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {waitForDialogSubmitApi} from './dialog_network';

async function setup(pw: Parameters<typeof setupDialogCommand>[0], request: Parameters<typeof setupDialogCommand>[1]) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'refresh_nav_dialog',
        requestPath: '/dialog/refresh_nav',
        description: 'Test for single-slot dialog refresh navigation',
        displayName: 'Refresh Nav Dialog Test',
    });

    // # Restore the webhook's in-memory demo data
    const reset = await request.post(`${testConfig.webhookBaseUrl}/dialog/reset`);
    expect(reset.status()).toBe(200);

    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    return {channelsPage, page, command};
}

/**
 * @objective Verify the board dialog opens with an intro table and a mission radio group.
 */
test(
    'MM-T2570A - Board dialog opens with mission select and intro table',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, command} = await setup(pw, request);

        // # Open the dialog
        await postSlashCommand(channelsPage, `/${command.trigger} `);
        const modal = channelsPage.appsModal;
        await expect(modal.container).toBeVisible();

        // * Title is the board title
        await expect(modal.title).toContainText('Mission Board');

        // * Intro table lists both missions
        await expect(modal.bodyText('M-1').first()).toBeVisible();
        await expect(modal.bodyText('M-2').first()).toBeVisible();
        await expect(modal.cell('Operation Falcon')).toBeVisible();
        await expect(modal.cell('Operation Raven')).toBeVisible();

        // * Mission radio buttons are present
        await expect(modal.bodyText('Mission', {exact: true})).toBeVisible();
        await expect(modal.form.radioInputs).toHaveCount(2);
        await expect(modal.submitButton).toContainText('Close');

        // * Only one modal is open
        await expect(modal.anyDialog).toHaveCount(1);
    },
);

/**
 * @objective Verify selecting a mission morphs the same dialog into the mission detail form.
 */
test(
    'MM-T2570B - Selecting a mission morphs the dialog to the mission detail in-place',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, command} = await setup(pw, request);

        await postSlashCommand(channelsPage, `/${command.trigger} `);
        const modal = channelsPage.appsModal;
        await expect(modal.title).toContainText('Mission Board');

        // # Click the radio button for the first mission and wait for the field refresh
        const refresh = waitForDialogSubmitApi(page);
        await modal.labelWithText('M-1').click();
        expect((await refresh).status()).toBe(200);

        // * Dialog title morphed to the mission detail title
        await expect(modal.title).toContainText('M-1');
        await expect(modal.title).toContainText('Operation Falcon');

        // * Task checkboxes are now visible
        await expect(modal.text('Secure perimeter')).toBeVisible();
        await expect(modal.text('Establish comms')).toBeVisible();
        await expect(modal.text('Deploy assets')).toBeVisible();

        // * Submit label changed and no modal was stacked
        await expect(modal.submitButton).toContainText('Save & Return to Board');
        await expect(modal.anyDialog).toHaveCount(1);
    },
);

/**
 * @objective Verify saving the detail form returns a refreshed board with updated task counts.
 */
test(
    'MM-T2570C - Saving the detail form returns a refreshed board with updated task counts',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, command} = await setup(pw, request);

        await postSlashCommand(channelsPage, `/${command.trigger} `);
        const modal = channelsPage.appsModal;
        await expect(modal.container).toBeVisible();

        // # Select M-2 (all tasks start incomplete)
        const refresh = waitForDialogSubmitApi(page);
        await modal.labelWithText('M-2').click();
        expect((await refresh).status()).toBe(200);
        await expect(modal.title).toContainText('M-2');

        // # Check one of the tasks
        await modal.checkboxByName('Brief team').check({force: true});

        // # Submit the detail form
        const save = waitForDialogSubmitApi(page);
        await modal.submit();
        expect((await save).status()).toBe(200);

        // * Dialog morphed back to the board in the same modal
        await expect(modal.title).toContainText('Mission Board');

        // * M-2 row in the intro table now shows 1/2 tasks
        await expect(modal.body).toContainText('1/2');
        await expect(modal.anyDialog).toHaveCount(1);
    },
);

/**
 * @objective Verify different missions show their own distinct task lists.
 */
test(
    'MM-T2570D - Selecting different missions shows their distinct task lists',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, command} = await setup(pw, request);

        await postSlashCommand(channelsPage, `/${command.trigger} `);
        const modal = channelsPage.appsModal;
        await expect(modal.container).toBeVisible();

        // # Select M-1
        const refresh = waitForDialogSubmitApi(page);
        await modal.labelWithText('M-1').click();
        expect((await refresh).status()).toBe(200);

        // * M-1 tasks visible; M-2 tasks not visible
        await expect(modal.text('Secure perimeter')).toBeVisible();
        await expect(modal.anyText('Brief team')).toHaveCount(0);

        // # Cancel (the cancel notification also goes through the submit API)
        const cancel = waitForDialogSubmitApi(page);
        await modal.cancel();
        expect((await cancel).status()).toBe(200);
        await expect(modal.container).not.toBeVisible();

        // # Reopen and select M-2
        await postSlashCommand(channelsPage, `/${command.trigger} `);
        await expect(modal.container).toBeVisible();
        const refresh2 = waitForDialogSubmitApi(page);
        await modal.labelWithText('M-2').click();
        expect((await refresh2).status()).toBe(200);

        // * M-2 tasks visible; M-1 tasks not visible
        await expect(modal.text('Brief team')).toBeVisible();
        await expect(modal.text('Check equipment')).toBeVisible();
        await expect(modal.anyText('Secure perimeter')).toHaveCount(0);
    },
);

/**
 * @objective Verify closing the board without choosing a mission submits an empty mission and closes the dialog.
 */
test(
    'MM-T2570E - Close on the board without choosing a mission closes the dialog',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, command} = await setup(pw, request);

        await postSlashCommand(channelsPage, `/${command.trigger} `);
        const modal = channelsPage.appsModal;
        await expect(modal.title).toContainText('Mission Board');

        // # Click Close without selecting a mission
        const submit = waitForDialogSubmitApi(page);
        await expect(modal.submitButton).toContainText('Close');
        await modal.submit();

        // * The board is submitted without a mission and the dialog closes
        const response = await submit;
        const body = response.request().postDataJSON();
        expect(body.callback_id).toBe('refresh_nav_board');
        expect(body.submission.mission_id).toBeFalsy();
        expect(response.status()).toBe(200);
        await expect(modal.container).not.toBeVisible();
    },
);
