// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/** Opens the Elasticsearch settings with indexing and autocomplete on, and confirms the connection works. */
async function openElasticsearchSettings(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureElasticsearch();
    const {adminUser} = await pw.initSetup();
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const elasticsearch = systemConsolePage.elasticsearch;

    // # Visit the Elasticsearch settings page and enable indexing and autocomplete
    await elasticsearch.goto();
    await elasticsearch.enableIndexingAndAutocomplete();
    await expect(elasticsearch.enableAutocompleteTrue).toBeChecked();

    // * Verify the connection to Elasticsearch works
    await elasticsearch.testConnectionButton.click();
    await expect(elasticsearch.testConnectionSuccessMessage).toBeVisible();

    return {systemConsolePage, elasticsearch};
}

/**
 * @objective Verify the Elasticsearch indexes can be purged from the System Console.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    'MM-T2519 can purge indexes',
    {tag: ['@enterprise', '@elasticsearch', '@autocomplete', '@system_console']},
    async ({pw}) => {
        const {elasticsearch} = await openElasticsearchSettings(pw);

        // # Click the Purge Indexes button
        await elasticsearch.purgeIndexesButton.click();

        // * Verify a success message shows
        await expect(elasticsearch.purgeIndexesSuccessMessage).toBeVisible();
    },
);

/**
 * @objective Verify a bulk index can be started from the System Console and finishes successfully.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    'MM-T2520 Can perform a bulk index',
    {tag: ['@enterprise', '@elasticsearch', '@autocomplete', '@system_console', '@bulk_index']},
    async ({pw}) => {
        // The index job covers every post and user on the server, so it takes longer the later it runs; the pipeline
        // dispatches this spec first (tag @bulk_index), and the job can still take up to 5 minutes, longer than the default timeout
        test.setTimeout(7 * 60 * 1000);

        const {elasticsearch} = await openElasticsearchSettings(pw);

        // # Click the Index Now button to start the index, starting it again if the job does not get going
        await elasticsearch.indexUntilSuccess();

        // * Verify the newest job row reports Success
        await expect(elasticsearch.newestJobSuccessStatus).toBeVisible();
    },
);

/**
 * @objective Verify Elasticsearch for autocomplete queries can be disabled from the System Console.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    'MM-T2521 Elasticsearch for autocomplete queries can be disabled',
    {tag: ['@enterprise', '@elasticsearch', '@autocomplete', '@system_console']},
    async ({pw}) => {
        const {systemConsolePage, elasticsearch} = await openElasticsearchSettings(pw);
        const {adminClient} = await pw.getAdminClient();

        // # Turn off autocomplete queries and save
        await elasticsearch.disableAutocomplete();
        await expect(elasticsearch.enableAutocompleteFalse).toBeChecked();
        await systemConsolePage.saveButton.click();
        await expect(systemConsolePage.saveButton).toHaveText('Save');

        // * Verify the server configuration has autocomplete disabled
        await expect(async () => {
            const config = await adminClient.getConfig();
            expect(config.ElasticsearchSettings.EnableAutocomplete).toBe(false);
        }).toPass();
    },
);
