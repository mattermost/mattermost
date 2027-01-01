// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getHistory} from 'utils/browser_history';
import {getSiteURL, isUrlSafe} from 'utils/url';

const PROTOCOL_RELATIVE_RE = /^\/[\t\n\r]*[/\\]/;

const isSingleSlashPath = (path: string): boolean => path.startsWith('/') && !PROTOCOL_RELATIVE_RE.test(path);

const hasParentTraversal = (path: string): boolean => {
    const pathOnly = path.split(/[?#]/, 1)[0];
    return pathOnly.split('/').some((segment) => {
        try {
            return decodeURIComponent(segment) === '..';
        } catch {
            return true;
        }
    });
};

/**
 * Client navigation for integration responses (slash commands, post actions, etc.)
 * that include goto_location — same rules as executeCommand.
 */
export function applyIntegrationGotoLocation(goToLocation: string | undefined): void {
    if (!goToLocation || !isUrlSafe(goToLocation)) {
        return;
    }
    if (isSingleSlashPath(goToLocation)) {
        getHistory().push(goToLocation);
        return;
    }
    const siteURL = getSiteURL().replace(/\/$/, '');
    if (siteURL && goToLocation.startsWith(siteURL)) {
        const rest = goToLocation.substring(siteURL.length);
        if (rest === '' || rest.startsWith('?') || rest.startsWith('#') || (isSingleSlashPath(rest) && !hasParentTraversal(rest))) {
            getHistory().push(rest.startsWith('/') ? rest : `/${rest}`);
            return;
        }
    }
    window.open(goToLocation, '_blank', 'noopener,noreferrer');
}
