// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, getAdminClient, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {createBot} from './bot_helpers2';
import {createSysadmin} from './bot_list_helpers';

let originalCreationSetting: boolean | undefined;

test.beforeEach(async () => {
    // # Make sure bot account creation is enabled before each test
    const {adminClient} = await getAdminClient();
    originalCreationSetting = (await adminClient.getConfig()).ServiceSettings.EnableBotAccountCreation;
    await adminClient.patchConfig({ServiceSettings: {EnableBotAccountCreation: true}});
});

test.afterEach(async () => {
    const {adminClient} = await getAdminClient();
    await adminClient.patchConfig({ServiceSettings: {EnableBotAccountCreation: originalCreationSetting}});
});

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const {channelsPage, integrationsPage, systemConsolePage} = await pw.testBrowser.login(adminUser);
    return {adminClient, adminUser, team, channelsPage, integrationsPage, systemConsolePage};
}

async function disableBotCreationInConsole(systemConsolePage: Awaited<ReturnType<typeof setup>>['systemConsolePage']) {
    // # Visit the bot accounts config and choose 'false'
    await systemConsolePage.gotoBotAccounts();
    await systemConsolePage.botAccountsSettings.disableCreation();

    // # Save
    await systemConsolePage.save();
}

/**
 * @objective Verify the Add Bot Account option is not shown when bot account creation is disabled.
 */
test(
    'MM-T1851 No option to create BOT accounts when Enable Bot Account Creation is set to False.',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {team, integrationsPage, systemConsolePage} = await setup(pw);

        // # Disable bot account creation in the System Console
        await disableBotCreationInConsole(systemConsolePage);

        // # Visit the bot accounts page
        await integrationsPage.gotoSection(team.name, 'botAccounts');
        await expect(integrationsPage.list.searchInput).toBeVisible();

        // * Verify adding bots is not possible
        await expect(integrationsPage.list.addButton('botAccounts')).toHaveCount(0);
    },
);

/**
 * @objective Verify creating a bot through the API is rejected when bot account creation is disabled.
 */
test(
    'MM-T1852 Bot creation via API is not permitted when Enable Bot Account Creation is set to False',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {adminClient, systemConsolePage} = await setup(pw);

        // # Disable bot account creation in the System Console
        await disableBotCreationInConsole(systemConsolePage);

        // * The setting is saved on the server before the API call is made
        await expect
            .poll(async () => (await adminClient.getConfig()).ServiceSettings.EnableBotAccountCreation)
            .toBe(false);

        // * Verify creating a bot through the API as the admin fails
        await expect(
            adminClient.createBot({
                username: `bot-${pw.random.id()}`,
                display_name: 'test bot',
                description: 'test bot',
            }),
        ).rejects.toMatchObject({status_code: 403, message: 'Bot creation has been disabled.'});
    },
);

/**
 * @objective Verify bots can be created when bot account creation is enabled.
 */
test(
    'MM-T1854 Bots can be create when Enable Bot Account Creation is set to True.',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {team, integrationsPage, systemConsolePage} = await setup(pw);

        // # Visit the bot accounts config
        await systemConsolePage.gotoBotAccounts();

        // * Verify creation is enabled
        await expect(systemConsolePage.botAccountsSettings.enableCreationTrue).toBeChecked();

        // # Visit the bot accounts page
        await integrationsPage.gotoSection(team.name, 'botAccounts');

        // * Verify adding bots is possible
        await expect(integrationsPage.list.addButton('botAccounts')).toBeVisible();
    },
);

/**
 * @objective Verify a bot can be disabled and moves to the disabled section.
 */
test('MM-T1856 Disable Bot', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, integrationsPage} = await setup(pw);
    const bot = await createBot(adminClient, pw.random.id(), 'test-bot');

    // # Visit the bot accounts page and filter for the bot
    await integrationsPage.gotoSection(team.name, 'botAccounts');
    await integrationsPage.list.search(bot.username);

    // # Disable the bot
    await integrationsPage.bots.row(bot.fullDisplayName).disableButton.click();

    // * Verify the bot is in the disabled section
    await expect(integrationsPage.bots.disabledBot(bot.fullDisplayName)).toBeVisible();
});

/**
 * @objective Verify a disabled bot can be enabled again and moves out of the disabled section.
 */
test('MM-T1857 Enable Bot', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, integrationsPage} = await setup(pw);
    const bot = await createBot(adminClient, pw.random.id(), 'test-bot');

    // # Disable the bot
    await adminClient.disableBot(bot.user_id);

    // # Visit the bot accounts page and filter for the bot
    await integrationsPage.gotoSection(team.name, 'botAccounts');
    await integrationsPage.list.search(bot.username);

    // # Enable the bot from the disabled section
    const disabledRow = integrationsPage.bots.row(bot.fullDisplayName);
    await expect(integrationsPage.bots.disabledBot(bot.fullDisplayName)).toBeVisible();
    await disabledRow.enableButton.click();

    // * Verify the bot is in the enabled section
    await expect(integrationsPage.bots.disabledSection).toHaveCount(0);
    await expect(integrationsPage.list.text(bot.fullDisplayName, true)).toBeVisible();
});

/**
 * @objective Verify the disabled section follows the search results for active and disabled bots.
 */
test('MM-T1858 Search active and disabled Bot accounts', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, integrationsPage} = await setup(pw);
    const bot = await createBot(adminClient, pw.random.id(), 'hello-bot');

    // # Visit the bot accounts page and disable the bot
    await integrationsPage.gotoSection(team.name, 'botAccounts');
    await integrationsPage.bots.row(bot.fullDisplayName).disableButton.click();

    // * Verify the disabled section appears
    await expect(integrationsPage.bots.disabledSection).toBeVisible();

    // # Search for another, enabled bot
    const otherBot = await createBot(adminClient, pw.random.id(), 'other-bot');
    await integrationsPage.reload();
    await integrationsPage.list.search(otherBot.username);

    // * Verify the disabled section disappears
    await expect(integrationsPage.list.text(otherBot.fullDisplayName, true)).toBeVisible();
    await expect(integrationsPage.bots.disabledSection).toHaveCount(0);
});

/**
 * @objective Verify a bot is disabled when its owner is deactivated and the system admins are notified.
 */
test('MM-T1860 Bot is disabled when owner is deactivated', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, adminUser, team, channelsPage, integrationsPage} = await setup(pw);

    // # Disable bots when their owner is deactivated
    const originalSetting = (await adminClient.getConfig()).ServiceSettings.DisableBotsWhenOwnerIsDeactivated;
    await adminClient.patchConfig({ServiceSettings: {DisableBotsWhenOwnerIsDeactivated: true}});

    try {
        // # Create another admin who owns a new bot
        const {sysadmin, client: sysadminClient} = await createSysadmin(pw, adminClient);
        const bot = await createBot(sysadminClient, pw.random.id(), 'stay-enabled-bot');

        // # Deactivate the new admin
        await adminClient.updateUserActive(sysadmin.id, false);

        // # Open the bot list and search for the bot
        await integrationsPage.gotoSection(team.name, 'botAccounts');
        await integrationsPage.list.search(bot.display_name!);

        // * Verify the bot is disabled since its owner is deactivated
        await expect(integrationsPage.bots.disabledBot(bot.fullDisplayName)).toBeVisible();

        // # Open the admin's own direct message channel
        await channelsPage.gotoMessage(team.name, `@${adminUser.username}`);
        await channelsPage.toBeVisible();

        // * Verify the notification message
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container).toContainText(
            `${sysadmin.username} was deactivated. They managed the following bot account which`,
        );
        await expect(lastPost.container).toContainText(bot.username);
    } finally {
        await adminClient.patchConfig({ServiceSettings: {DisableBotsWhenOwnerIsDeactivated: originalSetting}});
    }
});
