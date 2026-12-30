// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {submitBotForm} from './bot_helpers2';

async function createBotViaUi(pw: PlaywrightExtended, tokensEnabled: boolean) {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const patched = await adminClient.patchConfig({ServiceSettings: {EnableUserAccessTokens: tokensEnabled}});
    try {
        const {channelsPage, integrationsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Send a message as the system admin (only admins see Integrations) then go to the bot integrations page
        await channelsPage.postMessage('hello');
        const menu = await channelsPage.globalHeader.openSwitchProductMenu();
        await menu.openIntegrations();
        await integrationsPage.bots.integrationOption.click();
        await integrationsPage.list.add('botAccounts');

        // # Fill and submit the form, verifying the confirmation page
        await submitBotForm(integrationsPage, team.name, `bot-${pw.random.id()}`.toLowerCase());
        await integrationsPage.confirmation.done();
    } finally {
        await patched.restore();
    }
}

/**
 * @objective Verify a bot can be created through the UI when personal access tokens are enabled.
 */
test('MM-T1810 Create a Bot via the UI', {tag: '@bot_accounts'}, async ({pw}) => {
    // # Create a bot through the UI with personal access tokens enabled
    // * The helper verifies the confirmation page and token
    await createBotViaUi(pw, true);
});

/**
 * @objective Verify a bot can be created through the UI when personal access tokens are disabled.
 */
test('MM-T1811 Create a Bot when personal access tokens are set to False', {tag: '@bot_accounts'}, async ({pw}) => {
    // # Create a bot through the UI with personal access tokens disabled
    // * The helper verifies the confirmation page and token
    await createBotViaUi(pw, false);
});
