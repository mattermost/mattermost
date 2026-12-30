// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import GenericConfirmModal from './generic_confirm_modal';

export default class EditChannelHeaderModal extends GenericConfirmModal {
    readonly input: Locator;

    constructor(container: Locator) {
        super(container, 'Save');

        this.input = container.getByPlaceholder('Enter the Channel Header');
    }

    async setHeader(header: string) {
        await expect(this.input).toBeVisible();
        await this.input.fill(header);
        await this.confirmButton.click();
        await expect(this.container).not.toBeVisible();
    }

    async setHeaderWithEnter(header: string) {
        await expect(this.input).toBeVisible();
        await this.input.fill(header);
        await this.input.press('Enter');
        await expect(this.container).not.toBeVisible();
    }
}
