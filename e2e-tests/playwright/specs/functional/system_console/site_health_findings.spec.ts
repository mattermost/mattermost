// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {readFile} from 'node:fs/promises';

import {duration, expect, test} from '@mattermost/playwright-lib';

import {
    ENTERPRISE_TIER,
    LOG_WEBHOOK_PAYLOADS,
    SESSION_EXTEND_OFF,
    escapeRegExp,
    getFingerprint,
    getStoredFinding,
    registerSiteHealthHooks,
    runHealthCheck,
    skipUnlessLicensed,
} from './site_health_helpers';

// The server picks up a new run within 15 seconds, and a test runs up to three of them.
test.describe.configure({timeout: duration.four_min});

registerSiteHealthHooks();

/**
 * @objective Verify muting a finding moves it from Open to Muted, credited to the admin who muted it, and
 * it stays muted after a reload and another run.
 */
test('keeps a muted finding muted across reloads and runs', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig(SESSION_EXTEND_OFF.fire);
    await runHealthCheck(adminClient);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;
    await systemConsolePage.gotoSiteHealth();

    // # Mute the finding
    await siteHealth.finding(SESSION_EXTEND_OFF.title).muteButton.click();

    // * Verify the finding leaves Open and the server stores the mute
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).not.toBeVisible();
    await expect
        .poll(async () => (await getStoredFinding(adminClient, SESSION_EXTEND_OFF.code))?.muted_at ?? 0)
        .toBeGreaterThan(0);

    // # Reload the page
    await systemConsolePage.page.reload();
    await siteHealth.toBeVisible();

    // * Verify the finding is still not open
    await expect(siteHealth.openTab).toHaveAttribute('aria-selected', 'true');
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).not.toBeVisible();

    // # Open Muted
    await siteHealth.mutedToggle.click();

    // * Verify the finding is listed as muted by the admin just now
    const mutedRow = siteHealth.finding(SESSION_EXTEND_OFF.title);
    await expect(mutedRow.mutedBy).toHaveText(`Muted by @${adminUser.username} just now`);

    // # Run the checks again
    await siteHealth.runChecks();

    // * Verify the run kept the finding muted
    expect((await getStoredFinding(adminClient, SESSION_EXTEND_OFF.code))?.muted_at).toBeGreaterThan(0);
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).mutedBy).toHaveText(
        new RegExp(`^Muted by @${escapeRegExp(adminUser.username)} `),
    );
    await siteHealth.openTab.click();
    await expect(siteHealth.openTab).toHaveAttribute('aria-selected', 'true');
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).not.toBeVisible();
});

/**
 * @objective Verify unmuting a muted finding returns it to Open.
 */
test('returns an unmuted finding to Open', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig(SESSION_EXTEND_OFF.fire);
    await runHealthCheck(adminClient);
    await adminClient.muteHealthFinding(await getFingerprint(adminClient, SESSION_EXTEND_OFF.code));

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;
    await systemConsolePage.gotoSiteHealth();
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).not.toBeVisible();

    // # Open Muted and unmute the finding
    await siteHealth.mutedToggle.click();
    await siteHealth.finding(SESSION_EXTEND_OFF.title).unmuteButton.click();

    // * Verify the finding leaves Muted and the server stores the unmute
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).not.toBeVisible();
    await expect
        .poll(async () => (await getStoredFinding(adminClient, SESSION_EXTEND_OFF.code))?.muted_at ?? 0)
        .toBe(0);

    // # Select Open
    await siteHealth.openTab.click();

    // * Verify the finding is open again
    const row = siteHealth.finding(SESSION_EXTEND_OFF.title);
    await expect(row.muteButton).toBeVisible();
    await expect(row.mutedBy).not.toBeVisible();

    // # Reload the page
    await systemConsolePage.page.reload();
    await siteHealth.toBeVisible();

    // * Verify the server kept the finding unmuted
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).muteButton).toBeVisible();
});

/**
 * @objective Verify a finding muted by one system admin is muted for every system admin, credited to the
 * admin who muted it.
 */
test('shows a mute to every system admin', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig(SESSION_EXTEND_OFF.fire);
    await runHealthCheck(adminClient);
    await adminClient.muteHealthFinding(await getFingerprint(adminClient, SESSION_EXTEND_OFF.code));

    const otherAdmin = await pw.createNewUserProfile(adminClient, {prefix: 'admin'});
    await adminClient.updateUserRoles(otherAdmin.id, 'system_user system_admin');

    // # Open Site health as another system admin
    const {systemConsolePage} = await pw.testBrowser.login(otherAdmin);
    const siteHealth = systemConsolePage.siteHealth;
    await systemConsolePage.gotoSiteHealth();

    // * Verify the finding is not open
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).not.toBeVisible();

    // # Open Muted
    await siteHealth.mutedToggle.click();

    // * Verify the finding is muted, credited to the first admin
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).mutedBy).toHaveText(
        new RegExp(`^Muted by @${escapeRegExp(adminUser.username)} `),
    );
});

/**
 * @objective Verify each severity tab lists only findings of its severity, and grouping by category lists
 * each area with its number of findings.
 */
test('filters findings by severity and groups them by category', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig({...SESSION_EXTEND_OFF.fire, ...LOG_WEBHOOK_PAYLOADS.fire});
    await runHealthCheck(adminClient);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;
    await systemConsolePage.gotoSiteHealth();

    // # Select the Info tab
    await siteHealth.infoTab.click();

    // * Verify it lists the Info finding and not the Warning one
    await expect(siteHealth.infoTab).toHaveAttribute('aria-selected', 'true');
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).toBeVisible();
    await expect(siteHealth.finding(LOG_WEBHOOK_PAYLOADS.title).container).not.toBeVisible();

    // # Select the Warning tab
    await siteHealth.warningTab.click();

    // * Verify it lists the Warning finding and not the Info one
    await expect(siteHealth.warningTab).toHaveAttribute('aria-selected', 'true');
    await expect(siteHealth.finding(LOG_WEBHOOK_PAYLOADS.title).container).toBeVisible();
    await expect(siteHealth.finding(SESSION_EXTEND_OFF.title).container).not.toBeVisible();

    // # Select Open and group by category
    await siteHealth.openTab.click();
    await siteHealth.groupByCategoryButton.click();

    // * Verify each area lists its finding and counts every open finding in it, including any the server
    // * already had
    const {findings} = await adminClient.getHealthFindings();
    const openIn = (area: string) =>
        findings.filter((finding) => finding.area === area && ['firing', 'unknown'].includes(finding.state)).length;

    for (const [label, area, rule, otherRule] of [
        ['Authentication', 'auth', SESSION_EXTEND_OFF, LOG_WEBHOOK_PAYLOADS],
        ['Platform', 'platform', LOG_WEBHOOK_PAYLOADS, SESSION_EXTEND_OFF],
    ] as const) {
        const section = siteHealth.area(label);
        const count = openIn(area);
        await expect(section.count).toHaveText(`${count} ${count === 1 ? 'finding' : 'findings'}`);
        await section.expand();
        await expect(section.finding(rule.title).container).toBeVisible();
        await expect(section.finding(otherRule.title).container).not.toBeVisible();
    }
});

/**
 * @objective Verify a system admin can download the Site health findings as an HTML report that is named
 * after the site and the date and contains a known finding.
 */
test('downloads the Site health findings as HTML', {tag: '@system_console'}, async ({pw}) => {
    await skipUnlessLicensed(pw, ENTERPRISE_TIER);

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig(LOG_WEBHOOK_PAYLOADS.fire);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const siteHealth = systemConsolePage.siteHealth;
    const {page} = systemConsolePage;

    // # Open Site health and run the checks
    await systemConsolePage.gotoSiteHealth();
    await siteHealth.runChecks();

    // * Verify the finding is listed
    await expect(siteHealth.finding(LOG_WEBHOOK_PAYLOADS.title).container).toBeVisible();

    // # Download the HTML export
    await page.getByTestId('healthDashboardExportButton').click();
    const [download] = await Promise.all([
        page.waitForEvent('download'),
        page.getByRole('menuitem', {name: 'Download HTML'}).click(),
    ]);

    // * Verify the file name and that the report contains the finding
    expect(download.suggestedFilename()).toMatch(/^mm_site_health_.+_\d{4}-\d{2}-\d{2}T\d{2}-\d{2}\.html$/);
    const html = await readFile(await download.path(), 'utf8');
    expect(html).toContain(LOG_WEBHOOK_PAYLOADS.title);
});
