// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class UserAccountMenu {
    readonly container: Locator;

    readonly setCustomStatus;
    readonly online;
    readonly away;
    readonly dnd;
    readonly offline;
    readonly profile;
    readonly logout;
    readonly customStatusItem;

    constructor(container: Locator) {
        this.container = container;

        this.setCustomStatus = container.getByRole('menuitem', {name: 'Set custom status'});
        this.online = container.getByRole('menuitemradio', {name: 'Online'});
        this.away = container.getByRole('menuitemradio', {name: 'Away'});
        this.dnd = container.locator('[id="userAccountMenu\\.dndMenuItem"]');
        this.offline = container.getByRole('menuitemradio', {name: 'Offline'});
        this.profile = container.getByRole('menuitem', {name: 'Profile'});
        this.logout = container.getByRole('menuitem', {name: 'Log out'});
        this.customStatusItem = container.locator('.userAccountMenu_customStatusMenuItem');
    }

    /**
     * Closes the menu with the Escape key.
     */
    async close() {
        await this.container.page().keyboard.press('Escape');
    }

    /**
     * Any text shown in the menu (for example the custom status text or its expiry time).
     */
    text(text: string | RegExp) {
        return this.container.getByText(text);
    }

    /**
     * The first menu entry containing the given text, matched as a substring.
     */
    menuItemWithText(text: string) {
        return this.container.getByText(text, {exact: false}).first();
    }

    /**
     * An element of the menu by its aria label (for example the custom status emoji).
     */
    labeled(label: string) {
        return this.container.getByLabel(label);
    }

    /**
     * An entry of the Do not disturb submenu by its id suffix (`doNotClear`, `30Minutes`, `1Hour`, `2Hours`, `tomorrow`).
     * The submenu renders in a portal outside the menu, so it is looked up on the page.
     */
    dndSubMenuItem(key: string) {
        return this.container.page().locator(`[id="userAccountMenu.dndSubMenuItem.${key}"]`);
    }

    /** The "Choose date and time" entry of the Do not disturb submenu. */
    get dndChooseDateAndTimeItem() {
        return this.container.page().getByRole('menuitem', {name: 'Choose date and time'});
    }

    /** The "@username" line shown in the menu header. */
    handle(username: string) {
        return this.container.getByText(`@${username}`);
    }

    /**
     * Locates the availability status item (Online, Away, Offline) by its name.
     */
    statusItem(name: string) {
        return this.container.getByRole('menuitemradio', {name});
    }

    /**
     * Locates the status icon of the given CSS class inside the menu.
     */
    statusIcon(iconClass: string) {
        return this.container.locator(`.${iconClass}`);
    }

    /**
     * Locates the menu entry on top of the menu that shows the user's name and opens the profile.
     */
    get headerItem() {
        return this.container.locator('li').first();
    }

    /**
     * Locates the last divider of the menu.
     */
    get lastSeparator() {
        return this.container.getByRole('separator').last();
    }

    /**
     * Chooses Do not disturb for 30 minutes: hovers the item to open its submenu and picks the duration.
     */
    async setDoNotDisturbFor30Minutes() {
        await this.dnd.hover();
        await this.container.page().getByRole('menuitem', {name: '30 mins'}).click();
    }

    async toBeVisible(name: string) {
        await expect(this.container.getByRole('heading', {name})).toBeVisible();
    }
}
