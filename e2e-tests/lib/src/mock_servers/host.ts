// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {testConfig} from '@/test_config';

/** Hostname containers use to reach the Docker host. */
const DOCKER_HOST_INTERNAL = 'host.docker.internal';

/**
 * Host used in URLs of host-side helper servers (mock file server, LibreTranslate mock, webhook test server). Must be reachable from both the host-side
 * browser (Markdown images load directly) and the Mattermost container (link previews / metadata).
 * On macOS/Windows the bridge gateway does not reach host listeners, so use host.docker.internal;
 * on Linux use the bridge gateway IP (works both sides; host.docker.internal is often absent from host DNS).
 */
export function hostServerHost(): string {
    if (!testConfig.useTestContainers) {
        return 'localhost';
    }
    if (process.platform === 'darwin' || process.platform === 'win32') {
        return DOCKER_HOST_INTERNAL;
    }
    return testConfig.testcontainersNetworkGatewayIp || DOCKER_HOST_INTERNAL;
}
