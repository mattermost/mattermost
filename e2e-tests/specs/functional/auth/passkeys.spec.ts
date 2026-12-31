// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {CDPSession, Page} from '@playwright/test';

import {LicenseSkus, expect, test, testConfig} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

// A platform authenticator that answers every WebAuthn prompt as if the user touched it, so the browser never
// shows a dialog.
async function addVirtualAuthenticator(page: Page) {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('WebAuthn.enable');
    const {authenticatorId} = await cdp.send('WebAuthn.addVirtualAuthenticator', {
        options: {
            protocol: 'ctap2',
            transport: 'internal',
            hasResidentKey: true,
            hasUserVerification: true,
            isUserVerified: true,
            automaticPresenceSimulation: true,
        },
    });
    return {cdp, authenticatorId};
}

async function storedPasskeys(cdp: CDPSession, authenticatorId: string) {
    const {credentials} = await cdp.send('WebAuthn.getCredentials', {authenticatorId});
    return credentials.length;
}

// Passkeys need the flag, a license, and a Site URL the browser can reach: testcontainers mode boots with an
// internal http Site URL, which passkeys refuse (http is allowed only for localhost). ensureSiteUrl() skips against
// an external server, whose own Site URL is the one the browser uses. Container-runner mode has no usable URL: the
// browser reaches the server at http://server:8065, which is neither https nor localhost.
async function setupPasskeys(pw: PlaywrightExtended) {
    test.skip(
        testConfig.containerRunner,
        'Passkeys need https or localhost; container-runner mode serves http://server:8065',
    );
    // The Site URL goes first: changing it restarts the server, which drops a feature flag patched before it.
    if (testConfig.useTestContainers) {
        await pw.ensureSiteUrl();
    }
    await pw.ensureFeatureFlag('Passkeys', true);
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const setup = await pw.initSetup();
    const license = await setup.adminClient.getClientLicenseOld();
    const enterpriseOrHigher: string[] = [LicenseSkus.Enterprise, LicenseSkus.EnterpriseAdvanced, LicenseSkus.Entry];
    test.skip(
        !enterpriseOrHigher.includes(license.SkuShortName),
        'Skipping test - passkeys need an Enterprise or higher license',
    );

    const {ServiceSettings: found} = await setup.adminClient.getConfig();
    await setup.adminClient.patchConfig({
        ServiceSettings: {
            EnablePasskeyEnrollment: true,
            PasskeyEnrollmentPrompt: 'after_login',
            EnablePasskeyLogin: false,
        },
    });
    const restore = () =>
        setup.adminClient.patchConfig({
            ServiceSettings: {
                EnablePasskeyEnrollment: found.EnablePasskeyEnrollment,
                PasskeyEnrollmentPrompt: found.PasskeyEnrollmentPrompt,
                EnablePasskeyLogin: found.EnablePasskeyLogin,
            },
        });

    return {...setup, restore};
}

const enrollmentUrl = /\/login\/passkey\/enroll/;

/**
 * @objective Verify a user adds a passkey on the page shown after password login, lands where they were going, and
 * can then log in with that passkey.
 *
 * @precondition
 * Chromium, for its virtual authenticator. A licensed server whose Site URL is reachable from the browser.
 */
test(
    'adds a passkey after password login and logs in with it',
    {tag: '@authentication'},
    async ({pw, page, browserName}) => {
        test.skip(browserName !== 'chromium', 'Virtual authenticators are only available in Chromium');

        const {adminClient, user, team, restore} = await setupPasskeys(pw);
        try {
            const {cdp, authenticatorId} = await addVirtualAuthenticator(page);
            const destination = `/${team.name}/channels/off-topic`;

            // # Open a channel while logged out, then log in with a password
            await pw.hasSeenLandingPage();
            await page.goto(destination);
            await pw.loginPage.toBeVisible();
            await pw.loginPage.login(user);

            // * Verify the enrollment page is shown
            await expect(page).toHaveURL(enrollmentUrl);
            await expect(page.getByRole('heading', {name: 'Add a passkey'})).toBeVisible();

            // # Add a passkey
            await page.getByRole('button', {name: 'Add passkey'}).click();

            // * Verify the user lands on the channel they opened, and the authenticator holds the new passkey
            await expect(page).toHaveURL(new RegExp(`${destination}$`));
            await pw.channelsPage.toBeVisible();
            expect(await storedPasskeys(cdp, authenticatorId)).toBe(1);

            // # Log out, turn on passkey login, and log in with the passkey
            await pw.channelsPage.logout();
            await pw.loginPage.expectOnLoginPage();
            await adminClient.patchConfig({ServiceSettings: {EnablePasskeyLogin: true}});
            // The virtual authenticator answers passkey autofill on its own and would log in before the page is
            // checked, so turn autofill off and log in with the Passkey button.
            await page.addInitScript(() => {
                PublicKeyCredential.isConditionalMediationAvailable = async () => false;
            });
            await pw.loginPage.goto();
            await pw.loginPage.toBeVisible();
            await page.locator('#passkey').click();

            // * Verify the user is logged in, without the enrollment page
            await pw.loginPage.expectNotOnLoginPage();
            await pw.channelsPage.toBeVisible();

            // # Open Profile -> Security
            const profileModal = await pw.channelsPage.openProfileModal();
            await profileModal.openSecurityTab();

            // * Verify the passkey is listed
            await expect(profileModal.securityTab.container.getByText('1 passkey', {exact: true})).toBeVisible();
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify skipping the enrollment page continues to where the user was going, and the page is offered again
 * at the next password login.
 *
 * @precondition
 * Chromium, for its virtual authenticator. A licensed server whose Site URL is reachable from the browser.
 */
test(
    'offers the enrollment page again at the next login after Skip',
    {tag: '@authentication'},
    async ({pw, page, browserName}) => {
        test.skip(browserName !== 'chromium', 'Virtual authenticators are only available in Chromium');

        const {user, team, restore} = await setupPasskeys(pw);
        try {
            await addVirtualAuthenticator(page);
            const destination = `/${team.name}/channels/off-topic`;

            // # Open a channel while logged out, then log in with a password
            await pw.hasSeenLandingPage();
            await page.goto(destination);
            await pw.loginPage.toBeVisible();
            await pw.loginPage.login(user);

            // # Skip the enrollment page
            await expect(page).toHaveURL(enrollmentUrl);
            await page.getByRole('button', {name: 'Skip'}).click();

            // * Verify the user lands on the channel they opened
            await expect(page).toHaveURL(new RegExp(`${destination}$`));
            await pw.channelsPage.toBeVisible();

            // # Log out and log in with a password again
            await pw.channelsPage.logout();
            await pw.loginPage.expectOnLoginPage();
            await pw.loginPage.goto();
            await pw.loginPage.toBeVisible();
            await pw.loginPage.login(user);

            // * Verify the enrollment page is shown again
            await expect(page).toHaveURL(enrollmentUrl);
            await expect(page.getByRole('heading', {name: 'Add a passkey'})).toBeVisible();
        } finally {
            await restore();
        }
    },
);
