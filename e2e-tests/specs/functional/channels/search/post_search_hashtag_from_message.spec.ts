// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify clicking a hashtag in a message opens the search results RHS with posts for that hashtag.
 *
 * @precondition
 * Not supported on Cloud. Requires ServiceSettings.EnableTesting, which is enabled for the test and restored afterwards.
 */
test(
    'MM-T2286 Clicking a hashtag from a message opens messages with that hashtag on RHS',
    {tag: ['@search']},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();

        // # Enable testing commands, restoring the original value afterwards
        const {restore} = await adminClient.patchConfig({ServiceSettings: {EnableTesting: true}});

        try {
            // # `/test` commands require a system admin
            const {channelsPage} = await pw.testBrowser.login(adminUser);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();

            // # Post the test-search command and expand the resulting message
            await channelsPage.postMessage('/test url test-search');
            await channelsPage.page.locator('#showMoreButton').first().click();

            // # Click the #hello hashtag in the message
            await channelsPage.page.locator('[data-hashtag="#hello"]').first().click();

            // * The RHS shows search results for the hashtag
            await expect(channelsPage.searchResultsContainer).toBeVisible();
            await expect(channelsPage.searchResultItems.first()).toBeVisible();
            await expect(channelsPage.searchResultItems.first()).toContainText('#hello');
        } finally {
            await restore();
        }
    },
);
