// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Access History lists timestamp, action, IP address, and session.
 */
test('MM-T2087 access history lists recent sign-ins', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Security and View Access History
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSecurityTab();
    await profile.securityTab.container.getByText('View Access History').click();

    // * The table has the four columns and at least one row
    const dialog = page.getByRole('dialog', {name: 'Access History'});
    await expect(dialog).toBeVisible();
    const headers = dialog.locator('thead th');
    await expect(headers).toHaveText(['Timestamp', 'Action', 'IP Address', 'Session ID']);
    await expect(dialog.getByTestId('auditTableBody').locator('tr').first()).toBeVisible();
});
