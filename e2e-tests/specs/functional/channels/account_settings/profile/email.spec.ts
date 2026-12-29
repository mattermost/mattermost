// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, extractEmailLink, getRecentEmail, test, LoginPage} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

// Sets up a verified user with email verification required, and returns everything a test needs.
async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const {restore} = await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: true}});
    const config = await adminClient.getConfig();
    await adminClient.verifyUserEmailById(user.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profileModal = await channelsPage.openProfileModal();

    return {adminClient, channelsPage, page, profileModal, restore, siteName: config.TeamSettings.SiteName, user};
}

function randomEmail(pw: PlaywrightExtended) {
    const username = `user-${pw.random.id()}`;
    return {username, email: `${username}@example.com`};
}

const announcementBar = (page: Page) => page.locator('.announcement-bar');

test.describe('Profile Settings > Email', {tag: ['@account_setting', '@email_verification_required']}, () => {
    /**
     * @objective Verify a user can "change" their email to the one they already have without triggering verification.
     */
    test('MM-T2065 Email: Can "change" to existing email address and save', async ({pw}) => {
        const {page, profileModal, restore, user} = await setup(pw);
        try {
            // # Edit email, type the same email and save
            await profileModal.changeEmail(user.email, user.password);

            // * No email verification message is shown
            await expect(profileModal.getSectionEditButton('email')).toBeVisible();
            await expect(announcementBar(page)).toHaveCount(0);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify an empty email shows a validation error.
     */
    test('MM-T2066 email address required', async ({pw}) => {
        const {profileModal, restore} = await setup(pw);
        try {
            // # Edit email, focus and blur the input
            await profileModal.openSection('email');
            await profileModal.primaryEmailInput.focus();
            await profileModal.primaryEmailInput.blur();

            // * Validation error is shown
            await expect(profileModal.container.locator('#error_primaryEmail')).toHaveText(
                'Please enter a valid email address.',
            );
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify changing to an email already used by another account shows an error.
     */
    test('MM-T2067 email address already taken error', async ({pw}) => {
        const {adminClient, profileModal, restore, user} = await setup(pw);
        try {
            const otherUser = await adminClient.createUser(await pw.random.user('other'), '', '');

            // # Try to change the email to the other user's email
            await profileModal.changeEmail(otherUser.email, user.password);

            // * Error is shown
            await expect(profileModal.container.locator('#serverError')).toHaveText(
                'An account with that email already exists.',
            );
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify an email confirmation mismatch shows an error.
     */
    test("MM-T2068 email address and confirmation don't match", async ({pw}) => {
        const {profileModal, restore} = await setup(pw);
        try {
            // # Type an email and leave the confirmation empty
            await profileModal.openSection('email');
            await profileModal.primaryEmailInput.fill('random@example.com');
            await profileModal.confirmEmailInput.clear();

            // The input validates on blur, and only once the newly focused element is clicked
            await profileModal.currentPasswordInput.click();
            await profileModal.currentPasswordInput.fill('randompass');

            // * Mismatch error is shown
            await expect(profileModal.container.locator('#error_confirmEmail')).toHaveText(
                'The new emails you entered do not match.',
            );
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify a user can update their email and verify it through the email notification.
     */
    test('MM-T2069 Email: Can update email address and verify through email notification', async ({pw}) => {
        test.setTimeout(120000);
        const {channelsPage, page, profileModal, restore, siteName, user} = await setup(pw);
        try {
            const {email} = randomEmail(pw);
            const started = new Date();

            // # Change the email and close the modal
            await profileModal.changeEmail(email, user.password);
            await expect(profileModal.getSectionEditButton('email')).toBeVisible();
            await profileModal.closeModal();

            // * The announcement bar asks to verify the address
            // The id fallback covers a webapp build whose loaded en catalog lacks this string and renders the raw message id
            await expect(announcementBar(page)).toContainText(
                /Check your email inbox to verify the address\.|announcement_bar\.error\.email_verification_required/,
            );

            // # Reload the page
            await page.reload();

            // * The verification message is no longer shown
            await channelsPage.toBeVisible();
            await expect(announcementBar(page)).toHaveCount(0);

            // * The verification email has the expected subject and body
            const mail = await getRecentEmail(email, {receivedAfter: started});
            expect(mail.subject).toBe(`[${siteName}] Verify new email address`);
            expect(mail.body.text).toContain('You successfully updated your email');

            // # Follow the verification link
            await page.goto(extractEmailLink(mail, '/do_verify_email'));

            // * The old address is notified of the change
            const changed = await getRecentEmail(user.email, {receivedAfter: started});
            expect(changed.subject).toBe(`[${siteName}] Your email address has changed`);

            // * The new email is shown in the profile
            await channelsPage.goto();
            await channelsPage.toBeVisible();
            const modal = await channelsPage.openProfileModal();
            await expect(modal.container.locator('#emailDesc')).toHaveText(email);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the email verification link works after the user logs out.
     */
    test('MM-T2073 Verify email verification message after logout', async ({pw}) => {
        test.setTimeout(120000);
        const {channelsPage, page, profileModal, restore, siteName, user} = await setup(pw);
        try {
            const {email} = randomEmail(pw);
            const started = new Date();

            // # Change the email, close the modal and log out
            await profileModal.changeEmail(email, user.password);
            await expect(profileModal.getSectionEditButton('email')).toBeVisible();
            await profileModal.closeModal();
            await channelsPage.logout();

            // * The verification email has the expected subject and body
            const mail = await getRecentEmail(email, {receivedAfter: started});
            expect(mail.subject).toBe(`[${siteName}] Verify new email address`);
            expect(mail.body.text).toContain('You successfully updated your email');

            // # Open the verification link
            await page.goto(extractEmailLink(mail, '/do_verify_email'));

            // * The login page shows the email verified banner
            await expect(page.locator('.AlertBanner.success')).toContainText('Email Verified');

            // # Log in with the new email
            const loginPage = new LoginPage(page);
            await loginPage.loginInput.fill(email);
            await loginPage.passwordInput.fill(user.password);
            await loginPage.signInButton.click();

            // * No verification message is shown
            await channelsPage.toBeVisible();
            await expect(announcementBar(page)).toHaveCount(0);
        } finally {
            await restore();
        }
    });
});
