// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

import {appsModal, closeAppsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';

async function setup(pw: Parameters<typeof setupDialogCommand>[0], request: Parameters<typeof setupDialogCommand>[1]) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'multiform_dialog',
        requestPath: '/dialog/multistep',
        description: 'Test for multiform functionality - step by step form submissions',
        displayName: 'Multiform Dialog Test',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = appsModal(page);
    await expect(modal).toBeVisible();
    await expect(modal.locator('#appsModalLabel')).toContainText('Step 1 - Personal Info');
    return {channelsPage, page, modal, command};
}

async function submitStep1(modal: Locator, name: string, email: string) {
    await modal.getByPlaceholder('Enter your first name').fill(name);
    await modal.getByPlaceholder('Enter your email address').fill(email);
    await modal.locator('#appsModalSubmit').click();
}

/**
 * @objective Verify the first multiform step renders its title, submit label and fields.
 */
test(
    'MM-T2550A - Multiform initial step (Step 1) UI verification',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the multiform dialog at its first step
        const {page, modal} = await setup(pw, request);

        // * Verify Step 1 dialog structure and fields
        await expect(modal.locator('#appsModalSubmit')).toContainText('Next Step');
        const body = modal.locator('.modal-body');
        await expect(body.getByText('First Name')).toBeVisible();
        await expect(body.locator('label', {hasText: /^Email/})).toBeVisible();
        await expect(body.locator('.form-group')).toHaveCount(2);

        await closeAppsModal(page);
    },
);

/**
 * @objective Verify a full Step 1 to Step 3 multiform workflow completes and posts the accumulated values.
 */
test(
    'MM-T2550B - Complete multiform workflow: Step 1 → Step 2 → Step 3',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, modal} = await setup(pw, request);

        // # Fill out and submit Step 1
        await submitStep1(modal, 'John', 'john.doe@example.com');

        // * Verify Step 2 replaced Step 1
        await expect(modal.locator('#appsModalLabel')).toContainText('Step 2 - Work Info');
        await expect(modal.locator('#appsModalSubmit')).toContainText('Next Step');
        const body = modal.locator('.modal-body');
        await expect(body.locator('label', {hasText: 'Department'})).toBeVisible();
        await expect(body.locator('label', {hasText: 'Experience Level'})).toBeVisible();
        await expect(body.getByText('First Name')).toHaveCount(0);

        // # Fill out Step 2
        await modal.locator('.form-group').filter({hasText: 'Department'}).locator('[id^="MultiInput_"]').click();
        await page.getByRole('option', {name: 'Engineering'}).click();

        // Compass Radio hides the native input, so force the check on the underlying control
        await modal.locator('input[type="radio"][value="senior"]').check({force: true});
        await modal.locator('#appsModalSubmit').click();

        // * Verify Step 3
        await expect(modal.locator('#appsModalLabel')).toContainText('Step 3 - Final Details');
        await expect(modal.locator('#appsModalSubmit')).toContainText('Complete Registration');
        await expect(body.getByText('Comments')).toBeVisible();
        await expect(body.getByText('Terms & Conditions')).toBeVisible();

        // # Fill out and submit the final step
        await modal.getByPlaceholder('Any additional comments...').fill('Multiform test completed successfully');
        await modal.locator('input[type="checkbox"]').check({force: true});
        await modal.locator('#appsModalSubmit').click();

        // * Verify the dialog closed and the completion message is posted
        await expect(modal).not.toBeVisible();
        const lastPost = channelsPage.centerView.postViews.last();
        await expect(lastPost).toContainText('Multistep completed successfully');
        await expect(lastPost).toContainText('Final step values');
    },
);

/**
 * @objective Verify submitting an empty Step 1 shows validation errors and stays on the step.
 */
test('MM-T2550C - Multiform step progression validation', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await setup(pw, request);

    // # Submit empty form
    await modal.locator('#appsModalSubmit').click();

    // * Verify validation errors appear and we stay on Step 1
    await expect(modal.locator('#appsModalLabel')).toContainText('Step 1 - Personal Info');
    await expect(modal.locator('.form-group').filter({hasText: 'First Name'}).locator('div.error-text')).toBeVisible();
    await expect(modal.locator('.form-group').filter({hasText: 'Email'}).locator('div.error-text')).toBeVisible();

    await closeAppsModal(page);
});

/**
 * @objective Verify cancelling at Step 1 and at Step 2 closes the dialog and reports the cancel.
 */
test('MM-T2550D - Multiform cancellation at different steps', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {channelsPage, modal, command} = await setup(pw, request);

    // # Cancel from Step 1
    await modal.locator('#appsModalCancel').click();

    // * Verify closed and cancel reported
    await expect(modal).not.toBeVisible();
    await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog cancelled');

    // # Start again and progress to Step 2
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    await expect(modal).toBeVisible();
    await submitStep1(modal, 'Jane', 'jane@test.com');
    await expect(modal.locator('#appsModalLabel')).toContainText('Step 2 - Work Info');

    // # Cancel from Step 2
    await modal.locator('#appsModalCancel').click();

    // * Verify closed and cancel reported
    await expect(modal).not.toBeVisible();
    await expect(channelsPage.centerView.postViews.last()).toContainText('Dialog cancelled');
});

/**
 * @objective Verify each multiform step shows only its own content.
 */
test('MM-T2550E - Multiform maintains step-specific content', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await setup(pw, request);
    const body = modal.locator('.modal-body');

    // * Step 1 specific elements
    await expect(body.getByText('First Name')).toBeVisible();
    await expect(body.locator('label', {hasText: /^Email/})).toBeVisible();

    // # Fill and submit Step 1
    await submitStep1(modal, 'Bob', 'bob@company.com');

    // * Step 2 has different content and Step 1 content is gone
    await expect(modal.locator('#appsModalLabel')).toContainText('Step 2 - Work Info');
    await expect(body.locator('label', {hasText: 'Department'})).toBeVisible();
    await expect(body.locator('label', {hasText: 'Experience Level'})).toBeVisible();
    await expect(body.getByText('First Name')).toHaveCount(0);
    await expect(body.locator('label', {hasText: /^Email/})).toHaveCount(0);

    await closeAppsModal(page);
});
