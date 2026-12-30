// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * The rows of a "more modal" list (team members, browse channels, add groups, ...) within the given scope.
 */
export function moreModalRows(scope: Locator): Locator {
    return scope.locator('.more-modal__row');
}

/**
 * The name labels of a "more modal" list (the display name of a user, channel or group) within the given scope.
 */
export function moreModalNames(scope: Locator): Locator {
    return scope.locator('.more-modal__name');
}
