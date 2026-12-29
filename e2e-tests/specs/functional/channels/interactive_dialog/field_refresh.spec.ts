// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {appsModal, closeAppsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {pickDialogSelectOption, waitForDialogSubmitApi} from './dialog_network';

async function openFieldRefreshDialog(pw: PlaywrightExtended, request: APIRequestContext) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'field_refresh_dialog',
        requestPath: '/dialog/field-refresh',
        description: 'Test for field refresh functionality',
        displayName: 'Field Refresh Dialog Test',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    await expect(appsModal(page)).toBeVisible();
    return {channelsPage, page, modal: appsModal(page)};
}

/**
 * @objective Verify changing a refresh-enabled field changes the form content within the same modal
 */
test(
    'MM-T2540A - Field refresh changes form content within same modal',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, modal} = await openFieldRefreshDialog(pw, request);

        // * Verify initial state
        await expect(modal.locator('#appsModalLabel')).toContainText('Field Refresh Demo');
        const body = modal.locator('.modal-body');
        await expect(body.locator('label', {hasText: 'Project Name'})).toBeVisible();
        await expect(body.locator('label', {hasText: 'Project Type'})).toBeVisible();
        await expect(body.locator('.form-group')).toHaveCount(2);

        // # Enter project name first
        const nameInput = modal.getByPlaceholder('Enter project name');
        await nameInput.fill('Web App Project');

        // # Trigger field refresh by changing project type
        const refreshed = waitForDialogSubmitApi(page);
        await pickDialogSelectOption(page, 'Project Type', 'Web Application');
        await refreshed;

        // * The title stays the same (refresh, not submission)
        await expect(modal.locator('#appsModalLabel')).toContainText('Field Refresh Demo');

        // * Basic fields are still visible, name preserved, selection made
        await expect(body.locator('label', {hasText: 'Project Name'})).toBeVisible();
        await expect(body.locator('label', {hasText: 'Project Type'})).toBeVisible();
        await expect(nameInput).toHaveValue('Web App Project');
        await expect(modal.locator('.react-select__single-value')).toContainText('Web Application');

        // * A framework field appears for web application
        await expect(body.locator('label', {hasText: 'Framework'})).toBeVisible();
        await expect(body.locator('.form-group')).toHaveCount(3);

        await closeAppsModal(page);
    },
);

/**
 * @objective Verify field values are preserved across a refresh and the form then submits successfully
 */
test(
    'MM-T2540B - Field values preserved during refresh and form submits successfully',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, modal} = await openFieldRefreshDialog(pw, request);

        // # Fill in initial values
        const nameInput = modal.getByPlaceholder('Enter project name');
        await nameInput.fill('My Test Project');

        // # Trigger refresh by selecting project type
        const refreshed = waitForDialogSubmitApi(page);
        await pickDialogSelectOption(page, 'Project Type', 'Mobile App');
        await refreshed;

        // * Project name and type selection are preserved, and the platform field appeared
        await expect(nameInput).toHaveValue('My Test Project');
        await expect(modal.locator('.react-select__single-value')).toContainText('Mobile App');
        await expect(modal.locator('label', {hasText: 'Platform'})).toBeVisible();

        // # Fill in the platform field and submit
        await pickDialogSelectOption(page, 'Platform', 'React Native');
        await modal.locator('.modal-footer').getByRole('button', {name: 'Submit'}).click();

        // * Verify the form was submitted successfully with preserved values
        const lastPost = (await channelsPage.getLastPost()).container;
        await expect(lastPost).toContainText('Field refresh dialog submitted successfully!');
        await expect(lastPost).toContainText('My Test Project');
        await expect(lastPost).toContainText('mobile');
        await expect(lastPost).toContainText('react-native');
    },
);

/**
 * @objective Verify multiple consecutive refresh cycles keep the basic fields and show type-specific fields
 */
test('MM-T2540C - Multiple refresh cycles work correctly', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await openFieldRefreshDialog(pw, request);

    // # Enter project name first
    const nameInput = modal.getByPlaceholder('Enter project name');
    await nameInput.fill('Multi-Test Project');

    const cycles = [
        {type: 'Web Application', field: 'Framework'},
        {type: 'Mobile App', field: 'Platform'},
        {type: 'API Service', field: 'Language'},
        {type: 'Web Application', field: 'Framework'},
    ];

    for (const {type, field} of cycles) {
        // # Select a different project type
        const refreshed = waitForDialogSubmitApi(page);
        await pickDialogSelectOption(page, 'Project Type', type);
        await refreshed;

        // * Basic fields are always present and the name is preserved
        await expect(modal.locator('label', {hasText: 'Project Name'})).toBeVisible();
        await expect(modal.locator('label', {hasText: 'Project Type'})).toBeVisible();
        await expect(nameInput).toHaveValue('Multi-Test Project');
        await expect(modal.locator('.react-select__single-value')).toContainText(type);

        // * Project-specific field appears dynamically
        await expect(modal.locator('label', {hasText: field})).toBeVisible();
        await expect(modal.locator('.modal-body .form-group')).toHaveCount(3);
    }

    await closeAppsModal(page);
});
