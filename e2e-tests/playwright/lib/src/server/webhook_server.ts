// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@playwright/test';
import type {APIRequestContext} from '@playwright/test';

import {testConfig} from '@/test_config';

/**
 * Health check for the webhook sidecar used by integration tests. Testcontainers starts it with the
 * stack; otherwise it is whatever `PW_WEBHOOK_BASE_URL` points at (default http://localhost:3000).
 */
export async function isWebhookTestServerReachable(
    request: APIRequestContext,
    webhookBaseUrl: string = testConfig.webhookBaseUrl,
): Promise<boolean> {
    try {
        const res = await request.get(webhookBaseUrl, {timeout: 5000});
        return res.ok();
    } catch {
        return false;
    }
}

/**
 * POST /setup on the webhook sidecar so it can call back into Mattermost (dialogs, OAuth, etc.).
 * Required before routes that use `baseUrl` / admin credentials.
 */
export async function setupWebhookTestServer(
    request: APIRequestContext,
    opts: {
        mattermostBaseUrl: string;
        adminUsername: string;
        adminPassword: string;
        webhookBaseUrl?: string;
    },
): Promise<void> {
    const webhookBaseUrl = opts.webhookBaseUrl ?? testConfig.webhookBaseUrl;
    const res = await request.post(`${webhookBaseUrl}/setup`, {
        headers: {'Content-Type': 'application/json'},
        data: {
            baseUrl: opts.mattermostBaseUrl,
            webhookBaseUrl,
            adminUsername: opts.adminUsername,
            adminPassword: opts.adminPassword,
        },
        timeout: 15000,
    });
    if (!res.ok()) {
        const body = await res.text();
        throw new Error(`Webhook test server /setup failed: HTTP ${res.status()} ${body}`);
    }
}

/**
 * Skips the test when the webhook sidecar is not reachable, otherwise points it at this server.
 * The sidecar builds the callback URLs it hands to Mattermost (e.g. a dialog's submit URL) from the
 * base URL given here, and the Mattermost server is the one that calls them, so it advertises
 * `webhookInternalUrl` (the Docker alias under Testcontainers, the same as `webhookBaseUrl` otherwise).
 */
export async function requireWebhook(request: APIRequestContext): Promise<void> {
    test.skip(
        !(await isWebhookTestServerReachable(request)),
        [
            `Webhook test server is not reachable at ${testConfig.webhookBaseUrl}.`,
            'It starts with the Testcontainers stack: run with PW_USE_TESTCONTAINERS=true (e.g. npm run tc:up).',
            'Against your own server, set PW_WEBHOOK_BASE_URL to a running webhook sidecar.',
        ].join('\n'),
    );

    // Request goes to the host-reachable URL; the URL the sidecar stores is the one the server can reach.
    const res = await request.post(`${testConfig.webhookBaseUrl}/setup`, {
        headers: {'Content-Type': 'application/json'},
        data: {
            baseUrl: testConfig.internalBaseURL,
            webhookBaseUrl: testConfig.webhookInternalUrl,
            adminUsername: testConfig.adminUsername,
            adminPassword: testConfig.adminPassword,
        },
        timeout: 15000,
    });
    if (!res.ok()) {
        throw new Error(`Webhook test server /setup failed: HTTP ${res.status()} ${await res.text()}`);
    }
}
