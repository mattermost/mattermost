// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {escapeRegExp, expect} from '@mattermost/playwright-lib';

export type DiscoverableFeature = {sidebarName: string; featureDiscoveryTitle: string};

export const professionalPaidFeatures: DiscoverableFeature[] = [
    {sidebarName: 'System-wide Notifications', featureDiscoveryTitle: 'custom announcement banners'},
    {sidebarName: 'AD/LDAP', featureDiscoveryTitle: 'LDAP'},
    {sidebarName: 'SAML 2.0', featureDiscoveryTitle: 'SAML'},
    {sidebarName: 'OpenID Connect', featureDiscoveryTitle: 'OpenID Connect'},
    {sidebarName: 'Guest Access', featureDiscoveryTitle: 'guest accounts'},
];

export const enterprisePaidFeatures: DiscoverableFeature[] = [
    {sidebarName: 'Groups', featureDiscoveryTitle: 'Active Directory/LDAP groups'},
    {
        sidebarName: 'Delegated Granular Administration',
        featureDiscoveryTitle: 'controlled access to the System Console',
    },
    {
        sidebarName: 'Data Retention Policy',
        featureDiscoveryTitle: 'Create data retention schedules with Mattermost Enterprise',
    },
    {sidebarName: 'Compliance Export', featureDiscoveryTitle: 'Run compliance exports with Mattermost Enterprise'},
    {
        sidebarName: 'Custom Terms of Service',
        featureDiscoveryTitle: 'Create custom terms of service with Mattermost Enterprise',
    },
];

/** Opens a System Console sidebar entry and verifies its feature discovery page shows the expected title. */
export async function openFeatureDiscovery(page: Page, {sidebarName, featureDiscoveryTitle}: DiscoverableFeature) {
    // # Open the feature from the System Console sidebar; an unlicensed server adds a lock icon glyph after gated links
    await page
        .getByTestId('admin-sidebar')
        .getByRole('link', {name: new RegExp(`^${escapeRegExp(sidebarName)}\\s*\\p{Co}?$`, 'u')})
        .click();

    // * Verify the feature discovery page for that feature is shown
    await expect(page.getByTestId('featureDiscovery_title')).toContainText(featureDiscoveryTitle);
}

/** Mocks whether a trial license has been used before on this server. The webapp compares against the string 'true'. */
export async function mockPreviousTrial(page: Page, trialed: boolean) {
    await page.route('**/api/v4/trial-license/prev', (route) =>
        route.fulfill({status: 200, json: {IsLicensed: String(trialed), IsTrial: String(trialed)}}),
    );
}
