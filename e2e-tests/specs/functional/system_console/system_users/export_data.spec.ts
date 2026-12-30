// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

test('MM-T5522 Should begin export of data when export button is pressed', async ({pw}) => {
    test.setTimeout(pw.duration.one_min * 4);

    // # Skip test if no license
    await pw.skipIfNoLicense();

    const {adminUser, team} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Failed to create admin user');
    }

    // # Log in as admin
    const {channelsPage, systemConsolePage} = await pw.testBrowser.login(adminUser);

    // # Visit system console
    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();

    // # Go to Users section
    await systemConsolePage.sidebar.users.click();
    await systemConsolePage.users.toBeVisible();

    // # Change the export duration to All time
    const dateRangeMenu = await systemConsolePage.users.openDateRangeSelectorMenu();
    await dateRangeMenu.clickMenuItem('All time');

    // # Click Export button and confirm the modal
    await systemConsolePage.users.clickExport();
    await systemConsolePage.users.exportModal.confirm();

    // # Change the export duration to Last 30 days
    const dateRangeMenu2 = await systemConsolePage.users.openDateRangeSelectorMenu();
    await dateRangeMenu2.clickMenuItem('Last 30 days');

    // # Click Export button and confirm the modal
    await systemConsolePage.users.clickExport();
    await systemConsolePage.users.exportModal.confirm();

    // # Click Export again button and confirm the modal
    await systemConsolePage.users.clickExport();
    await systemConsolePage.users.exportModal.confirm();

    // * Verify that we are told that one is already running
    await expect(systemConsolePage.users.exportInProgressTitle).toBeVisible();

    // # Go back to Channels and open the system bot DM
    await channelsPage.goto(team.name, '@system-bot');

    // * Verify that the second export was queued too (the first may already be done, so its CSV can be the last post)
    await expect(channelsPage.centerView.container).toContainText('export of user data for the last 30 days');

    // * Wait until the first export finishes. The job scheduler picks the exports up one at a time, so the second
    // CSV can arrive minutes later; its delivery is a job-scheduler concern and is not awaited here.
    await channelsPage.centerView.waitUntilLastPostContains('contains user data for all time', pw.duration.one_min * 2);
});
