// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {downloadPluginBundle, duration, expect, removePluginIfInstalled, test} from '@mattermost/playwright-lib';

import {gitlabPlugin} from './helpers';

/**
 * @objective Verify a plugin that fails to start can be disabled from Plugin Management.
 */
test(
    'MM-T2391 If plugins fail to start, they can be disabled',
    {tag: ['@channels', '@system_console', '@plugins']},
    async ({pw}) => {
        test.setTimeout(10 * 60 * 1000);
        const {adminClient, adminUser} = await pw.initSetup();
        await removePluginIfInstalled(adminClient, gitlabPlugin.id);
        const bundlePath = await downloadPluginBundle(gitlabPlugin);

        try {
            // # Visit plugin management in the system console
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoPluginManagement();

            // # Upload the GitLab plugin
            const {pluginManagement} = systemConsolePage;
            await pluginManagement.pluginFileInput.setInputFiles(bundlePath);
            await expect(pluginManagement.pluginRow(gitlabPlugin.id)).toBeVisible({timeout: 5 * 60 * 1000});

            // * The GitLab plugin title is shown
            await expect(pluginManagement.rowTitle(gitlabPlugin.id)).toHaveText('GitLab');

            // # Enable the plugin, which fails to start without an oauth client id
            await pluginManagement.rowAction(gitlabPlugin.id, 'Enable').click();

            // * The failure and its reason are shown
            await expect(pluginManagement.failedToStartMessage(gitlabPlugin.id)).toBeVisible({
                timeout: duration.one_min,
            });
            await expect(
                pluginManagement.rowMessage(gitlabPlugin.id, 'must have a GitLab oauth client id'),
            ).toBeVisible();

            // # Disable the plugin
            await pluginManagement.disablePlugin(gitlabPlugin.id);

            // * The plugin is shown as not enabled
            await expect(pluginManagement.notEnabledMessage(gitlabPlugin.id)).toBeVisible();
        } finally {
            await removePluginIfInstalled(adminClient, gitlabPlugin.id);
        }
    },
);
