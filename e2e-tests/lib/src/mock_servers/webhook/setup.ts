// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {forkMockServer, mockServerPath} from '../launcher';
import {hostServerHost} from '../host';

import {testConfig} from '@/test_config';

/**
 * Starts the webhook test server (server.js: interactive message, dialog, slash command, outgoing webhook and OAuth
 * callbacks) on the host, like setupFileServer() does for the mock file server, and points testConfig at it. Returns
 * a function that stops it.
 *
 * Testcontainers runs only, and only without PW_WEBHOOK_BASE_URL: with it set, tests use that external instance.
 * The test process and browser reach it at localhost; the Mattermost container reaches it at the Docker host
 * address (see hostServerHost()), which is what testConfig.webhookInternalUrl holds.
 */
export async function setupWebhookServer(): Promise<() => void> {
    if (!testConfig.useTestContainers || process.env.PW_WEBHOOK_BASE_URL) {
        return () => {};
    }

    const server = await forkMockServer('webhook test server', mockServerPath('webhook', 'server.js'));

    testConfig.webhookBaseUrl = `http://localhost:${server.port}`;
    testConfig.webhookInternalUrl = `http://${hostServerHost()}:${server.port}`;
    testConfig.webhookOnHost = true;

    return server.stop;
}
