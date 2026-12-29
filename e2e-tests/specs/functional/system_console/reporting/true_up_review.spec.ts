// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {dueInDays, expectNoTrueUpReviewOnStatistics, mockReviewApis} from './true_up_review_helpers';

// The True Up Review panel is no longer part of the webapp or the server (there is no /license/review route), so
// every scenario below checks that the panel and its actions stay absent, however the review APIs would answer.

/** Logs in on a licensed server with diagnostics set as requested, and mocks the review APIs. */
async function openStatisticsWithReviewMock(
    pw: PlaywrightExtended,
    {
        asAdmin = true,
        diagnostics = false,
        ...review
    }: {asAdmin?: boolean; diagnostics?: boolean; complete: boolean; dueDate: number; submitStatus?: number},
) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {user, adminUser, adminClient} = await pw.initSetup();
    const restore = await patchConfigWithRestore(adminClient, {LogSettings: {EnableDiagnostics: diagnostics}});

    const {page} = await pw.testBrowser.login(asAdmin ? adminUser : user);
    const submissions = await mockReviewApis(page, review);
    return {page, submissions, restore};
}

/**
 * @objective Verify non-admin users do not see the True Up Review sections
 */
test('non-admin users do no see the true up review sections', {tag: '@system_console'}, async ({pw}) => {
    const {page, restore} = await openStatisticsWithReviewMock(pw, {
        asAdmin: false,
        complete: false,
        dueDate: dueInDays(1),
    });

    try {
        // # Visit the statistics pages as a regular user
        // * Verify the true up review sections are not shown on the statistics pages for a non-admin user
        await expectNoTrueUpReviewOnStatistics(page, {asAdmin: false});
    } finally {
        await restore();
    }
});

/**
 * @objective Verify no True Up Review section is shown in any statistics page even when a review is reported as due
 */
test('true up review does not exist in the statistics sections', {tag: '@system_console'}, async ({pw}) => {
    const {page, restore} = await openStatisticsWithReviewMock(pw, {complete: false, dueDate: dueInDays(1)});

    try {
        // # Visit the team and site statistics pages with a review due tomorrow
        // * Verify no True Up Review section is shown on either page
        await expectNoTrueUpReviewOnStatistics(page);
    } finally {
        await restore();
    }
});

/**
 * @objective Verify no True Up Review request can be submitted from the statistics pages
 */
test(
    'true up review requests cannot be submitted from the statistics pages',
    {tag: '@system_console'},
    async ({pw}) => {
        const {page, submissions, restore} = await openStatisticsWithReviewMock(pw, {
            complete: false,
            dueDate: dueInDays(1),
        });

        try {
            // # Visit the statistics pages with a review due tomorrow
            // * Verify no Share to Mattermost action is offered
            await expectNoTrueUpReviewOnStatistics(page);

            // * Verify the webapp never submitted a review request
            expect(submissions).toHaveLength(0);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify no True Up Review failure state is shown when the review endpoint would fail
 */
test('no error state is shown when the review request would fail', {tag: '@system_console'}, async ({pw}) => {
    const {page, submissions, restore} = await openStatisticsWithReviewMock(pw, {
        complete: false,
        dueDate: dueInDays(1),
        submitStatus: 500,
    });

    try {
        // # Visit the statistics pages with a failing review endpoint
        // * Verify no review section or failure message is shown
        await expectNoTrueUpReviewOnStatistics(page);

        // * Verify the webapp never called the failing endpoint
        expect(submissions).toHaveLength(0);
    } finally {
        await restore();
    }
});

/**
 * @objective Verify the True Up Review panel is not present when the review is already complete
 */
test('panel should not be present if true up review is already complete', {tag: '@system_console'}, async ({pw}) => {
    const {page, restore} = await openStatisticsWithReviewMock(pw, {complete: true, dueDate: dueInDays(1)});

    try {
        // # Mock a completed review that is due tomorrow
        // * Verify neither statistics page shows the panel
        await expectNoTrueUpReviewOnStatistics(page);
    } finally {
        await restore();
    }
});

/**
 * @objective Verify the True Up Review panel is not present when the current date is outside the due date window
 */
test(
    'panel should not be present if current date is not within the due date window',
    {tag: '@system_console'},
    async ({pw}) => {
        const {page, restore} = await openStatisticsWithReviewMock(pw, {complete: true, dueDate: dueInDays(20)});

        try {
            // # Mock a review due in 20 days
            // * Verify neither statistics page shows the panel
            await expectNoTrueUpReviewOnStatistics(page);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify the True Up Review panel is not present when telemetry is enabled
 */
test('panel should not be present if telemetry is enabled', {tag: '@system_console'}, async ({pw}) => {
    const {page, restore} = await openStatisticsWithReviewMock(pw, {
        diagnostics: true,
        complete: true,
        dueDate: dueInDays(1),
    });

    try {
        // # Enable telemetry and mock a completed review
        // * Verify neither statistics page shows the panel
        await expectNoTrueUpReviewOnStatistics(page);
    } finally {
        await restore();
    }
});
