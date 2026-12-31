// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';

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

    const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
    await systemConsolePage.permissionsSchemes.goto();

    return {systemConsolePage};
}

async function expectBookmarkPermissionsCheckedForAllUsers(systemConsolePage: SystemConsolePage) {
    for (const id of bookmarkPermissionIds) {
        await expect(systemConsolePage.permissionsSchemes.permission(id)).toBeVisible();
        await expect(systemConsolePage.permissionsSchemes.permission(id)).toHaveClass(/checked/);
    }
}

/**
 * @objective Verify the channel bookmark management permissions are visible and enabled for all users in the system scheme.
 */
test(
    'Channel Bookmarks permissions should be visible and set in the system scheme',
    {tag: '@permissions'},
    async ({pw}) => {
        const {systemConsolePage} = await setup(pw);

        // # Edit the System Scheme
        await systemConsolePage.permissionsSchemes.systemSchemeLink.click();

        // * The manage bookmarks permissions are visible and set
        await expectBookmarkPermissionsCheckedForAllUsers(systemConsolePage);
    },
);

/**
 * @objective Verify the channel bookmark management permissions are visible and enabled for all users in a new team override scheme.
 */
test(
    'Channel Bookmarks permissions should be visible and set in a custom scheme',
    {tag: '@permissions'},
    async ({pw}) => {
        const {systemConsolePage} = await setup(pw);
        const schemeName = `custom test scheme ${pw.random.id()}`;

        // # Create a new team override scheme
        await systemConsolePage.permissionsSchemes.startTeamOverrideScheme(schemeName, 'description');
        await systemConsolePage.permissionsSchemes.saveScheme();

        // # Edit the new scheme
        await systemConsolePage.permissionsSchemes.editSchemeLink(schemeName).click();

        // * The manage bookmarks permissions are visible and set
        await expectBookmarkPermissionsCheckedForAllUsers(systemConsolePage);
    },
);
