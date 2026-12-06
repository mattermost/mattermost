// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class ForwardMessageModal {
    readonly container: Locator;
    readonly channelInput: Locator;
    readonly commentInput: Locator;
    readonly forwardButton: Locator;
    readonly cancelButton: Locator;

    constructor(container: Locator) {
        this.container = container;
        this.channelInput = container.getByRole('combobox');
        this.commentInput = container.locator('#forward_post_textbox');
        this.forwardButton = container.getByRole('button', {name: 'Forward', exact: true});
        this.cancelButton = container.getByRole('button', {name: 'Cancel', exact: true});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async notToBeVisible() {
        await expect(this.container).not.toBeVisible();
    }

    async selectChannel(name: string) {
        await this.channelInput.fill(name);
        await this.container.page().getByRole('option', {name}).click();
    }

    async forward() {
        await this.forwardButton.click();
        await this.notToBeVisible();
    }

    async cancel() {
        await this.cancelButton.click();
        await this.notToBeVisible();
    }
}
