// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {botRow, createBotInteractive} from './bot_list_helpers';

/**
 * @objective Verify a personal access token can be created for a bot when the email configuration is invalid.
 */
test('MM-T1849 Create a Personal Access Token when email config is invalid', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();

    // # Use an invalid email config
    const config = await adminClient.getConfig();
    const originalSmtpServer = config.EmailSettings.SMTPServer;
    const originalPluginsEnabled = config.PluginSettings.Enable;
    await adminClient.patchConfig({EmailSettings: {SMTPServer: ''}, PluginSettings: {Enable: true}});

    try {
        const {page} = await pw.testBrowser.login(adminUser);

        // # Create a bot through the form and close the confirmation page
        const botUsername = `bot-${pw.random.id()}`;
        await createBotInteractive(page, team, botUsername);
        await page.locator('#doneButton').click();

        // * Verify the bot is listed
        const row = botRow(page, `Test Bot (@${botUsername})`);
        await expect(row).toBeVisible();

        // # Add a new token to the bot
        await row.getByRole('button', {name: 'Create New Token'}).click();
        await row.getByLabel('Token Description:').fill('description!');
        await page.getByTestId('saveSetting').click();

        // # Close the created token notice
        await row.getByRole('button', {name: 'Close'}).click();

        // * Verify both tokens are listed
        await expect(row.getByText(/Token ID:/)).toHaveCount(2);
    } finally {
        await adminClient.patchConfig({
            EmailSettings: {SMTPServer: originalSmtpServer},
            PluginSettings: {Enable: originalPluginsEnabled},
        });
    }
});
