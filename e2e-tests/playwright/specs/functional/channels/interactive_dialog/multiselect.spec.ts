// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {closeDialog, openDialog, pickOption, pickOptionAt, selectField, setupDialogCommand} from './dialog_helpers';

const DIALOG_TITLE = 'Title for Dialog Test with multiselect elements';
const SUBMIT_LABEL = 'Submit Multiselect Test';
const WITH_DEFAULTS = '/multiselect_dialog_request?includeDefaults=true';
const CLEAN = '/multiselect_dialog_request?includeDefaults=false';

const OPTIONS = 'multiselect_options';
const USERS = 'multiselect_users';
const SINGLE = 'single_select_options';

/**
 * @objective Verify a multiselect dialog preselects the default values and leaves fields without defaults empty.
 */
test('MM-T2510A Multiselect default values verification', {tag: '@interactive_dialog'}, async ({pw}) => {
    await pw.requireWebhook();
    const {channelsPage, page, trigger} = await setupDialogCommand(pw, WITH_DEFAULTS);

    // # Open the dialog whose multiselect has defaults
    const modal = await openDialog(channelsPage, page, trigger, DIALOG_TITLE);

    // * Verify the defaults (opt1, opt3) are preselected, in order
    const options = selectField(modal, OPTIONS);
    await expect(options.chips).toHaveCount(2);
    await expect(options.chips.nth(0)).toContainText('Engineering');
    await expect(options.chips.nth(1)).toContainText('Marketing');

    // * Verify the users multiselect has no default
    await expect(selectField(modal, USERS).chips).toHaveCount(0);

    // * Verify the single select shows its default
    await expect(selectField(modal, SINGLE).single).toContainText('Single Option 2');

    await closeDialog(modal);
});

/**
 * @objective Verify the multiselect dialog layout and that options can be added and removed.
 */
test('MM-T2510B Multiselect UI and functionality (clean)', {tag: '@interactive_dialog'}, async ({pw}) => {
    await pw.requireWebhook();
    const {channelsPage, page, trigger} = await setupDialogCommand(pw, CLEAN);

    // # Open the dialog without defaults
    const modal = await openDialog(channelsPage, page, trigger, DIALOG_TITLE);

    // * Verify the header has an icon, the title and a close button
    await expect(modal.locator('#appsModalIconUrl')).toHaveAttribute('src', /.+/);
    await expect(modal.getByRole('button', {name: 'Close'})).toBeVisible();

    // * Verify the body has the three fields, each with its label
    await expect(modal.locator('.modal-body .form-group')).toHaveCount(3);
    const options = selectField(modal, OPTIONS);
    const users = selectField(modal, USERS);
    const single = selectField(modal, SINGLE);
    await expect(options.group).toContainText('Multi Option Selector');
    await expect(users.group).toContainText('Multi User Selector');
    await expect(single.group).toContainText('Single Option Selector');
    await expect(options.group.locator('.help-text')).toContainText('You can select multiple options');

    // # Add two options to the multiselect
    await expect(options.chips).toHaveCount(0);
    await pickOption(page, options.container, 'Engineering');
    await pickOption(page, options.container, 'Sales');

    // * Verify both are selected, in order
    await expect(options.chips).toHaveCount(2);
    await expect(options.chips.nth(0)).toContainText('Engineering');
    await expect(options.chips.nth(1)).toContainText('Sales');

    // # Remove the first option
    await options.chips
        .nth(0)
        .getByRole('button', {name: /Remove/})
        .click();

    // * Verify only the second remains
    await expect(options.chips).toHaveCount(1);
    await expect(options.chips.nth(0)).toContainText('Sales');

    // # Select two users
    await expect(users.chips).toHaveCount(0);
    await pickOptionAt(page, users.container, 0);
    await pickOptionAt(page, users.container, 0);

    // * Verify two users are selected
    await expect(users.chips).toHaveCount(2);

    // # Pick a single option
    await pickOption(page, single.container, 'Single Option 3');

    // * Verify it is shown as the value
    await expect(single.single).toContainText('Single Option 3');

    // * Verify the footer buttons
    await expect(modal.locator('#appsModalCancel')).toHaveText('Cancel');
    await expect(modal.locator('#appsModalSubmit')).toHaveText(SUBMIT_LABEL);

    await closeDialog(modal);
});

/**
 * @objective Verify submitting with defaults sends the defaults plus the added selection as arrays.
 */
test('MM-T2511A Multiselect form submission with defaults', {tag: '@interactive_dialog'}, async ({pw}) => {
    await pw.requireWebhook();
    const {channelsPage, page, trigger} = await setupDialogCommand(pw, WITH_DEFAULTS);
    const modal = await openDialog(channelsPage, page, trigger, DIALOG_TITLE);

    // # Add an option on top of the defaults and select two users
    await pickOption(page, selectField(modal, OPTIONS).container, 'Support');
    await pickOptionAt(page, selectField(modal, USERS).container, 0);
    await pickOptionAt(page, selectField(modal, USERS).container, 0);
    await expect(selectField(modal, OPTIONS).chips).toHaveCount(3);
    await expect(selectField(modal, USERS).chips).toHaveCount(2);

    // # Submit the form
    const submitRequest = page.waitForRequest('**/api/v4/actions/dialogs/submit');
    await modal.locator('#appsModalSubmit').click();
    const {submission} = (await submitRequest).postDataJSON();

    // * Verify the dialog closes
    await expect(modal).not.toBeVisible();

    // * Verify the multiselects are sent as arrays and the single select as a string
    expect(submission[OPTIONS]).toEqual(expect.arrayContaining(['opt1', 'opt3', 'opt4']));
    expect(submission[OPTIONS]).toHaveLength(3);
    expect(Array.isArray(submission[USERS])).toBe(true);
    expect(submission[USERS]).toHaveLength(2);
    expect(submission[SINGLE]).toBe('single2');

    // * Verify the integration answered
    await channelsPage.centerView.getPostByText('Dialog submitted');
});

/**
 * @objective Verify submitting a dialog filled in from empty sends the selection as arrays.
 */
test('MM-T2511B Multiselect form submission (clean)', {tag: '@interactive_dialog'}, async ({pw}) => {
    await pw.requireWebhook();
    const {channelsPage, page, trigger} = await setupDialogCommand(pw, CLEAN);
    const modal = await openDialog(channelsPage, page, trigger, DIALOG_TITLE);

    // # Fill every field from empty
    const options = selectField(modal, OPTIONS);
    const users = selectField(modal, USERS);
    await pickOption(page, options.container, 'Engineering');
    await pickOption(page, options.container, 'Sales');
    await pickOptionAt(page, users.container, 0);
    await pickOptionAt(page, users.container, 0);
    await pickOption(page, selectField(modal, SINGLE).container, 'Single Option 1');
    await expect(options.chips).toHaveCount(2);
    await expect(users.chips).toHaveCount(2);

    // # Submit the form
    const submitRequest = page.waitForRequest('**/api/v4/actions/dialogs/submit');
    await modal.locator('#appsModalSubmit').click();
    const {submission} = (await submitRequest).postDataJSON();

    // * Verify the dialog closes
    await expect(modal).not.toBeVisible();

    // * Verify the submitted values
    expect(submission[OPTIONS]).toEqual(expect.arrayContaining(['opt1', 'opt2']));
    expect(submission[OPTIONS]).toHaveLength(2);
    expect(Array.isArray(submission[USERS])).toBe(true);
    expect(submission[USERS]).toHaveLength(2);
    expect(submission[SINGLE]).toBe('single1');

    // * Verify the integration answered
    await channelsPage.centerView.getPostByText('Dialog submitted');
});

/**
 * @objective Verify submitting with an empty required multiselect keeps the dialog open and shows the error.
 */
test('MM-T2512 Multiselect validation error handling', {tag: '@interactive_dialog'}, async ({pw}) => {
    await pw.requireWebhook();
    const {channelsPage, page, trigger} = await setupDialogCommand(pw, CLEAN);
    const modal = await openDialog(channelsPage, page, trigger, DIALOG_TITLE);

    // * Verify the required multiselect starts empty
    const options = selectField(modal, OPTIONS);
    await expect(options.group).toContainText('Multi Option Selector');
    await expect(options.chips).toHaveCount(0);

    // # Submit without selecting anything
    await modal.locator('#appsModalSubmit').click();

    // * Verify the dialog stays open and the field reports the error
    await expect(modal).toBeVisible();
    await expect(options.group.locator('.error-text', {hasText: 'This field is required'})).toBeVisible();

    await closeDialog(modal);
});

/**
 * @objective Verify a multiselect can be driven with the keyboard: arrow keys, type-to-filter and removal.
 */
test('MM-T2513 Multiselect with keyboard navigation', {tag: '@interactive_dialog'}, async ({pw}) => {
    await pw.requireWebhook();
    const {channelsPage, page, trigger} = await setupDialogCommand(pw, CLEAN);
    const modal = await openDialog(channelsPage, page, trigger, DIALOG_TITLE);
    const options = selectField(modal, OPTIONS);

    // # Open the menu, move down to the second option and select it
    await options.container.click();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');

    // * Verify Sales was added
    await expect(options.chips).toHaveCount(1);
    await expect(options.chips.nth(0)).toContainText('Sales');

    // # Type to filter and select Product
    await options.container.click();
    await page.keyboard.type('Prod');
    await expect(page.getByRole('option')).toHaveCount(1);
    await page.keyboard.press('Enter');

    // * Verify Product was added
    await expect(options.chips).toHaveCount(2);
    await expect(options.chips.nth(1)).toContainText('Product');

    // # Remove Product
    await options.chips
        .nth(1)
        .getByRole('button', {name: /Remove/})
        .click();

    // * Verify only Sales remains and the menu is closed
    await expect(options.chips).toHaveCount(1);
    await expect(options.chips.nth(0)).toContainText('Sales');
    await expect(page.getByRole('option')).toHaveCount(0);

    await closeDialog(modal);
});

/**
 * @objective Verify the multiselect exposes a label, help text and a menu that opens and closes.
 */
test('MM-T2514 Multiselect accessibility check', {tag: '@interactive_dialog'}, async ({pw}) => {
    await pw.requireWebhook();
    const {channelsPage, page, trigger} = await setupDialogCommand(pw, CLEAN);
    const modal = await openDialog(channelsPage, page, trigger, DIALOG_TITLE);
    const options = selectField(modal, OPTIONS);

    // * Verify the label, the control and the help text are visible
    const label = options.group.locator('label').first();
    const helpText = options.group.locator('.help-text');
    await expect(label).toBeVisible();
    await expect(label).toContainText('Multi Option Selector');
    await expect(options.container).toBeVisible();
    await expect(helpText).toBeVisible();
    await expect(helpText).toContainText('You can select multiple options');

    // # Open the menu
    await options.container.click();

    // * Verify the options are listed
    await expect(page.getByRole('option').first()).toBeVisible();

    // # Click elsewhere in the dialog
    await modal.locator('.modal-body').click({position: {x: 5, y: 5}});

    // * Verify the menu closes
    await expect(page.getByRole('option')).toHaveCount(0);

    await closeDialog(modal);
});
