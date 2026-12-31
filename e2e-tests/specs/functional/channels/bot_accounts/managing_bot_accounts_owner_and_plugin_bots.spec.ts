// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {readFileSync} from 'node:fs';

import {
    downloadPluginBundle,
    expect,
    expectPluginStatus,
    patchConfigWithRestore,
    removePluginIfInstalled,
    test,
} from '@mattermost/playwright-lib';

const matterpollPlugin = {
    id: 'com.github.matterpoll.matterpoll',
    url: 'https://github.com/matterpoll/matterpoll/releases/download/v1.8.0/com.github.matterpoll.matterpoll-1.8.0.tar.gz',
    filename: 'com.github.matterpoll.matterpoll-1.8.0.tar.gz',
};

/**
 * @objective Verify a bot stays active when its owner is deactivated and DisableBotsWhenOwnerIsDeactivated is false.
 */
test('MM-T1859 Bot is kept active when owner is disabled', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();

    // # Disable "disable bots when owner is deactivated"
    const patched = await adminClient.patchConfig({ServiceSettings: {DisableBotsWhenOwnerIsDeactivated: false}});
    try {
        // # Create another admin account and a bot owned by that admin
        const otherAdmin = await pw.createNewUserProfile(adminClient, {prefix: 'sysadmin'});
        await adminClient.updateUserRoles(otherAdmin.id, 'system_user system_admin');
        const {client: otherAdminClient} = await pw.makeClient(
            {username: otherAdmin.username, password: otherAdmin.password},
            {useCache: false},
        );
        const botSuffix = pw.random.id();
        const botDisplayName = `stay-enabled-bot ${botSuffix}`;
        const bot = await otherAdminClient.createBot({
            username: `stay-enabled-bot-${botSuffix}`.toLowerCase(),
            display_name: botDisplayName,
        });

        // # Deactivate the other admin
        await adminClient.updateUserActive(otherAdmin.id, false);

        // # Open the bot list as the main admin and search for the bot
        const {channelsPage, integrationsPage} = await pw.testBrowser.login(adminUser);
        await integrationsPage.gotoSection(team.name, 'botAccounts');
        await integrationsPage.list.search(botDisplayName);

        // * Verify the bot is still active even though its owner is disabled
        await expect(integrationsPage.list.text(`${botDisplayName} (@${bot.username})`)).toBeVisible();
        await expect(integrationsPage.bots.disabledSection).toHaveCount(0);

        // # Open the admin's own DM channel
        await channelsPage.gotoMessage(team.name, `@${adminUser.username}`);

        // * Verify the system message about the deactivated owner
        const lastMessage = channelsPage.centerView.lastPostMessageText;
        await expect(lastMessage).toContainText(
            `${otherAdmin.username} was deactivated. They managed the following bot account which`,
        );
        await expect(lastMessage).toContainText(bot.username);
    } finally {
        await patched.restore();
    }
});

/**
 * @objective Verify a plugin managed bot (Matterpoll) can be created when Enable Bot Account Creation is false.
 *
 * @precondition
 * The test runner must be able to download the Matterpoll plugin bundle, and the server must allow plugin uploads.
 */
test(
    'MM-T1853 Bots managed plugins can be created when Enable Bot Account Creation is set to false',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        test.skip(
            !(await adminClient.getConfig()).PluginSettings.EnableUploads,
            'Plugin uploads are disabled on this server',
        );

        const restore = await patchConfigWithRestore(adminClient, {
            PluginSettings: {Enable: true},
            ServiceSettings: {EnableBotAccountCreation: false},
        });
        try {
            // # Upload and enable the Matterpoll plugin
            await removePluginIfInstalled(adminClient, matterpollPlugin.id);
            const bundlePath = await downloadPluginBundle(matterpollPlugin);
            await adminClient.uploadPlugin(new File([readFileSync(bundlePath)], matterpollPlugin.filename), true);
            await adminClient.enablePlugin(matterpollPlugin.id);
            await expectPluginStatus(adminClient, matterpollPlugin.id, {isInstalled: true, isActive: true});

            // # Visit the bot accounts page
            const {integrationsPage} = await pw.testBrowser.login(adminUser);
            await integrationsPage.gotoSection(team.name, 'botAccounts');

            // * Verify the plugin managed bot is listed even though bot account creation is disabled
            await expect(integrationsPage.list.text('Matterpoll (@matterpoll)')).toBeVisible();
        } finally {
            await removePluginIfInstalled(adminClient, matterpollPlugin.id);
            await restore();
        }
    },
);
