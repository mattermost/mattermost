// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The "Delete Comment" / "Delete Post" confirmation (`#deletePostModal`).
 */
export default class DeletePostModal {
    readonly container: Locator;
    readonly cancelButton: Locator;
    readonly confirmButton: Locator;

    constructor(container: Locator) {
        this.container = container;
        this.cancelButton = container.getByRole('button', {name: 'Cancel'});
        this.confirmButton = container.locator('#deletePostModalButton');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
        await expect(this.cancelButton).toBeVisible();
        await expect(this.confirmButton).toBeVisible();
    }

    async notToBeVisible() {
        await expect(this.container).not.toBeVisible();
        await expect(this.cancelButton).not.toBeVisible();
        await expect(this.confirmButton).not.toBeVisible();
    }

    async confirm() {
        await this.confirmButton.waitFor();
        await this.confirmButton.click();

        // Wait for the modal to disappear
        await expect(this.container).not.toBeVisible();
    }
}
