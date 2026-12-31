// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createBot} from './bot_helpers2';

/**
 * @objective Verify a bot account cannot log in with the login form and the user is told bot login is forbidden.
 */
test('MM-T1855 Bot cannot login', {tag: '@bot_accounts'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient} = await pw.initSetup();
    const bot = await createBot(adminClient, pw.random.id(), 'test-bot');

    // # Visit the login page as a logged-out user, past the landing page a fresh browser is sent to
    await pw.hasSeenLandingPage();
    await pw.loginPage.goto();

    // # Enter the bot username and an invalid password, then log in
    await pw.loginPage.submitCredentials(bot.username, 'invalidPassword@#%(^!');

    // * Verify the bot login is rejected with the forbidden message
    await expect(pw.loginPage.errorBanner).toContainText('Bot login is forbidden.');
});
