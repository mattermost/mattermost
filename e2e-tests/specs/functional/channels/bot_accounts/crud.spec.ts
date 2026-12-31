// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {createBot} from './bot_helpers2';
import {createBotInteractive} from './bot_list_helpers';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const bot = await createBot(adminClient, pw.random.id());
    const {page, integrationsPage} = await pw.testBrowser.login(adminUser);
    await integrationsPage.gotoSection(team.name, 'botAccounts');
    await integrationsPage.list.search(bot.username);
    return {team, bot, page, integrationsPage, row: integrationsPage.bots.row(bot.fullDisplayName)};
}

/**
 * @objective Verify a bot description accepts up to 1024 characters and truncates further input.
 */
test('MM-T1841 Long description text', {tag: '@bot_accounts'}, async ({pw}) => {
    const {team, page, integrationsPage, row} = await setup(pw);

    // # Click the edit link of the bot
    await row.editLink.click();

    // * Verify the redirect to the edit screen
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots/edit`));

    // # Type a long description
    const longDescription = 'A'.repeat(1020); // 1024 is the limit
    const description = integrationsPage.bots.description;
    await description.fill(longDescription);

    // * Verify it is fully typed
    await expect(description).toHaveValue(longDescription);

    // # Type some more characters
    await description.press('End');
    await description.pressSequentially('12345');

    // * Verify it is only partially updated
    await expect(description).toHaveValue(longDescription + '1234');

    // # Update the bot
    await integrationsPage.bots.saveBot.click();

    // * Verify the bot saved and the description is listed
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots$`));
    await expect(integrationsPage.list.text(longDescription + '1234').first()).toBeVisible();
});

/**
 * @objective Verify changing a bot's role to System Admin sets its post permissions as read-only and saves.
 */
test('MM-T1842 Change BOT role', {tag: '@bot_accounts'}, async ({pw}) => {
    const {team, page, integrationsPage, row} = await setup(pw);
    const {bots} = integrationsPage;

    // # Click the edit link of the bot
    await row.editLink.click();
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots/edit`));

    // # Select System Admin
    await bots.roleSelect.selectOption({label: 'System Admin'});

    // * Verify the permissions are set and read only
    await expect(bots.postChannels).toBeChecked();
    await expect(bots.postChannels).toBeDisabled();
    await expect(bots.postAll).toBeChecked();
    await expect(bots.postAll).toBeDisabled();

    // # Update the bot
    await bots.saveBot.click();

    // * Verify the bot saved
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots$`));
});

/**
 * @objective Verify creating a bot shows its ID and the actual token on the confirmation page.
 */
test('MM-T1843 ID along with actual token is created', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {integrationsPage} = await pw.testBrowser.login(adminUser);

    // # Create the bot
    // * Verify the bot ID and token are displayed on the confirmation page
    await createBotInteractive(integrationsPage, team, `bot-${pw.random.id()}`);

    // # Close the confirmation page
    await integrationsPage.confirmation.done();
});

/**
 * @objective Verify the token is hidden when returning to the bot list.
 */
test(
    'MM-T1844 Token is hidden when you return to the page but ID is still visible',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {adminUser, team} = await pw.initSetup();
        const {integrationsPage} = await pw.testBrowser.login(adminUser);
        const botUsername = `bot-${pw.random.id()}`;

        // # Create the bot and read the token from the confirmation page
        const text = await createBotInteractive(integrationsPage, team, botUsername);
        const token = text.substring(text.indexOf('Token: ') + 7, text.indexOf('Token: ') + 7 + 26);

        // # Close the confirmation page
        await integrationsPage.confirmation.done();

        // * Verify the bot is listed
        await expect(integrationsPage.list.text(`Test Bot (@${botUsername})`)).toBeVisible();

        // * Verify the token is not visible on the list
        await expect(integrationsPage.list.text(token)).toHaveCount(0);
    },
);

/**
 * @objective Verify a new access token can be created for a bot from the bot list.
 */
test('MM-T1845 Create a new token via the UI', {tag: '@bot_accounts'}, async ({pw}) => {
    const {bot, integrationsPage, row} = await setup(pw);
    const {bots} = integrationsPage;

    // # Click 'Create New Token'
    await row.createTokenButton.click();

    // * Verify save is disabled until a description is entered
    await expect(bots.tokenSaveButton).toBeDisabled();

    // # Add a description
    const tokenDescription = bot.username + 'description!';
    await row.tokenDescriptionInput.fill(tokenDescription);

    // # Save
    await expect(bots.tokenSaveButton).toBeEnabled();
    await bots.tokenSaveButton.click();

    // * Verify there is no error and the token description is shown
    await expect(bots.clientError).toHaveCount(0);
    await expect(integrationsPage.list.text(tokenDescription).first()).toBeVisible();
});

/**
 * @objective Verify a bot access token can be deleted.
 */
test('MM-T1848 Delete Token', {tag: '@bot_accounts'}, async ({pw}) => {
    const {integrationsPage, row} = await setup(pw);

    // # Create a token
    await row.createTokenButton.click();
    await row.tokenDescriptionInput.fill('description!');
    await integrationsPage.bots.tokenSaveButton.click();

    // # Close the created token notice
    await row.closeButton.click();

    // * Verify the token is listed
    await expect(row.tokenIds).toBeVisible();

    // # Delete the token and confirm
    await row.deleteLink.click();
    await integrationsPage.list.confirmModal.confirmButton.click();

    // * Verify the token is no longer listed
    await expect(row.tokenIds).toHaveCount(0);
});
