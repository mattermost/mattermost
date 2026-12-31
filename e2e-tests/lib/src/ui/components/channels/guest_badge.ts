// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * The "GUEST" badge shown next to a guest user's name (posts, popovers, member lists, search results,
 * channel headers, autocomplete). Pass the element the badge is looked up in.
 */
export default function guestBadge(container: Locator): Locator {
    return container.getByText('GUEST', {exact: true});
}
