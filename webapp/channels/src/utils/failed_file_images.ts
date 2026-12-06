// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Remembers file image URLs (previews, thumbnails and originals) that failed to load.
// Components that mount again, for example after switching channels, scrolling back to
// a post or reopening the preview modal, check this first and show their fallback
// instead of requesting the same image again.
//
// A 404 means the object is missing from file storage, so it is remembered for longer.
// Other failures (network errors or 5xx) may be temporary, so they expire quickly.
// Expiry also lets a preview that an admin has regenerated show up again without a
// page reload.

import {Client4} from 'mattermost-redux/client';

export const NOT_FOUND_TTL_MS = 60 * 60 * 1000;
export const OTHER_FAILURE_TTL_MS = 60 * 1000;
const MAX_ENTRIES = 1000;

// A status of 0 means the failure had no HTTP status, such as a network error.
type FailedImage = {status: number; expiresAt: number};

const failedImages = new Map<string, FailedImage>();

export function rememberFailedFileImage(url: string, status = 0) {
    const ttl = status === 404 ? NOT_FOUND_TTL_MS : OTHER_FAILURE_TTL_MS;

    // Re-insert so the Map's insertion order stays oldest-first for eviction.
    failedImages.delete(url);
    failedImages.set(url, {status, expiresAt: Date.now() + ttl});

    if (failedImages.size > MAX_ENTRIES) {
        const oldest = failedImages.keys().next().value;
        if (oldest !== undefined) {
            failedImages.delete(oldest);
        }
    }
}

// Returns the HTTP status of a recent failure to load the URL, or undefined if the
// URL has not failed recently and should be requested normally.
export function getFailedFileImageStatus(url: string): number | undefined {
    const failure = failedImages.get(url);
    if (!failure) {
        return undefined;
    }

    if (Date.now() >= failure.expiresAt) {
        failedImages.delete(url);
        return undefined;
    }

    return failure.status;
}

// An <img> error doesn't say why the image failed. Remember the failure right away, then
// ask the server for the status once, so a missing image is remembered as a 404 and not
// requested again every minute.
export function rememberFailedImageLoad(url: string) {
    if (getFailedFileImageStatus(url) !== undefined) {
        // Already remembered, and its status has been or is being checked.
        return;
    }

    rememberFailedFileImage(url);

    fetch(url, Client4.getOptions({method: 'HEAD'})).then((response) => {
        if (!response.ok) {
            rememberFailedFileImage(url, response.status);
        }
    }).catch(() => {
        // The reason is still unknown, so keep the short expiry.
    });
}

export function forgetFailedFileImages() {
    failedImages.clear();
}
