// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';

const STATISTICS_PAGES = ['/admin_console/reporting/team_statistics', '/admin_console/reporting/system_analytics'];

export function dueInDays(days: number) {
    return Math.floor(Date.now() / 1000) + days * 24 * 60 * 60;
}

/** Mocks the review APIs and returns the list of review submissions (POST /license/review) the webapp attempted. */
export async function mockReviewApis(
    page: Page,
    {complete, dueDate, submitStatus = 200}: {complete: boolean; dueDate: number; submitStatus?: number},
) {
    const submissions: string[] = [];
    await page.route('**/api/v4/hosted_customer/signup_available', (route) =>
        route.fulfill({status: 200, json: {status: 'OK'}}),
    );
    await page.route('**/api/v4/license/review/status', (route) =>
        route.fulfill({status: 200, json: {complete, due_date: dueDate}}),
    );
    await page.route('**/api/v4/license/review', (route) => {
        submissions.push(route.request().url());
        return route.fulfill(submitStatus === 200 ? {status: 200, json: {status: 'OK'}} : {status: submitStatus});
    });
    return submissions;
}

export async function expectNoTrueUpReviewOnStatistics(page: Page, {asAdmin = true}: {asAdmin?: boolean} = {}) {
    for (const path of STATISTICS_PAGES) {
        // # Go to the statistics page
        await page.goto(path);

        // * Verify an admin reaches the statistics page, while a regular user is turned away from the System Console
        if (asAdmin) {
            await expect(page.getByTestId('admin-console-header')).toBeVisible();
        } else {
            await expect(page).not.toHaveURL(/\/admin_console/);
        }

        // * Verify there is no True Up Review section or action
        await expect(page.getByText('True Up Review')).toHaveCount(0);
        await expect(page.getByText('Share to Mattermost')).toHaveCount(0);
        await expect(page.getByText('There was an issue sending your True Up Review. Please try again.')).toHaveCount(
            0,
        );
    }
}
