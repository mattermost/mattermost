// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';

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
    const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
    const {permissionsSchemes} = systemConsolePage;

    // # The Guests permissions block is only listed when guest accounts are enabled
    restoreConfig = await patchConfigWithRestore(adminClient, {GuestAccountsSettings: {Enable: true}});

    // # Go to the new team override scheme page and give it a unique name
    await permissionsSchemes.gotoNewTeamOverrideScheme();
    const schemeName = `TestScheme-${pw.random.id()}`;
    await permissionsSchemes.schemeNameInput.fill(schemeName);

    // # Check all the guest permissions
    for (const permission of PERMISSIONS) {
        await permissionsSchemes.checkboxes.setPermission(buttonId(permission), true);
    }

    // # Save the scheme
    await permissionsSchemes.saveScheme();
    await permissionsSchemes.toBeOnOverview();

    // # Reopen the team scheme
    await permissionsSchemes.editSchemeLink(schemeName).click();

    // * All checkboxes are checked
    for (const permission of PERMISSIONS) {
        await permissionsSchemes.checkboxes.expectPermission(buttonId(permission), true);
    }

    // # Uncheck all the guest permissions and save
    for (const permission of PERMISSIONS) {
        await permissionsSchemes.checkboxes.setPermission(buttonId(permission), false);
    }
    await permissionsSchemes.saveScheme();
    await permissionsSchemes.toBeOnOverview();

    // # Reopen the team scheme
    await permissionsSchemes.editSchemeLink(schemeName).click();

    // * All checkboxes are unchecked
    for (const permission of PERMISSIONS) {
        await permissionsSchemes.checkboxes.expectPermission(buttonId(permission), false);
    }

    // # Cancel and clean up by deleting the scheme
    await permissionsSchemes.cancelSchemeButton.click();
    await permissionsSchemes.deleteSchemeLink(schemeName).click();
    await permissionsSchemes.confirmModal.confirmButton.click();
    await expect(permissionsSchemes.schemeSummary(schemeName)).toHaveCount(0);
});
