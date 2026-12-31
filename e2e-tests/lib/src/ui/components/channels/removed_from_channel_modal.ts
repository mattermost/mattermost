// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The modal telling a user they were removed from a channel. It is rendered with role=none, so it is located
 * by its content.
 */
export default class RemovedFromChannelModal {
    readonly container: Locator;

    readonly title: Locator;

    constructor(page: Page, channelDisplayName: string) {
        this.container = page.locator('.modal-content').filter({hasText: `Removed from ${channelDisplayName}`});

        this.title = this.container.locator('#removeFromChannelModalLabel');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}
