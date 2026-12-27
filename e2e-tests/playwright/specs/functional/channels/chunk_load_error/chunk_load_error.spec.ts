// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const CHUNK_PATTERN = '**/static/**/*.js';

type MarkedWindow = Window & {notReloaded?: boolean};

/**
 * @objective Verify a code download that keeps failing shows a reload prompt instead of a blank page, and that Reload recovers the app.
 */
test(
    'MM-72827 shows a reload prompt when part of the app fails to download',
    {tag: '@chunk_load_error'},
    async ({pw}) => {
        const {adminUser, team} = await pw.initSetup();

        // # Log in and wait for the app to finish its initial load
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name);
        await channelsPage.toBeVisible();

        // # Make every further code download fail, as a proxy rate limiting /static/ would
        const blockedRequests: string[] = [];
        await page.route(CHUNK_PATTERN, (route) => {
            blockedRequests.push(route.request().url());
            return route.fulfill({status: 429, body: 'Too Many Requests'});
        });

        // # Open Integrations, whose code has not been downloaded yet
        const menu = await channelsPage.globalHeader.openSwitchProductMenu();
        await menu.openIntegrations();

        // * The error screen replaces the blank page, after the download was retried once
        await expect(page.getByRole('heading', {name: "The app couldn't finish loading"})).toBeVisible();
        expect(new Set(blockedRequests).size).toBeLessThan(blockedRequests.length);

        // # Let downloads through again and click Reload
        await page.unroute(CHUNK_PATTERN);
        await page.getByRole('button', {name: 'Reload'}).click();

        // * The page reloads and Integrations loads
        await expect(page.getByRole('link', {name: 'Incoming Webhooks'}).first()).toBeVisible();
        await expect(page.getByRole('heading', {name: "The app couldn't finish loading"})).not.toBeVisible();
    },
);

/**
 * @objective Verify a code download that fails once and then succeeds is retried without the user noticing.
 */
test('MM-72827 retries a failed code download without showing an error', {tag: '@chunk_load_error'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();

    // # Log in and wait for the app to finish its initial load
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name);
    await channelsPage.toBeVisible();

    // # Make the first download of each file fail
    const failedOnce = new Set<string>();
    await page.route(CHUNK_PATTERN, (route) => {
        const url = route.request().url();
        if (failedOnce.has(url)) {
            return route.continue();
        }
        failedOnce.add(url);
        return route.fulfill({status: 503, body: ''});
    });

    // # Mark the page so a reload would be noticed, then open Integrations, whose code has not been downloaded yet
    await page.evaluate(() => {
        (window as MarkedWindow).notReloaded = true;
    });
    const menu = await channelsPage.globalHeader.openSwitchProductMenu();
    await menu.openIntegrations();

    // * Integrations loads in the same page, with no error screen and no reload
    await expect(page.getByRole('link', {name: 'Incoming Webhooks'}).first()).toBeVisible();
    expect(failedOnce.size).toBeGreaterThan(0);
    await expect(page.getByRole('heading', {name: "The app couldn't finish loading"})).not.toBeVisible();
    expect(await page.evaluate(() => (window as MarkedWindow).notReloaded)).toBe(true);
});
