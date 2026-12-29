// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

// These tests exercise the license upload preview/diff flow. The preview and upload endpoints
// need real signed license bytes, so the network is stubbed and a dummy file is fed to the hidden file
// input. They reproduce two reported issues:
//   1. After uploading a new license, the success screen showed the previous tier and the License page
//      did not refresh.
//   2. Re-uploading the currently applied license was not handled gracefully.

const OLD_LICENSE_ID = 'old-license-id-0000000000000';

// Current (already applied) license, as returned by GET /license/client.
const currentClientLicense = buildClientLicense({
    id: OLD_LICENSE_ID,
    skuName: 'Professional',
    skuShortName: 'professional',
    users: '100',
});

// New license returned by the preview/upload endpoints (an upgrade to Enterprise).
const newLicense = buildLicense({
    id: 'new-license-id-0000000000000',
    skuName: 'Enterprise',
    skuShortName: 'enterprise',
    users: 500,
});

async function selectLicenseFile(page: Page) {
    await page
        .getByTestId('EnterpriseEditionLeftPanel')
        .locator('input[type="file"]')
        .setInputFiles({
            name: 'test-license.mattermost-license',
            mimeType: 'application/octet-stream',
            buffer: Buffer.from('dummy-license-content'),
        });
}

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminUser} = await pw.initSetup();

    const {page} = await pw.testBrowser.login(adminUser);
    return page;
}

/**
 * @objective Verify the success screen shows the newly uploaded license tier and the License page refreshes after closing the modal.
 */
test(
    'Shows the newly uploaded license tier on success and refreshes the page after closing',
    {tag: '@system_console'},
    async ({pw}) => {
        const page = await setup(pw);

        // # Serve the displayed license from a mutable holder so the new license is only reported after the modal closes
        let clientLicense: Record<string, string> = currentClientLicense;
        await page.route('**/api/v4/license/client*', (route) => route.fulfill({json: clientLicense}));

        // # Preview and upload both return the new Enterprise license
        await page.route('**/api/v4/license/preview', (route) => route.fulfill({json: newLicense}));
        await page.route('**/api/v4/license', (route) => {
            if (route.request().method() === 'POST') {
                return route.fulfill({json: newLicense});
            }
            return route.fallback();
        });

        await page.goto('/admin_console/about/license');

        // * The page initially shows the current Professional license
        await expect(page.locator('.EnterpriseEditionLeftPanel__Title')).toContainText('Mattermost Professional');

        // # Select a license file to open the upload modal
        await selectLicenseFile(page);

        // * The diff view compares the current and new license tiers
        const modal = page.locator('#UploadLicenseModal');
        await expect(modal).toBeVisible();
        await expect(modal.getByText('Review License Changes')).toBeVisible();
        // # The license tier is the first row of the diff table
        await expect(modal.locator('.diff-current').first()).toContainText('Professional');
        await expect(modal.locator('.diff-new').first()).toContainText('Enterprise');

        // # Apply the new license
        await modal.locator('#confirm-button').click();

        // * The success screen reflects the newly uploaded tier, not the previous one
        await expect(modal.getByText('New license successfully applied')).toBeVisible();
        await expect(modal.locator('.subtitle')).toContainText('Enterprise');
        await expect(modal.locator('.subtitle')).not.toContainText('Professional');

        // # By the time the admin closes the modal, the server reports the new license
        clientLicense = buildClientLicense({
            id: newLicense.id,
            skuName: 'Enterprise',
            skuShortName: 'enterprise',
            users: '500',
        });
        await modal.locator('#done-button').click();
        await expect(modal).not.toBeVisible();

        // * The License page refreshes to the new license without a manual reload
        await expect(page.locator('.EnterpriseEditionLeftPanel__Title')).toContainText('Mattermost Enterprise');
    },
);

/**
 * @objective Verify re-uploading the currently applied license warns that it is already active and leaves it unchanged.
 */
test(
    'Warns when re-uploading the currently applied license and leaves it unchanged',
    {tag: '@system_console'},
    async ({pw}) => {
        const page = await setup(pw);

        // # The displayed license stays Professional throughout
        await page.route('**/api/v4/license/client*', (route) => route.fulfill({json: currentClientLicense}));

        // # Preview and upload return the license that is already applied (same id)
        const sameLicense = buildLicense({
            id: OLD_LICENSE_ID,
            skuName: 'Professional',
            skuShortName: 'professional',
            users: 100,
        });
        await page.route('**/api/v4/license/preview', (route) => route.fulfill({json: sameLicense}));
        await page.route('**/api/v4/license', (route) => {
            if (route.request().method() === 'POST') {
                return route.fulfill({json: sameLicense});
            }
            return route.fallback();
        });

        await page.goto('/admin_console/about/license');
        await expect(page.locator('.EnterpriseEditionLeftPanel__Title')).toContainText('Mattermost Professional');

        // # Select the same license file to open the upload modal
        await selectLicenseFile(page);

        // * The diff view warns that the license is already active
        const modal = page.locator('#UploadLicenseModal');
        await expect(modal.getByText('This license is already active')).toBeVisible();

        // # Apply it anyway
        await modal.locator('#confirm-button').click();

        // * The flow completes and the modal can be closed
        await expect(modal.getByText('New license successfully applied')).toBeVisible();
        await modal.locator('#done-button').click();
        await expect(modal).not.toBeVisible();

        // * The applied license is unchanged and the page remains functional
        await expect(page.locator('.EnterpriseEditionLeftPanel__Title')).toContainText('Mattermost Professional');
    },
);

// Build a License object matching the shape returned by POST /license/preview
// and POST /license (server model.License serialized to JSON).
function buildLicense({
    id,
    skuName,
    skuShortName,
    users,
}: {
    id: string;
    skuName: string;
    skuShortName: string;
    users: number;
}) {
    const now = Date.now();
    return {
        id,
        issued_at: now,
        starts_at: now,
        expires_at: now + 365 * 24 * 60 * 60 * 1000,
        customer: {
            id: 'customer-id',
            name: 'Test Customer',
            email: 'test@example.com',
            company: 'Test Company',
        },
        features: {
            users,
            ldap: true,
            ldap_groups: true,
            mfa: true,
            google_oauth: true,
            office365_oauth: true,
            compliance: true,
            cluster: true,
            metrics: true,
            mhpns: true,
            saml: true,
            elastic_search: true,
            announcement: true,
            theme_management: true,
            email_notification_contents: true,
            data_retention: true,
            message_export: true,
            custom_permissions_schemes: true,
            custom_terms_of_service: true,
            guest_accounts: true,
            guest_accounts_permissions: true,
        },
        sku_name: skuName,
        sku_short_name: skuShortName,
        is_gov_sku: false,
    };
}

// Build a ClientLicense object (old format) matching GET /license/client.
// All values are strings, as produced by the server.
function buildClientLicense({
    id,
    skuName,
    skuShortName,
    users,
}: {
    id: string;
    skuName: string;
    skuShortName: string;
    users: string;
}) {
    const now = Date.now();
    return {
        IsLicensed: 'true',
        IsTrial: 'false',
        Id: id,
        SkuName: skuName,
        SkuShortName: skuShortName,
        Users: users,
        IssuedAt: String(now),
        StartsAt: String(now),
        ExpiresAt: String(now + 365 * 24 * 60 * 60 * 1000),
        Name: 'Test Customer',
        Email: 'test@example.com',
        Company: 'Test Company',
        IsGovSku: 'false',
        LDAP: 'true',
        LDAPGroups: 'true',
        MFA: 'true',
        SAML: 'true',
        Cluster: 'true',
        Metrics: 'true',
        GoogleOAuth: 'true',
        Office365OAuth: 'true',
        OpenId: 'true',
        Compliance: 'true',
        MHPNS: 'true',
        Announcement: 'true',
        Elasticsearch: 'true',
        DataRetention: 'true',
        IDLoadedPushNotifications: 'true',
        EmailNotificationContents: 'true',
        MessageExport: 'true',
        CustomPermissionsSchemes: 'true',
        GuestAccounts: 'true',
        GuestAccountsPermissions: 'true',
        CustomTermsOfService: 'true',
        LockTeammateNameDisplay: 'true',
        Cloud: 'false',
        SharedChannels: 'true',
        RemoteClusterService: 'true',
        OutgoingOAuthConnections: 'true',
    };
}
