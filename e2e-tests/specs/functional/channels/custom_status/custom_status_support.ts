// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import {CustomStatusDuration} from '@mattermost/types/users';
import type {Page} from '@playwright/test';

export const defaultCustomStatuses = [
    'In a meeting',
    'Out for lunch',
    'Out sick',
    'Working from home',
    'On a vacation',
];

export const defaultDurations = [
    "Don't clear",
    '30 minutes',
    '1 hour',
    '4 hours',
    'Today',
    'This week',
    'Choose date and time',
];

/**
 * Sets the user's custom status through the API.
 */
export async function setCustomStatusThroughApi(
    client: Client4,
    status: {emoji: string; text: string; duration?: CustomStatusDuration; expiresAt?: Date},
) {
    await client.updateCustomStatus({
        emoji: status.emoji,
        text: status.text,
        duration: status.duration ?? CustomStatusDuration.DONT_CLEAR,
        expires_at: status.expiresAt?.toISOString(),
    });
}

/**
 * Formats a date the way the webapp shows custom status expiry times (e.g. "3:45 PM").
 */
export function formatExpiryTime(date: Date) {
    const hours = date.getHours();
    const minutes = String(date.getMinutes()).padStart(2, '0');
    return `${hours % 12 || 12}:${minutes} ${hours >= 12 ? 'PM' : 'AM'}`;
}

/**
 * The expiry time formatted for the given date and for the minute either side of it, since the
 * browser's and the server's calculations can differ slightly.
 */
export function acceptableExpiryTimes(expiresAt: Date) {
    return [-1, 0, 1].map((offset) => formatExpiryTime(new Date(expiresAt.getTime() + offset * 60 * 1000)));
}

export function expiryRegExp(expiresAt: Date) {
    return new RegExp(`(${acceptableExpiryTimes(expiresAt).join('|')})`);
}

/**
 * Makes the webapp see a user as created `days` days ago. The server sets a user's create time itself and ignores
 * one sent on creation, and the "Update your status" call to action and the pulsating dot only show for accounts
 * older than 7 days. The webapp keeps the current user in its profile store, which later user lookups (post
 * authors, status, ids) overwrite, so every users API response that carries the user is rewritten. Call it before
 * reloading, so the page load picks it up.
 */
export async function backdateUser(page: Page, userId: string, days: number) {
    const createAt = Date.now() - days * 24 * 60 * 60 * 1000;
    await page.route(/\/api\/v4\/users(\/|\?|$)/, async (route) => {
        const response = await route.fetch();
        const contentType = response.headers()['content-type'] ?? '';
        if (route.request().method() !== 'GET' || !contentType.includes('application/json')) {
            await route.fulfill({response});
            return;
        }

        const body = await response.json();
        const rewrite = (item: unknown) => {
            const isUser = Boolean(item) && typeof item === 'object' && (item as {id?: string}).id === userId;
            return isUser ? {...(item as object), create_at: createAt} : item;
        };
        await route.fulfill({response, json: Array.isArray(body) ? body.map(rewrite) : rewrite(body)});
    });
}
