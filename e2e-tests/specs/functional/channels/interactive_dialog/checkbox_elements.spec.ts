// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';

async function openCheckboxDemoDialog(pw: PlaywrightExtended, request: APIRequestContext) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'checkbox_group_dialog',
        requestPath: '/checkbox_group_dialog_request',
        description: 'Checkbox dialog feature demo',
        displayName: 'Checkbox Dialog Demo',
    });
    const {channelsPage} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = channelsPage.appsModal;
    await expect(modal.container).toBeVisible();
    return {modal};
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
        const groupA = modal.fieldByTestId('waiver_group_label_before');
        await expect(groupA.controlLabel).toContainText('Group A: label before');
        await expect(groupA.choiceRows).toHaveCount(3);
        for (let i = 0; i < 3; i++) {
            const choice = groupA.choiceParts(i);
            await expect(choice.label).toHaveClass(/inline-choice-setting--label-before/);
            await expect(choice.label).toHaveCSS('flex-direction', 'row-reverse');
            await expect(choice.text).toHaveCount(1);
            await expect(choice.checkboxInput).toHaveCount(1);
        }
        await expect(groupA.checkboxes.nth(0)).toBeChecked();
        await expect(groupA.checkboxes.nth(1)).not.toBeChecked();
        await expect(groupA.checkboxes.nth(2)).toBeChecked();

        // * Group B renders the label after each checkbox
        const groupB = modal.fieldByTestId('waiver_group_label_after');
        await expect(groupB.controlLabel).toContainText('Group B: label after');
        await expect(groupB.choiceRows).toHaveCount(3);
        for (let i = 0; i < 3; i++) {
            const choice = groupB.choiceParts(i);
            await expect(choice.label).not.toHaveClass(/inline-choice-setting--label-before/);
            await expect(choice.text).toHaveCount(1);
            await expect(choice.checkboxInput).toHaveCount(1);
        }
        await expect(groupB.checkboxes.nth(1)).toBeChecked();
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

        const matrix = modal.fieldByTestId('severity_multiple');
        await matrix.matrixTable.scrollIntoViewIfNeeded();
        await expect(matrix.matrixTable).toBeVisible();
        await expect(matrix.matrixBodyRows).toHaveCount(3);
        await expect(matrix.matrixHeaderCells).toHaveCount(3);
        await expect(matrix.checkboxes).toHaveCount(6);

        // # Check the first and last box of the first row
        const row = matrix.matrixRowCheckboxes(0);
        await row.first().check();
        await row.last().check();

        // * Both stay checked
        await expect(row.first()).toBeChecked();
        await expect(row.last()).toBeChecked();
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

        const matrix = modal.fieldByTestId('priority_single');
        await expect(matrix.matrixBodyRows).toHaveCount(3);
        await expect(matrix.radios).toHaveCount(9);

        // # Pick the second column in the first row
        const radios = matrix.matrixRowRadios(0);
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

    const department = modal.fieldByTestId('department');
    await expect(department.radioByValue('sales')).toBeChecked();

    // # Click the clear selection control
    await department.radioClearControl.scrollIntoViewIfNeeded();
    await expect(department.radioClearControl).toBeVisible();
    await department.radioClearControl.click();

    // * No radio remains selected
    await expect(department.checkedRadioInputs).toHaveCount(0);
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
        const group = modal.fieldByTestId('waiver_group_label_before');
        for (let i = 0; i < 3; i++) {
            await group.checkboxes.nth(i).uncheck();
        }
        await modal.submit();

        // * An error is shown on the group
        await expect(modal.fieldHelpTextByTestId('waiver_group_label_before')).toContainText('This field is required.');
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
        const ack = modal.fieldByTestId('acknowledged');
        await expect(ack.controlLabel).toContainText('Acknowledgement');
        await expect(ack.choiceText).toContainText('I understand the waiver terms');
        await expect(ack.checkboxes).toHaveCount(1);

        // * The optional group is marked optional
        await expect(modal.fieldByTestId('waiver_group_label_after').controlLabel).toContainText('(optional)');
    },
);
