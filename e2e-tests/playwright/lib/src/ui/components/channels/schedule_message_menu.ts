// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class ScheduleMessageMenu {
    readonly container: Locator;

    readonly tomorrowMenuItem;
    readonly mondayMenuItem;
    readonly nextMondayMenuItem;
    readonly recentlyUsedCustomTimeMenuItem;
    readonly customTimeMenuItem;

    // The preset time options offered, which vary with the current weekday
    readonly presetTimeMenuItems;

    constructor(container: Locator) {
        this.container = container;

        this.tomorrowMenuItem = container.getByTestId('scheduling_time_tomorrow_9_am');
        this.mondayMenuItem = container.getByTestId('scheduling_time_monday_9_am');
        this.nextMondayMenuItem = container.getByTestId('scheduling_time_next_monday_9_am');
        this.recentlyUsedCustomTimeMenuItem = container.getByTestId('recently_used_custom_time');
        this.customTimeMenuItem = container.getByText('Choose a custom time');
        this.presetTimeMenuItems = container.locator('[data-testid^="scheduling_time_"]');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async selectCustomTime() {
        await this.customTimeMenuItem.click();
    }

    async toBeHidden() {
        await expect(this.container).toBeHidden();
    }

    /**
     * Taps the page outside the menu, which dismisses it. The menu is a popover in mobile view too.
     */
    async clickOutside() {
        await expect(this.container).toBeVisible();

        const menuBox = await this.container.boundingBox();
        expect(menuBox).not.toBeNull();

        // The top left of the page is well clear of a menu that opens above the Send button.
        const point = {x: 5, y: 5};
        expect(
            point.x < menuBox!.x ||
                point.x > menuBox!.x + menuBox!.width ||
                point.y < menuBox!.y ||
                point.y > menuBox!.y + menuBox!.height,
        ).toBe(true);

        await this.container.page().mouse.click(point.x, point.y);
    }
}
