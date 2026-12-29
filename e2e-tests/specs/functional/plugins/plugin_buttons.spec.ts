// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {demoPluginId, expect, removePluginIfInstalled, test} from '@mattermost/playwright-lib';

import {testPlugin} from './helpers';

/**
 * @objective Verify that more than 15 plugin channel header buttons collapse into a single dropdown icon
 * and expand again once the count drops back to 15.
 */
test(
    'MM-T1649 Greater than 15 plugin buttons collapse to one icon in top nav',
    {tag: ['@channels', '@plugins']},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        await pw.ensureDemoPlugin({activate: false});
        const maxPluginHeaderCount = 15;

        // # Turn the App Bar off: while it is on, plugin buttons are shown there and not in the channel header
        const {ExperimentalSettings} = await adminClient.getConfig();
        await adminClient.patchConfig({ExperimentalSettings: {DisableAppBar: true}});

        // # Switch off every other running plugin: their channel header buttons count towards the limit of 15
        const runningPluginIds: string[] = [];
        for (const {plugin_id: pluginId} of await adminClient.getPluginStatuses()) {
            if (pluginId !== testPlugin.id && (await pw.isPluginActive(adminClient, pluginId))) {
                runningPluginIds.push(pluginId);
                await adminClient.disablePlugin(pluginId);
            }
        }

        try {
            // # Start with the demo plugin disabled so it can be the 16th channel header button
            await adminClient.disablePlugin(demoPluginId);
            await removePluginIfInstalled(adminClient, testPlugin.id);

            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            const headerIcons = page.locator('.channel-header__icon');
            const baseline = await headerIcons.count();

            // # Install and enable the test plugin, which adds 15 channel header icons
            await adminClient.installPluginFromUrl(testPlugin.url, true);
            await adminClient.enablePlugin(testPlugin.id);
            await expect(headerIcons).toHaveCount(baseline + maxPluginHeaderCount);
            const icons = baseline + maxPluginHeaderCount;

            // # Enable the demo plugin with one additional channel header icon
            await adminClient.enablePlugin(demoPluginId);

            // * The header icons collapse and the count is reduced by 14
            await expect(headerIcons).toHaveCount(icons - (maxPluginHeaderCount - 1));

            // * The plugin count is 16 (15 from the test plugin and 1 from the demo plugin)
            await expect(page.locator('#pluginCount')).toHaveText(String(maxPluginHeaderCount + 1));

            // # Click the collapsed plugin channel header button
            await page.locator('#pluginChannelHeaderButtonDropdown').click();

            // * The dropdown menu exists
            await expect(page.locator('ul.dropdown-menu.channel-header_plugin-dropdown')).toBeVisible();
            await page.keyboard.press('Escape');

            // # Disable the demo plugin
            await adminClient.disablePlugin(demoPluginId);

            // * The plugin icons expand to show individually instead of being collapsed
            await expect(headerIcons).toHaveCount(icons);
        } finally {
            await adminClient.patchConfig({ExperimentalSettings: {DisableAppBar: ExperimentalSettings.DisableAppBar}});
            await removePluginIfInstalled(adminClient, testPlugin.id);
            for (const pluginId of runningPluginIds) {
                await adminClient.enablePlugin(pluginId);
            }
            await pw.ensureDemoPlugin();
        }
    },
);
