// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    appsModal,
    closeAppsModal,
    loginAndOpenTeam,
    postSlashCommand,
    serveDialogLookups,
    setupDialogCommand,
} from './dialog_helpers';
import {getDynamicSelectDialog} from './dialog_payloads_fields';
import {waitForDialogSubmit} from './dialog_network';

async function openDynamicSelectDialog(pw: PlaywrightExtended, request: APIRequestContext) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'dynamic_select_dialog',
        requestPath: '/dynamic_select_dialog_request',
        description: 'Test for dynamic select dialog elements',
        displayName: 'Dynamic Select Dialog Test',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    await serveDialogLookups(page);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = appsModal(page);
    await expect(modal).toBeVisible();
    return {
        channelsPage,
        page,
        modal,
        dialog: getDynamicSelectDialog(command.id, ''),
        group: (index: number) => modal.locator('.modal-body > .form-group').nth(index),
    };
}

const selectInput = (group: ReturnType<Awaited<ReturnType<typeof openDynamicSelectDialog>>['group']>) =>
    group.locator("[id^='MultiInput_']");

/**
 * @objective Verify the dynamic select dialog renders its header, fields, help text and footer
 */
test(
    'MM-T2520A - Dynamic select UI and structure verification',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the dynamic select dialog
        const {page, modal, dialog, group} = await openDynamicSelectDialog(pw, request);

        // * Verify the header
        const header = modal.locator('.modal-header');
        await expect(header.locator('#appsModalLabel')).toHaveText(dialog.dialog.title);
        await expect(header.locator('#appsModalIconUrl')).toHaveAttribute('src', /.+/);
        await expect(header.getByRole('button', {name: 'Close'}).first()).toBeVisible();

        // * Verify the body contains both dynamic select elements
        await expect(modal.locator('.modal-body > .form-group')).toHaveCount(2);
        for (const [index, element] of dialog.dialog.elements.entries()) {
            const field = group(index);
            await expect(field.locator('label').first()).toContainText(element.display_name);
            await expect(selectInput(field)).toBeVisible();

            if (element.name === 'dynamic_role_selector') {
                // * The required field starts empty
                await expect(field.locator('.react-select__single-value')).toHaveCount(0);
                await expect(field.locator('.react-select__placeholder')).toContainText(element.placeholder);
            }
            if (element.help_text) {
                await expect(field.locator('.help-text')).toContainText(element.help_text);
            }
        }

        // * Verify the footer
        await expect(modal.locator('#appsModalCancel')).toHaveText('Cancel');
        await expect(modal.locator('#appsModalSubmit')).toHaveText(dialog.dialog.submit_label);

        await closeAppsModal(page);
    },
);

/**
 * @objective Verify typing in a dynamic select searches and filters the options loaded from the server
 */
test('MM-T2520B - Dynamic select search functionality', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal, group} = await openDynamicSelectDialog(pw, request);
    const options = page.locator('.react-select__option');

    // # Open the dropdown
    await selectInput(group(0)).click();

    // * Initial options load
    await expect(options.first()).toContainText('Backend Engineer');

    // # Type a search term
    await selectInput(group(0)).pressSequentially('frontend');

    // * Filtered results all match
    await expect(options.first()).toContainText('Frontend');
    await expect(options.filter({hasNotText: 'Frontend'})).toHaveCount(0);

    // # Select an option
    await options.getByText('Frontend Engineer', {exact: true}).click();

    // * Selection was made
    await expect(modal.locator('.react-select__single-value').first()).toContainText('Frontend Engineer');

    await closeAppsModal(page);
});

/**
 * @objective Verify dynamic select handles different search terms, including one with no matches
 */
test('MM-T2520C - Dynamic select with different search terms', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, group} = await openDynamicSelectDialog(pw, request);
    const input = selectInput(group(0));
    const options = page.locator('.react-select__option');

    // # Search for "manager"
    await input.click();
    await input.pressSequentially('manager');

    // * All results are manager-related
    await expect(options.first()).toContainText(/manager/i);
    await expect(options.filter({hasNotText: /manager/i})).toHaveCount(0);

    // # Replace the search with "senior"
    await input.press('ControlOrMeta+a');
    await input.pressSequentially('senior');

    // * All results are senior-related
    await expect(options.first()).toContainText(/senior/i);
    await expect(options.filter({hasNotText: /senior/i})).toHaveCount(0);

    // # Search with no matches
    await input.press('ControlOrMeta+a');
    await input.pressSequentially('xyz123nomatch');

    // * No options are offered (a "No options" notice or an empty menu)
    await expect(options).toHaveCount(0);

    // # Clear the search to get back to the default options and pick one
    await input.press('ControlOrMeta+a');
    await input.press('Backspace');
    await expect(options.first()).toBeVisible();
    await options.first().click();
    await expect(group(0).locator('.react-select__single-value')).toBeVisible();

    await closeAppsModal(page);
});

/**
 * @objective Verify a dynamic select form submits the selected values
 */
test('MM-T2521A - Dynamic select form submission', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, page, modal, group} = await openDynamicSelectDialog(pw, request);

    // # Select a value in the required field
    await selectInput(group(0)).click();
    await page.getByRole('option', {name: 'DevOps Engineer'}).click();

    // # Modify the optional field (which has a default)
    await selectInput(group(1)).click();
    await page.getByRole('option', {name: 'QA Engineer'}).click();

    // # Submit the form
    const submitted = waitForDialogSubmit(page);
    await modal.locator('#appsModalSubmit').click();

    // * The modal is closed
    await expect(modal).toHaveCount(0);

    // * The submitted values are correct
    const {submission} = (await submitted).request().postDataJSON();
    expect(submission.dynamic_role_selector).toBe('devops_eng');
    expect(submission.optional_dynamic_selector).toBe('qa_eng');

    // * Success message is posted
    await expect((await channelsPage.getLastPost()).container).toContainText('Dialog submitted');
});

/**
 * @objective Verify submitting a dynamic select with an empty required field shows a validation error
 */
test('MM-T2521B - Dynamic select validation error handling', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal, group} = await openDynamicSelectDialog(pw, request);

    // * The required field starts empty
    await expect(group(0).locator('.react-select__single-value')).toHaveCount(0);

    // # Submit the form with an empty required field
    await modal.locator('#appsModalSubmit').click();

    // * The modal is still open and the required field shows an error
    await expect(modal).toBeVisible();
    await expect(group(0).locator('div.error-text')).toContainText('This field is required');

    await closeAppsModal(page);
});

/**
 * @objective Verify a dynamic select option can be chosen with the keyboard
 */
test('MM-T2522 - Dynamic select keyboard navigation', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, group} = await openDynamicSelectDialog(pw, request);
    const input = selectInput(group(0));

    // # Open the dropdown and wait for options
    await input.click();
    await expect(page.locator('.react-select__option').first()).toBeVisible();

    // # Navigate using arrow keys and select
    await input.press('ArrowDown');
    await input.press('ArrowDown');
    await input.press('Enter');

    // * A selection was made
    await expect(group(0).locator('.react-select__single-value')).not.toBeEmpty();

    await closeAppsModal(page);
});

/**
 * @objective Verify the dynamic select exposes its label and help text and opens its options on click
 */
test('MM-T2523 - Dynamic select accessibility check', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal, group} = await openDynamicSelectDialog(pw, request);
    const field = group(0);

    // * The label and help text are visible
    await expect(field.locator('label')).toContainText('Dynamic Role Selector');
    await expect(selectInput(field)).toBeVisible();
    await expect(field.locator('.help-text')).toContainText('Start typing to search');

    // # Click to open the dropdown
    await selectInput(field).click();

    // * Options become available
    await expect(page.locator('.react-select__option').first()).toBeVisible();

    // # Close the dropdown by clicking elsewhere in the modal
    await modal.locator('.modal-body').click({force: true});

    await closeAppsModal(page);
});
