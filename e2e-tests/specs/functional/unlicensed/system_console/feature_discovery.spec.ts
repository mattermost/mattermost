// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    enterprisePaidFeatures,
    mockPreviousTrial,
    openFeatureDiscovery,
    professionalPaidFeatures,
} from './feature_discovery_helpers';

/** Feature discovery only renders on an unlicensed, self-hosted server. */
async function openConsoleOnUnlicensedSelfHosted(pw: PlaywrightExtended) {
    await pw.requireUnlicensedServer();

    const {adminUser, adminClient} = await pw.initSetup();
    return {adminClient, ...(await pw.testBrowser.login(adminUser))};
}

test.describe('Feature discovery self hosted', () => {
    /**
     * @objective Verify every feature discovery page exists and its calls to action open in a new tab with a link
     */
    test('MM-T4035 Make Sure All Feature Discoveries Exist', {tag: '@system_console'}, async ({pw}) => {
        const {systemConsolePage} = await openConsoleOnUnlicensedSelfHosted(pw);

        // # Open the System Console
        await systemConsolePage.goto();

        for (const feature of [
            {sidebarName: 'AD/LDAP', featureDiscoveryTitle: 'LDAP'},
            {sidebarName: 'SAML 2.0', featureDiscoveryTitle: 'SAML'},
            {sidebarName: 'OpenID Connect', featureDiscoveryTitle: 'OpenID Connect'},
            {sidebarName: 'Groups', featureDiscoveryTitle: 'Active Directory/LDAP groups'},
            {sidebarName: 'Compliance Export', featureDiscoveryTitle: 'compliance exports'},
            {
                sidebarName: 'Delegated Granular Administration',
                featureDiscoveryTitle: 'controlled access to the System Console',
            },
            {sidebarName: 'Custom Terms of Service', featureDiscoveryTitle: 'custom terms of service'},
            {sidebarName: 'System-wide Notifications', featureDiscoveryTitle: 'custom announcement banners'},
            {sidebarName: 'Guest Access', featureDiscoveryTitle: 'guest accounts'},
        ]) {
            await openFeatureDiscovery(systemConsolePage, feature);

            // * Verify each link-style call to action has a target and opens in a new tab (the Learn more link is
            // always rendered, so wait for it before taking the snapshot of links)
            await expect(systemConsolePage.featureDiscovery.linkCallsToAction.first()).toBeVisible();
            for (const link of await systemConsolePage.featureDiscovery.linkCallsToAction.all()) {
                await expect(link).toHaveAttribute('href', /.+/);
                await expect(link).toHaveAttribute('target', '_blank');
            }
        }
    });

    /**
     * @objective Verify feature discovery offers a trial start when no trial has been done before
     *
     * @precondition
     * An Enterprise-ready build: Team Edition builds always show the post-trial calls to action
     */
    test(
        'MM-T5123 Self-Hosted | feature discovery shows option to start trial when no trial has ever been done before',
        {tag: '@system_console'},
        async ({pw}) => {
            const {page, systemConsolePage, adminClient} = await openConsoleOnUnlicensedSelfHosted(pw);
            const config = await adminClient.getClientConfig();
            test.skip(config.BuildEnterpriseReady !== 'true', 'Skipping test - Team Edition has no trial option');

            // # Mock that no trial was ever started, then open the System Console
            await mockPreviousTrial(page, false);
            await systemConsolePage.goto();

            for (const feature of [...professionalPaidFeatures, ...enterprisePaidFeatures]) {
                await openFeatureDiscovery(systemConsolePage, feature);

                // * Verify the Start trial button is offered
                await expect(systemConsolePage.featureDiscovery.startTrialButton).toBeVisible();
            }
        },
    );

    /**
     * @objective Verify feature discovery for professional features does not offer a trial once a trial has been used
     *
     * The legacy "Purchase a license" button no longer exists: after a previous trial the primary action is Contact sales.
     */
    test(
        'MM-T5124 Self-Hosted | professional features show a purchase option when a trial has been done before',
        {tag: '@system_console'},
        async ({pw}) => {
            const {page, systemConsolePage} = await openConsoleOnUnlicensedSelfHosted(pw);

            // # Mock that a trial was already used, then open the System Console
            await mockPreviousTrial(page, true);
            await systemConsolePage.goto();

            for (const feature of professionalPaidFeatures) {
                await openFeatureDiscovery(systemConsolePage, feature);

                // * Verify there is no trial button and the primary action is enabled
                await expect(systemConsolePage.featureDiscovery.startTrialButton).toHaveCount(0);
                await expect(systemConsolePage.featureDiscovery.primaryCallToAction).toBeEnabled();
            }
        },
    );

    /**
     * @objective Verify feature discovery for enterprise features shows Contact sales when a trial has been done before
     */
    test(
        'MM-T5125 Self-Hosted | enterprise features show Contact sales when a trial has been done before',
        {tag: '@system_console'},
        async ({pw}) => {
            const {page, systemConsolePage} = await openConsoleOnUnlicensedSelfHosted(pw);

            // # Mock that a trial was already used, then open the System Console
            await mockPreviousTrial(page, true);
            await systemConsolePage.goto();

            for (const feature of enterprisePaidFeatures) {
                await openFeatureDiscovery(systemConsolePage, feature);

                // * Verify the primary action is an enabled Contact sales button
                const primary = systemConsolePage.featureDiscovery.primaryCallToAction;
                await expect(primary).toHaveText('Contact sales');
                await expect(primary).toBeEnabled();
            }
        },
    );
});
