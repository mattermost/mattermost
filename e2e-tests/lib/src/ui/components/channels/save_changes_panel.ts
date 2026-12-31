// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The "Save changes" panel at the bottom of the channel and team settings modals (`SaveChangesPanel`): its Save and
 * Reset/Undo buttons and the status text it shows. Pass the modal, or the settings tab, that holds the panel.
 */
export default class SaveChangesPanel {
    readonly container: Locator;
    readonly saveButton: Locator;
    readonly resetButton: Locator;

    constructor(scope: Locator) {
        this.container = scope.locator('.SaveChangesPanel');
        this.saveButton = scope.getByTestId('SaveChangesPanel__save-btn');
        this.resetButton = scope.getByTestId('SaveChangesPanel__cancel-btn');
    }

    async save() {
        await expect(this.saveButton).toBeVisible();
        await this.saveButton.click();
    }

    async reset() {
        await expect(this.resetButton).toBeVisible();
        await this.resetButton.click();
    }
}
