// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class SidebarSettings {
    readonly container: Locator;

    readonly title;
    public id = '#sidebarSettings';
    readonly expandedSection;
    public expandedSectionId = '.section-max';

    readonly groupUnreadEditButton;
    readonly limitVisibleDMsEditButton;
    readonly limitVisibleDMsSelect;
    readonly limitVisibleDMsDescription;
    readonly groupUnreadDescription;
    readonly saveButton;

    constructor(container: Locator) {
        this.container = container;

        this.title = container.getByRole('heading', {name: 'Sidebar', exact: true});
        this.expandedSection = container.locator(this.expandedSectionId);

        this.groupUnreadEditButton = container.locator('#showUnreadsCategoryEdit');
        this.limitVisibleDMsEditButton = container.locator('#limitVisibleGMsDMsEdit');
        this.limitVisibleDMsSelect = container.locator('#limitVisibleGMsDMs');
        this.limitVisibleDMsDescription = container.locator('#limitVisibleGMsDMsDesc');
        this.groupUnreadDescription = container.locator('#showUnreadsCategoryDesc');
        this.saveButton = container.getByRole('button', {name: 'Save', exact: true});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * Sets "Group unread channels separately" to the given value and saves the section.
     */
    async setGroupUnreadsSeparately(enabled: boolean) {
        await this.groupUnreadEditButton.click();
        await this.container.getByTestId(enabled ? 'showUnreadsCategoryOn' : 'showUnreadsCategoryOff').check();
        await this.saveButton.click();
        await expect(this.groupUnreadDescription).toHaveText(enabled ? 'On' : 'Off');
    }

    /**
     * Sets "Number of direct messages to show" to the given option, e.g. '10', and saves the section.
     */
    async setNumberOfDirectMessagesShown(option: string) {
        await this.limitVisibleDMsEditButton.click();
        await this.limitVisibleDMsSelect.click();
        await this.container.page().getByRole('option', {name: option, exact: true}).click();
        await this.saveButton.click();
    }
}
