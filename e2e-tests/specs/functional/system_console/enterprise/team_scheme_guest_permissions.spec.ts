// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';

import {expectPermission, setPermission} from './scheme_helpers';

const PERMISSIONS = [
    'create_private_channel',
    'edit_post',
    'delete_post',
    'reactions',
    'use_channel_mentions',
    'use_group_mentions',
];

const buttonId = (permission: string) => `guests-guest_${permission}-checkbox`;

let restoreConfig: (() => Promise<void>) | undefined;

test.afterEach(async () => {
    await restoreConfig?.();
    restoreConfig = undefined;
});

/**
 * @objective Verify all guest permissions of a team override scheme can be enabled and disabled and the state persists.
 *
 * @precondition
 * Server has an enterprise license
 */
test('MM- - Enable and Disable all guest permission', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensurePhase2MigrationCompleted();

    const {adminClient, adminUser} = await pw.initSetup();
    const {page} = await pw.testBrowser.login(adminUser!);

    // # The Guests permissions block is only listed when guest accounts are enabled
    restoreConfig = await patchConfigWithRestore(adminClient, {GuestAccountsSettings: {Enable: true}});

    // # Go to the new team override scheme page and give it a unique name
    await page.goto('/admin_console/user_management/permissions/team_override_scheme');
    const schemeName = `TestScheme-${pw.random.id()}`;
    await page.locator('#scheme-name').fill(schemeName);

    // # Check all the guest permissions
    for (const permission of PERMISSIONS) {
        await setPermission(page, buttonId(permission), true);
    }

    // # Save the scheme
    await page.locator('#saveSetting').click();
    await expect(page).toHaveURL(/\/admin_console\/user_management\/permissions$/);

    // # Reopen the team scheme
    const summary = page.getByTestId('permissions-scheme-summary').filter({hasText: schemeName});
    await summary.getByTestId(`${schemeName}-edit`).click();

    // * All checkboxes are checked
    for (const permission of PERMISSIONS) {
        await expectPermission(page, buttonId(permission), true);
    }

    // # Uncheck all the guest permissions and save
    for (const permission of PERMISSIONS) {
        await setPermission(page, buttonId(permission), false);
    }
    await page.locator('#saveSetting').click();
    await expect(page).toHaveURL(/\/admin_console\/user_management\/permissions$/);

    // # Reopen the team scheme
    await page.getByTestId(`${schemeName}-edit`).click();

    // * All checkboxes are unchecked
    for (const permission of PERMISSIONS) {
        await expectPermission(page, buttonId(permission), false);
    }

    // # Cancel and clean up by deleting the scheme
    await page.getByTestId('permission-scheme-cancel-button').click();
    await page.getByTestId(`${schemeName}-delete`).click();
    await page.locator('#confirmModalButton').click();
    await expect(page.getByTestId('permissions-scheme-summary').filter({hasText: schemeName})).toHaveCount(0);
});
