// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {checkMetrics, toggleMetricsOn} from './metrics_helpers';

/**
 * @objective Verify the metrics endpoint is served when the server is licensed, in both dev and non-dev builds.
 */
test('Metrics with a license serves the metrics endpoint', {tag: '@metrics'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient} = await pw.initSetup();

    // # Turn metrics off and on again to evaluate it against the current license
    const restore = await toggleMetricsOn(adminClient);

    try {
        // * The metrics endpoint answers with 200 regardless of the build number
        await checkMetrics(adminClient, 200);
    } finally {
        await restore();
    }
});
