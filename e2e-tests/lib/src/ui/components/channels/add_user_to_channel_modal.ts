// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The "Add to a Channel" modal opened from a user's profile popover.
 */
export default class AddUserToChannelModal {
    readonly container: Locator;

    readonly input;
    readonly suggestionList;
    readonly userIsMemberError;
    readonly addButton;

    constructor(page: Page) {
        this.container = page.locator('div[aria-labelledby="addChannelModalLabel"]');

        this.input = this.container.locator('input');
        this.suggestionList = page.locator('#suggestionList').first();
        this.userIsMemberError = this.container.locator('#add-user-to-channel-modal__user-is-member');
        this.addButton = this.container.locator('#add-user-to-channel-modal__add-button');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * Searches for a channel and selects the first suggestion with Enter.
     */
    async selectChannel(text: string) {
        await this.input.fill(text);
        await expect(this.suggestionList).toBeVisible();
        await this.input.press('Enter');
    }
}
