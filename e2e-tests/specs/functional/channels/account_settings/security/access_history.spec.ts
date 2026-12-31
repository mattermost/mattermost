// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Access History modal lists the user's recent activity.
 */
test('MM-T2087 View Access History', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open Profile > Security and click View Access History
    const profileModal = await channelsPage.openProfileModal();
    await profileModal.openSecurityTab();
    const modal = await profileModal.openAccessHistory();

    // * The Access History modal and table are visible
    await expect(modal.container).toBeVisible();
    await expect(modal.table).toBeVisible();

    // * The table has the expected columns
    const headers = modal.columnHeaders;
    await expect(headers).toHaveCount(4);
    await expect(headers.nth(0)).toContainText('Timestamp');
    await expect(headers.nth(1)).toContainText('Action');
    await expect(headers.nth(2)).toContainText('IP Address');
    await expect(headers.nth(3)).toContainText('Session ID');

    // * The table body is not empty
    await expect(modal.rows.first()).toBeVisible();
});
