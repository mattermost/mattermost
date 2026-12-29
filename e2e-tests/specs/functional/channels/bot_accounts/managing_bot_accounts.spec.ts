// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, getAdminClient, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {createBot} from './bot_helpers2';
import {botRow, createSysadmin} from './bot_list_helpers';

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
    const {page, channelsPage} = await pw.testBrowser.login(adminUser);
    return {adminClient, adminUser, team, page, channelsPage};
}

async function disableBotCreationInConsole(page: Awaited<ReturnType<typeof setup>>['page']) {
    // # Visit the bot accounts config and choose 'false'
    await page.goto('/admin_console/integrations/bot_accounts');
    await page.getByTestId('ServiceSettings.EnableBotAccountCreationfalse').click();

    // # Save
    const save = page.getByTestId('saveSetting');
    await expect(save).toBeEnabled();
    await save.click();
    await expect(save).toBeDisabled();
}

/**
 * @objective Verify the Add Bot Account option is not shown when bot account creation is disabled.
 */
test(
    'MM-T1851 No option to create BOT accounts when Enable Bot Account Creation is set to False.',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {team, page} = await setup(pw);

        // # Disable bot account creation in the System Console
        await disableBotCreationInConsole(page);

        // # Visit the bot accounts page
        await page.goto(`/${team.name}/integrations/bots`);
        await expect(page.locator('#searchInput')).toBeVisible();

        // * Verify adding bots is not possible
        await expect(page.locator('#addBotAccount')).toHaveCount(0);
    },
);

/**
 * @objective Verify creating a bot through the API is rejected when bot account creation is disabled.
 */
test(
    'MM-T1852 Bot creation via API is not permitted when Enable Bot Account Creation is set to False',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {adminClient, page} = await setup(pw);

        // # Disable bot account creation in the System Console
        await disableBotCreationInConsole(page);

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
        const {team, page} = await setup(pw);

        // # Visit the bot accounts config
        await page.goto('/admin_console/integrations/bot_accounts');

        // * Verify creation is enabled
        await expect(page.getByTestId('ServiceSettings.EnableBotAccountCreationtrue')).toBeChecked();

        // # Visit the bot accounts page
        await page.goto(`/${team.name}/integrations/bots`);

        // * Verify adding bots is possible
        await expect(page.locator('#addBotAccount')).toBeVisible();
    },
);

/**
 * @objective Verify a bot can be disabled and moves to the disabled section.
 */
test('MM-T1856 Disable Bot', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, page} = await setup(pw);
    const bot = await createBot(adminClient, pw.random.id(), 'test-bot');

    // # Visit the bot accounts page and filter for the bot
    await page.goto(`/${team.name}/integrations/bots`);
    await page.locator('#searchInput').fill(bot.username);

    // # Disable the bot
    await botRow(page, bot.fullDisplayName).getByRole('button', {name: 'Disable'}).click();

    // * Verify the bot is in the disabled section
    await expect(page.locator('.bot-list__disabled').getByText(bot.fullDisplayName, {exact: true})).toBeVisible();
});

/**
 * @objective Verify a disabled bot can be enabled again and moves out of the disabled section.
 */
test('MM-T1857 Enable Bot', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, page} = await setup(pw);
    const bot = await createBot(adminClient, pw.random.id(), 'test-bot');

    // # Disable the bot
    await adminClient.disableBot(bot.user_id);

    // # Visit the bot accounts page and filter for the bot
    await page.goto(`/${team.name}/integrations/bots`);
    await page.locator('#searchInput').fill(bot.username);

    // # Enable the bot from the disabled section
    const disabledRow = botRow(page, bot.fullDisplayName);
    await expect(page.locator('.bot-list__disabled').getByText(bot.fullDisplayName, {exact: true})).toBeVisible();
    await disabledRow.getByRole('button', {name: 'Enable'}).click();

    // * Verify the bot is in the enabled section
    await expect(page.locator('.bot-list__disabled')).toHaveCount(0);
    await expect(page.getByText(bot.fullDisplayName, {exact: true})).toBeVisible();
});

/**
 * @objective Verify the disabled section follows the search results for active and disabled bots.
 */
test('MM-T1858 Search active and disabled Bot accounts', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, page} = await setup(pw);
    const bot = await createBot(adminClient, pw.random.id(), 'hello-bot');

    // # Visit the bot accounts page and disable the bot
    await page.goto(`/${team.name}/integrations/bots`);
    await botRow(page, bot.fullDisplayName).getByRole('button', {name: 'Disable'}).click();

    // * Verify the disabled section appears
    await expect(page.locator('.bot-list__disabled')).toBeVisible();

    // # Search for another, enabled bot
    const otherBot = await createBot(adminClient, pw.random.id(), 'other-bot');
    await page.reload();
    await page.locator('#searchInput').fill(otherBot.username);

    // * Verify the disabled section disappears
    await expect(page.getByText(otherBot.fullDisplayName, {exact: true})).toBeVisible();
    await expect(page.locator('.bot-list__disabled')).toHaveCount(0);
});

/**
 * @objective Verify a bot is disabled when its owner is deactivated and the system admins are notified.
 */
test('MM-T1860 Bot is disabled when owner is deactivated', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, adminUser, team, page, channelsPage} = await setup(pw);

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
        await page.goto(`/${team.name}/integrations/bots`);
        await page.locator('#searchInput').fill(bot.display_name!);

        // * Verify the bot is disabled since its owner is deactivated
        await expect(page.locator('.bot-list__disabled').getByText(bot.fullDisplayName, {exact: true})).toBeVisible();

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
