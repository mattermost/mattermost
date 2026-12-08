// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getAttributeFieldValueCount} from './utils';

export type AttributeFieldValueCountTarget = {
    objectType: string;
    fieldId: string;
};

export type AttributeFieldValueCountResult = number | 'error';

// Warm cache for Attribute Management value counts.
//
// Attribute Details (edit) prefetches counts for value-bearing resource fields
// in the background so Remove Applies-to / Delete can open with a number and
// Confirm enabled immediately when a warm entry exists. Modals always kick a
// refresh on open so the shown count is not stuck on a stale prefetch.
//
// Templates are never prefetched or counted here (the count API rejects
// template); only user/channel/post field IDs are stored.
//
// Guards: each (objectType, fieldId) keeps a monotonic fetch id. Starting a
// new fetch or cancelling a prefetch batch bumps the id so an older response
// cannot write the cache or be treated as authoritative. Callers still use a
// local cancelled flag to ignore setState after unmount / field change /
// modal close.

const cache = new Map<string, number>();
const fetchIds = new Map<string, number>();

function cacheKey(objectType: string, fieldId: string): string {
    return `${objectType}:${fieldId}`;
}

function bumpFetchId(key: string): number {
    const next = (fetchIds.get(key) ?? 0) + 1;
    fetchIds.set(key, next);
    return next;
}

function currentFetchId(key: string): number {
    return fetchIds.get(key) ?? 0;
}

/** Successful count only — missing or failed fetches are not warm. */
export function peekAttributeFieldValueCount(objectType: string, fieldId: string): number | undefined {
    return cache.get(cacheKey(objectType, fieldId));
}

/** Test helper: drop every warm entry and in-flight generation. */
export function clearAttributeFieldValueCountCache(): void {
    cache.clear();
    fetchIds.clear();
}

/**
 * Fetch one field's count, update the warm cache on success, and ignore the
 * response when a newer fetch for the same key has started (or the key was
 * cancelled via prefetch cleanup).
 */
export async function refreshAttributeFieldValueCount(
    objectType: string,
    fieldId: string,
): Promise<AttributeFieldValueCountResult> {
    const key = cacheKey(objectType, fieldId);
    const fetchId = bumpFetchId(key);
    try {
        const result = await getAttributeFieldValueCount(objectType, fieldId);
        if (currentFetchId(key) !== fetchId) {
            return 'error';
        }
        cache.set(key, result.count);
        return result.count;
    } catch {
        if (currentFetchId(key) !== fetchId) {
            return 'error';
        }
        return 'error';
    }
}

/**
 * Background-warm the given resource fields. Returns a cancel function that
 * supersedes in-flight requests for those keys so late responses are ignored.
 * No-ops for an empty list. Callers must not pass template fields.
 */
export function prefetchAttributeFieldValueCounts(
    targets: readonly AttributeFieldValueCountTarget[],
): () => void {
    if (targets.length === 0) {
        return () => {};
    }

    const keys = targets.map((target) => cacheKey(target.objectType, target.fieldId));
    for (const target of targets) {
        refreshAttributeFieldValueCount(target.objectType, target.fieldId);
    }

    return () => {
        for (const key of keys) {
            bumpFetchId(key);
        }
    };
}
