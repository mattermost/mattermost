// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {appsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';

async function openCheckboxDemoDialog(pw: PlaywrightExtended, request: APIRequestContext) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'checkbox_group_dialog',
        requestPath: '/checkbox_group_dialog_request',
        description: 'Checkbox dialog feature demo',
        displayName: 'Checkbox Dialog Demo',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = appsModal(page);
    await expect(modal).toBeVisible();
    return {page, modal};
}

/**
 * @objective Verify checkbox_group renders label before and label after the checkboxes with defaults checked
 */
test(
    'MM-T9001 - checkbox_group renders label before and label after',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the checkbox demo dialog
        const {modal} = await openCheckboxDemoDialog(pw, request);

        // * Group A renders the label before each checkbox
        const groupA = modal.getByTestId('waiver_group_label_before');
        await expect(groupA.locator('label.control-label')).toContainText('Group A: label before');
        await expect(groupA.locator('.checkbox')).toHaveCount(3);
        const labelsA = groupA.locator('.checkbox label');
        for (let i = 0; i < 3; i++) {
            const label = labelsA.nth(i);
            await expect(label).toHaveClass(/inline-choice-setting--label-before/);
            await expect(label).toHaveCSS('flex-direction', 'row-reverse');
            await expect(label.locator('.inline-choice-setting__text')).toHaveCount(1);
            await expect(label.locator('input[type="checkbox"]')).toHaveCount(1);
        }
        const boxesA = groupA.getByRole('checkbox');
        await expect(boxesA.nth(0)).toBeChecked();
        await expect(boxesA.nth(1)).not.toBeChecked();
        await expect(boxesA.nth(2)).toBeChecked();

        // * Group B renders the label after each checkbox
        const groupB = modal.getByTestId('waiver_group_label_after');
        await expect(groupB.locator('label.control-label')).toContainText('Group B: label after');
        await expect(groupB.locator('.checkbox')).toHaveCount(3);
        const labelsB = groupB.locator('.checkbox label');
        for (let i = 0; i < 3; i++) {
            const label = labelsB.nth(i);
            await expect(label).not.toHaveClass(/inline-choice-setting--label-before/);
            await expect(label.locator('.inline-choice-setting__text')).toHaveCount(1);
            await expect(label.locator('input[type="checkbox"]')).toHaveCount(1);
        }
        await expect(groupB.getByRole('checkbox').nth(1)).toBeChecked();
    },
);

/**
 * @objective Verify a multiple-selection checkbox_matrix allows several checked boxes per row
 */
test(
    'MM-T9002 - checkbox_matrix multiple toggles checkboxes per row',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {modal} = await openCheckboxDemoDialog(pw, request);

        const matrix = modal.getByTestId('severity_multiple');
        const table = matrix.locator('table.checkbox-matrix');
        await table.scrollIntoViewIfNeeded();
        await expect(table).toBeVisible();
        await expect(table.locator('tbody tr')).toHaveCount(3);
        await expect(table.locator('thead th')).toHaveCount(3);
        await expect(matrix.getByRole('checkbox')).toHaveCount(6);

        // # Check the first and last box of the first row
        const row = table.locator('tbody tr').first();
        await row.getByRole('checkbox').first().check();
        await row.getByRole('checkbox').last().check();

        // * Both stay checked
        await expect(row.getByRole('checkbox').first()).toBeChecked();
        await expect(row.getByRole('checkbox').last()).toBeChecked();
    },
);

/**
 * @objective Verify a single-selection checkbox_matrix uses radio inputs so only one column is chosen per row
 */
test(
    'MM-T9003 - checkbox_matrix single uses radio inputs per row',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {modal} = await openCheckboxDemoDialog(pw, request);

        const matrix = modal.getByTestId('priority_single');
        const table = matrix.locator('table.checkbox-matrix');
        await expect(table.locator('tbody tr')).toHaveCount(3);
        await expect(matrix.getByRole('radio')).toHaveCount(9);

        // # Pick the second column in the first row
        const radios = table.locator('tbody tr').first().getByRole('radio');
        await radios.nth(1).check();

        // * Only that one is checked
        await expect(radios.nth(1)).toBeChecked();
        await expect(radios.nth(0)).not.toBeChecked();
        await expect(radios.nth(2)).not.toBeChecked();
    },
);

/**
 * @objective Verify an optional radio shows a clear selection control that unselects the default
 */
test('MM-T9004 - optional radio shows clear selection control', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await openCheckboxDemoDialog(pw, request);

    const department = modal.getByTestId('department');
    await expect(department.locator('input[type="radio"][value="sales"]')).toBeChecked();

    // # Click the clear selection control
    const clear = department.locator('.radio-setting__clear');
    await clear.scrollIntoViewIfNeeded();
    await expect(clear).toBeVisible();
    await clear.click();

    // * No radio remains selected
    await expect(department.locator('input[type="radio"]:checked')).toHaveCount(0);
});

/**
 * @objective Verify a required checkbox_group blocks submit when nothing is checked
 */
test(
    'MM-T9005 - required checkbox_group blocks submit when empty',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {modal} = await openCheckboxDemoDialog(pw, request);

        // # Uncheck every box of the required group and submit
        const group = modal.getByTestId('waiver_group_label_before');
        const boxes = group.getByRole('checkbox');
        for (let i = 0; i < 3; i++) {
            await boxes.nth(i).uncheck();
        }
        await modal.locator('#appsModalSubmit').click();

        // * An error is shown on the group
        await expect(modal.getByTestId('waiver_group_label_beforehelp-text')).toContainText('This field is required.');
    },
);

/**
 * @objective Verify the bool field and the optional checkbox_group render on the demo dialog
 */
test(
    'MM-T9006 - bool and optional checkbox_group render on demo dialog',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the checkbox demo dialog
        const {modal} = await openCheckboxDemoDialog(pw, request);

        // * The bool field shows its label and checkbox
        const ack = modal.getByTestId('acknowledged');
        await expect(ack.locator('label.control-label')).toContainText('Acknowledgement');
        await expect(ack.locator('.inline-choice-setting__text')).toContainText('I understand the waiver terms');
        await expect(ack.getByRole('checkbox')).toHaveCount(1);

        // * The optional group is marked optional
        await expect(modal.getByTestId('waiver_group_label_after').locator('label.control-label')).toContainText(
            '(optional)',
        );
    },
);
