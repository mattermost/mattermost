// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext} from '@playwright/test';
import {test} from '@playwright/test';

import {testConfig} from '@/test_config';
import {duration} from '@/util';

/**
 * Health check for the webhook test server that serves interactive message/dialog/slash command callbacks.
 * Testcontainers runs start it on the host (see setup.ts); otherwise point PW_WEBHOOK_BASE_URL at a running
 * instance (default http://localhost:3000).
 */
export async function isWebhookServerReachable(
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
 * POST /setup on the webhook test server so it can call back into Mattermost (dialogs, OAuth, etc.).
 * Required before routes that use `baseUrl` / admin credentials.
 */
export async function configureWebhookServer(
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
            webhookInternalUrl: testConfig.webhookInternalUrl,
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
 * Skips the test unless the webhook test server is reachable, then points it at the server under test
 * (see configureWebhookServer()).
 */
export async function requireWebhook(request: APIRequestContext): Promise<void> {
    const reachable = await isWebhookServerReachable(request);
    test.skip(
        !reachable,
        `Webhook test server is not reachable at ${testConfig.webhookBaseUrl}. Run with PW_USE_TESTCONTAINERS=true ` +
            '(it starts the webhook server on the host) or set PW_WEBHOOK_BASE_URL to a running webhook server.',
    );
    await configureWebhookServer(request, {
        // A webhook server on the host can't resolve the Docker network alias that internalBaseURL uses.
        mattermostBaseUrl: testConfig.webhookOnHost ? testConfig.baseURL : testConfig.internalBaseURL,
        adminUsername: testConfig.adminUsername,
        adminPassword: testConfig.adminPassword,
    });
}

/**
 * POSTs a payload to an incoming webhook (hook id, or full URL) and returns the raw response.
 */
export async function postIncomingWebhook(hookIdOrUrl: string, payload: Record<string, unknown>): Promise<Response> {
    const url = hookIdOrUrl.startsWith('http') ? hookIdOrUrl : `${testConfig.baseURL}/hooks/${hookIdOrUrl}`;
    return fetch(url, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify(payload),
        signal: AbortSignal.timeout(duration.ten_sec),
    });
}

/**
 * Same as postIncomingWebhook(), but throws unless the server accepted the payload.
 */
export async function sendIncomingWebhook(hookIdOrUrl: string, payload: Record<string, unknown>): Promise<void> {
    const response = await postIncomingWebhook(hookIdOrUrl, payload);
    if (!response.ok) {
        throw new Error(`Webhook POST failed: ${response.status} ${await response.text()}`);
    }
}

/**
 * Callback URL of the webhook test server's outgoing webhook endpoint, reachable from the Mattermost server.
 */
export function outgoingWebhookCallbackUrl(query?: Record<string, string>): string {
    const qs = query ? `?${new URLSearchParams(query).toString()}` : '';
    return `${testConfig.webhookInternalUrl}/post_outgoing_webhook${qs}`;
}

/**
 * URL of the webhook test server endpoint that replies with a message in the given channel, reachable from the
 * Mattermost server. Use as a slash command URL.
 */
export function sendMessageToChannelUrl(channelId: string, query?: Record<string, string>): string {
    const qs = new URLSearchParams({...query, channel_id: channelId}).toString();
    return `${testConfig.webhookInternalUrl}/send_message_to_channel?${qs}`;
}
