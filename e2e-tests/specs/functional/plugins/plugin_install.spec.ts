// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {downloadPluginBundle, expect, removePluginIfInstalled, test} from '@mattermost/playwright-lib';

import {demoPlugin} from './helpers';

const longTimeout = 5 * 60 * 1000;

test.describe('Plugins Management', () => {
    test.beforeEach(async ({pw}) => {
        const {adminClient} = await pw.initSetup();
        await removePluginIfInstalled(adminClient, demoPlugin.id);
    });

    test.afterEach(async ({pw}) => {
        // The demo plugin is shared with other specs, so put it back as found
        await pw.ensureDemoPlugin();
    });

    /**
     * @objective Verify a plugin can be uploaded, enabled and disabled from Plugin Management with the right status text at each step.
     */
    test('MM-T2400 Plugins Management', {tag: ['@channels', '@system_console', '@plugins']}, async ({pw}) => {
        test.setTimeout(10 * 60 * 1000);
        const {adminUser} = await pw.initSetup();
        const bundlePath = await downloadPluginBundle(demoPlugin);
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {pluginManagement, pluginDetail} = systemConsolePage;

        // # Visit the plugin management page and upload the demo plugin
        await systemConsolePage.gotoPluginManagement();
        await pluginManagement.pluginFileInput.setInputFiles(bundlePath);

        // * The plugin is listed in its initial disabled state
        const row = pluginManagement.pluginRow(demoPlugin.id);
        await expect(row).toBeVisible({timeout: longTimeout});
        await expect(pluginManagement.rowAction(demoPlugin.id, 'Enable')).toBeVisible();
        await expect(pluginManagement.rowAction(demoPlugin.id, 'Remove')).toBeVisible();
        await expect(pluginManagement.notEnabledMessage(demoPlugin.id)).toBeVisible();

        // # Reload so the plugin's Settings link appears
        await systemConsolePage.reload();

        // * The disabled state shows Enable, Remove and Settings
        await expect(row).toBeVisible();
        await expect(pluginManagement.rowAction(demoPlugin.id, 'Enable')).toBeVisible();
        await expect(pluginManagement.rowAction(demoPlugin.id, 'Remove')).toBeVisible();
        await expect(pluginManagement.rowAction(demoPlugin.id, 'Settings')).toBeVisible();
        await expect(pluginManagement.notEnabledMessage(demoPlugin.id)).toBeVisible();

        // # Enable the plugin
        await pluginManagement.rowAction(demoPlugin.id, 'Enable').click();

        // * It goes through the starting state to running
        await expect(pluginManagement.runningMessage(demoPlugin.id)).toBeVisible({timeout: longTimeout});

        // # Open the plugin settings page
        await pluginManagement.rowAction(demoPlugin.id, 'Settings').click();

        // * The status is also shown on the plugin settings page
        await expect(pluginDetail.metadataPanel).toBeVisible();
        await expect(pluginDetail.runningStatus).toBeVisible();

        // # Return to Plugin Management and disable the plugin
        await systemConsolePage.gotoPluginManagement();
        await pluginManagement.rowAction(demoPlugin.id, 'Disable').click();

        // * The final state is disabled again
        await expect(pluginManagement.notEnabledMessage(demoPlugin.id)).toBeVisible({timeout: longTimeout});
        await expect(pluginManagement.rowAction(demoPlugin.id, 'Enable')).toBeVisible();
    });

    /**
     * @objective Verify a plugin can be disabled, re-enabled and uninstalled from its own settings page.
     */
    test(
        'MM-T5714 Enable, disable and uninstall a plugin from its settings page',
        {tag: ['@channels', '@system_console', '@plugins']},
        async ({pw}) => {
            const {adminClient, adminUser} = await pw.initSetup();
            await adminClient.installPluginFromUrl(demoPlugin.url, true);
            await adminClient.enablePlugin(demoPlugin.id);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {pluginDetail} = systemConsolePage;
            await systemConsolePage.gotoPluginDetail(demoPlugin.id);

            // * The enable toggle reflects the running state
            await expect(pluginDetail.metadataPanel).toBeVisible();
            const toggle = pluginDetail.enableToggle(demoPlugin.id);
            await expect(toggle).toHaveAttribute('aria-checked', 'true');
            await expect(toggle).toHaveAttribute('aria-label', 'Disable plugin');

            // # Disable the plugin from the settings page
            await pluginDetail.enableToggleLabel(demoPlugin.id).click();

            // * It disables in place, without needing Save
            await expect(pluginDetail.metadataStatus).toContainText('Not running');
            await expect(toggle).toHaveAttribute('aria-checked', 'false');
            await expect(toggle).toHaveAttribute('aria-label', 'Enable plugin');

            // # Re-enable the plugin from the settings page
            await pluginDetail.enableToggleLabel(demoPlugin.id).click();
            await expect(pluginDetail.metadataStatus).toContainText('Running');

            // # Uninstall the plugin from the settings page
            await pluginDetail.clickUninstall(demoPlugin.id);

            // * The confirmation dialog is shown
            await expect(pluginDetail.removePluginDialog).toBeVisible();
            await systemConsolePage.confirmModal.confirmButton.click();

            // * It redirects to Plugin Management and the plugin is gone
            await expect(systemConsolePage.page).toHaveURL(/\/admin_console\/plugins\/plugin_management/);
            await expect(systemConsolePage.pluginManagement.pluginRow(demoPlugin.id)).toHaveCount(0);
        },
    );

    /**
     * @objective Verify plugin enable/uninstall actions on the settings page are blocked while there are unsaved changes.
     */
    test(
        'MM-T5715 Blocks plugin actions on the settings page when there are unsaved changes',
        {tag: ['@channels', '@system_console', '@plugins']},
        async ({pw}) => {
            const {adminClient, adminUser} = await pw.initSetup();
            await adminClient.installPluginFromUrl(demoPlugin.url, true);
            await adminClient.enablePlugin(demoPlugin.id);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {pluginDetail} = systemConsolePage;
            await systemConsolePage.gotoPluginDetail(demoPlugin.id);

            // # Dirty a plugin setting without saving
            await pluginDetail.settingInput(demoPlugin.id, 'channelname').fill('a_new_channel_name');

            // # Attempt to disable the plugin while unsaved changes exist
            const toggle = pluginDetail.enableToggle(demoPlugin.id);
            await pluginDetail.enableToggleLabel(demoPlugin.id).click();

            // * The action is blocked with the expected warning and the plugin stays enabled
            await expect(pluginDetail.unsavedChangesWarning).toBeVisible();
            await expect(toggle).toHaveAttribute('aria-checked', 'true');

            // # Attempt to uninstall the plugin while unsaved changes exist
            await pluginDetail.clickUninstall(demoPlugin.id);

            // * The action is still blocked: no confirmation dialog, warning still shown
            await expect(pluginDetail.removePluginDialog).toHaveCount(0);
            await expect(pluginDetail.unsavedChangesWarning).toBeVisible();
        },
    );
});
