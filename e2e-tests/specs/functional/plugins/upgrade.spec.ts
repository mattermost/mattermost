// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    downloadPluginBundle,
    expect,
    expectPluginStatus,
    removePluginIfInstalled,
    test,
} from '@mattermost/playwright-lib';

import {demoPlugin, demoPluginOld} from './helpers';

test.describe('Plugin remains enabled when upgraded', () => {
    test.beforeEach(async ({pw}) => {
        const {adminClient} = await pw.initSetup();
        await removePluginIfInstalled(adminClient, demoPlugin.id);
    });

    test.afterEach(async ({pw}) => {
        // The demo plugin is shared with other specs, so put it back as found
        await pw.ensureDemoPlugin();
    });

    /**
     * @objective Verify uploading a newer version over an enabled plugin overwrites it and keeps it running.
     */
    test(
        'MM-T40 Plugin remains enabled when upgraded',
        {tag: ['@channels', '@system_console', '@plugins']},
        async ({pw}) => {
            test.setTimeout(10 * 60 * 1000);
            const {adminClient, adminUser} = await pw.initSetup();
            const oldBundle = await downloadPluginBundle(demoPluginOld);
            const newBundle = await downloadPluginBundle(demoPlugin);

            // # Set plugin settings, restoring them afterwards
            const config = await adminClient.getConfig();
            const restore = {
                ServiceSettings: {EnableGifPicker: config.ServiceSettings.EnableGifPicker},
                FileSettings: {EnablePublicLink: config.FileSettings.EnablePublicLink},
            };
            await adminClient.patchConfig({
                ServiceSettings: {EnableGifPicker: true},
                FileSettings: {EnablePublicLink: true},
            });

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page, pluginManagement} = systemConsolePage;
                await systemConsolePage.gotoPluginManagement();

                // # Upload the old demo plugin from the browser
                await pluginManagement.pluginFileInput.setInputFiles(oldBundle);

                // * The old demo plugin is installed and the upload is confirmed
                await expectPluginStatus(adminClient, demoPluginOld.id, {isInstalled: true});
                await expect(page.getByText(/Successfully uploaded plugin/)).toBeVisible();

                // # Enable the demo plugin
                await expect(page.getByText(/Installed Plugins/)).toBeVisible();
                const row = pluginManagement.pluginRow(demoPluginOld.id);
                await expect(row.locator('strong')).toHaveText('Demo Plugin');
                await row.getByText('Enable', {exact: true}).click();
                await expectPluginStatus(adminClient, demoPluginOld.id, {isActive: true});

                // * The older version of the demo plugin is listed
                await expect(row.getByTestId('plugin-metadata-id')).toHaveText(demoPluginOld.id);
                await expect(row.getByTestId('plugin-metadata-version')).toHaveText(`v${demoPluginOld.version}`);
                await expect(page.getByText('Click or drop plugin bundle to upload')).toBeVisible();

                // # Upload the newer version
                await pluginManagement.pluginFileInput.setInputFiles(newBundle);

                // # Review and confirm the overwrite of the plugin with the same id
                const review = page.getByTestId('plugin-upload-overwrite-review');
                await expect(review).toBeVisible();
                await expect(review.getByText('This upload upgrades the existing plugin.')).toBeVisible();

                // * The review shows the upgrade from the old version to the version in the new bundle's manifest, which
                // can differ from the release tag the bundle is downloaded from
                const upgrade = review.getByText(
                    new RegExp(`^v${demoPluginOld.version.replace(/\./g, '\\.')} \u2192 v\\d+\\.\\d+\\.\\d+`),
                );
                await expect(upgrade).toBeVisible();
                const newVersion = ((await upgrade.textContent()) ?? '').split('\u2192')[1].trim();
                expect(newVersion).not.toBe(`v${demoPluginOld.version}`);
                await page.locator('#confirmModalButton').click();

                // * The overwrite is confirmed (the message goes away on its own, so it is checked first). Its wording
                // depends on how the page compares the old and new versions, so only the outcome is matched.
                await expect(
                    page.getByText(/Successfully (upgraded|updated|replaced|downgraded) plugin/),
                ).toBeVisible();

                // * The latest demo plugin is uploaded and remains active after the overwrite
                await expectPluginStatus(adminClient, demoPlugin.id, {isActive: true});
                await expect(row.getByText('This plugin is running.')).toBeVisible({timeout: 120_000});
                await expect(row.getByTestId('plugin-metadata-version')).toHaveText(newVersion);
            } finally {
                await adminClient.patchConfig(restore);
            }
        },
    );

    /**
     * @objective Verify a plugin removed while enabled is reinstalled as installed but disabled.
     */
    test('MM-T39 Disable Plugin on Removal', {tag: ['@channels', '@system_console', '@plugins']}, async ({pw}) => {
        test.setTimeout(10 * 60 * 1000);
        const {adminClient, adminUser} = await pw.initSetup();
        const {id: pluginId, url: pluginUrl} = demoPlugin;

        // # Install the demo plugin, enable it and open Plugin Management
        await adminClient.installPluginFromUrl(pluginUrl, true);
        await adminClient.enablePlugin(pluginId);
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.gotoPluginManagement();
        const row = systemConsolePage.pluginManagement.pluginRow(pluginId);

        // * The plugin is active and running
        await expectPluginStatus(adminClient, pluginId, {isActive: true});
        await expect(row.getByText('This plugin is running.')).toBeVisible({timeout: 120_000});

        // # Remove the demo plugin
        await adminClient.removePlugin(pluginId);
        await expectPluginStatus(adminClient, pluginId, {isInstalled: false});
        await systemConsolePage.page.reload();

        // * The plugin is gone from the list
        await expect(row).toHaveCount(0);

        // # Install the demo plugin again
        await adminClient.installPluginFromUrl(pluginUrl, true);
        await expectPluginStatus(adminClient, pluginId, {isInstalled: true, isActive: false});
        await systemConsolePage.page.reload();

        // * The plugin is installed but disabled
        await expect(row.getByText('This plugin is not enabled.')).toBeVisible({timeout: 120_000});
    });
});
