// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {InteractiveDialog} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {waitForDialogSubmit} from './dialog_network';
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
    const modal = channelsPage.appsModal;
    await expect(modal.container).toBeVisible();
    return {channelsPage, page, modal, dialog: getMultiSelectDialog(command.id, '', includeDefaults).dialog};
}

async function openSelect(modal: InteractiveDialog, index: number) {
    await modal.fieldAt(index).selectInput.click();
    await expect(modal.selectMenu).toBeVisible();
}

async function pickOption(modal: InteractiveDialog, index: number, text: string) {
    await openSelect(modal, index);
    await modal.selectOptionWithText(text).first().click();
}

async function pickOptionAt(modal: InteractiveDialog, index: number, optionIndex: number) {
    await openSelect(modal, index);
    await modal.selectOptions.nth(optionIndex).click();
}

/**
 * @objective Verify multiselect and single select defaults are preselected.
 */
test('MM-T2510A - Multiselect default values verification', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // # Open the multiselect dialog with default values
    const {modal, dialog} = await setup(pw, request, true);

    // * Verify the header title
    await expect(modal.title).toHaveText(dialog.title);

    // * Verify multiselect options have defaults (opt1,opt3 = Engineering, Marketing)
    const options = modal.fieldAt(0).multiValues;
    await expect(options).toHaveCount(2);
    await expect(options.nth(0)).toContainText('Engineering');
    await expect(options.nth(1)).toContainText('Marketing');

    // * Verify multiselect users has no defaults
    await expect(modal.fieldAt(1).multiValues).toHaveCount(0);

    // * Verify single select default (single2)
    await expect(modal.fieldAt(2).singleValue).toContainText('Single Option 2');

    await modal.close();
});

/**
 * @objective Verify multiselect UI: adding, removing and single selection work from a clean dialog.
 */
test('MM-T2510B - Multiselect UI and functionality (clean)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal, dialog} = await setup(pw, request, false);

    // * Verify the header
    await expect(modal.icon).toHaveAttribute('src', /.+/);
    await expect(modal.title).toHaveText(dialog.title);
    await expect(modal.closeButton).toBeVisible();

    // * Verify the body contains all elements with their labels and help text
    await expect(modal.formGroups).toHaveCount(3);
    for (let i = 0; i < 3; i++) {
        const element = dialog.elements[i];
        await expect(modal.fieldAt(i).label).toContainText(element.display_name);
        await expect(modal.fieldAt(i).selectInput).toBeVisible();
        await expect(modal.fieldAt(i).helpText).toContainText(element.help_text);
    }

    // * Multiselect options start empty; add two options
    const values = modal.fieldAt(0).multiValues;
    await expect(values).toHaveCount(0);
    await pickOption(modal, 0, 'Engineering');
    await pickOption(modal, 0, 'Sales');
    await expect(values).toHaveCount(2);
    await expect(values.nth(0)).toContainText('Engineering');
    await expect(values.nth(1)).toContainText('Sales');

    // # Remove the first option
    await modal.fieldAt(0).removeMultiValueAt(0);

    // * Verify only one option remains
    await expect(values).toHaveCount(1);
    await expect(values.nth(0)).toContainText('Sales');

    // * Multiselect users start empty; select two users
    const users = modal.fieldAt(1).multiValues;
    await expect(users).toHaveCount(0);
    await pickOptionAt(modal, 1, 0);
    await pickOptionAt(modal, 1, 1);
    await expect(users).toHaveCount(2);

    // * Single select: choose an option
    await pickOption(modal, 2, 'Single Option 3');
    await expect(modal.fieldAt(2).singleValue).toContainText('Single Option 3');

    // * Verify footer buttons
    await expect(modal.cancelButton).toHaveText('Cancel');
    await expect(modal.submitButton).toHaveText(dialog.submit_label);

    await modal.close();
});

/**
 * @objective Verify submitting with defaults sends arrays for multiselects and the default single value.
 */
test('MM-T2511A - Multiselect form submission with defaults', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, page, modal} = await setup(pw, request, true);

    // # Add one more option to the defaults and pick two users
    await pickOption(modal, 0, 'Support');
    await pickOptionAt(modal, 1, 0);
    await pickOptionAt(modal, 1, 1);

    // # Submit the form
    const submitRequest = waitForDialogSubmit(page);
    await modal.submit();

    // * Verify the modal closes
    await expect(modal.container).not.toBeVisible();

    // * Verify submitted values
    const {submission} = (await submitRequest).request().postDataJSON();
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
    await pickOption(modal, 0, 'Engineering');
    await pickOption(modal, 0, 'Sales');
    await pickOptionAt(modal, 1, 0);
    await pickOptionAt(modal, 1, 1);
    await pickOption(modal, 2, 'Single Option 1');

    // # Submit the form
    const submitRequest = waitForDialogSubmit(page);
    await modal.submit();
    await expect(modal.container).not.toBeVisible();

    // * Verify submitted values
    const {submission} = (await submitRequest).request().postDataJSON();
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
    const {modal} = await setup(pw, request, false);

    // * Required multiselect starts empty
    await expect(modal.fieldAt(0).label).toContainText('Multi Option Selector');
    await expect(modal.fieldAt(0).multiValues).toHaveCount(0);

    // # Submit with the empty required multiselect
    await modal.submit();

    // * Verify the modal is still open with a required error
    await expect(modal.container).toBeVisible();
    await expect(modal.fieldAt(0).errorText).toContainText('This field is required');

    await modal.close();
});

/**
 * @objective Verify the multiselect supports keyboard selection, type-ahead filtering and removal.
 */
test('MM-T2513 - Multiselect with keyboard navigation', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await setup(pw, request, false);
    const input = modal.fieldAt(0).selectInput;
    const values = modal.fieldAt(0).multiValues;

    // # Use the keyboard to select the Sales option
    await input.click();
    await expect(modal.selectMenu).toBeVisible();

    // # The menu opens with the first option (Engineering) focused, so one ArrowDown lands on Sales
    await modal.pressKey('ArrowDown');
    await modal.pressKey('Enter');

    // * Verify Sales was added
    await expect(values).toHaveCount(1);
    await expect(values).toContainText('Sales');

    // # Type to filter and select Product
    await input.click();
    await modal.typeText('Prod');
    await modal.pressKey('Enter');

    // * Verify Product was added
    await expect(values).toHaveCount(2);
    await expect(modal.fieldAt(0).container).toContainText('Product');

    // # Remove Product
    await modal.fieldAt(0).removeMultiValue('Product');

    // * Verify Product was removed
    await expect(values).toHaveCount(1);
    await expect(values.filter({hasText: 'Product'})).toHaveCount(0);

    // * Verify the dropdown is closed
    await expect(modal.selectMenu).toHaveCount(0);

    await modal.close();
});

/**
 * @objective Verify the multiselect exposes a label, help text and an openable list of options.
 */
test('MM-T2514 - Multiselect accessibility check', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await setup(pw, request, false);
    const first = modal.fieldAt(0);

    // * Verify label, input and help text are visible
    await expect(first.label).toContainText('Multi Option Selector');
    await expect(first.selectInput).toBeVisible();
    await expect(first.helpText).toContainText('You can select multiple options');

    // # Open the list
    await first.selectInput.click();

    // * Verify options become available
    await expect(modal.selectOptions.first()).toBeVisible();

    // # Close the dropdown by clicking elsewhere in the modal
    await modal.body.click({force: true});

    await modal.close();
});
