// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

// The Users table's default page size
const perPage = 10;

/**
 * @objective Verify the Users list pages through deactivated users, showing a full page and a Next button
 * until the last page, which shows the remainder
 */
test('SC18512 List pages of inactive users', {tag: '@system_console'}, async ({pw}) => {
    const {adminClient, adminUser} = await pw.initSetup();

    // # Make sure there are more deactivated users than fit on one page
    const analytics = await adminClient.getAnalytics('standard');
    const existing = Number(analytics.find((d) => d.name === 'inactive_user_count')?.value ?? 0);
    const needed = Math.max(0, perPage + 5 - existing);
    for (let i = 0; i < needed; i++) {
        const user = await adminClient.createUser(await pw.random.user('inactive'), '', '');
        await adminClient.updateUserActive(user.id, false);
    }
    const total = existing + needed;

    // # Go to the Users page and filter by deactivated users
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.gotoUsers();
    await systemConsolePage.toBeVisible();
    const users = systemConsolePage.users;
    await users.filtersButton.click();
    await users.filterPopover.filterByStatus('Deactivated users');
    await users.filterPopover.save();

    const pages = Math.ceil(total / perPage);
    for (let index = 0; index < pages; index++) {
        const isLast = index === pages - 1;
        const expected = isLast ? total - perPage * (pages - 1) : perPage;

        // * Verify the page shows the expected number of users
        await expect(users.usersTable.bodyRows).toHaveCount(expected);

        if (isLast) {
            // * Verify there is no more page to load
            await expect(users.nextPageButton).toBeDisabled();
        } else {
            // * Verify there is a next page, then load it
            await expect(users.nextPageButton).toBeEnabled();
            await users.nextPageButton.click();
        }
    }
});
