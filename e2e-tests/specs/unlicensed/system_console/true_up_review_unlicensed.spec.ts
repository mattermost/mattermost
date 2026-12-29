// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {
    dueInDays,
    expectNoTrueUpReviewOnStatistics,
    mockReviewApis,
} from '../../functional/system_console/reporting/true_up_review_helpers';

/**
 * @objective Verify unlicensed (Team Edition) instances do not see the True Up Review sections
 */
test('starter instances should not see true up review sections', {tag: '@system_console'}, async ({pw}) => {
    await pw.requireUnlicensedServer();
    const {adminUser} = await pw.initSetup();
    const {page} = await pw.testBrowser.login(adminUser);
    await mockReviewApis(page, {complete: false, dueDate: dueInDays(1)});

    // # Visit the statistics pages as an admin
    // * Verify the true up review sections are not shown on the statistics pages
    await expectNoTrueUpReviewOnStatistics(page);
});
