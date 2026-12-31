// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import os from 'node:os';

import {expect, test} from '@playwright/test';
import type {PluginManifest} from '@mattermost/types/plugins';

import {callsPluginId} from './constant';
import {UNLICENSED_BOOT_ENV} from './containers/env_baseline';
import {restartMattermostContainer} from './containers/stack';
import {getAdminClient} from './server/init';
import {requireSubpathServer} from './server/server_env';
import {testConfig} from './test_config';

export async function shouldHaveCallsEnabled(enabled = true) {
    const {adminClient} = await getAdminClient();
    const config = await adminClient.getConfig();

    const callsEnabled = config.PluginSettings.PluginStates[callsPluginId].Enable;

    const matched = callsEnabled === enabled;
    expect(matched, matched ? '' : `Calls expect "${enabled}" but actual "${callsEnabled}"`).toBeTruthy();
}

export async function shouldHaveFeatureFlag(name: string, value: string | boolean) {
    const {adminClient} = await getAdminClient();
    const config = await adminClient.getConfig();

    const matched = config.FeatureFlags[name] === value;
    expect(
        matched,
        matched ? '' : `FeatureFlags["${name}'] expect "${value}" but actual "${config.FeatureFlags[name]}"`,
    ).toBeTruthy();
}

export async function shouldRunInLinux() {
    const platform = os.platform();
    expect(platform, 'Run in Linux or Playwright docker image only').toBe('linux');
}

export async function ensureLicense() {
    test.skip(testConfig.unlicensedMode, 'Skipping test - the server is booted unlicensed (PW_SERVER_LICENSE=none)');

    const {adminClient} = await getAdminClient();
    let license = await adminClient.getClientLicenseOld();

    if (license?.IsLicensed !== 'true') {
        const config = await adminClient.getClientConfig();
        expect(
            config.ServiceEnvironment === 'dev',
            'The trial license request fails in the local development environment. Please manually upload the test license.',
        ).toBeFalsy();

        await requestTrialLicense();

        license = await adminClient.getClientLicenseOld();
    }

    expect(license?.IsLicensed === 'true', 'Ensure server has license').toBeTruthy();
}

export async function requestTrialLicense() {
    const {adminClient} = await getAdminClient();
    const admin = await adminClient.getMe();
    try {
        await adminClient.requestTrialLicense({
            receive_emails_accepted: true,
            terms_accepted: true,
            users: 100,
            contact_name: admin.first_name + ' ' + admin.last_name,
            contact_email: admin.email,
            company_name: 'Mattermost Playwright E2E Tests',
            company_size: '101-250',
            company_country: 'United States',
        });
    } catch (error) {
        expect(error, 'Failed to request trial license').toBeFalsy();
        throw error;
    }
}

/**
 * Removes the server license for a spec that checks unlicensed behavior. Pair it with restoreLicense() in a
 * finally block, and tag the spec with the literal '@license_removal' (the dispatcher reads tag strings, not constants) so CI runs it after the specs that need a license.
 *
 * Skips the test unless the license can be put back: Testcontainers with the license in MM_LICENSE. Otherwise the
 * license is left alone, so a spec never leaves the server unlicensed with no way back.
 */
export async function removeLicense() {
    // Already unlicensed from boot, and nothing to restore
    if (testConfig.unlicensedMode) {
        return;
    }

    test.skip(
        !testConfig.useTestContainers || !process.env.MM_LICENSE,
        'Skipping test - removing the license requires PW_USE_TESTCONTAINERS=true and the license in MM_LICENSE, so it can be restored',
    );

    // MM_LICENSE overrides every other license source and is reloaded whenever caches are invalidated, so the
    // removeLicense API alone leaves the server licensed: boot without it, then drop any license kept in the database.
    // An enterprise server without a license is also given a Mattermost Entry license (reported as licensed) unless
    // that flag is off, so boot with it off to get a truly unlicensed server.
    await restartMattermostContainer(UNLICENSED_BOOT_ENV);

    try {
        const {adminClient} = await getAdminClient();
        await adminClient.removeLicense();

        const license = await adminClient.getClientLicenseOld();
        expect(license.IsLicensed, 'Server should be unlicensed after removing the license').toBe('false');
    } catch (error) {
        // Never leave the server unlicensed when the caller's try/finally has not started yet
        await restoreLicense();
        throw error;
    }
}

/**
 * Puts back the license from MM_LICENSE after removeLicense(), by restarting the Testcontainers server, which
 * reloads it from the env. Never requests a trial.
 */
export async function restoreLicense() {
    if (testConfig.unlicensedMode) {
        return;
    }

    expect(
        testConfig.useTestContainers && process.env.MM_LICENSE,
        'restoreLicense requires PW_USE_TESTCONTAINERS=true and MM_LICENSE',
    ).toBeTruthy();

    await restartMattermostContainer({}, Object.keys(UNLICENSED_BOOT_ENV));

    const {adminClient} = await getAdminClient();
    const license = await adminClient.getClientLicenseOld();
    expect(license.IsLicensed, 'Server should be licensed again from MM_LICENSE').toBe('true');
}

/**
 * Safety net for specs tagged '@license_removal': puts the license back from MM_LICENSE if the server was left
 * unlicensed, for example by a failing test or a missing finally. No-op without Testcontainers and MM_LICENSE.
 */
export async function restoreLicenseIfRemoved() {
    if (testConfig.unlicensedMode || !testConfig.useTestContainers || !process.env.MM_LICENSE) {
        return;
    }

    const {adminClient} = await getAdminClient();
    const license = await adminClient.getClientLicenseOld();
    if (license.IsLicensed === 'false') {
        await restoreLicense();
    }
}

export async function skipIfNoLicense() {
    const {adminClient} = await getAdminClient();
    const license = await adminClient.getClientLicenseOld();

    test.skip(license.IsLicensed === 'false', 'Skipping test - server not licensed');
}

/**
 * Fails (does not skip) unless the server is unlicensed, so an unlicensed spec can't silently pass or skip on a
 * licensed server. Does not restart.
 */
export async function requireUnlicensedServer() {
    const {adminClient} = await getAdminClient();
    const license = await adminClient.getClientLicenseOld();

    expect(
        license.IsLicensed,
        'Server is licensed. Run unlicensed specs with PW_SERVER_LICENSE=none (e.g. via "--project unlicensed").',
    ).toBe('false');
}

// ensureServerDeployment is used to ensure server deployment type is as expected.
// If server is not deployed as expected, test will fail.
export async function ensureServerDeployment() {
    const {adminClient} = await getAdminClient();

    // Based on test config, ensure server is on an HA cluster.
    if (testConfig.haClusterEnabled) {
        const {haClusterNodeCount, haClusterName} = testConfig;

        const {Enable, ClusterName} = (await adminClient.getConfig()).ClusterSettings;
        expect(Enable, Enable ? '' : 'Should have cluster enabled').toBe(true);

        const sameClusterName = ClusterName === haClusterName;
        expect(
            sameClusterName,
            sameClusterName
                ? ''
                : `Should have cluster name set and as expected. Got "${ClusterName}" but expected "${haClusterName}"`,
        ).toBe(true);

        const clusterInfo = await adminClient.getClusterStatus();
        const sameCount = clusterInfo?.length === haClusterNodeCount;
        expect(
            sameCount,
            sameCount
                ? ''
                : `Should match number of nodes in a cluster as expected. Got "${clusterInfo?.length}" but expected "${haClusterNodeCount}"`,
        ).toBe(true);

        clusterInfo.forEach((info) =>
            // eslint-disable-next-line no-console
            console.log(`hostname: ${info.hostname}, version: ${info.version}, config_hash: ${info.config_hash}`),
        );
    }

    // Based on test config, ensure server booted under the subpath.
    if (testConfig.subpathMode) {
        requireSubpathServer();
    }

    // Based on test config, ensure server booted without a license.
    if (testConfig.unlicensedMode) {
        await requireUnlicensedServer();
    }
}

// ensurePluginsLoaded is used to ensure all pluginIds including from testConfig.ensurePluginsInstalled are installed and active.
// If any pluginId is not installed, test will fail.
// testConfig.ensurePluginsInstalled is derived from `PW_ENSURE_PLUGINS_INSTALLED` environment variable.
export async function ensurePluginsLoaded(pluginIds: string[] = []) {
    const {adminClient} = await getAdminClient();

    const pluginStatus = await adminClient.getPluginStatuses();
    const plugins = await adminClient.getPlugins();

    // Ensure all plugins are installed and active.
    testConfig.ensurePluginsInstalled
        .concat(pluginIds)
        .filter((pluginId) => Boolean(pluginId))
        .forEach(async (pluginId) => {
            const isInstalled = pluginStatus.some((plugin) => plugin.plugin_id === pluginId);

            // If not installed, test will fail.
            expect(isInstalled, `${pluginId} is not installed. Related test will fail.`).toBe(true);

            const isActive = plugins.active.some((plugin: PluginManifest) => plugin.id === pluginId);
            if (isActive) {
                // eslint-disable-next-line no-console
                console.log(`${pluginId} is installed and active.`);
            } else {
                await adminClient.enablePlugin(pluginId);

                // eslint-disable-next-line no-console
                console.log(`${pluginId} is installed and has been activated.`);
            }
        });
}
