// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createBot} from './bot_helpers2';

/**
 * @objective Verify a bot account cannot log in with the login form and the user is told bot login is forbidden.
 */
test('MM-T1855 Bot cannot login', {tag: '@bot_accounts'}, async ({pw, page}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient} = await pw.initSetup();
    const bot = await createBot(adminClient, pw.random.id(), 'test-bot');

    // # Visit the login page as a logged-out user, past the landing page a fresh browser is sent to
    await pw.hasSeenLandingPage();
    await page.goto('/login');

    // # Enter the bot username and an invalid password, then log in
    await page.locator('#input_loginId').fill(bot.username);
    await page.locator('#input_password-input').fill('invalidPassword@#%(^!');
    await page.getByRole('button', {name: 'Log in'}).click();

    // * Verify the bot login is rejected with the forbidden message
    await expect(page.getByText('Bot login is forbidden.')).toBeVisible();
});
