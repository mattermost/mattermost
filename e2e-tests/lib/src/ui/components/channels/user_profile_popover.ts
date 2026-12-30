// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class UserProfilePopover {
    readonly container: Locator;

    readonly messageButton;
    readonly attributeHeadings;
    readonly bottomRow;
    readonly avatarImage;
    readonly usernameText;
    readonly status;
    readonly statusExpiryTime;
    readonly addToChannelButton;
    readonly addToChannelText;

    constructor(container: Locator) {
        this.container = container;

        this.messageButton = container.getByRole('button', {name: 'Message'});
        this.attributeHeadings = container.getByRole('heading', {level: 3});
        this.bottomRow = container.getByTestId('user-profile-popover-bottom-row');
        this.avatarImage = container.locator('#userAvatar');
        this.usernameText = container.locator('#userPopoverUsername');
        this.status = container.locator('#user-popover-status');
        this.statusExpiryTime = this.status.locator('time');
        this.addToChannelButton = container.page().locator('#addToChannelButton');
        this.addToChannelText = container.page().getByText('Add to a Channel');
    }

    fullName(username: string) {
        return this.container.getByTestId(`popover-fullname-${username}`);
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * True if the popover's avatar <img> actually loaded a real image (not broken/blank).
     */
    async hasLoadedAvatar(): Promise<boolean> {
        await expect(this.avatarImage).toBeVisible();
        return this.avatarImage.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth > 0);
    }

    /**
     * Clicks the "Message" button to open a direct message with the user.
     */
    async message() {
        await expect(this.messageButton).toBeVisible();
        await this.messageButton.click();
    }

    /** The title of a custom profile attribute, by the id of its property field. */
    customAttributeTitle(fieldId: string) {
        return this.container.page().locator(`#user-popover__custom_attributes-title-${fieldId}`);
    }

    async closeWithEscape() {
        await this.container.page().keyboard.press('Escape');
    }

    async close() {
        await this.container.getByLabel('Close user profile popover').click();
    }
}
