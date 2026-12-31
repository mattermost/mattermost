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
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {complianceMonitoring} = systemConsolePage;

        const restore = await patchConfigWithRestore(adminClient, {ComplianceSettings: {Enable: false}});

        try {
            // # Enable compliance reporting from the console
            await complianceMonitoring.goto();
            await complianceMonitoring.enableTrue.click();
            await systemConsolePage.save();

            // # Fill in the report job
            const reportName = `sample report ${pw.random.id()}`;
            const now = new Date();
            const yesterday = new Date(now);
            yesterday.setDate(yesterday.getDate() - 1);
            await complianceMonitoring.descriptionInput.fill(reportName);
            await complianceMonitoring.toDateInput.fill(formatDate(now));
            await complianceMonitoring.fromDateInput.fill(formatDate(yesterday));

            // # Run the report and reload the list of completed reports
            await complianceMonitoring.runReportButton.click();

            // * Verify the report appears in the table with a download link (the job is async, so reload until it shows)
            const reportRow = complianceMonitoring.reportRow(reportName);
            await expect(async () => {
                await complianceMonitoring.reloadReportsButton.click();
                await expect(reportRow).toContainText('Download', {timeout: 2000});
            }).toPass({timeout: 2 * 60 * 1000});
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
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {channelsList, channelDetail} = systemConsolePage;

        // # Open the channel list and search for a channel of the new team
        await channelsList.goto();
        await channelsList.searchInput.fill(channel.display_name);
        const row = channelsList.row(channel.display_name);
        await expect(row).toBeVisible();

        // # Read the team name shown in the row and open the channel
        const teamName = (await channelsList.teamNameOfRow(row).innerText()).trim();
        expect(teamName.length).toBeGreaterThan(0);
        await channelsList.openRow(row);

        // * Verify the channel configuration page shows the same team
        await expect(channelDetail.teamName).toHaveText(`Team${teamName}`);
    },
);
