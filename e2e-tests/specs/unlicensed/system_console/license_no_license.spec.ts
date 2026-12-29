// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {checkMetrics, toggleMetricsOn} from '../../functional/system_console/metrics/metrics_helpers';

/**
 * @objective Verify the metrics endpoint is only served without a license in dev builds (BUILD_NUMBER == dev).
 */
test('Metrics without a license is only served in dev builds', {tag: '@metrics'}, async ({pw}) => {
    await pw.requireUnlicensedServer();
    const {adminClient} = await pw.initSetup();

    // # Turn metrics off and on again to evaluate it without a license
    const restore = await toggleMetricsOn(adminClient);

    try {
        const {BuildNumber} = await adminClient.getClientConfig();

        // * 200 on dev builds (metrics enabled), 404 otherwise
        await checkMetrics(adminClient, BuildNumber === 'dev' ? 200 : 404);
    } finally {
        await restore();
    }
});
