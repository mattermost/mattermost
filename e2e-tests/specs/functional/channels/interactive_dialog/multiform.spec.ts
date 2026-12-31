// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {InteractiveDialog} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';

async function setup(pw: Parameters<typeof setupDialogCommand>[0], request: Parameters<typeof setupDialogCommand>[1]) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'multiform_dialog',
        requestPath: '/dialog/multistep',
        description: 'Test for multiform functionality - step by step form submissions',
        displayName: 'Multiform Dialog Test',
    });
    const {channelsPage} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = channelsPage.appsModal;
    await expect(modal.container).toBeVisible();
    await expect(modal.title).toContainText('Step 1 - Personal Info');
    return {channelsPage, modal, command};
}

async function submitStep1(modal: InteractiveDialog, name: string, email: string) {
    await modal.inputWithPlaceholder('Enter your first name').fill(name);
    await modal.inputWithPlaceholder('Enter your email address').fill(email);
    await modal.submit();
}

/**
 * @objective Verify the first multiform step renders its title, submit label and fields.
 */
test(
    'MM-T2550A - Multiform initial step (Step 1) UI verification',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the multiform dialog at its first step
        const {modal} = await setup(pw, request);

        // * Verify Step 1 dialog structure and fields
        await expect(modal.submitButton).toContainText('Next Step');
        await expect(modal.bodyText('First Name')).toBeVisible();
        await expect(modal.bodyLabel(/^Email/)).toBeVisible();
        await expect(modal.bodyFormGroups).toHaveCount(2);

        await modal.close();
    },
);

/**
 * @objective Verify a full Step 1 to Step 3 multiform workflow completes and posts the accumulated values.
 */
test(
    'MM-T2550B - Complete multiform workflow: Step 1 → Step 2 → Step 3',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, modal} = await setup(pw, request);

        // # Fill out and submit Step 1
        await submitStep1(modal, 'John', 'john.doe@example.com');

        // * Verify Step 2 replaced Step 1
        await expect(modal.title).toContainText('Step 2 - Work Info');
        await expect(modal.submitButton).toContainText('Next Step');
        await expect(modal.bodyLabel('Department')).toBeVisible();
        await expect(modal.bodyLabel('Experience Level')).toBeVisible();
        await expect(modal.bodyText('First Name')).toHaveCount(0);

        // # Fill out Step 2
        await modal.openSelectOfField('Department');
        await modal.selectOptionByName('Engineering').click();

        // Compass Radio hides the native input, so force the check on the underlying control
        await modal.form.radioByValue('senior').check({force: true});
        await modal.submit();

        // * Verify Step 3
        await expect(modal.title).toContainText('Step 3 - Final Details');
        await expect(modal.submitButton).toContainText('Complete Registration');
        await expect(modal.bodyText('Comments')).toBeVisible();
        await expect(modal.bodyText('Terms & Conditions')).toBeVisible();

        // # Fill out and submit the final step
        await modal.inputWithPlaceholder('Any additional comments...').fill('Multiform test completed successfully');
        await modal.form.rawCheckboxInputs.check({force: true});
        await modal.submit();

        // * Verify the dialog closed and the completion message is posted
        await expect(modal.container).not.toBeVisible();
        const lastPost = channelsPage.centerView.postViews.last();
        await expect(lastPost).toContainText('Multistep completed successfully');
        await expect(lastPost).toContainText('Final step values');
    },
);

/**
 * @objective Verify submitting an empty Step 1 shows validation errors and stays on the step.
 */
test('MM-T2550C - Multiform step progression validation', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await setup(pw, request);

    // # Submit empty form
    await modal.submit();

    // * Verify validation errors appear and we stay on Step 1
    await expect(modal.title).toContainText('Step 1 - Personal Info');
    await expect(modal.field('First Name').errorText).toBeVisible();
    await expect(modal.field('Email').errorText).toBeVisible();

    await modal.close();
});

/**
 * @objective Verify cancelling at Step 1 and at Step 2 closes the dialog and reports the cancel.
 */
test('MM-T2550D - Multiform cancellation at different steps', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, modal, command} = await setup(pw, request);

    // # Cancel from Step 1
    await modal.cancel();

    // * Verify closed and cancel reported
    await expect(modal.container).not.toBeVisible();
    await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog cancelled');

    // # Start again and progress to Step 2
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    await expect(modal.container).toBeVisible();
    await submitStep1(modal, 'Jane', 'jane@test.com');
    await expect(modal.title).toContainText('Step 2 - Work Info');

    // # Cancel from Step 2
    await modal.cancel();

    // * Verify closed and cancel reported
    await expect(modal.container).not.toBeVisible();
    await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog cancelled');
});

/**
 * @objective Verify each multiform step shows only its own content.
 */
test('MM-T2550E - Multiform maintains step-specific content', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await setup(pw, request);

    // * Step 1 specific elements
    await expect(modal.bodyText('First Name')).toBeVisible();
    await expect(modal.bodyLabel(/^Email/)).toBeVisible();

    // # Fill and submit Step 1
    await submitStep1(modal, 'Bob', 'bob@company.com');

    // * Step 2 has different content and Step 1 content is gone
    await expect(modal.title).toContainText('Step 2 - Work Info');
    await expect(modal.bodyLabel('Department')).toBeVisible();
    await expect(modal.bodyLabel('Experience Level')).toBeVisible();
    await expect(modal.bodyText('First Name')).toHaveCount(0);
    await expect(modal.bodyLabel(/^Email/)).toHaveCount(0);

    await modal.close();
});
