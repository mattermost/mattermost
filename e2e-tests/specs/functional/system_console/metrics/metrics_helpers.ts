// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {request} from '@playwright/test';

import {expect, resolveMetricsUrl, test} from '@mattermost/playwright-lib';
import type {PlaywrightClient4} from '@mattermost/playwright-lib';

/**
 * Requests the Prometheus metrics endpoint on the configured metrics listen port and asserts its status code.
 * Skips the test when the metrics port is not reachable from the test runner (e.g. not published by the container).
 */
export async function checkMetrics(adminClient: PlaywrightClient4, expectedStatusCode: number) {
    const config = await adminClient.getConfig();

    const url = resolveMetricsUrl(config.MetricsSettings.ListenAddress);

    const context = await request.newContext();
    try {
        const response = await context
            .get(url.toString(), {headers: {'X-Requested-With': 'XMLHttpRequest'}, failOnStatusCode: false})
            .catch((error) => {
                test.skip(true, `Metrics endpoint ${url.toString()} is not reachable: ${String(error)}`);
                throw error;
            });

        // * Should not hit the webapp
        expect(response.headers()['content-type'] ?? '').not.toContain('text/html');

        // * Status code matches the expected one
        expect(response.status()).toBe(expectedStatusCode);
    } finally {
        await context.dispose();
    }
}

/**
 * Turns metrics off and back on, forcing it to be evaluated against the current license.
 * Returns the restore function of the patch.
 */
export async function toggleMetricsOn(adminClient: PlaywrightClient4) {
    await adminClient.patchConfig({MetricsSettings: {Enable: false}});
    const {restore} = await adminClient.patchConfig({MetricsSettings: {Enable: true}});

    return restore;
}
