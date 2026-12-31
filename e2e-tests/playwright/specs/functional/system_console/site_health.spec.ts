// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {duration, expect, test} from '@mattermost/playwright-lib';

import {
    ENTERPRISE_TIER,
    PLUGIN_HEALTH_OFF_TITLE,
    PROFESSIONAL_TIER,
    SESSION_EXTEND_OFF,
    getStoredFinding,
    registerSiteHealthHooks,
    runHealthCheck,
    skipUnlessLicensed,
} from './site_health_helpers';

// The server picks up a new run within 15 seconds, and a test runs up to four of them.
test.describe.configure({timeout: duration.four_min});

registerSiteHealthHooks();

/**
 * @objective Verify a system admin can open the Site health page and it loads findings without an error,
 * with the HealthDashboard feature flag at its default (on).
 */
test('shows the Site health page to a system admin', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, PROFESSIONAL_TIER);

    const {adminUser} = await pw.initSetup();
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);

    // # Open Reporting > Site health
    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();

    // * Verify Site health replaces Workspace Optimization in the sidebar
    await expect(systemConsolePage.sidebar.reporting.siteHealth.link).toBeVisible();
    await expect(systemConsolePage.sidebar.reporting.workspaceOptimization.link).not.toBeVisible();

    await systemConsolePage.sidebar.reporting.siteHealth.click();

    // * Verify the page loaded its findings from the API, rather than the load error
    await systemConsolePage.siteHealth.toBeVisible();
});

/**
 * @objective Verify the first health check on a server can be started from the page, and the page shows
 * the run in progress and then its findings.
 *
 * @precondition
 * The server has never run the health check. Skipped otherwise, as there is no way to clear past runs, except
 * on a retry, which fails instead.
 */
test('runs the first health check from the page', {tag: '@system_console'}, async ({pw}, testInfo) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    const {evaluated_at: evaluatedAt} = await adminClient.getHealthFindings();
    test.skip(
        evaluatedAt !== 0 && testInfo.retry === 0,
        'Skipping test - the health check has already run on this server',
    );

    // A retry must not skip: the failed attempt is what ran the health check.
    expect(evaluatedAt, 'an earlier attempt already ran the health check').toBe(0);

    await adminClient.patchConfig(SESSION_EXTEND_OFF.fire);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;

    // # Open Site health
    await systemConsolePage.gotoSiteHealth();

    // * Verify the page says the server was never evaluated
    await expect(siteHealth.notEvaluated).toBeVisible();
    await expect(siteHealth.lastEvaluated).not.toBeVisible();

    // # Select Re-run checks
    await siteHealth.rerunButton.click();

    // * Verify the button shows the run in progress and can't start another
    await expect(siteHealth.runningButton).toBeDisabled();
    await expect(siteHealth.runningButton).toHaveAttribute('aria-busy', 'true');

    // * Verify the page shows the run's findings once it finishes
    await expect(siteHealth.lastEvaluated).toHaveText('Last checked just now', {timeout: 60000});
    await expect(siteHealth.notEvaluated).not.toBeVisible();
    await expect(siteHealth.rerunButton).toBeEnabled();
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).toBeVisible();
});

/**
 * @objective Verify a firing finding is listed in Open and in the tab for its severity, with its
 * severity, area and how long it has been firing.
 */
test('lists a firing finding in Open and in its severity tab', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig(SESSION_EXTEND_OFF.fire);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;

    // # Open Site health and run the checks
    await systemConsolePage.gotoSiteHealth();
    await siteHealth.runChecks();

    // * Verify Open lists the finding under Info, with its area and how long it has been firing
    await expect(siteHealth.openTab).toHaveAttribute('aria-selected', 'true');
    const openRow = siteHealth.section('Info').finding(SESSION_EXTEND_OFF.title);
    await expect(openRow.container).toBeVisible();
    await expect(openRow.area).toHaveText('Authentication');
    // The finding may have been firing since before this test on a reused server.
    await expect(openRow.trend).toHaveText(/^Open for \d+ (minute|hour|day)s?$/);

    // # Select the Info tab
    await siteHealth.infoTab.click();

    // * Verify the Info tab lists the finding
    await expect(siteHealth.infoTab).toHaveAttribute('aria-selected', 'true');
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).toBeVisible();

    // # Group by category
    await siteHealth.groupByCategoryButton.click();

    // * Verify the finding is listed under Authentication with an Info badge
    const areaRow = siteHealth.area('Authentication').finding(SESSION_EXTEND_OFF.title);
    await expect(areaRow.container).toBeVisible();
    await expect(areaRow.severityBadge).toHaveText('Info');
});

/**
 * @objective Verify an expanded finding shows how to fix it and links to its documentation, and Go to
 * setting opens the setting in the System Console.
 */
// REMOVE BEFORE MERGE: MultiAuthPolicy is temporarily forced on by 6a5f2dcd36, redirecting environment/session_lengths to authentication/session_policies.
test.skip('shows how to fix a finding and opens its setting', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig(SESSION_EXTEND_OFF.fire);
    await runHealthCheck(adminClient);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;

    // # Open Site health and expand the finding
    await systemConsolePage.gotoSiteHealth();
    const row = siteHealth.finding(SESSION_EXTEND_OFF.title);
    await row.expand();

    // * Verify the row shows how to fix it, with the setting path as code, and links to the documentation
    await expect(row.remediationHeading).toBeVisible();
    await expect(row.remediation).toHaveText(
        'Enable ServiceSettings.ExtendSessionLengthWithActivity unless your security policy forbids it.',
    );
    await expect(row.remediation.locator('code')).toHaveText(['ServiceSettings.ExtendSessionLengthWithActivity']);
    await expect(row.openSettingLink).toHaveAttribute('href', /\/admin_console\/environment\/session_lengths$/);
    await expect(row.docsLink).toHaveAttribute('href', /configure-session-lengths/);

    // # Select Go to setting
    await row.goToSettingButton.click();

    // * Verify System Console > Session Lengths opens
    await expect(systemConsolePage.page).toHaveURL(/\/admin_console\/environment\/session_lengths$/);
    await systemConsolePage.header.toHaveTitle('Session Lengths');
});

/**
 * @objective Verify a finding whose setting is fixed moves from Open to Recently resolved after the next
 * run, a check that never fired is not listed as resolved, and a finding that fires again shows when it
 * was first detected.
 */
test('moves a fixed finding to Recently resolved', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    const hadPluginHealthFinding = Boolean(await getStoredFinding(adminClient, 'PLUGIN_HEALTH_OFF'));
    await adminClient.patchConfig(SESSION_EXTEND_OFF.fire);
    await runHealthCheck(adminClient);
    const firstSeenAt = (await getStoredFinding(adminClient, SESSION_EXTEND_OFF.code))!.first_seen_at;

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;
    await systemConsolePage.gotoSiteHealth();
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).toBeVisible();

    // # Fix the setting and run the checks again
    await adminClient.patchConfig(SESSION_EXTEND_OFF.clear);
    await siteHealth.runChecks();

    // * Verify the finding is no longer open
    await expect(siteHealth.openTab).toHaveAttribute('aria-selected', 'true');
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).not.toBeVisible();

    // # Select Recently resolved
    await siteHealth.resolvedTab.click();

    // * Verify the finding is listed as resolved just now, with its severity
    const resolvedRow = siteHealth.section('Recently resolved').finding(SESSION_EXTEND_OFF.title);
    await expect(resolvedRow.trend).toHaveText('Resolved just now');
    await resolvedRow.expand();
    await expect(resolvedRow.detail('Severity')).toHaveText('Info');

    // * Verify a check that never fired has no finding and is not listed as resolved, unless the server already
    // * had one for it
    if (!hadPluginHealthFinding) {
        expect(await getStoredFinding(adminClient, 'PLUGIN_HEALTH_OFF')).toBeUndefined();
        await expect(siteHealth.finding(PLUGIN_HEALTH_OFF_TITLE).container).not.toBeVisible();
    }

    // # Break the setting again and run the checks
    await adminClient.patchConfig(SESSION_EXTEND_OFF.fire);
    await siteHealth.openTab.click();
    await siteHealth.runChecks();

    // * Verify the finding is open again and shows when it was first detected, not when it fired again
    const refired = await getStoredFinding(adminClient, SESSION_EXTEND_OFF.code);
    expect(refired!.first_seen_at).toBe(firstSeenAt);
    expect(refired!.state_since).toBeGreaterThan(firstSeenAt);

    const refiredRow = siteHealth.finding(SESSION_EXTEND_OFF.title);
    await refiredRow.expand();
    const firstDetected = refiredRow.detail('First detected');
    await expect(firstDetected).toHaveText(
        new RegExp(`^[A-Z][a-z]+ \\d{1,2}, ${new Date(firstSeenAt).getFullYear()}$`),
    );

    // The datetime is local time without an offset, so it is parsed in the browser that wrote it.
    const shownAt = await firstDetected
        .locator('time')
        .evaluate((time: HTMLTimeElement) => new Date(time.getAttribute('datetime')!).getTime());
    expect(shownAt).toBe(firstSeenAt);
});
