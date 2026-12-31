// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a bot description can be long and contain special characters.
 */
test('MM-T1840 Description allows for special character', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const userName = `bot-${pw.random.id()}`;
    const description = `${'This is a long description. '.repeat(10)}!@#$%&*`;

    // # Log in as admin and create a bot through the Integrations page
    const {page, channelsPage, integrationsPage} = await pw.testBrowser.login(adminUser);
    const {bots} = integrationsPage;
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await integrationsPage.gotoSection(team.name, 'botAccounts');
    await integrationsPage.list.add('botAccounts');
    await bots.fillAndSave(userName);

    // * Verify the confirmation page and token
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/confirm(\\?.*)?$`));
    const confirmation = integrationsPage.confirmation.container;
    await expect(confirmation).toContainText('Setup Successful');
    await expect(confirmation).toContainText(/Token: [a-zA-Z0-9]{26}/);
    await integrationsPage.confirmation.done();

    // * Verify the bot is listed
    const botEntry = bots.rowWithText(userName);
    await expect(botEntry.container).toBeVisible();

    // # Edit the bot
    await botEntry.editLink.click();

    // * Verify the username is as expected and the details are empty
    await expect(bots.username).toHaveValue(userName);
    await expect(bots.displayName).toHaveValue('');
    await expect(bots.description).toHaveValue('');

    // # Set a long description and update
    await bots.description.fill(description);
    await bots.saveBot.click();

    // * Verify the long description is shown on the bot entry
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots$`));
    await expect(botEntry.botDescription).toHaveText(description);
});
