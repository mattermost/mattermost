// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

import {appsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';

async function setup(pw: Parameters<typeof setupDialogCommand>[0], request: Parameters<typeof setupDialogCommand>[1]) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'action_button_dialog',
        requestPath: '/dialog/action_button_request',
        description: 'Test for stacked dialogs via action_button elements',
        displayName: 'Action Button Dialog Test',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = appsModal(page);
    await expect(modal).toBeVisible();
    await expect(modal.locator('#appsModalLabel')).toContainText('Parent Dialog with Action Button');
    return {page, modal};
}

function waitForExecute(page: Page) {
    return page.waitForResponse(
        (r) => r.url().includes('/api/v4/actions/dialogs/execute') && r.request().method() === 'POST',
    );
}

/**
 * @objective Verify the parent dialog renders two distinct action buttons plus the standard footer buttons.
 */
test(
    'MM-T2560A - Parent dialog renders two distinct action_button elements',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the parent dialog with action buttons
        const {modal} = await setup(pw, request);

        // * Verify the text field and both action buttons render
        const body = modal.locator('.modal-body');
        await expect(body.getByText('Your Name')).toBeVisible();
        await expect(body.getByRole('button', {name: 'Open Details'})).toBeVisible();
        await expect(body.getByRole('button', {name: 'Open Summary'})).toBeVisible();

        // * Verify the standard submit and cancel buttons are present
        await expect(modal.locator('#appsModalSubmit')).toBeVisible();
        await expect(modal.locator('#appsModalCancel')).toBeVisible();
    },
);

/**
 * @objective Verify "Open Details" stacks a child dialog that reflects the Details source.
 */
test(
    'MM-T2560B - Open Details button stacks a child dialog that reflects the Details source',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, modal} = await setup(pw, request);

        // # Click the "Open Details" action button
        const execute = waitForExecute(page);
        await modal.getByRole('button', {name: 'Open Details'}).click();
        expect((await execute).status()).toBe(200);

        // * The child dialog reflects where it was pressed
        await expect(page.locator('[id="appsModalLabel"]').filter({hasText: 'Details Dialog'})).toBeVisible();
        await expect(page.getByText('This child dialog was opened from the "Details" action button.')).toBeVisible();

        // * The child stacks on top while the parent stays open
        await expect(page.locator('.apps-form-modal')).toHaveCount(2);
        await expect(page.locator('.apps-form-modal .modal-title').filter({hasText: 'Summary Dialog'})).toHaveCount(0);
        await expect(
            page.locator('.apps-form-modal .modal-title').filter({hasText: 'Parent Dialog with Action Button'}),
        ).toHaveCount(1);
    },
);

/**
 * @objective Verify "Open Summary" stacks a child dialog that reflects the Summary source.
 */
test(
    'MM-T2560C - Open Summary button stacks a child dialog that reflects the Summary source',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, modal} = await setup(pw, request);

        // # Click the "Open Summary" action button
        const execute = waitForExecute(page);
        await modal.getByRole('button', {name: 'Open Summary'}).click();
        expect((await execute).status()).toBe(200);

        // * The child dialog reflects the Summary source
        await expect(page.locator('[id="appsModalLabel"]').filter({hasText: 'Summary Dialog'})).toBeVisible();
        await expect(page.getByText('This child dialog was opened from the "Summary" action button.')).toBeVisible();

        // * The child stacks on top while the parent stays open
        await expect(page.locator('.apps-form-modal')).toHaveCount(2);
        await expect(page.locator('.apps-form-modal .modal-title').filter({hasText: 'Details Dialog'})).toHaveCount(0);
        await expect(
            page.locator('.apps-form-modal .modal-title').filter({hasText: 'Parent Dialog with Action Button'}),
        ).toHaveCount(1);
    },
);

/**
 * @objective Verify submitting the child dialog dismisses it and returns to the parent dialog.
 */
test(
    'MM-T2560D - Submitting the child dialog returns to the parent dialog',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, modal} = await setup(pw, request);

        // # Click an action button
        const execute = waitForExecute(page);
        await modal.getByRole('button', {name: 'Open Details'}).click();
        expect((await execute).status()).toBe(200);

        // * Both dialogs are stacked
        const childTitle = page.locator('[id="appsModalLabel"]').filter({hasText: 'Details Dialog'});
        await expect(childTitle).toBeVisible();
        await expect(page.locator('.apps-form-modal')).toHaveCount(2);

        // # Submit the child dialog
        await page.locator('.apps-form-modal').filter({has: childTitle}).locator('#appsModalSubmit').click();

        // * The child dialog is dismissed and only the parent remains
        await expect(page.locator('.apps-form-modal')).toHaveCount(1);
        await expect(page.locator('#appsModalLabel')).toContainText('Parent Dialog with Action Button');
    },
);
