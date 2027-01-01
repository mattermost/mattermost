// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Client} from 'pg';
import type {Page} from '@playwright/test';

import type {ChannelsPage} from '@mattermost/playwright-lib';
import {expect, getRecentEmail, test, testConfig} from '@mattermost/playwright-lib';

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
    const staleAt = Date.UTC(2020, 5, 15, 15, 4);
    await setLastPasswordUpdate(user.id, staleAt);
    const started = new Date();

    // # Open Security while the saved password time is still the old one, then save a new password
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSecurityTab();
    const description = profile.container.locator('#passwordDesc');
    const staleLabel = await passwordUpdatedLabel(page, staleAt);
    await expect(description).toHaveText(staleLabel);
    await profile.container.locator('#passwordEdit').click();
    await expect(profile.container.locator('#newPassword')).toBeVisible();
    await fillPasswords(profile, user.password, replacementPassword, replacementPassword);
    const earliest = Date.now();
    await profile.saveButton.click();

    // * The description shows this change, not the old time, and the inbox has the notice
    await expect(description).not.toHaveText(staleLabel);
    const latest = Date.now();
    const shown = normalizeSpaces(await description.innerText());
    const accepted = new Set<string>();
    for (const timestamp of minuteRange(earliest, latest)) {
        accepted.add(normalizeSpaces(await passwordUpdatedLabel(page, timestamp)));
    }
    expect(accepted).toContain(shown);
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

async function setLastPasswordUpdate(userId: string, timestamp: number) {
    const client = new Client({connectionString: testConfig.postgresUrl});
    await client.connect();
    try {
        const result = await client.query('UPDATE users SET lastpasswordupdate = $1 WHERE id = $2', [
            timestamp,
            userId,
        ]);
        expect(result.rowCount).toBe(1);
    } finally {
        await client.end();
    }
}

async function passwordUpdatedLabel(page: Page, timestamp: number) {
    return page.evaluate((value) => {
        const date = new Intl.DateTimeFormat('en', {day: '2-digit', month: 'short', year: 'numeric'}).format(value);
        const time = new Intl.DateTimeFormat('en', {hour: '2-digit', minute: '2-digit', hour12: true}).format(value);
        return `Last updated ${date} at ${time}`;
    }, timestamp);
}

function minuteRange(earliest: number, latest: number) {
    const first = Math.floor(earliest / 60_000) * 60_000;
    const last = Math.floor(latest / 60_000) * 60_000;
    const timestamps = [];
    for (let timestamp = first; timestamp <= last; timestamp += 60_000) {
        timestamps.push(timestamp);
    }
    return timestamps;
}

function normalizeSpaces(value: string) {
    return value.replace(/\s+/g, ' ').trim();
}
