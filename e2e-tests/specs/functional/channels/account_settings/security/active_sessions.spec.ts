// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, LoginPage, test} from '@mattermost/playwright-lib';

const platforms = [
    'Linux',
    'Macintosh',
    'Windows',
    'Native Desktop App',
    'iPhone Native App',
    'Android Native App',
    'iPhone Native Classic App',
    'Android Native Classic App',
];

/**
 * @objective Verify a user can view active sessions, see more info, and log out of a session.
 */
test('MM-T2088 View and Logout of Active Sessions (Se)', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Replace the API-created session (reported as "Unknown" platform) with a real browser session
    await channelsPage.logout();
    const browserLogin = new LoginPage(page);
    await browserLogin.toBeVisible();
    await browserLogin.loginInput.fill(user.username);
    await browserLogin.passwordInput.fill(user.password);
    await browserLogin.signInButton.click();
    await channelsPage.toBeVisible();

    // # Open Profile > Security > View and Log Out of Active Sessions
    const profileModal = await channelsPage.openProfileModal();
    await profileModal.openSecurityTab();
    await profileModal.container.getByText('View and Log Out of Active Sessions').click();
    const modal = page.locator('#activityLogModal');
    await expect(modal).toBeVisible();

    // * An appropriate platform is shown
    await expect(modal.locator('.report__platform').first()).toContainText(new RegExp(platforms.join('|')));

    // # Click More info for the login session
    await modal.getByRole('link', {name: 'More info'}).first().click();

    // * The session info is displayed
    const info = modal.locator('.report__info').first();
    for (const label of ['Last activity:', 'First time active:', 'OS:', 'Browser:', 'Session ID:']) {
        await expect(info).toContainText(label);
    }

    // # Log out of the session
    await modal.getByRole('button', {name: 'Log Out'}).first().click();

    // * The user is logged out and can log back in
    const loginPage = new LoginPage(page);
    await loginPage.toBeVisible();
    await loginPage.loginInput.fill(user.username);
    await loginPage.passwordInput.fill(user.password);
    await loginPage.signInButton.click();
    await channelsPage.toBeVisible();
});
