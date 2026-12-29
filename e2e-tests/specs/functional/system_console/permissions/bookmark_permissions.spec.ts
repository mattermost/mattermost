// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const bookmarkPermissionIds = [
    'all_users-public_channel-manage_public_channel_bookmarks-checkbox',
    'all_users-private_channel-manage_private_channel_bookmarks-checkbox',
];

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensurePhase2MigrationCompleted();

    const {adminUser, adminClient} = await pw.initSetup();

    // # Remove existing team override schemes
    const schemes = await adminClient.getSchemes('team');
    for (const scheme of schemes) {
        await adminClient.deleteScheme(scheme.id);
    }

    const {page} = await pw.testBrowser.login(adminUser!);
    await page.goto('/admin_console/user_management/permissions');

    return {page};
}

async function expectBookmarkPermissionsCheckedForAllUsers(page: Page) {
    for (const id of bookmarkPermissionIds) {
        await expect(page.getByTestId(id)).toBeVisible();
        await expect(page.getByTestId(id)).toHaveClass(/checked/);
    }
}

/**
 * @objective Verify the channel bookmark management permissions are visible and enabled for all users in the system scheme.
 */
test(
    'Channel Bookmarks permissions should be visible and set in the system scheme',
    {tag: '@permissions'},
    async ({pw}) => {
        const {page} = await setup(pw);

        // # Edit the System Scheme
        await page.getByTestId('systemScheme-link').click();

        // * The manage bookmarks permissions are visible and set
        await expectBookmarkPermissionsCheckedForAllUsers(page);
    },
);

/**
 * @objective Verify the channel bookmark management permissions are visible and enabled for all users in a new team override scheme.
 */
test(
    'Channel Bookmarks permissions should be visible and set in a custom scheme',
    {tag: '@permissions'},
    async ({pw}) => {
        const {page} = await setup(pw);
        const schemeName = `custom test scheme ${pw.random.id()}`;

        // # Create a new team override scheme
        await page.getByTestId('team-override-schemes-link').click();
        await page.locator('#scheme-name').fill(schemeName);
        await page.locator('#scheme-description').fill('description');
        await page.locator('#saveSetting').click();

        // # Edit the new scheme
        await page.getByTestId(`${schemeName}-edit`).click();

        // * The manage bookmarks permissions are visible and set
        await expectBookmarkPermissionsCheckedForAllUsers(page);
    },
);
