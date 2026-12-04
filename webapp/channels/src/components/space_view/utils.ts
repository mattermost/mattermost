// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

const TARGET_BLANK_URL_PREFIX = '!';

/**
 * The host a link bookmark points at, shown under its title. A link inside Mattermost has no host of
 * its own, so it resolves against the site URL and shows the site's host.
 */
export function getBookmarkDomain(linkUrl: string, siteURL: string): string {
    const url = linkUrl.startsWith(TARGET_BLANK_URL_PREFIX) ? linkUrl.substring(1) : linkUrl;

    try {
        return new URL(url, siteURL).hostname.replace(/^www\./, '');
    } catch {
        return url;
    }
}
