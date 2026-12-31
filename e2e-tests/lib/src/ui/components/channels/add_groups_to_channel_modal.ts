// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {moreModalRows} from './more_modal';

/**
 * The "Add Groups" modal of a channel, opened from the channel header menu of a group-synced channel.
 */
export default class AddGroupsToChannelModal {
    readonly container: Locator;

    readonly rows: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.rows = moreModalRows(container);
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}
