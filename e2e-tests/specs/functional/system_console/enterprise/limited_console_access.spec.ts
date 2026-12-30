// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {patchConfigWithRestore, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {verifyConsoleSectionsForRole} from './limited_console_access_helpers';
import type {SystemRole} from './limited_console_access_helpers';

// Walking every console section is slow.
test.describe.configure({timeout: 5 * 60 * 1000});

async function verifyRole(pw: PlaywrightExtended, role: SystemRole) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, user} = await pw.initSetup();

    // # Make the user a system role holder
    await adminClient.updateUserRoles(user.id, `system_user ${role}`);

    // # Enable metrics, since its settings are only editable while metrics are on
    const restoreConfig = await patchConfigWithRestore(adminClient, {MetricsSettings: {Enable: true}});

    try {
        // # Log in as the new user and open the System Console
        const {systemConsolePage} = await pw.testBrowser.login(user);

        // * Verify the role permissions match the expected access for every console section
        await verifyConsoleSectionsForRole(systemConsolePage, role, adminClient);
    } finally {
        await restoreConfig();
    }
}

/**
 * @objective Verify a System User Manager only sees and can edit the console sections allowed for that role.
 */
test('MM-T3387 Verify the Admin Role - System User Manager', {tag: '@system_console'}, async ({pw}) => {
    // # Assign the system role to a user, log in as that user and open the System Console
    // * Verify the role permissions match the expected access for every console section
    await verifyRole(pw, 'system_user_manager');
});

/**
 * @objective Verify a System Manager only sees and can edit the console sections allowed for that role (self-hosted only).
 */
test('MM-T3386 Verify the Admin Role - System Manager', {tag: '@system_console'}, async ({pw}) => {
    // # Assign the system role to a user, log in as that user and open the System Console
    // * Verify the role permissions match the expected access for every console section
    await verifyRole(pw, 'system_manager');
});

/**
 * @objective Verify a System Read Only Admin sees the allowed console sections with read-only inputs (self-hosted only).
 */
test('MM-T3388 Verify the Admin Role - System Read Only Admin', {tag: '@system_console'}, async ({pw}) => {
    // # Assign the system role to a user, log in as that user and open the System Console
    // * Verify the role permissions match the expected access for every console section
    await verifyRole(pw, 'system_read_only_admin');
});
