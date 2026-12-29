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
    const {page, channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await page.goto(`/${team.name}/integrations/bots`);
    await page.locator('#addBotAccount').click();
    await page.locator('#username').fill(userName);
    await page.locator('#saveBot').click();

    // * Verify the confirmation page and token
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/confirm(\\?.*)?$`));
    const confirmation = page.locator('div.backstage-form');
    await expect(confirmation).toContainText('Setup Successful');
    await expect(confirmation).toContainText(/Token: [a-zA-Z0-9]{26}/);
    await page.locator('#doneButton').click();

    // * Verify the bot is listed
    const botEntry = page.locator('.backstage-list__item', {hasText: userName});
    await expect(botEntry).toBeVisible();

    // # Edit the bot
    await botEntry.getByRole('link', {name: 'Edit'}).click();

    // * Verify the username is as expected and the details are empty
    await expect(page.locator('#username')).toHaveValue(userName);
    await expect(page.locator('#displayName')).toHaveValue('');
    await expect(page.locator('#description')).toHaveValue('');

    // # Set a long description and update
    await page.locator('#description').fill(description);
    await page.locator('#saveBot').click();

    // * Verify the long description is shown on the bot entry
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/bots$`));
    await expect(botEntry.locator('.bot-details__description')).toHaveText(description);
});
