// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import GenericConfirmModal from './generic_confirm_modal';

/**
 * The confirmation modal of the "Mark all as read" button of the global threads list.
 */
export default class MarkAllThreadsAsReadModal extends GenericConfirmModal {
    readonly page: Page;

    constructor(page: Page) {
        super(page.locator('#mark-all-threads-as-read-modal'), 'Mark all as read');
        this.page = page;
    }

    async closeWithEscape() {
        await this.page.keyboard.press('Escape');
    }
}
