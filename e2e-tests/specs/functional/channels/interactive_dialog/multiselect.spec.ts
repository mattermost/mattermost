// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

import {appsModal, closeAppsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {getMultiSelectDialog} from './dialog_payloads_fields';

type Pw = Parameters<typeof setupDialogCommand>[0];
type Req = Parameters<typeof setupDialogCommand>[1];

// Opens the dialog with or without default selections.
async function setup(pw: Pw, request: Req, includeDefaults: boolean) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: includeDefaults ? 'multiselect_dialog_defaults' : 'multiselect_dialog_clean',
        requestPath: `/multiselect_dialog_request?includeDefaults=${includeDefaults}`,
        description: `Test for multiselect dialog elements ${includeDefaults ? 'with defaults' : '(clean)'}`,
        displayName: `Multiselect Dialog Test (${includeDefaults ? 'Defaults' : 'Clean'})`,
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = appsModal(page);
    await expect(modal).toBeVisible();
    return {channelsPage, page, modal, dialog: getMultiSelectDialog(command.id, '', includeDefaults).dialog};
}

function group(modal: Locator, index: number) {
    return modal.locator('.modal-body').locator('> .form-group').nth(index);
}

async function openSelect(page: Page, modal: Locator, index: number) {
    await group(modal, index).locator('[id^="MultiInput_"]').click();
    await expect(page.locator('.react-select__menu')).toBeVisible();
}

async function pickOption(page: Page, modal: Locator, index: number, text: string) {
    await openSelect(page, modal, index);
    await page.locator('.react-select__option').filter({hasText: text}).first().click();
}

async function pickOptionAt(page: Page, modal: Locator, index: number, optionIndex: number) {
    await openSelect(page, modal, index);
    await page.locator('.react-select__option').nth(optionIndex).click();
}

/**
 * @objective Verify multiselect and single select defaults are preselected.
 */
test('MM-T2510A - Multiselect default values verification', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // # Open the multiselect dialog with default values
    const {page, modal, dialog} = await setup(pw, request, true);

    // * Verify the header title
    await expect(modal.locator('#appsModalLabel')).toHaveText(dialog.title);

    // * Verify multiselect options have defaults (opt1,opt3 = Engineering, Marketing)
    const options = group(modal, 0).locator('.react-select__multi-value');
    await expect(options).toHaveCount(2);
    await expect(options.nth(0)).toContainText('Engineering');
    await expect(options.nth(1)).toContainText('Marketing');

    // * Verify multiselect users has no defaults
    await expect(group(modal, 1).locator('.react-select__multi-value')).toHaveCount(0);

    // * Verify single select default (single2)
    await expect(group(modal, 2).locator('.react-select__single-value')).toContainText('Single Option 2');

    await closeAppsModal(page);
});

/**
 * @objective Verify multiselect UI: adding, removing and single selection work from a clean dialog.
 */
test('MM-T2510B - Multiselect UI and functionality (clean)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal, dialog} = await setup(pw, request, false);

    // * Verify the header
    await expect(modal.locator('#appsModalIconUrl')).toHaveAttribute('src', /.+/);
    await expect(modal.locator('#appsModalLabel')).toHaveText(dialog.title);
    await expect(modal.getByRole('button', {name: 'Close'}).first()).toBeVisible();

    // * Verify the body contains all elements with their labels and help text
    await expect(modal.locator('.modal-body').locator('> .form-group')).toHaveCount(3);
    for (let i = 0; i < 3; i++) {
        const element = dialog.elements[i];
        await expect(group(modal, i).locator('label').first()).toContainText(element.display_name);
        await expect(group(modal, i).locator('[id^="MultiInput_"]')).toBeVisible();
        await expect(group(modal, i).locator('.help-text')).toContainText(element.help_text);
    }

    // * Multiselect options start empty; add two options
    const values = group(modal, 0).locator('.react-select__multi-value');
    await expect(values).toHaveCount(0);
    await pickOption(page, modal, 0, 'Engineering');
    await pickOption(page, modal, 0, 'Sales');
    await expect(values).toHaveCount(2);
    await expect(values.nth(0)).toContainText('Engineering');
    await expect(values.nth(1)).toContainText('Sales');

    // # Remove the first option
    await values.nth(0).locator('.react-select__multi-value__remove').click();

    // * Verify only one option remains
    await expect(values).toHaveCount(1);
    await expect(values.nth(0)).toContainText('Sales');

    // * Multiselect users start empty; select two users
    const users = group(modal, 1).locator('.react-select__multi-value');
    await expect(users).toHaveCount(0);
    await pickOptionAt(page, modal, 1, 0);
    await pickOptionAt(page, modal, 1, 1);
    await expect(users).toHaveCount(2);

    // * Single select: choose an option
    await pickOption(page, modal, 2, 'Single Option 3');
    await expect(group(modal, 2).locator('.react-select__single-value')).toContainText('Single Option 3');

    // * Verify footer buttons
    await expect(modal.locator('#appsModalCancel')).toHaveText('Cancel');
    await expect(modal.locator('#appsModalSubmit')).toHaveText(dialog.submit_label);

    await closeAppsModal(page);
});

/**
 * @objective Verify submitting with defaults sends arrays for multiselects and the default single value.
 */
test('MM-T2511A - Multiselect form submission with defaults', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, page, modal} = await setup(pw, request, true);

    // # Add one more option to the defaults and pick two users
    await pickOption(page, modal, 0, 'Support');
    await pickOptionAt(page, modal, 1, 0);
    await pickOptionAt(page, modal, 1, 1);

    // # Submit the form
    const submitRequest = page.waitForRequest('**/api/v4/actions/dialogs/submit');
    await modal.locator('#appsModalSubmit').click();

    // * Verify the modal closes
    await expect(modal).not.toBeVisible();

    // * Verify submitted values
    const {submission} = (await submitRequest).postDataJSON();
    expect(Array.isArray(submission.multiselect_options)).toBe(true);
    expect(submission.multiselect_options).toEqual(expect.arrayContaining(['opt1', 'opt3', 'opt4']));
    expect(Array.isArray(submission.multiselect_users)).toBe(true);
    expect(submission.multiselect_users).toHaveLength(2);
    expect(submission.single_select_options).toBe('single2');

    // * Verify success message
    await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog submitted');
});

/**
 * @objective Verify submitting a clean dialog sends the selected arrays and single value.
 */
test('MM-T2511B - Multiselect form submission (clean)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, page, modal} = await setup(pw, request, false);

    // # Select options, users and a single option
    await pickOption(page, modal, 0, 'Engineering');
    await pickOption(page, modal, 0, 'Sales');
    await pickOptionAt(page, modal, 1, 0);
    await pickOptionAt(page, modal, 1, 1);
    await pickOption(page, modal, 2, 'Single Option 1');

    // # Submit the form
    const submitRequest = page.waitForRequest('**/api/v4/actions/dialogs/submit');
    await modal.locator('#appsModalSubmit').click();
    await expect(modal).not.toBeVisible();

    // * Verify submitted values
    const {submission} = (await submitRequest).postDataJSON();
    expect(Array.isArray(submission.multiselect_options)).toBe(true);
    expect(submission.multiselect_options).toEqual(expect.arrayContaining(['opt1', 'opt2']));
    expect(Array.isArray(submission.multiselect_users)).toBe(true);
    expect(submission.multiselect_users).toHaveLength(2);
    expect(submission.single_select_options).toBe('single1');

    // * Verify success message
    await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog submitted');
});

/**
 * @objective Verify submitting with the required multiselect empty shows a validation error.
 */
test('MM-T2512 - Multiselect validation error handling', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await setup(pw, request, false);

    // * Required multiselect starts empty
    await expect(group(modal, 0).locator('label')).toContainText('Multi Option Selector');
    await expect(group(modal, 0).locator('.react-select__multi-value')).toHaveCount(0);

    // # Submit with the empty required multiselect
    await modal.locator('#appsModalSubmit').click();

    // * Verify the modal is still open with a required error
    await expect(modal).toBeVisible();
    await expect(group(modal, 0).locator('div.error-text')).toContainText('This field is required');

    await closeAppsModal(page);
});

/**
 * @objective Verify the multiselect supports keyboard selection, type-ahead filtering and removal.
 */
test('MM-T2513 - Multiselect with keyboard navigation', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await setup(pw, request, false);
    const input = group(modal, 0).locator('[id^="MultiInput_"]');
    const values = group(modal, 0).locator('.react-select__multi-value');

    // # Use the keyboard to select the Sales option
    await input.click();
    await expect(page.locator('.react-select__menu')).toBeVisible();

    // # The menu opens with the first option (Engineering) focused, so one ArrowDown lands on Sales
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');

    // * Verify Sales was added
    await expect(values).toHaveCount(1);
    await expect(values).toContainText('Sales');

    // # Type to filter and select Product
    await input.click();
    await page.keyboard.type('Prod');
    await page.keyboard.press('Enter');

    // * Verify Product was added
    await expect(values).toHaveCount(2);
    await expect(group(modal, 0)).toContainText('Product');

    // # Remove Product
    await values.filter({hasText: 'Product'}).locator('.react-select__multi-value__remove').click();

    // * Verify Product was removed
    await expect(values).toHaveCount(1);
    await expect(values.filter({hasText: 'Product'})).toHaveCount(0);

    // * Verify the dropdown is closed
    await expect(page.locator('.react-select__menu')).toHaveCount(0);

    await closeAppsModal(page);
});

/**
 * @objective Verify the multiselect exposes a label, help text and an openable list of options.
 */
test('MM-T2514 - Multiselect accessibility check', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await setup(pw, request, false);
    const first = group(modal, 0);

    // * Verify label, input and help text are visible
    await expect(first.locator('label')).toContainText('Multi Option Selector');
    await expect(first.locator('[id^="MultiInput_"]')).toBeVisible();
    await expect(first.locator('.help-text')).toContainText('You can select multiple options');

    // # Open the list
    await first.locator('[id^="MultiInput_"]').click();

    // * Verify options become available
    await expect(page.locator('.react-select__option').first()).toBeVisible();

    // # Close the dropdown by clicking elsewhere in the modal
    await modal.locator('.modal-body').click({force: true});

    await closeAppsModal(page);
});
