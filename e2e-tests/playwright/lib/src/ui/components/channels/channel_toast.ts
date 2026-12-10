// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class ChannelToast {
    readonly container: Locator;
    readonly jump: Locator;

    constructor(scope: Locator) {
        this.container = scope.locator('.toast.toast__visible');
        this.jump = this.container.locator('.toast__jump');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async notToBeVisible() {
        await expect(this.container).toHaveCount(0);
    }

    async toContainText(text: string | RegExp) {
        await expect(this.container).toContainText(text);
    }

    async clickJump() {
        await this.jump.click();
    }
}
