// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {IntegrationsPage} from '@mattermost/playwright-lib';

import {BOT_TOKEN_REGEX} from './bot_helpers2';

const NAMING_WARNING_STANDARD =
    'Usernames have to begin with a lowercase letter and be 3-22 characters long. You can use lowercase letters, numbers, periods, dashes, and underscores.';
const NAMING_WARNING_ENDING_PERIOD = 'Bot usernames cannot have a period as the last character';

async function goToCreateBot(integrationsPage: IntegrationsPage, teamName: string) {
    await integrationsPage.gotoSection(teamName, 'botAccounts');
    const addBot = integrationsPage.list.addButton('botAccounts');
    await expect(addBot).toBeVisible();
    await addBot.click();
}

/**
 * @objective Verify a bot's username can be edited from the Bot Accounts list.
 */
test('MM-T2923 Edit bot username.', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();

    // * Verify bot account creation is enabled
    const config = await adminClient.getConfig();
    expect(config.ServiceSettings.EnableBotAccountCreation).toBe(true);

    const {integrationsPage} = await pw.testBrowser.login(adminUser);
    const {bots} = integrationsPage;
    await goToCreateBot(integrationsPage, team.name);

    // # Fill and submit the form
    const initialBotName = `bot-${pw.random.id()}`.toLowerCase();
    await bots.username.fill(initialBotName);
    await bots.displayName.fill('Test Bot');
    await bots.saveBot.click();
    await integrationsPage.confirmation.done();

    // * Verify the bot entry exists in the bot list
    await integrationsPage.list.search(initialBotName);
    const botEntry = bots.rowWithText(initialBotName);
    await expect(botEntry.container).toBeVisible();

    // # Click the edit link for the bot
    await botEntry.editLink.click();

    // * Verify the form shows the bot's current values
    await expect(bots.username).toHaveValue(initialBotName);
    await expect(bots.displayName).toHaveValue('Test Bot');
    await expect(bots.description).toHaveValue('');

    // # Enter a new username and update
    const newBotName = `bot-${pw.random.id()}`.toLowerCase();
    await bots.username.fill(newBotName);
    await bots.saveBot.click();

    // * Verify the renamed bot entry is in the list
    await integrationsPage.list.search(newBotName);
    await expect(bots.rowWithText(newBotName).container).toBeVisible();
});

/**
 * @objective Verify the bot username naming rules are enforced when creating a bot.
 */
test('MM-T1838 Bot naming convention is enforced', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {page, integrationsPage} = await pw.testBrowser.login(adminUser);
    await goToCreateBot(integrationsPage, team.name);

    const warning = integrationsPage.bots.formError;
    const tryUsername = async (name: string, warningMessage?: string) => {
        await integrationsPage.bots.fillAndSave(name);

        if (warningMessage) {
            // * Verify expected warning
            await expect(warning).toHaveText(warningMessage);
            return;
        }

        // * Verify confirmation page and token
        await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/confirm`));
        expect(page.url()).not.toMatch(/[?&]token=/);
        const confirmation = integrationsPage.confirmation.container;
        await expect(confirmation).toContainText('Setup Successful');
        await expect(confirmation).toContainText(name);
        await expect(confirmation).toContainText(BOT_TOKEN_REGEX);
    };

    // # Attempt invalid bot usernames
    await tryUsername('be', NAMING_WARNING_STANDARD);
    await tryUsername('@be', NAMING_WARNING_STANDARD);
    await tryUsername('abe.', NAMING_WARNING_ENDING_PERIOD);

    // # Attempt a valid bot username
    await tryUsername(`abe-the-bot-${pw.random.id()}`.toLowerCase());
});
