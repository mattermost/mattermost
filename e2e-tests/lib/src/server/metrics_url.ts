// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {MATTERMOST_METRICS_FIXED_HOST_PORT, MATTERMOST_METRICS_PORT} from '../containers/constants';
import {testConfig} from '../test_config';

/**
 * The URL of the server's Prometheus metrics endpoint as the test runner reaches it. On Testcontainers the server's
 * default metrics port is published on a fixed host port; any other port is used as configured.
 *
 * @param listenAddress MetricsSettings.ListenAddress, e.g. ":8067"
 */
export function resolveMetricsUrl(listenAddress: string): URL {
    const url = new URL(testConfig.baseURL);
    const port = listenAddress.replace(/^.*:/, '');
    url.port =
        testConfig.useTestContainers && port === String(MATTERMOST_METRICS_PORT)
            ? String(MATTERMOST_METRICS_FIXED_HOST_PORT)
            : port;
    url.pathname = '/metrics';

    return url;
}
