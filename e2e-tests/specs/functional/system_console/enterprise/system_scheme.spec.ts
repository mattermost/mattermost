// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, patchConfigWithRestore} from '@mattermost/playwright-lib';
import type {RestoreConfig} from '@mattermost/playwright-lib';

test.describe('System Scheme', () => {
    let restoreConfig: RestoreConfig | undefined;

    test.beforeEach(async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        await pw.ensurePhase2MigrationCompleted();

        // # Enable guest accounts, since the guest permission rows only render when they are on
        const {adminClient} = await pw.getAdminClient();
        restoreConfig = await patchConfigWithRestore(adminClient, {GuestAccountsSettings: {Enable: true}});
    });

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    /**
     * @objective Verify permission changes in the system scheme are inherited by a new team override scheme.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        'MM-T2862 Default permissions set inherited from system scheme',
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            const {adminUser} = await pw.initSetup();
            const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
            const {permissionsSchemes} = systemConsolePage;
            await permissionsSchemes.goto();

            // # Open the system scheme
            await permissionsSchemes.openSystemScheme();

            // # Make a few scheme changes
            const publicChannel = permissionsSchemes.permission(
                'all_users-public_channel-create_public_channel-checkbox',
            );
            const privateChannel = permissionsSchemes.permission(
                'all_users-private_channel-create_private_channel-checkbox',
            );
            const inviteGuest = permissionsSchemes.permission('all_users-teams-invite_guest-checkbox');
            await expect(publicChannel).toHaveClass(/checked/);
            await publicChannel.click();
            await expect(privateChannel).toHaveClass(/checked/);
            await privateChannel.click();
            await expect(inviteGuest).not.toHaveClass(/checked/);
            await inviteGuest.click();

            // # Save the scheme
            await permissionsSchemes.saveScheme();
            await expect(permissionsSchemes.saveSchemeButton).toBeDisabled();

            // # Go back to the permission schemes page and start a new team override scheme
            await permissionsSchemes.goto();
            await permissionsSchemes.openNewTeamOverrideScheme();

            // * The modified settings are reflected in the new scheme
            await expect(
                permissionsSchemes.permission('all_users-public_channel-create_public_channel-checkbox'),
            ).not.toHaveClass(/checked/);
            await expect(
                permissionsSchemes.permission('all_users-private_channel-create_private_channel-checkbox'),
            ).not.toHaveClass(/checked/);
            await expect(permissionsSchemes.permission('all_users-teams_team_scope-invite_guest-checkbox')).toHaveClass(
                /checked/,
            );
        },
    );

    /**
     * @objective Verify resetting the system scheme to defaults reverts permissions to their default values.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        'MM-T2863 Reset system scheme defaults will revert permissions to defaults',
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            const {adminUser} = await pw.initSetup();
            const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
            const {permissionsSchemes} = systemConsolePage;
            await permissionsSchemes.goto();

            const guestPrivate = permissionsSchemes.permission('guests-guest_create_private_channel-checkbox');
            const publicChannel = permissionsSchemes.permission(
                'all_users-public_channel-create_public_channel-checkbox',
            );
            const privateChannel = permissionsSchemes.permission(
                'all_users-private_channel-create_private_channel-checkbox',
            );
            const saveButton = permissionsSchemes.saveSchemeButton;

            // # Open the system scheme and reset it to defaults
            await permissionsSchemes.openSystemScheme();
            await permissionsSchemes.resetToDefaults();

            // # Make a few changes to the scheme
            await expect(guestPrivate).not.toHaveClass(/checked/);
            await guestPrivate.click();
            await expect(publicChannel).toHaveClass(/checked/);
            await publicChannel.click();
            await expect(privateChannel).toHaveClass(/checked/);
            await privateChannel.click();

            // # Save the changes
            await saveButton.click();
            await expect(saveButton).toBeDisabled();

            // # Go back and reopen the system scheme
            await permissionsSchemes.goto();
            await permissionsSchemes.openSystemScheme();

            // * The previous changes were saved
            await expect(guestPrivate).toHaveClass(/checked/);
            await expect(publicChannel).not.toHaveClass(/checked/);
            await expect(privateChannel).not.toHaveClass(/checked/);

            // # Reset to defaults again and save
            await permissionsSchemes.resetToDefaults();
            await saveButton.click();
            await expect(saveButton).toBeDisabled();

            // # Reload the page
            await systemConsolePage.reload();

            // * The settings are back to defaults
            await expect(guestPrivate).not.toHaveClass(/checked/);
            await expect(publicChannel).toHaveClass(/checked/);
            await expect(privateChannel).toHaveClass(/checked/);
        },
    );
});
