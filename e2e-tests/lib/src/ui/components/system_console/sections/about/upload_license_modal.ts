// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The modal that opens after a license file is selected on Edition and License: it reviews the license
 * changes, applies the license, and then shows the success screen.
 */
export default class UploadLicenseModal {
    readonly container: Locator;

    readonly reviewTitle: Locator;
    readonly alreadyActiveMessage: Locator;
    readonly currentLicenseDiff: Locator;
    readonly newLicenseDiff: Locator;
    readonly confirmButton: Locator;
    readonly successMessage: Locator;
    readonly subtitle: Locator;
    readonly doneButton: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.reviewTitle = container.getByText('Review License Changes');
        this.alreadyActiveMessage = container.getByText('This license is already active');
        this.currentLicenseDiff = container.locator('.diff-current').first();
        this.newLicenseDiff = container.locator('.diff-new').first();
        this.confirmButton = container.locator('#confirm-button');
        this.successMessage = container.getByText('New license successfully applied');
        this.subtitle = container.locator('.subtitle');
        this.doneButton = container.locator('#done-button');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async toBeHidden() {
        await expect(this.container).not.toBeVisible();
    }

    async apply() {
        await this.confirmButton.click();
    }

    async close() {
        await this.doneButton.click();
    }
}
