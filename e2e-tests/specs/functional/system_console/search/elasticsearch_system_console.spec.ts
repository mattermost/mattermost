// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const tags = ['@enterprise', '@elasticsearch', '@autocomplete', '@system_console'];

/** Opens the Elasticsearch settings with indexing and autocomplete on, and confirms the connection works. */
async function openElasticsearchSettings(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureElasticsearch();
    const {adminUser} = await pw.initSetup();
    const {page} = await pw.testBrowser.login(adminUser);

    // # Visit the Elasticsearch settings page and enable indexing and autocomplete
    await page.goto('/admin_console/environment/elasticsearch');
    await page.locator('#enableIndexingtrue').check();
    await page.locator('#enableAutocompletetrue').check();
    await expect(page.locator('#enableAutocompletetrue')).toBeChecked();

    // * Verify the connection to Elasticsearch works
    await page.getByRole('button', {name: 'Test Connection'}).click();
    await expect(page.getByText('Test successful. Configuration saved.')).toBeVisible();

    return page;
}

/**
 * @objective Verify the Elasticsearch indexes can be purged from the System Console.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test('MM-T2519 can purge indexes', {tag: tags}, async ({pw}) => {
    const page = await openElasticsearchSettings(pw);

    // # Click the Purge Indexes button
    await page.locator('#purgeIndexesSection').getByRole('button', {name: 'Purge Indexes'}).click();

    // * Verify a success message shows
    await expect(page.locator('#purgeIndexesSection').getByText('Indexes purged successfully.')).toBeVisible();
});

/**
 * @objective Verify a bulk index can be started from the System Console and finishes successfully.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test('MM-T2520 Can perform a bulk index', {tag: tags}, async ({pw}) => {
    // The index job can take up to 5 minutes, longer than the default test timeout
    test.setTimeout(7 * 60 * 1000);

    const page = await openElasticsearchSettings(pw);

    // # Click the Index Now button to start the index
    await page.getByRole('button', {name: 'Index Now'}).click();

    // * Verify the newest job row eventually reports Success
    const firstRow = page.locator('.job-table__table tbody tr').first();
    await expect(firstRow.locator('.status-icon-success')).toHaveText('Success', {timeout: 5 * 60 * 1000});
    await expect(firstRow.locator('.status-icon-success')).toBeVisible();
});

/**
 * @objective Verify Elasticsearch for autocomplete queries can be disabled from the System Console.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test('MM-T2521 Elasticsearch for autocomplete queries can be disabled', {tag: tags}, async ({pw}) => {
    const page = await openElasticsearchSettings(pw);
    const {adminClient} = await pw.getAdminClient();

    // # Turn off autocomplete queries and save
    await page.locator('#enableAutocompletefalse').check();
    await expect(page.locator('#enableAutocompletefalse')).toBeChecked();
    await page.getByTestId('saveSetting').click();
    await expect(page.getByTestId('saveSetting')).toHaveText('Save');

    // * Verify the server configuration has autocomplete disabled
    await expect(async () => {
        const config = await adminClient.getConfig();
        expect(config.ElasticsearchSettings.EnableAutocomplete).toBe(false);
    }).toPass();
});
