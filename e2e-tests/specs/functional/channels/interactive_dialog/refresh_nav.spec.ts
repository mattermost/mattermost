// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test, testConfig} from '@mattermost/playwright-lib';

import {appsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';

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

// Field refreshes, saves and cancel notifications all go through the dialog submit API.
function waitForSubmit(page: Page) {
    return page.waitForResponse(
        (r) => r.url().includes('/api/v4/actions/dialogs/submit') && r.request().method() === 'POST',
    );
}

/**
 * @objective Verify the board dialog opens with an intro table and a mission radio group.
 */
test(
    'MM-T2570A - Board dialog opens with mission select and intro table',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, command} = await setup(pw, request);

        // # Open the dialog
        await postSlashCommand(channelsPage, `/${command.trigger} `);
        const modal = appsModal(page);
        await expect(modal).toBeVisible();

        // * Title is the board title
        await expect(modal.locator('#appsModalLabel')).toContainText('Mission Board');

        // * Intro table lists both missions
        const body = modal.locator('.modal-body');
        await expect(body.getByText('M-1').first()).toBeVisible();
        await expect(body.getByText('M-2').first()).toBeVisible();
        await expect(body.getByRole('cell', {name: 'Operation Falcon'})).toBeVisible();
        await expect(body.getByRole('cell', {name: 'Operation Raven'})).toBeVisible();

        // * Mission radio buttons are present
        await expect(body.getByText('Mission', {exact: true})).toBeVisible();
        await expect(body.locator('input[type="radio"]')).toHaveCount(2);
        await expect(modal.locator('#appsModalSubmit')).toContainText('Close');

        // * Only one modal is open
        await expect(page.locator('[id="appsModal"]')).toHaveCount(1);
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
        const modal = appsModal(page);
        await expect(modal.locator('#appsModalLabel')).toContainText('Mission Board');

        // # Click the radio button for the first mission and wait for the field refresh
        const refresh = waitForSubmit(page);
        await modal.locator('label', {hasText: 'M-1'}).click();
        expect((await refresh).status()).toBe(200);

        // * Dialog title morphed to the mission detail title
        await expect(modal.locator('#appsModalLabel')).toContainText('M-1');
        await expect(modal.locator('#appsModalLabel')).toContainText('Operation Falcon');

        // * Task checkboxes are now visible
        await expect(modal.getByText('Secure perimeter')).toBeVisible();
        await expect(modal.getByText('Establish comms')).toBeVisible();
        await expect(modal.getByText('Deploy assets')).toBeVisible();

        // * Submit label changed and no modal was stacked
        await expect(modal.locator('#appsModalSubmit')).toContainText('Save & Return to Board');
        await expect(page.locator('[id="appsModal"]')).toHaveCount(1);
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
        const modal = appsModal(page);
        await expect(modal).toBeVisible();

        // # Select M-2 (all tasks start incomplete)
        const refresh = waitForSubmit(page);
        await modal.locator('label', {hasText: 'M-2'}).click();
        expect((await refresh).status()).toBe(200);
        await expect(modal.locator('#appsModalLabel')).toContainText('M-2');

        // # Check one of the tasks
        await modal.getByRole('checkbox', {name: 'Brief team'}).check({force: true});

        // # Submit the detail form
        const save = waitForSubmit(page);
        await modal.locator('#appsModalSubmit').click();
        expect((await save).status()).toBe(200);

        // * Dialog morphed back to the board in the same modal
        await expect(modal.locator('#appsModalLabel')).toContainText('Mission Board');

        // * M-2 row in the intro table now shows 1/2 tasks
        await expect(modal.locator('.modal-body')).toContainText('1/2');
        await expect(page.locator('[id="appsModal"]')).toHaveCount(1);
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
        const modal = appsModal(page);
        await expect(modal).toBeVisible();

        // # Select M-1
        const refresh = waitForSubmit(page);
        await modal.locator('label', {hasText: 'M-1'}).click();
        expect((await refresh).status()).toBe(200);

        // * M-1 tasks visible; M-2 tasks not visible
        await expect(modal.getByText('Secure perimeter')).toBeVisible();
        await expect(page.getByText('Brief team')).toHaveCount(0);

        // # Cancel (the cancel notification also goes through the submit API)
        const cancel = waitForSubmit(page);
        await modal.locator('#appsModalCancel').click();
        expect((await cancel).status()).toBe(200);
        await expect(modal).not.toBeVisible();

        // # Reopen and select M-2
        await postSlashCommand(channelsPage, `/${command.trigger} `);
        await expect(modal).toBeVisible();
        const refresh2 = waitForSubmit(page);
        await modal.locator('label', {hasText: 'M-2'}).click();
        expect((await refresh2).status()).toBe(200);

        // * M-2 tasks visible; M-1 tasks not visible
        await expect(modal.getByText('Brief team')).toBeVisible();
        await expect(modal.getByText('Check equipment')).toBeVisible();
        await expect(page.getByText('Secure perimeter')).toHaveCount(0);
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
        const modal = appsModal(page);
        await expect(modal.locator('#appsModalLabel')).toContainText('Mission Board');

        // # Click Close without selecting a mission
        const submit = waitForSubmit(page);
        await expect(modal.locator('#appsModalSubmit')).toContainText('Close');
        await modal.locator('#appsModalSubmit').click();

        // * The board is submitted without a mission and the dialog closes
        const response = await submit;
        const body = response.request().postDataJSON();
        expect(body.callback_id).toBe('refresh_nav_board');
        expect(body.submission.mission_id).toBeFalsy();
        expect(response.status()).toBe(200);
        await expect(modal).not.toBeVisible();
    },
);
