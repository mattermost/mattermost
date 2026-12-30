// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createSysadmin} from './bot_list_helpers';

/**
 * @objective Verify a bot disabled because its owner was deactivated stays disabled after the owner is re-activated.
 */
test('MM-T1861 Bots do not re-enable if the owner is re-activated', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();

    // # Disable bots when their owner is deactivated
    const originalSetting = (await adminClient.getConfig()).ServiceSettings.DisableBotsWhenOwnerIsDeactivated;
    await adminClient.patchConfig({ServiceSettings: {DisableBotsWhenOwnerIsDeactivated: true}});

    try {
        // # Create another admin who owns a new bot
        const {sysadmin, client: sysadminClient} = await createSysadmin(pw, adminClient);
        const bot = await sysadminClient.createBot({
            username: `stay-enabled-bot-${pw.random.id()}`,
            display_name: `Stay Enabled ${pw.random.id()}`,
        });

        // # Deactivate the new admin
        await adminClient.updateUserActive(sysadmin.id, false);

        // # Open the bot list as the main admin and search for the bot
        const {integrationsPage} = await pw.testBrowser.login(adminUser);
        await integrationsPage.gotoSection(team.name, 'botAccounts');
        await integrationsPage.list.search(bot.username);

        // * Verify the bot is disabled since its owner is deactivated
        await expect(integrationsPage.bots.disabledSection).toBeVisible();

        // # Re-activate the new admin and reload the bot list
        await adminClient.updateUserActive(sysadmin.id, true);
        await integrationsPage.gotoSection(team.name, 'botAccounts');
        await integrationsPage.list.search(bot.username);

        // * Verify the bot is still disabled even though its owner is active again
        await expect(integrationsPage.bots.disabledSection).toBeVisible();
    } finally {
        await adminClient.patchConfig({ServiceSettings: {DisableBotsWhenOwnerIsDeactivated: originalSetting}});
    }
});
