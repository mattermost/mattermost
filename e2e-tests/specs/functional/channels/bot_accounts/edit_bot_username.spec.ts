// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

import {BOT_TOKEN_REGEX} from './bot_helpers2';
import {searchBotList} from './bot_list_helpers';

const NAMING_WARNING_STANDARD =
    'Usernames have to begin with a lowercase letter and be 3-22 characters long. You can use lowercase letters, numbers, periods, dashes, and underscores.';
const NAMING_WARNING_ENDING_PERIOD = 'Bot usernames cannot have a period as the last character';

async function goToCreateBot(page: Page, teamName: string) {
    await page.goto(`/${teamName}/integrations/bots`);
    const addBot = page.locator('#addBotAccount');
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

    const {page} = await pw.testBrowser.login(adminUser);
    await goToCreateBot(page, team.name);

    // # Fill and submit the form
    const initialBotName = `bot-${pw.random.id()}`.toLowerCase();
    await page.locator('#username').fill(initialBotName);
    await page.locator('#displayName').fill('Test Bot');
    await page.locator('#saveBot').click();
    await page.locator('#doneButton').click();

    // * Verify the bot entry exists in the bot list
    await searchBotList(page, initialBotName);
    const botEntry = page.locator('.backstage-list__item', {hasText: initialBotName});
    await expect(botEntry).toBeVisible();

    // # Click the edit link for the bot
    await botEntry.getByRole('link', {name: 'Edit'}).click();

    // * Verify the form shows the bot's current values
    await expect(page.locator('#username')).toHaveValue(initialBotName);
    await expect(page.locator('#displayName')).toHaveValue('Test Bot');
    await expect(page.locator('#description')).toHaveValue('');

    // # Enter a new username and update
    const newBotName = `bot-${pw.random.id()}`.toLowerCase();
    await page.locator('#username').fill(newBotName);
    await page.locator('#saveBot').click();

    // * Verify the renamed bot entry is in the list
    await searchBotList(page, newBotName);
    await expect(page.locator('.backstage-list__item', {hasText: newBotName})).toBeVisible();
});

/**
 * @objective Verify the bot username naming rules are enforced when creating a bot.
 */
test('MM-T1838 Bot naming convention is enforced', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {page} = await pw.testBrowser.login(adminUser);
    await goToCreateBot(page, team.name);

    const warning = page.locator('.backstage-form__footer .has-error');
    const tryUsername = async (name: string, warningMessage?: string) => {
        await page.locator('#username').fill(name);
        await page.locator('#saveBot').click();

        if (warningMessage) {
            // * Verify expected warning
            await expect(warning).toHaveText(warningMessage);
            return;
        }

        // * Verify confirmation page and token
        await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/confirm`));
        expect(page.url()).not.toMatch(/[?&]token=/);
        const confirmation = page.locator('div.backstage-form');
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
