// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext, Page} from '@playwright/test';
import type {Command} from '@mattermost/types/integrations';

import {expect, test, testConfig} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, webhookUrl} from './dialog_helpers';
import {waitForDialogExecute, waitForDialogRefresh, waitForDialogSubmit} from './dialog_network';

const MISSION_TITLE = 'M-1 — Operation Falcon';
const CARGO_TITLE = 'Cargo by Sortie — M-1';

async function resetWebhookData(request: APIRequestContext) {
    const res = await request.post(`${testConfig.webhookBaseUrl}/dialog/reset`);
    expect(res.status()).toBe(200);
}

async function setup(pw: PlaywrightExtended, request: APIRequestContext) {
    await pw.requireWebhook(request);
    await resetWebhookData(request);

    const {user, team, adminClient} = await pw.initSetup();
    const base = {
        auto_complete: false,
        description: 'Test for stacked interactive dialogs',
        display_name: 'Stacked Dialogs Test',
        icon_url: '',
        method: 'P',
        team_id: team.id,
        trigger: 'mission_dialog',
        url: `${webhookUrl()}/dialog/mission`,
        username: '',
    };
    const missionCommand = await adminClient.addCommand(base as unknown as Command);
    const submitButtonsCommand = await adminClient.addCommand({
        ...base,
        description: 'Test for dialog submit_buttons',
        display_name: 'Submit Buttons Dialog Test',
        trigger: 'submit_buttons_dialog',
        url: `${webhookUrl()}/dialog/submit_buttons`,
    } as unknown as Command);

    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    return {channelsPage, page, missionCommand, submitButtonsCommand};
}

// Only the visible dialog carries the appsModal ids; a hidden parent drops them.
const topDialog = (page: Page) => page.locator('[id="appsModal"]:visible');

async function expectTopDialog(page: Page, title: string) {
    await expect(page.locator('[id="appsModalLabel"]').filter({hasText: title})).toBeVisible();
    await expect(topDialog(page)).toHaveCount(1);
}

async function openMissionDialog(channelsPage: Parameters<typeof postSlashCommand>[0], page: Page, trigger: string) {
    await postSlashCommand(channelsPage, `/${trigger} `);
    await expectTopDialog(page, MISSION_TITLE);
}

async function openCargoDialog(channelsPage: Parameters<typeof postSlashCommand>[0], page: Page, trigger: string) {
    await openMissionDialog(channelsPage, page, trigger);

    // # Click the Cargo action button on the Mission dialog
    const executed = waitForDialogExecute(page);
    await topDialog(page).getByRole('button', {name: 'Cargo'}).click();
    expect((await executed).status()).toBe(200);
    await expectTopDialog(page, CARGO_TITLE);
}

const sortieRow = (page: Page, sortieId: string) =>
    page.locator('[id="appsModal"]:visible .apps-form-action-button').filter({hasText: `${sortieId} ·`});

const sortieRowText = (page: Page, sortieId: string) =>
    sortieRow(page, sortieId).locator('.apps-form-action-button__description');

/**
 * @objective Verify an action button opens a child dialog on top while the parent stays mounted but hidden
 */
test(
    'MM-T2580A - Action button opens a child dialog on top and hides the parent',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, missionCommand} = await setup(pw, request);

        // # Open the Mission dialog and click Cargo
        await openCargoDialog(channelsPage, page, missionCommand.trigger);

        // * Both dialogs are mounted, but only the child is visible
        await expect(page.locator('.apps-form-modal')).toHaveCount(2);
        await expect(topDialog(page)).toHaveCount(1);

        // * The parent Mission dialog is still in the DOM but hidden, without the dialog ids
        const parentTitle = page.locator('.apps-form-modal .modal-title').filter({hasText: MISSION_TITLE});
        await expect(parentTitle).toBeHidden();
        await expect(parentTitle).not.toHaveAttribute('id', /.+/);

        // * Only the visible dialog has the title id that aria-labelledby points to
        await expect(page.locator('[id="appsModalLabel"]')).toHaveCount(1);
        await expect(page.locator('[id="appsModalLabel"]')).toContainText(CARGO_TITLE);
        await expect(page.locator('[id="appsModal"]')).toHaveAttribute('aria-labelledby', 'appsModalLabel');

        // * Only one backdrop is displayed
        await expect
            .poll(() =>
                page
                    .locator('.modal-backdrop')
                    .evaluateAll((els) => els.filter((el) => getComputedStyle(el).display !== 'none').length),
            )
            .toBe(1);

        // * The Cargo dialog shows a row with a Schedule button for each sortie
        const dialog = topDialog(page);
        await expect(dialog.getByText('Select a sortie to view its schedule.')).toBeVisible();
        await expect(dialog.locator('#dispatcher_notes')).toBeVisible();
        await expect(dialog.getByRole('button', {name: 'Schedule'}).first()).toBeVisible();
        for (const sortieId of ['S-101', 'S-102', 'S-103']) {
            await expect(sortieRow(page, sortieId).getByRole('button')).toContainText('Schedule');
        }
    },
);

/**
 * @objective Verify saving a child schedule makes the parent Cargo dialog re-fetch its form (refresh_on_return)
 */
test(
    'MM-T2580B - Saving a child schedule refreshes the parent Cargo dialog (refresh_on_return)',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, missionCommand} = await setup(pw, request);
        await openCargoDialog(channelsPage, page, missionCommand.trigger);

        // # Read the current task progress for S-103
        const rowText = (await sortieRowText(page, 'S-103').textContent()) ?? '';
        const match = rowText.match(/tasks (\d+)\/(\d+)/);
        expect(match).not.toBeNull();
        const doneBefore = Number(match![1]);
        const total = match![2];

        // # Open the S-103 schedule on top of the Cargo dialog
        const executed = waitForDialogExecute(page);
        await sortieRow(page, 'S-103').getByRole('button').click();
        expect((await executed).status()).toBe(200);
        await expectTopDialog(page, 'S-103 Schedule — KADW');

        // * Three dialogs are mounted, one is visible
        await expect(page.locator('.apps-form-modal')).toHaveCount(3);
        await expect(page.locator('.apps-form-modal .modal-title').filter({hasText: CARGO_TITLE})).toBeHidden();

        // # Toggle the first task
        const checkbox = topDialog(page).locator('#task_0');
        const wasChecked = await checkbox.isChecked();
        const expectedDone = doneBefore + (wasChecked ? -1 : 1);
        await checkbox.setChecked(!wasChecked);

        // # Save the schedule
        const submitted = waitForDialogSubmit(page, (b) => b.callback_id === 'mission_schedule');
        const refreshed = waitForDialogRefresh(page);
        await topDialog(page).locator('#appsModalSubmit').click();

        // * The schedule submission carries the toggled task
        const submitResponse = await submitted;
        const submitBody = submitResponse.request().postDataJSON();
        expect(submitBody.state).toBe('S-103');
        expect(String(submitBody.submission.task_0)).toBe(String(!wasChecked));
        expect(submitResponse.status()).toBe(200);

        // * The Cargo dialog re-fetched its form from source_url when it became top again
        const refreshResponse = await refreshed;
        const refreshBody = refreshResponse.request().postDataJSON();
        expect(refreshBody.url).toContain('/dialog/mission/cargo_source');
        expect(refreshBody.callback_id).toBe('mission_cargo');
        expect(refreshResponse.status()).toBe(200);

        // * Cargo is visible again and shows the updated progress
        await expect(page.locator('.apps-form-modal')).toHaveCount(2);
        await expectTopDialog(page, CARGO_TITLE);
        await expect(sortieRowText(page, 'S-103')).toContainText(`tasks ${expectedDone}/${total}`);
    },
);

/**
 * @objective Verify values typed in the parent dialog survive the child closing and the parent refreshing
 */
test(
    'MM-T2580C - Values typed in the parent survive the child closing and the parent refreshing',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, missionCommand} = await setup(pw, request);
        await openCargoDialog(channelsPage, page, missionCommand.trigger);

        const notes = `Fragile load ${Date.now()}`;

        // # Type into the Cargo dialog's Notes field
        await topDialog(page).locator('#dispatcher_notes').fill(notes);
        await expect(topDialog(page).locator('#dispatcher_notes')).toHaveValue(notes);

        // # Open the S-102 schedule, then cancel it
        const executed = waitForDialogExecute(page);
        await sortieRow(page, 'S-102').getByRole('button').click();
        expect((await executed).status()).toBe(200);
        await expectTopDialog(page, 'S-102 Schedule — OKAS');

        const cancelled = waitForDialogSubmit(page, (b) => b.cancelled === true);
        const refreshed = waitForDialogRefresh(page);
        await topDialog(page).locator('#appsModalCancel').click();

        // * The cancel notification is sent for the schedule dialog
        expect((await cancelled).request().postDataJSON().callback_id).toBe('mission_schedule');

        // * The refresh request sends the typed value to source_url
        const refreshResponse = await refreshed;
        expect(refreshResponse.request().postDataJSON().submission.dispatcher_notes).toBe(notes);
        expect(refreshResponse.status()).toBe(200);

        // * Cargo is visible again with the typed value still in place
        await expectTopDialog(page, CARGO_TITLE);
        await expect(topDialog(page).locator('#dispatcher_notes')).toHaveValue(notes);
    },
);

/**
 * @objective Verify cancelling the child dialog shows the parent dialog again
 */
test(
    'MM-T2580D - Cancelling the child dialog shows the parent dialog again',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, missionCommand} = await setup(pw, request);
        await openCargoDialog(channelsPage, page, missionCommand.trigger);

        // # Cancel the Cargo dialog
        const cancelled = waitForDialogSubmit(page, (b) => b.cancelled === true);
        await topDialog(page).locator('#appsModalCancel').click();

        // * The cancel notification is sent for the Cargo dialog
        expect((await cancelled).request().postDataJSON().callback_id).toBe('mission_cargo');

        // * Only the Mission dialog remains, and it is visible
        await expect(page.locator('.apps-form-modal')).toHaveCount(1);
        await expectTopDialog(page, MISSION_TITLE);
        await expect(page.locator('.apps-form-modal .modal-title').filter({hasText: CARGO_TITLE})).toHaveCount(0);

        // # Close the Mission dialog
        const overview = waitForDialogSubmit(page);
        await topDialog(page).locator('#appsModalSubmit').click();
        expect((await overview).request().postDataJSON().callback_id).toBe('mission_overview');

        // * No dialogs remain
        await expect(page.locator('.apps-form-modal')).toHaveCount(0);
    },
);

/**
 * @objective Verify matrix selections for a row removed by the refresh are dropped, not submitted
 */
test(
    'MM-T2580F - Matrix selections for a row removed by the refresh are dropped, not submitted',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Restore the demo data so every sortie starts with open tasks (done by setup)
        const {channelsPage, page, missionCommand} = await setup(pw, request);
        await openCargoDialog(channelsPage, page, missionCommand.trigger);

        // # Tick a readiness check in S-103, which this test completes, and one in S-101
        const matrix = topDialog(page).getByTestId('readiness_checks');
        await matrix.locator('input[aria-label="S-103, Fuel"]').check();
        await matrix.locator('input[aria-label="S-101, Customs"]').check();

        // # Complete every task in the S-103 schedule and save it
        const executed = waitForDialogExecute(page);
        await sortieRow(page, 'S-103').getByRole('button').click();
        expect((await executed).status()).toBe(200);
        await expectTopDialog(page, 'S-103 Schedule — KADW');
        for (const task of ['#task_0', '#task_1', '#task_2']) {
            await topDialog(page).locator(task).check();
        }
        const scheduled = waitForDialogSubmit(page, (b) => b.callback_id === 'mission_schedule');
        const refreshed = waitForDialogRefresh(page);
        await topDialog(page).locator('#appsModalSubmit').click();
        await scheduled;
        expect((await refreshed).status()).toBe(200);

        // * The refreshed matrix no longer has an S-103 row, and the S-101 selection is kept
        await expectTopDialog(page, CARGO_TITLE);
        const refreshedMatrix = topDialog(page).getByTestId('readiness_checks');
        await expect(refreshedMatrix.locator('tbody th[scope="row"]')).toHaveCount(2);
        await expect(refreshedMatrix.locator('tbody th[scope="row"]').filter({hasText: 'S-103'})).toHaveCount(0);
        await expect(refreshedMatrix.locator('input[aria-label="S-101, Customs"]')).toBeChecked();

        // # Submit the Cargo dialog
        const cargoSubmitted = waitForDialogSubmit(page, (b) => b.callback_id === 'mission_cargo');
        await topDialog(page).locator('#appsModalSubmit').click();

        // * The submission carries only the selection that still exists
        const body = (await cargoSubmitted).request().postDataJSON();
        expect(body.submission.readiness_checks).toEqual(['S-101:customs']);
        await expectTopDialog(page, MISSION_TITLE);

        // # Restore the demo data for the tests that follow
        await resetWebhookData(request);
    },
);

/**
 * @objective Verify submit_buttons renders one submit button per option and submits the clicked option's value
 */
test(
    'MM-T2580E - submit_buttons renders one submit button per option and submits its value',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, submitButtonsCommand} = await setup(pw, request);

        // # Open the submit buttons dialog
        await postSlashCommand(channelsPage, `/${submitButtonsCommand.trigger} `);
        const dialog = topDialog(page);
        await expect(dialog.locator('#appsModalLabel')).toContainText('Submit Buttons Demo');
        await expect(dialog.getByText('Notes added: 0')).toBeVisible();

        // * Each option is rendered as its own submit button in place of the default one
        await expect(dialog.locator('#appsModalSubmitadd')).toContainText('Add Note');
        await expect(dialog.locator('#appsModalSubmitsave')).toContainText('Save & Close');
        await expect(dialog.locator('#appsModalSubmit')).toHaveCount(0);

        // * The select element itself is not rendered as a field
        await expect(dialog.locator('.modal-body')).not.toContainText('Action');

        // * Other fields are still rendered
        await expect(dialog.locator('#note')).toBeVisible();

        // # Enter a note and click "Add Note"
        await dialog.locator('#note').fill('First note');
        const added = waitForDialogSubmit(page);
        await dialog.locator('#appsModalSubmitadd').click();

        // * The clicked option's value is submitted under the select's name
        const addResponse = await added;
        const addBody = addResponse.request().postDataJSON();
        expect(addBody.callback_id).toBe('submit_buttons_demo');
        expect(addBody.submission.action).toBe('add');
        expect(addBody.submission.note).toBe('First note');
        expect(addResponse.status()).toBe(200);

        // * "add" returns a new form, so the dialog stays open with the updated content
        await expect(dialog.getByText('Notes added: 1')).toBeVisible();
        await expect(dialog.getByText('Last note: First note')).toBeVisible();
        await expect(dialog.locator('#appsModalSubmitsave')).toBeVisible();

        // # Click "Save & Close"
        const saved = waitForDialogSubmit(page);
        await dialog.locator('#appsModalSubmitsave').click();

        // * The "save" value is submitted and the dialog closes
        const saveResponse = await saved;
        expect(saveResponse.request().postDataJSON().submission.action).toBe('save');
        expect(saveResponse.status()).toBe(200);
        await expect(page.locator('.apps-form-modal')).toHaveCount(0);
    },
);
