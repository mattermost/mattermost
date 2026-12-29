// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {OutgoingWebhook} from '@mattermost/types/integrations';

import {outgoingWebhookCallbackUrl} from '@mattermost/playwright-lib';

/**
 * Creates an outgoing webhook through the API.
 */
export async function createOutgoingWebhook(
    client: Client4,
    teamId: string,
    overrides: Partial<OutgoingWebhook> & {display_name: string},
) {
    return client.createOutgoingWebhook({
        team_id: teamId,
        trigger_words: ['testing'],
        callback_urls: [outgoingWebhookCallbackUrl()],
        ...overrides,
    } as OutgoingWebhook);
}

/**
 * Counts the posts in a channel that were produced by the webhook test server's outgoing webhook endpoint.
 */
export async function countOutgoingWebhookPayloadPosts(client: Client4, channelId: string) {
    const {posts} = await client.getPosts(channelId, 0, 200);
    return Object.values(posts).filter((post) => post.message.includes('Outgoing Webhook Payload')).length;
}
