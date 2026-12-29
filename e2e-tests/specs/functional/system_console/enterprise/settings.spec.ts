// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';

function formatDate(date: Date): string {
    return date.toISOString().slice(0, 10);
}

/**
 * @objective Verify a compliance report run from Compliance Monitoring appears in the reports table with a download link.
 */
test(
    'MM-T1181 Compliance and Auditing: Run a report, it appears in the job table',
    {tag: '@system_console'},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminUser, adminClient} = await pw.initSetup();
        const {page} = await pw.testBrowser.login(adminUser);

        const restore = await patchConfigWithRestore(adminClient, {ComplianceSettings: {Enable: false}});

        try {
            // # Enable compliance reporting from the console
            await page.goto('/admin_console/compliance/monitoring');
            await page.getByTestId('ComplianceSettings.Enabletrue').click();
            const saveButton = page.getByTestId('saveSetting');
            await expect(saveButton).toBeEnabled();
            await saveButton.click();
            await expect(saveButton).toBeDisabled();

            // # Fill in the report job
            const reportName = `sample report ${pw.random.id()}`;
            const now = new Date();
            const yesterday = new Date(now);
            yesterday.setDate(yesterday.getDate() - 1);
            await page.locator('#desc').fill(reportName);
            await page.locator('#to').fill(formatDate(now));
            await page.locator('#from').fill(formatDate(yesterday));

            // # Run the report and reload the list of completed reports
            await page.getByRole('button', {name: 'Run Compliance Report'}).click();
            await page.getByRole('button', {name: 'Reload Completed Compliance Reports'}).click();

            // * Verify the report appears in the table with a download link
            const reportRow = page.locator('.compliance-panel__table tbody tr', {hasText: reportName});
            await expect(reportRow).toBeVisible();
            await expect(reportRow).toContainText('Download');
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify the channel configuration page shows the same team name as the channel list row.
 */
test(
    'MM-T1635 Channel listing is displayed correctly with proper team name',
    {tag: '@system_console'},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'channel-list', displayName: 'Channel List', unique: true}),
        );
        const {page} = await pw.testBrowser.login(adminUser);

        // # Open the channel list and search for a channel of the new team
        await page.goto('/admin_console/user_management/channels');
        await page.getByPlaceholder('Search').fill(channel.display_name);
        const row = page
            .getByTestId('dataGrid-rows')
            .locator(':scope > *')
            .filter({hasText: channel.display_name})
            .first();
        await expect(row).toBeVisible();

        // # Read the team name shown in the row and open the channel
        const teamName = (await row.locator('.group-description').first().innerText()).trim();
        expect(teamName.length).toBeGreaterThan(0);
        await row.getByTestId('channel-display-name').click();

        // * Verify the channel configuration page shows the same team
        await expect(page.locator('#channel_profile .channel-team')).toHaveText(`Team${teamName}`);
    },
);
