// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The sidebar menu of the narrow/mobile view, opened from the menu toggle of the channel header.
 */
export default class MobileSidebarMenu {
    readonly container: Locator;

    readonly toggleButton;
    readonly recentMentions;
    readonly savedMessages;

    constructor(page: Page) {
        this.container = page.locator('#sidebar-menu');

        this.toggleButton = page.locator('button.menu-toggle');
        this.recentMentions = page.locator('#recentMentions');
        this.savedMessages = page.locator('#flaggedPosts');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * Opens the menu with its toggle button.
     */
    async open() {
        await this.toggleButton.click();
        await this.toBeVisible();
    }
}
