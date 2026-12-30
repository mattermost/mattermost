// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The dialog shown on login to a user whose status is "Offline", asking whether to switch to "Online".
 */
export default class OfflineStatusModal {
    readonly container: Locator;

    readonly message: Locator;
    readonly stayOfflineButton: Locator;

    constructor(page: Page) {
        this.container = page.getByRole('dialog');

        this.message = this.container.getByText('Your status is set to "Offline"');
        this.stayOfflineButton = this.container.getByRole('button', {name: 'Stay "Offline"'});
    }

    async toBeVisible() {
        await expect(this.message).toBeVisible();
    }

    async stayOffline() {
        await this.stayOfflineButton.click();
    }
}
