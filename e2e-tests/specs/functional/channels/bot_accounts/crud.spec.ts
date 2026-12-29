// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {createBot} from './bot_helpers2';
import {botRow, createBotInteractive, searchBotList} from './bot_list_helpers';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const bot = await createBot(adminClient, pw.random.id());
    const {page} = await pw.testBrowser.login(adminUser);
    await page.goto(`/${team.name}/integrations/bots`);
    await searchBotList(page, bot.username);
    return {team, bot, page, row: botRow(page, bot.fullDisplayName)};
}

/**
 * @objective Verify a bot description accepts up to 1024 characters and truncates further input.
 */
test('MM-T1841 Long description text', {tag: '@bot_accounts'}, async ({pw}) => {
    const {team, page, row} = await setup(pw);

    // # Click the edit link of the bot
    await row.getByRole('link', {name: 'Edit'}).click();

    // * Verify the redirect to the edit screen
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots/edit`));

    // # Type a long description
    const longDescription = 'A'.repeat(1020); // 1024 is the limit
    const description = page.locator('#description');
    await description.fill(longDescription);

    // * Verify it is fully typed
    await expect(description).toHaveValue(longDescription);

    // # Type some more characters
    await description.press('End');
    await description.pressSequentially('12345');

    // * Verify it is only partially updated
    await expect(description).toHaveValue(longDescription + '1234');

    // # Update the bot
    await page.locator('#saveBot').click();

    // * Verify the bot saved and the description is listed
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots$`));
    await expect(page.getByText(longDescription + '1234').first()).toBeVisible();
});

/**
 * @objective Verify changing a bot's role to System Admin sets its post permissions as read-only and saves.
 */
test('MM-T1842 Change BOT role', {tag: '@bot_accounts'}, async ({pw}) => {
    const {team, page, row} = await setup(pw);

    // # Click the edit link of the bot
    await row.getByRole('link', {name: 'Edit'}).click();
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots/edit`));

    // # Select System Admin
    await page.locator('select').selectOption({label: 'System Admin'});

    // * Verify the permissions are set and read only
    await expect(page.locator('#postChannels')).toBeChecked();
    await expect(page.locator('#postChannels')).toBeDisabled();
    await expect(page.locator('#postAll')).toBeChecked();
    await expect(page.locator('#postAll')).toBeDisabled();

    // # Update the bot
    await page.locator('#saveBot').click();

    // * Verify the bot saved
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots$`));
});

/**
 * @objective Verify creating a bot shows its ID and the actual token on the confirmation page.
 */
test('MM-T1843 ID along with actual token is created', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {page} = await pw.testBrowser.login(adminUser);

    // # Create the bot
    // * Verify the bot ID and token are displayed on the confirmation page
    await createBotInteractive(page, team, `bot-${pw.random.id()}`);

    // # Close the confirmation page
    await page.locator('#doneButton').click();
});

/**
 * @objective Verify the token is hidden when returning to the bot list.
 */
test(
    'MM-T1844 Token is hidden when you return to the page but ID is still visible',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {adminUser, team} = await pw.initSetup();
        const {page} = await pw.testBrowser.login(adminUser);
        const botUsername = `bot-${pw.random.id()}`;

        // # Create the bot and read the token from the confirmation page
        const text = await createBotInteractive(page, team, botUsername);
        const token = text.substring(text.indexOf('Token: ') + 7, text.indexOf('Token: ') + 7 + 26);

        // # Close the confirmation page
        await page.locator('#doneButton').click();

        // * Verify the bot is listed
        await expect(page.getByText(`Test Bot (@${botUsername})`)).toBeVisible();

        // * Verify the token is not visible on the list
        await expect(page.getByText(token)).toHaveCount(0);
    },
);

/**
 * @objective Verify a new access token can be created for a bot from the bot list.
 */
test('MM-T1845 Create a new token via the UI', {tag: '@bot_accounts'}, async ({pw}) => {
    const {bot, page, row} = await setup(pw);

    // # Click 'Create New Token'
    await row.getByRole('button', {name: 'Create New Token'}).click();

    // * Verify save is disabled until a description is entered
    await expect(page.getByTestId('saveSetting')).toBeDisabled();

    // # Add a description
    const tokenDescription = bot.username + 'description!';
    await row.getByLabel('Token Description:').fill(tokenDescription);

    // # Save
    await expect(page.getByTestId('saveSetting')).toBeEnabled();
    await page.getByTestId('saveSetting').click();

    // * Verify there is no error and the token description is shown
    await expect(page.locator('#clientError')).toHaveCount(0);
    await expect(page.getByText(tokenDescription).first()).toBeVisible();
});

/**
 * @objective Verify a bot access token can be deleted.
 */
test('MM-T1848 Delete Token', {tag: '@bot_accounts'}, async ({pw}) => {
    const {page, row} = await setup(pw);

    // # Create a token
    await row.getByRole('button', {name: 'Create New Token'}).click();
    await row.getByLabel('Token Description:').fill('description!');
    await page.getByTestId('saveSetting').click();

    // # Close the created token notice
    await row.getByRole('button', {name: 'Close'}).click();

    // * Verify the token is listed
    await expect(row.getByText(/Token ID:/)).toBeVisible();

    // # Delete the token and confirm
    await row.getByRole('link', {name: 'Delete'}).click();
    await page.locator('#confirmModalButton').click();

    // * Verify the token is no longer listed
    await expect(row.getByText(/Token ID:/)).toHaveCount(0);
});
