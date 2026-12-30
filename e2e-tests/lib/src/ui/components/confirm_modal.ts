// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import BaseModal from './system_console/base_modal';

/**
 * The webapp's ConfirmModal (`components/confirm_modal.tsx`), which the System Console and the channels
 * product both use for destructive confirmations. Its buttons have fixed ids whatever their label says;
 * use GenericConfirmModal instead when the modal is found by its button labels.
 */
export default class ConfirmModal extends BaseModal {
    readonly confirmButton: Locator;
    readonly declineButton: Locator;
    readonly body: Locator;

    constructor(container: Locator) {
        super(container);
        this.confirmButton = container.locator('#confirmModalButton');
        this.declineButton = container.locator('#cancelModalButton');
        this.body = container.locator('#confirmModalBody');
    }

    /** The modal the webapp renders under `#<id>` (`confirmModal` unless the caller gave the modal its own id). */
    static onPage(page: Page, id = 'confirmModal') {
        return new ConfirmModal(page.locator(`#${id}`));
    }

    async toBeHidden() {
        await expect(this.container).toBeHidden();
    }

    async confirm() {
        await this.confirmButton.click();
        await this.toBeHidden();
    }

    /** Clicks the decline button, whatever its label ("Cancel", "No, keep it", ...). */
    async decline() {
        await this.declineButton.click();
        await this.toBeHidden();
    }
}
