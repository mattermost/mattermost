// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The Commercial Support modal, opened from the System Console menu.
 */
export default class CommercialSupportModal {
    readonly container: Locator;

    readonly closeButton: Locator;
    readonly downloadButton: Locator;
    readonly supportTicketLink: Locator;
    readonly loggingSettingsLink: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.closeButton = container.getByRole('button', {name: 'Close'}).first();
        this.downloadButton = container.getByRole('button', {name: 'Download Support Packet'});
        this.supportTicketLink = container.getByRole('link', {name: 'submit a support ticket'});
        this.loggingSettingsLink = container.getByRole('link', {name: 'here', exact: true});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async close() {
        await this.closeButton.click();
        await expect(this.container).not.toBeVisible();
    }
}
