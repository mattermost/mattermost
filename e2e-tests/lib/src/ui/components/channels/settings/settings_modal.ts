// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import AdvancedSettings from './advanced_settings';
import DisplaySettings from './display_settings';
import NotificationsSettings from './notifications_settings';
import SidebarSettings from './sidebar_settings';

export default class SettingsModal {
    readonly container: Locator;

    readonly content;
    readonly closeButton;
    readonly settingsLinks;
    readonly header;
    readonly headerLabel;

    /** Every tab, including the ones plugins register after the built-in four. */
    readonly tabs;

    readonly notificationsTab;
    readonly displayTab;
    readonly sidebarTab;
    readonly advancedTab;

    readonly notificationsSettings;
    readonly displaySettings;
    readonly sidebarSettings;
    readonly advancedSettings;

    constructor(container: Locator) {
        this.container = container;

        this.content = container;
        this.closeButton = container.getByRole('button', {name: 'Close'});
        this.settingsLinks = container.locator('.settings-links');
        this.header = container.locator('#accountSettingsHeader');
        this.headerLabel = container.locator('#accountSettingsModalLabel');

        this.tabs = container.getByRole('tab');
        this.notificationsTab = container.getByRole('tab', {name: 'notifications'});
        this.displayTab = container.getByRole('tab', {name: 'display'});
        this.sidebarTab = container.getByRole('tab', {name: 'sidebar'});
        this.advancedTab = container.getByRole('tab', {name: 'advanced'});

        this.notificationsSettings = new NotificationsSettings(
            container.getByRole('tabpanel', {name: 'notifications'}),
        );
        this.displaySettings = new DisplaySettings(container.getByRole('tabpanel', {name: 'display'}));
        this.sidebarSettings = new SidebarSettings(container.getByRole('tabpanel', {name: 'sidebar'}));
        this.advancedSettings = new AdvancedSettings(container.getByRole('tabpanel', {name: 'advanced'}));
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    getContainerId() {
        return this.container.getAttribute('id');
    }

    async openNotificationsTab() {
        await expect(this.notificationsTab).toBeVisible();
        await this.notificationsTab.click();

        await this.notificationsSettings.toBeVisible();

        return this.notificationsSettings;
    }

    async openDisplayTab() {
        await expect(this.displayTab).toBeVisible();
        await this.displayTab.click();

        await this.displaySettings.toBeVisible();

        return this.displaySettings;
    }

    async openSidebarTab() {
        await expect(this.sidebarTab).toBeVisible();
        await this.sidebarTab.click();

        await this.sidebarSettings.toBeVisible();

        return this.sidebarSettings;
    }

    /**
     * Opens Sidebar settings, sets "Group unread channels separately" to the given value and closes the modal.
     */
    async setGroupUnreadsSeparately(enabled: boolean) {
        const sidebarSettings = await this.openSidebarTab();
        await sidebarSettings.setGroupUnreadsSeparately(enabled);
        await this.closeButton.click();
    }

    /**
     * The icon of a premade theme inside the light or dark theme picker.
     * @param scheme 'light' or 'dark'
     * @param themeName e.g. 'Denim'
     */
    themeIcon(scheme: string, themeName: string) {
        return this.container
            .getByRole('group', {name: `Choose a ${scheme} theme`})
            .getByRole('img', {name: `${themeName} theme icon`});
    }

    async openAdvancedTab() {
        await expect(this.advancedTab).toBeVisible();
        await this.advancedTab.click();

        await this.advancedSettings.toBeVisible();

        return this.advancedSettings;
    }

    async close() {
        await this.container.getByLabel('Close').click();

        await expect(this.container).not.toBeVisible();
    }
}
