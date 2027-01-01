// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, extractEmailLink, getRandomId, getRecentEmail, test} from '@mattermost/playwright-lib';

function verificationNotice(page: Page) {
    return page.locator('.announcement-bar').filter({
        hasText: /Check your email inbox to verify the address|email_verification_required/,
    });
}

/**
 * @objective Verify saving the current email does not ask for verification.
 */
test('MM-T2065 saving the current email shows no verification notice', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();

    // # Require verification, then save the address that is already confirmed
    const {restore} = await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: true}});
    try {
        await adminClient.verifyUserEmailById(user.id);
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const profile = await channelsPage.openProfileModal();
        await profile.changeEmail(user.email, user.password);

        // * The section closes and no verification notice appears
        await expect(profile.getSectionEditButton('email')).toBeVisible();
        await profile.closeModal();
        await expect(verificationNotice(page)).not.toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify a blank email is rejected.
 */
test('MM-T2066 email address is required', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Email and leave New Email blank
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('email');
    await profile.primaryEmailInput.click();
    await profile.primaryEmailInput.blur();

    // * A valid email is required
    await expect(profile.container.locator('#error_primaryEmail')).toHaveText('Please enter a valid email address.');
    await profile.closeModal();
});

/**
 * @objective Verify an email another account already uses is rejected.
 */
test('MM-T2067 email address already taken', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'taken'});

    // # Save the other account's email
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('email');
    await profile.primaryEmailInput.fill(otherUser.email);
    await profile.confirmEmailInput.fill(otherUser.email);
    await profile.currentPasswordInput.fill(user.password);
    await profile.saveButton.click();

    // * The server reports that the email exists
    await expect(profile.container.locator('#serverError')).toHaveText('An account with that email already exists.');
    await profile.closeModal();
});

/**
 * @objective Verify mismatched email fields are rejected.
 */
test('MM-T2068 email and confirmation must match', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Enter an email and leave the confirmation blank
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('email');
    await profile.primaryEmailInput.fill('random@example.com');
    await profile.confirmEmailInput.click();
    await profile.confirmEmailInput.blur();

    // * The two emails must match
    await expect(profile.container.locator('#error_confirmEmail')).toHaveText(
        'The new emails you entered do not match.',
    );
    await profile.closeModal();
});

/**
 * @objective Verify a new email is confirmed from the verification message.
 */
test('MM-T2069 new email is verified from the notification', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const email = `new${getRandomId()}@example.com`;

    // # Require verification and save a new address
    const {restore} = await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: true}});
    try {
        await adminClient.verifyUserEmailById(user.id);
        const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;
        const started = new Date();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const profile = await channelsPage.openProfileModal();
        await profile.changeEmail(email, user.password);
        await expect(profile.getSectionEditButton('email')).toBeVisible();
        await profile.closeModal();

        // * The channel asks the user to check the new inbox, and a reload clears that notice
        await expect(verificationNotice(page)).toBeVisible();
        await page.reload();
        await channelsPage.toBeVisible();
        await expect(verificationNotice(page)).not.toBeVisible();

        // # Open the verification link from the new inbox
        const verifyMail = await getRecentEmail(email, {receivedAfter: started});
        expect(verifyMail.subject).toBe(`[${siteName}] Verify new email address`);
        expect(emailText(verifyMail)).toContain('You successfully updated your email');
        await page.goto(extractEmailLink(mailWithText(verifyMail), '/do_verify_email'));
        await channelsPage.toBeVisible();

        // * The previous inbox is told the address changed, and Profile shows the new one
        const changed = await getRecentEmail(user.email, {receivedAfter: started});
        expect(changed.subject).toBe(`[${siteName}] Your email address has changed`);
        const confirmed = await channelsPage.openProfileModal();
        await expect(confirmed.container.locator('#emailDesc')).toHaveText(email);
        await confirmed.closeModal();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify the email notice is gone after confirming the address from the login page.
 */
test('MM-T2073 verified email has no notice after login', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const email = `out${getRandomId()}@example.com`;

    // # Require verification, save a new address, and log out
    const {restore} = await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: true}});
    try {
        await adminClient.verifyUserEmailById(user.id);
        const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;
        const started = new Date();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const profile = await channelsPage.openProfileModal();
        await profile.changeEmail(email, user.password);
        await expect(profile.getSectionEditButton('email')).toBeVisible();
        await profile.closeModal();
        await channelsPage.logout();

        // # Open the verification link while logged out
        const verifyMail = await getRecentEmail(email, {receivedAfter: started});
        expect(verifyMail.subject).toBe(`[${siteName}] Verify new email address`);
        expect(emailText(verifyMail)).toContain('You successfully updated your email');
        await page.goto(extractEmailLink(mailWithText(verifyMail), '/do_verify_email'));

        // * Login shows the address is verified, and the channel has no verification notice
        await expect(page.locator('.AlertBanner.success')).toContainText('Email Verified');
        await signIn(page, email, user.password);
        await channelsPage.toBeVisible();
        await expect(verificationNotice(page)).not.toBeVisible();
    } finally {
        await restore();
    }
});

function emailText(mail: {body: {text: string; html: string}}) {
    return `${mail.body.text}\n${mail.body.html}`;
}

function mailWithText(mail: Awaited<ReturnType<typeof getRecentEmail>>) {
    return {...mail, body: {...mail.body, text: emailText(mail)}};
}

async function signIn(page: Page, loginId: string, password: string) {
    await page.locator('#input_loginId').fill(loginId);
    await page.locator('#input_password-input').fill(password);
    await page.getByRole('button', {name: 'Log in'}).click();
}
