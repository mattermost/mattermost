// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createBotInteractive} from './bot_list_helpers';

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
        const {integrationsPage} = await pw.testBrowser.login(adminUser);

        // # Create a bot through the form and close the confirmation page
        const botUsername = `bot-${pw.random.id()}`;
        await createBotInteractive(integrationsPage, team, botUsername);
        await integrationsPage.confirmation.done();

        // * Verify the bot is listed
        const row = integrationsPage.bots.row(`Test Bot (@${botUsername})`);
        await expect(row.container).toBeVisible();

        // # Add a new token to the bot
        await row.createTokenButton.click();
        await row.tokenDescriptionInput.fill('description!');
        await integrationsPage.bots.tokenSaveButton.click();

        // # Close the created token notice
        await row.closeButton.click();

        // * Verify both tokens are listed
        await expect(row.tokenIds).toHaveCount(2);
    } finally {
        await adminClient.patchConfig({
            EmailSettings: {SMTPServer: originalSmtpServer},
            PluginSettings: {Enable: originalPluginsEnabled},
        });
    }
});
