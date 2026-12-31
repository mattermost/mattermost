// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, SystemConsolePage} from '@mattermost/playwright-lib';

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
    const systemConsolePage = new SystemConsolePage(page);
    const {trueUpReview} = systemConsolePage;

    for (const goto of [() => systemConsolePage.teamStatistics.goto(), () => systemConsolePage.siteStatistics.goto()]) {
        // # Go to the statistics page
        await goto();

        // * Verify an admin reaches the statistics page, while a regular user is turned away from the System Console
        if (asAdmin) {
            await expect(systemConsolePage.header.title).toBeVisible();
        } else {
            await expect(page).not.toHaveURL(/\/admin_console/);
        }

        // * Verify there is no True Up Review section or action
        await expect(trueUpReview.title).toHaveCount(0);
        await expect(trueUpReview.shareButton).toHaveCount(0);
        await expect(trueUpReview.errorMessage).toHaveCount(0);
    }
}
