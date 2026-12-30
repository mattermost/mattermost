// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import CommercialSupportModal from './commercial_support_modal';

import AboutBuildModal from '@/ui/components/about_build_modal';

/**
 * System Console Sidebar Header component
 */
export default class SystemConsoleSidebarHeader {
    readonly container: Locator;
    readonly headerInfo: Locator;
    readonly title: Locator;
    readonly userName: Locator;
    readonly menuButton: Locator;
    readonly menu: Locator;
    readonly switchTeamsMenuItem: Locator;
    readonly switchTeamsMenu: Locator;
    readonly aboutMenuItem: Locator;
    readonly logOutMenuItem: Locator;
    readonly commercialSupportModal: CommercialSupportModal;
    readonly commercialSupportMenuItem: Locator;

    constructor(container: Locator) {
        this.container = container;
        this.headerInfo = container.getByTestId('admin-sidebar-header-info');
        this.title = container.getByText('System Console');
        this.userName = container.getByText(/^@/);
        this.menuButton = container; // container IS the #admin-sidebar-header button

        // Rendered in a portal at the page level once the menu is open.
        this.menu = container.page().getByRole('menu', {name: 'System Console Menu'});
        this.switchTeamsMenuItem = container.page().getByRole('menuitem', {name: 'Switch teams'});
        this.switchTeamsMenu = container.page().getByRole('menu', {name: 'Switch teams'});
        this.aboutMenuItem = container.page().getByRole('menuitem', {name: /^About /});
        this.logOutMenuItem = container.page().getByRole('menuitem', {name: 'Log Out'});
        this.commercialSupportModal = new CommercialSupportModal(container.page().locator('#commercialSupportModal'));
        this.commercialSupportMenuItem = container.page().getByRole('menuitem', {name: 'Commercial Support'});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
        await expect(this.title).toBeVisible();
    }

    /**
     * Opens the sidebar header's menu and returns the menu list.
     */
    async openMenu(): Promise<Locator> {
        await this.menuButton.click();
        await expect(this.menu).toBeVisible();
        return this.menu;
    }

    /**
     * Locates an item of the open header menu by its name.
     */
    menuItem(name: string): Locator {
        return this.menu.getByRole('menuitem', {name});
    }

    /**
     * Closes the open header menu with Escape and waits for it to go away.
     */
    async closeMenu() {
        await this.container.page().keyboard.press('Escape');
        await expect(this.menu).not.toBeVisible();
    }

    /**
     * Opens the header menu and the Commercial Support modal from it.
     */
    async openCommercialSupport() {
        await this.openMenu();
        await this.commercialSupportMenuItem.click();
        await this.commercialSupportModal.toBeVisible();

        return this.commercialSupportModal;
    }

    /**
     * Opens the header menu and the Switch teams submenu.
     * Returns the submenu paper — that is the scroll container, not the list.
     */
    async openSwitchTeamsMenu(): Promise<Locator> {
        await this.openMenu();
        await this.switchTeamsMenuItem.hover();
        await expect(this.switchTeamsMenu).toBeVisible();
        return this.container.page().locator('.MuiPaper-root:has(#adminConsoleSwitchTeamsMenu)');
    }

    /**
     * Opens the sidebar header's menu and selects "About {siteName}", returning the modal.
     */
    async openAbout(): Promise<AboutBuildModal> {
        await this.openMenu();
        await this.aboutMenuItem.click();

        const aboutModal = new AboutBuildModal(this.container.page().getByRole('dialog', {name: /^About /}));
        await aboutModal.toBeVisible();
        return aboutModal;
    }

    async logOut() {
        await this.openMenu();
        await this.logOutMenuItem.click();
    }
}
