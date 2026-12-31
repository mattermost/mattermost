// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import DateTimePicker from '../date_time_picker';

/**
 * The "Disable notifications until" modal opened from the Do not disturb submenu's "Choose date and time".
 */
export default class DndModal {
    readonly container: Locator;

    readonly dateTimePicker: DateTimePicker;
    readonly disableNotificationsButton;

    constructor(page: Page) {
        this.container = page.getByRole('dialog', {name: 'Disable notifications until'});

        this.dateTimePicker = new DateTimePicker(page, this.container);
        this.disableNotificationsButton = this.container.getByRole('button', {name: 'Disable Notifications'});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** Opens the date picker and clicks tomorrow's day. */
    async pickTomorrow() {
        // # Open the date picker and click on tomorrow's day
        await this.dateTimePicker.pickDateAhead(1);
    }

    /** Opens the time picker and clicks the last time available in the list. */
    async pickLastTime() {
        // # Open the time picker and click on the last time available in the list
        await this.dateTimePicker.pickLastTime();
    }

    async disableNotifications() {
        await this.disableNotificationsButton.click();
        await expect(this.container).not.toBeVisible();
    }
}
