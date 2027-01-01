// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getHistory} from 'utils/browser_history';
import {getSiteURL, isUrlSafe} from 'utils/url';

const PROTOCOL_RELATIVE_RE = /^\/[\t\n\r]*[/\\]/;

const isSingleSlashPath = (path: string): boolean => path.startsWith('/') && !PROTOCOL_RELATIVE_RE.test(path);

const hasParentTraversal = (path: string): boolean => {
    const pathOnly = path.split(/[?#]/, 1)[0];
    return pathOnly.split(/[/\\]/).some((segment) => {
        try {
            const decoded = decodeURIComponent(segment).replace(/[\t\n\r]/g, '');
            return decoded.split(/[/\\]/).includes('..');
        } catch {
            return true;
        }
    });
};

const resolveSameOriginRelativePath = (rawPath: string): string | null => {
    if (!isSingleSlashPath(rawPath)) {
        return null;
    }
    try {
        const parsed = new URL(rawPath, 'https://site.invalid');
        if (parsed.origin !== 'https://site.invalid' || parsed.username || parsed.password) {
            return null;
        }
        const route = `${parsed.pathname}${parsed.search}${parsed.hash}`;
        if (!isSingleSlashPath(route) || hasParentTraversal(route)) {
            return null;
        }
        return route;
    } catch {
        return null;
    }
};

const resolveSiteRelativePath = (goToLocation: string, rawSiteURL: string): string | null => {
    if (!rawSiteURL) {
        return null;
    }
    try {
        const site = new URL(rawSiteURL);
        const target = new URL(goToLocation);
        if (target.origin !== site.origin || target.username || target.password) {
            return null;
        }
        const siteBasePath = site.pathname.replace(/\/+$/, '');
        if (siteBasePath && target.pathname !== siteBasePath && !target.pathname.startsWith(`${siteBasePath}/`)) {
            return null;
        }
        const rest = target.pathname.substring(siteBasePath.length);
        const normalizedPath = rest || '/';
        if (!isSingleSlashPath(normalizedPath) || hasParentTraversal(normalizedPath)) {
            return null;
        }
        return `${normalizedPath}${target.search}${target.hash}`;
    } catch {
        return null;
    }
};

/**
 * Client navigation for integration responses (slash commands, post actions, etc.)
 * that include goto_location — same rules as executeCommand.
 */
export function applyIntegrationGotoLocation(goToLocation: string | undefined): void {
    if (!goToLocation || !isUrlSafe(goToLocation)) {
        return;
    }
    const route = resolveSameOriginRelativePath(goToLocation) ?? resolveSiteRelativePath(goToLocation, getSiteURL());
    if (route) {
        getHistory().push(route);
        return;
    }
    window.open(goToLocation, '_blank', 'noopener,noreferrer');
}
