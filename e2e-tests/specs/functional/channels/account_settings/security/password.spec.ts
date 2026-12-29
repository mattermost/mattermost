// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {escapeRegExp, expect, getRecentEmail, LoginPage, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const newTestPassword = () => `Pw-${Math.random().toString(36).slice(2, 12)}!Aa1xyz`;

async function openPasswordEditor(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    const profileModal = await channelsPage.openProfileModal();
    await profileModal.openSecurityTab();
    await profileModal.container.locator('#passwordEdit').click();

    const enterPasswords = async (current: string, next: string, confirm: string) => {
        // Click each field before filling it: the inputs validate on blur, and only once the newly
        // focused element receives a click, so a bare focus change leaves the previous field unvalidated.
        const newPasswordInput = profileModal.container.locator('#newPassword');
        const confirmPasswordInput = profileModal.container.locator('#confirmPassword');
        await profileModal.currentPasswordInput.click();
        await profileModal.currentPasswordInput.fill(current);
        await newPasswordInput.click();
        await newPasswordInput.fill(next);
        await confirmPasswordInput.click();
        await confirmPasswordInput.fill(confirm);
        await profileModal.currentPasswordInput.click();
        await profileModal.currentPasswordInput.blur();
    };

    return {adminClient, channelsPage, enterPasswords, page, profileModal, team, user};
}

test.describe('Profile > Security > Password', {tag: '@account_setting'}, () => {
    /**
     * @objective Verify valid values in the password change fields save successfully.
     */
    test('MM-T2085 Password: Valid values in password change fields allow the form to save successfully', async ({
        pw,
    }) => {
        const {enterPasswords, profileModal, user} = await openPasswordEditor(pw);
        const newPassword = newTestPassword();

        // # Enter valid values
        await enterPasswords(user.password, newPassword, newPassword);

        // * No errors are shown
        await expect(profileModal.container.locator('#error_currentPassword')).toHaveCount(0);
        await expect(profileModal.container.locator('#error_newPassword')).toHaveCount(0);
        await expect(profileModal.container.locator('#error_confirmPassword')).toHaveCount(0);

        // # Save
        await profileModal.saveButton.click();

        // * No server error, and the editor closes
        await expect(profileModal.container.locator('#serverError')).toHaveCount(0);
        await expect(profileModal.container.locator('#passwordEdit')).toBeVisible();
    });

    /**
     * @objective Verify a confirmation mismatch produces an error.
     */
    test('MM-T2082 Password: New password confirmation mismatch produces error', async ({pw}) => {
        const {enterPasswords, profileModal, user} = await openPasswordEditor(pw);

        // # Enter mismatching new passwords
        await enterPasswords(user.password, 'MismatchPass14!', 'MISmatchPass14!');

        // * Error is shown
        await expect(profileModal.container.locator('#error_confirmPassword')).toHaveText(
            'The new passwords you entered do not match.',
        );
    });

    /**
     * @objective Verify a too-short new password produces an error.
     */
    test('MM-T2083 Password: Too few characters in new password produces error', async ({pw}) => {
        const {enterPasswords, profileModal, user} = await openPasswordEditor(pw);

        // # Enter a two character new password
        await enterPasswords(user.password, 'pw', 'pw');

        // * Error is shown
        await expect(profileModal.container.locator('#error_newPassword')).toHaveText(
            'Your password must be 14-72 characters long.',
        );
    });

    /**
     * @objective Verify cancelling the password change leaves the password unchanged.
     */
    test('MM-T2084 Password: Cancel out of password changes causes no changes to be made', async ({pw}) => {
        const {channelsPage, enterPasswords, page, profileModal, team, user} = await openPasswordEditor(pw);
        const newPassword = 'Changed4Testing!';

        // # Enter new valid passwords and cancel
        await enterPasswords(user.password, newPassword, newPassword);
        await profileModal.closeSection();

        // * The editor is closed
        await expect(profileModal.currentPasswordInput).toHaveCount(0);
        await expect(profileModal.container.locator('#passwordEdit')).toBeVisible();

        // # Log out
        await profileModal.closeModal();
        await channelsPage.logout();

        // * The cancelled password cannot be used to log in
        const loginPage = new LoginPage(page);
        await loginPage.toBeVisible();
        await loginPage.loginInput.fill(user.username);
        await loginPage.passwordInput.fill(newPassword);
        await loginPage.signInButton.click();
        await expect(loginPage.invalidCredentialsError).toBeVisible();

        // * The old password still works
        await loginPage.passwordInput.fill(user.password);
        await loginPage.signInButton.click();
        await channelsPage.toBeVisible();
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');
    });

    /**
     * @objective Verify the password section shows the last-updated timestamp and an email is sent.
     */
    test('MM-T2086 Password: Timestamp and email', async ({pw}) => {
        const {adminClient, enterPasswords, page, profileModal, user} = await openPasswordEditor(pw);
        const newPassword = newTestPassword();
        const {TeamSettings} = await adminClient.getConfig();
        const started = new Date(Date.now() - 5_000);

        // # Enter valid values and save
        await enterPasswords(user.password, newPassword, newPassword);
        await profileModal.saveButton.click();

        // * The password description shows today's date (in the browser's locale) and a time
        const today = await page.evaluate(() =>
            new Date().toLocaleDateString('en-US', {day: '2-digit', month: 'short', year: 'numeric'}),
        );
        await expect(profileModal.container.locator('#passwordDesc')).toHaveText(
            new RegExp(`^Last updated ${escapeRegExp(today)} at \\d{2}:\\d{2} (AM|PM)$`),
        );

        // * The password change notification email is sent
        const mail = await getRecentEmail(user.email, {receivedAfter: started});
        expect(mail.subject).toBe(`[${TeamSettings.SiteName}] Your password has been updated`);
    });
});
