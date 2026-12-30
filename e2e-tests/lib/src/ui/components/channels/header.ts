// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {ChannelAttributeLabels} from './channel_attributes';

export default class ChannelsHeader {
    readonly container: Locator;

    readonly title: Locator;
    /** The description line below the title, e.g. "Channel has guests". */
    readonly description: Locator;
    readonly channelMenuDropdown;
    readonly callButton: Locator;
    readonly pinnedMessagesButton: Locator;
    readonly membersButton: Locator;
    readonly statusBadge: Locator;
    // The attribute chip strip. Header and info designations share it.
    readonly attributes: ChannelAttributeLabels;
    readonly addChannelHeaderButton: Locator;
    readonly statusText: Locator;
    readonly filesButton: Locator;
    readonly archiveIcon: Locator;
    readonly favoriteToggle: Locator;
    readonly memberCountText: Locator;
    readonly memberCount: Locator;
    readonly pluginIcons: Locator;
    readonly pluginCount: Locator;
    readonly pluginDropdownButton: Locator;
    readonly pluginDropdownMenu: Locator;
    readonly info: Locator;

    constructor(container: Locator) {
        this.container = container;
        this.info = container.page().locator('#channelHeaderInfo');

        this.statusText = container.locator('.header-status__text');
        this.filesButton = container.locator('#channelHeaderFilesButton');

        this.title = container.locator('#channelHeaderTitle');
        this.description = container.locator('#channelHeaderDescription');
        this.channelMenuDropdown = container.locator('#channelHeaderDropdownButton');
        this.callButton = container.getByRole('button', {name: /call/i}).first();
        this.pinnedMessagesButton = container.locator('#channelHeaderPinButton');
        this.membersButton = container.locator('#member_rhs');
        this.statusBadge = container.page().locator('.channel-header__top .user-status-badge');
        this.attributes = new ChannelAttributeLabels(
            container.getByTestId('channelAttributeLabels-info-header'),
            'info-header',
        );
        this.addChannelHeaderButton = container.getByRole('button', {name: 'Add a channel header'});
        this.archiveIcon = container.getByTestId('channel-header-archive-icon');
        this.favoriteToggle = container.page().locator('#toggleFavorite');
        this.memberCountText = container.page().locator('#channelMemberCountText');
        this.memberCount = container.locator('#channelMemberCountText');
        this.pluginIcons = container.page().locator('.channel-header__icon');
        this.pluginCount = container.page().locator('#pluginCount');
        this.pluginDropdownButton = container.page().locator('#pluginChannelHeaderButtonDropdown');
        this.pluginDropdownMenu = container.page().locator('ul.dropdown-menu.channel-header_plugin-dropdown');
    }

    /** Closes the dropdown of the collapsed plugin buttons with the Escape key. */
    /** The status icon (e.g. "Offline") shown next to the name of a direct message partner. */
    statusImage(status: string): Locator {
        return this.info.getByRole('img', {name: status}).first();
    }

    async closePluginDropdown() {
        await this.container.page().keyboard.press('Escape');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async toHaveTitle(title: string) {
        await expect(this.title).toContainText(title);
    }

    async openChannelMenu() {
        const page = this.container.page();
        const mobileMenuButton = page.locator('#navbar #channelHeaderDropdownButton');
        const mobileVisible = await mobileMenuButton.isVisible({timeout: 1000}).catch(() => false);
        const menuButton = mobileVisible ? mobileMenuButton : this.channelMenuDropdown;

        await expect(menuButton).toBeVisible();
        await menuButton.scrollIntoViewIfNeeded();
        await menuButton.click();
    }

    async openCalls() {
        await expect(this.callButton).toBeVisible();
        await this.callButton.click();
    }

    async openPinnedMessages() {
        await expect(this.pinnedMessagesButton).toBeVisible();
        await this.pinnedMessagesButton.click();
    }

    async openAddChannelHeader() {
        await this.container.hover();
        await this.addChannelHeaderButton.click();
    }

    /** A piece of text in the description line, e.g. "Channel has guests". */
    getDescriptionText(text: string) {
        return this.description.getByText(text);
    }

    getHeaderText(text: string) {
        return this.container.getByText(text, {exact: false});
    }

    getHeaderLink(name: string) {
        return this.container.getByRole('link', {name});
    }

    getHeaderMention(name: string) {
        return this.container.getByRole('button', {name});
    }

    getHeaderTooltip(text: string) {
        return this.container.page().getByRole('tooltip').filter({hasText: text});
    }
}
