// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify mobile-specific file sharing settings are hidden on Team Edition
 */
test('MM-T1149 Hide mobile-specific settings', {tag: ['@system_console', '@te_only']}, async ({pw}) => {
    await pw.requireUnlicensedServer();
    const {adminUser} = await pw.initSetup();

    // # Visit File Sharing and Downloads
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.gotoFileSharingAndDownloads();
    const {fileSharingAndDownloads} = systemConsolePage;

    // * Verify the file sharing setting is shown
    await expect(fileSharingAndDownloads.allowFileSharing).toBeVisible();

    // * Verify the mobile-specific settings are not shown
    await expect(fileSharingAndDownloads.allowFileUploadsOnMobile).toHaveCount(0);
    await expect(fileSharingAndDownloads.allowFileDownloadsOnMobile).toHaveCount(0);
});
