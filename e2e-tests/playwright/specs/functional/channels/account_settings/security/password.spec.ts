// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import type {ChannelsPage} from '@mattermost/playwright-lib';
import {expect, getRecentEmail, test} from '@mattermost/playwright-lib';

const replacementPassword = 'Changed4Testing!';

/**
 * @objective Verify a valid password change is saved.
 */
test('MM-T2085 valid password change is saved', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Enter the current password and a new matching pair
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await openPassword(channelsPage);
    await fillPasswords(profile, user.password, replacementPassword, replacementPassword);
    await profile.saveButton.click();

    // * The section closes with no error
    await expect(profile.container.locator('#passwordEdit')).toBeVisible();
    await expect(profile.container.locator('#serverError')).toHaveCount(0);
    await profile.closeModal();
});

/**
 * @objective Verify mismatched new passwords are rejected.
 */
test('MM-T2082 mismatched new passwords are rejected', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Enter two different new passwords
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await openPassword(channelsPage);
    await fillPasswords(profile, user.password, 'MismatchPass14!', 'MISmatchPass14!');

    // * The confirmation must match
    await expect(profile.container.locator('#error_confirmPassword')).toHaveText(
        'The new passwords you entered do not match.',
    );
    await profile.closeModal();
});

/**
 * @objective Verify a new password shorter than the minimum is rejected.
 */
test('MM-T2083 short new password is rejected', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Enter a two-character new password
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await openPassword(channelsPage);
    await fillPasswords(profile, user.password, 'pw', 'pw');

    // * The length rule is shown
    await expect(profile.container.locator('#error_newPassword')).toHaveText(
        'Your password must be 14-72 characters long.',
    );
    await profile.closeModal();
});

/**
 * @objective Verify cancelling a password change leaves the old password in place.
 */
test('MM-T2084 cancelling a password change keeps the old password', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Enter a new password and cancel
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await openPassword(channelsPage);
    await fillPasswords(profile, user.password, replacementPassword, replacementPassword);
    await profile.cancelButton.click();
    await expect(profile.container.locator('#passwordEdit')).toBeVisible();
    await profile.closeModal();
    await channelsPage.logout();

    // * The cancelled password is rejected and the original password still signs in
    await signIn(page, user.username, replacementPassword);
    await expect(page.getByText(/The email\/username or password is invalid/)).toBeVisible();
    await signIn(page, user.username, user.password);
    await expect(page).not.toHaveURL(/\/login/);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
});

/**
 * @objective Verify a password change records when it happened and emails the user.
 */
test('MM-T2086 password change shows the time and sends email', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;
    const started = new Date();

    // # Save a new password
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await openPassword(channelsPage);
    await fillPasswords(profile, user.password, replacementPassword, replacementPassword);
    await profile.saveButton.click();

    // * The setting says when it was updated, and the inbox has the notice
    await expect(profile.container.locator('#passwordDesc')).toContainText('Last updated');
    const mail = await getRecentEmail(user.email, {receivedAfter: started});
    expect(mail.subject).toBe(`[${siteName}] Your password has been updated`);
    await profile.closeModal();
});

async function openPassword(channelsPage: ChannelsPage) {
    const profile = await channelsPage.openProfileModal();
    await profile.openSecurityTab();
    await profile.container.locator('#passwordEdit').click();
    await expect(profile.container.locator('#newPassword')).toBeVisible();
    return profile;
}

async function fillPasswords(
    profile: Awaited<ReturnType<typeof openPassword>>,
    currentPassword: string,
    newPassword: string,
    confirmPassword: string,
) {
    await profile.container.locator('#currentPassword').fill(currentPassword);
    const newPasswordInput = profile.container.locator('#newPassword');
    const confirmPasswordInput = profile.container.locator('#confirmPassword');
    await newPasswordInput.fill(newPassword);
    await newPasswordInput.blur();
    await confirmPasswordInput.fill(confirmPassword);
    await confirmPasswordInput.blur();
}

async function signIn(page: Page, loginId: string, password: string) {
    await page.locator('#input_loginId').fill(loginId);
    await page.locator('#input_password-input').fill(password);
    await page.getByRole('button', {name: 'Log in'}).click();
}
