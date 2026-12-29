// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

export const CHIPS = 'post-attributes-chips';
export const OPTION_CHIP = 'select-property';
export const TEXT_CHIP = 'text-property';
export const USER_CHIP = 'user-property';
export const MULTIUSER_CHIP = 'multiuser-property';

// A post in the centre column, found by its message so a reply or an unrelated post
// never matches.
export function postWithMessage(scope: Locator, message: string) {
    return scope.getByTestId('postView').filter({hasText: message});
}
