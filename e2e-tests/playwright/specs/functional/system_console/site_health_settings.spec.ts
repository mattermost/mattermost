// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';

import {duration, expect, hasCustomPermissionsSchemesLicense, test} from '@mattermost/playwright-lib';

import {
    ENTERPRISE_TIER,
    LOG_TRACE_PROD,
    PLUGINS_OFF,
    PROFESSIONAL_TIER,
    SESSION_EXTEND_OFF,
    formatLogFilterDate,
    getStoredFinding,
    registerSiteHealthHooks,
    runHealthCheck,
    skipUnlessLicensed,
} from './site_health_helpers';

// The server picks up a new run within 15 seconds, and a test runs up to three of them.
test.describe.configure({timeout: duration.four_min});

registerSiteHealthHooks();

async function getAutomaticChecks(adminClient: Client4) {
    return (await adminClient.getConfig()).SiteHealthSettings.EnableAutomaticChecks;
}

/**
 * @objective Verify Last checked moves forward when the checks run again.
 */
test('updates Last checked after another run', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await runHealthCheck(adminClient);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;
    await systemConsolePage.gotoSiteHealth();
    const before = await siteHealth.lastEvaluatedTime.getAttribute('datetime');

    // # Run the checks again
    await siteHealth.runChecks();

    // * Verify Last checked is later than before
    const after = await siteHealth.lastEvaluatedTime.getAttribute('datetime');
    expect(Date.parse(after!)).toBeGreaterThan(Date.parse(before!));
});

/**
 * @objective Verify a finding from an internal-only rule is never shown on the page, though the rule fires.
 */
test('never shows internal-only findings', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();

    // # Evaluate with plugins enabled, so the rule fires for the first time in the run under test. The run logs
    // # each change of state at debug level, so keep the file log at debug.
    await adminClient.patchConfig({...PLUGINS_OFF.clear, ...LOG_TRACE_PROD.clear});
    await runHealthCheck(adminClient);

    const startedAt = Date.now();
    await adminClient.patchConfig({...PLUGINS_OFF.fire, ...SESSION_EXTEND_OFF.fire});

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;

    // # Open Site health and run the checks
    await systemConsolePage.gotoSiteHealth();
    await siteHealth.runChecks();

    // * Verify the rule fired: the run logs each change of state at debug level, which the file log keeps
    await expect
        .poll(async () => {
            const logsByNode = await adminClient.getLogs({
                server_names: [],
                log_levels: [],
                date_from: formatLogFilterDate(startedAt - 5000),
                date_to: '',
                fields: {msg: ['Health finding changed state'], code: [PLUGINS_OFF.code], to: ['firing']},
            });
            return Object.values(logsByNode).flat().length;
        })
        .toBeGreaterThan(0);

    // * Verify the findings API doesn't return it
    expect(await getStoredFinding(adminClient, PLUGINS_OFF.code)).toBeUndefined();

    // * Verify Open and Info list the product finding that fired with it, but not the internal one
    for (const tab of [siteHealth.openTab, siteHealth.infoTab]) {
        await tab.click();
        await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).toBeVisible();
        await expect(siteHealth.finding(PLUGINS_OFF.title).container).not.toBeVisible();
    }
});

/**
 * @objective Verify the file log level finding is shown to admins at trace level, and not at debug level,
 * the default on new installations.
 */
test('shows a trace file log level, but not debug, to admins', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig(LOG_TRACE_PROD.clear);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;

    // # Open Site health and run the checks with the file log at debug
    await systemConsolePage.gotoSiteHealth();
    await siteHealth.runChecks();

    // * Verify no file log level finding is open
    await expect(siteHealth.finding(LOG_TRACE_PROD.title).container).not.toBeVisible();
    const atDebug = await getStoredFinding(adminClient, LOG_TRACE_PROD.code);
    expect(atDebug?.state ?? 'resolved').toBe('resolved');

    // # Set the file log to trace and run the checks again
    await adminClient.patchConfig(LOG_TRACE_PROD.fire);
    await siteHealth.runChecks();

    // * Verify Open lists the finding under Info
    const row = siteHealth.section('Info').finding(LOG_TRACE_PROD.title);
    await expect(row.container).toBeVisible();
    await expect(row.area).toHaveText('Platform');

    // * Verify it says how to fix it and links to the logging settings
    await row.expand();
    await expect(row.remediation).toHaveText(
        'If you are not actively troubleshooting, set LogSettings.FileLevel to DEBUG, which keeps the detail Mattermost Support needs.',
    );
    await expect(row.openSettingLink).toHaveAttribute('href', /\/admin_console\/environment\/logging$/);
});

/**
 * @objective Verify a delegated admin who can't read Site Statistics can't reach Site health, though
 * they can open the System Console.
 */
test('hides Site health from admins who cannot read Site Statistics', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, PROFESSIONAL_TIER);

    const {adminClient, user, userClient} = await pw.initSetup();
    await adminClient.updateUserRoles(user.id, 'system_user system_user_manager');

    const {systemConsolePage} = await pw.testBrowser.login(user);

    // # Open the System Console as a user manager
    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();

    // * Verify Site health is not listed in the sidebar
    await expect(systemConsolePage.sidebar.reporting.siteHealth.link).not.toBeVisible();

    // # Go straight to the Site health URL
    await systemConsolePage.page.goto('/admin_console/reporting/site_health');

    // * Verify they land on another System Console page instead
    await expect(systemConsolePage.page).toHaveURL(/\/admin_console\/(?!reporting\/site_health)/);
    await expect(systemConsolePage.header.title).toBeVisible();
    await expect(systemConsolePage.header.title).not.toHaveText('Site Health');

    // * Verify the findings API refuses them
    await expect(userClient.getHealthFindings()).rejects.toMatchObject({status_code: 403});
});

/**
 * @objective Verify a System Manager, who can read Site Statistics, gets Site health in place of Workspace Optimization,
 * with the HealthDashboard feature flag at its default (on).
 */
test(
    'shows the Site health page to a system manager instead of Workspace Optimization',
    {tag: '@system_console'},
    async ({pw}) => {
        await skipUnlessLicensed(pw, PROFESSIONAL_TIER);

        const {adminClient, user} = await pw.initSetup();

        // Assigning system_manager needs the Custom Permission Schemes license feature.
        test.skip(
            !hasCustomPermissionsSchemesLicense(await adminClient.getClientLicenseOld()),
            'Skipping test - server does not have Custom Permission Schemes',
        );

        await adminClient.updateUserRoles(user.id, 'system_user system_manager');
        const {systemConsolePage} = await pw.testBrowser.login(user);

        // # Open the System Console
        await systemConsolePage.goto();
        await systemConsolePage.toBeVisible();

        // * Verify Site health replaces Workspace Optimization in Reporting
        await expect(systemConsolePage.sidebar.reporting.siteHealth.link).toBeVisible();
        await expect(systemConsolePage.sidebar.reporting.workspaceOptimization.link).not.toBeVisible();

        // # Open Reporting > Site health
        await systemConsolePage.sidebar.reporting.siteHealth.click();

        // * Verify the page loaded from the findings API without an error
        await expect(systemConsolePage.page.getByTestId('admin-console-header')).toHaveText('Site Health');
        await expect(systemConsolePage.page.getByText(/^(Not checked yet|Last checked)/)).toBeVisible();
        await expect(systemConsolePage.page.getByText('Health findings could not be loaded')).not.toBeVisible();
    },
);

/**
 * @objective Verify a system admin can turn automatic checks off, still run the checks on demand while they are
 * off, and turn them back on.
 */
test('turns automatic checks off and back on', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig({SiteHealthSettings: {EnableAutomaticChecks: true}});

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;

    // # Open Site health
    await systemConsolePage.gotoSiteHealth();

    // * Verify automatic checks are on, with no banner
    await expect(siteHealth.automaticChecksSwitch.input).toBeChecked();
    await expect(siteHealth.automaticChecksOff).not.toBeVisible();

    // # Turn the Automatic checks switch off
    await siteHealth.automaticChecksSwitch.click();

    // * Verify the server stores the setting and the page says automatic checks are off
    await expect.poll(() => getAutomaticChecks(adminClient)).toBe(false);
    await expect(siteHealth.automaticChecksOff).toBeVisible();

    // # Reload the page
    await systemConsolePage.page.reload();
    await siteHealth.toBeVisible();

    // * Verify the setting stayed off
    await expect(siteHealth.automaticChecksSwitch.input).not.toBeChecked();
    await expect(siteHealth.automaticChecksOff).toBeVisible();

    // # Run the checks on demand while automatic checks are off
    await siteHealth.runChecks();

    // # Turn the Automatic checks switch back on
    await siteHealth.automaticChecksSwitch.click();

    // * Verify the server stores the setting, the banner goes away and the switch is on
    await expect.poll(() => getAutomaticChecks(adminClient)).toBe(true);
    await expect(siteHealth.automaticChecksOff).not.toBeVisible();
    await expect(siteHealth.automaticChecksSwitch.input).toBeChecked();
});

/**
 * @objective Verify a System Manager, who can read Site Statistics but lacks manage_system, sees automatic checks
 * read-only: the switch is disabled.
 */
test('shows automatic checks read-only to a system manager', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, PROFESSIONAL_TIER);

    const {adminClient, user} = await pw.initSetup();

    // Assigning system_manager needs the Custom Permission Schemes license feature.
    test.skip(
        !hasCustomPermissionsSchemesLicense(await adminClient.getClientLicenseOld()),
        'Skipping test - server does not have Custom Permission Schemes',
    );

    await adminClient.patchConfig({SiteHealthSettings: {EnableAutomaticChecks: false}});
    await adminClient.updateUserRoles(user.id, 'system_user system_manager');
    const {systemConsolePage} = await pw.testBrowser.login(user);
    const siteHealth = systemConsolePage.siteHealth;

    // # Open Site health
    await systemConsolePage.gotoSiteHealth();

    // * Verify the banner shows and the switch can't be changed
    await expect(siteHealth.automaticChecksOff).toBeVisible();
    await expect(siteHealth.automaticChecksSwitch.input).not.toBeChecked();
    await expect(siteHealth.automaticChecksSwitch.input).toBeDisabled();
});
