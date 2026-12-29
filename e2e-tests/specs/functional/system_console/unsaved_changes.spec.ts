// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const FILE_STORAGE_URL = '/admin_console/environment/file_storage';

async function openFileStorageWithDraft(pw: PlaywrightExtended, draftValue: string) {
    // Not applicable to Cloud

    const {adminUser, adminClient} = await pw.initSetup();

    const defaultMaxFileSizeMB = String((await adminClient.getConfig()).FileSettings.MaxFileSize / (1024 * 1024));

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const {page} = systemConsolePage;

    // # Make a change on the File Storage page
    await page.goto(FILE_STORAGE_URL);
    const maxFileSize = page.getByTestId('FileSettings.MaxFileSizenumber');
    await maxFileSize.fill(draftValue);

    // # Click a navigation item in the left nav
    await systemConsolePage.sidebar.environment.database.link.click();

    return {systemConsolePage, page, maxFileSize, defaultMaxFileSizeMB};
}

/**
 * @objective Verify leaving a changed page and discarding the changes opens the other page and drops the changes
 *
 * @precondition
 * Not applicable to Cloud
 */
test(
    'MM-T955 Warning leaving changed page without saving: Leave page, discard changes',
    {tag: '@system_console'},
    async ({pw}) => {
        const {systemConsolePage, page, maxFileSize, defaultMaxFileSizeMB} = await openFileStorageWithDraft(pw, '150');

        // # When prompted, confirm discarding the changes
        await systemConsolePage.users.confirmModal.toBeVisible();
        await systemConsolePage.users.confirmModal.confirm();

        // * Verify the other page opens
        await expect(page).toHaveURL(/\/environment\/database/);

        // * Verify the changes were discarded
        await page.goto(FILE_STORAGE_URL);
        await expect(maxFileSize).toHaveValue(defaultMaxFileSizeMB);
    },
);

/**
 * @objective Verify cancelling the leave-page warning keeps the user on the page with their changes
 *
 * @precondition
 * Not applicable to Cloud
 */
test(
    'MM-T956 Warning leaving changed page without saving: Cancel leaving page',
    {tag: '@system_console'},
    async ({pw}) => {
        const draftValue = '150';
        const {systemConsolePage, page, maxFileSize} = await openFileStorageWithDraft(pw, draftValue);

        // # When prompted, cancel
        await systemConsolePage.users.confirmModal.toBeVisible();
        await page.locator('#cancelModalButton').click();

        // * Verify the user stays on the current page with the changes kept
        await expect(page).toHaveURL(/\/environment\/file_storage/);
        await expect(maxFileSize).toHaveValue(draftValue);
    },
);
