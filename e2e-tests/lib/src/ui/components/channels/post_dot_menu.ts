// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class PostDotMenu {
    readonly container: Locator;

    // Also matches the menu while it closes: MUI hides it from the accessibility tree but keeps it,
    // and its backdrop, mounted until the close animation ends.
    private readonly mountedContainer: Locator;

    readonly replyMenuItem;
    readonly quoteMenuItem;
    readonly forwardMenuItem;
    readonly followMessageMenuItem;
    readonly markAsUnreadMenuItem;
    readonly remindMenuItem;
    readonly saveMenuItem;
    readonly removeFromSavedMenuItem;
    readonly pinToChannelMenuItem;
    readonly unpinFromChannelMenuItem;
    readonly copyLinkMenuItem;
    readonly editMenuItem;
    readonly copyTextMenuItem;
    readonly deleteMenuItem;
    readonly flagMessageMenuItem;
    readonly showTranslationMenuItem;
    readonly entries;

    constructor(container: Locator, mountedContainer: Locator) {
        this.container = container;
        this.mountedContainer = mountedContainer;

        const getMenuItem = (hasText: string) => container.getByRole('menuitem').filter({hasText});

        this.replyMenuItem = getMenuItem('Reply');
        this.quoteMenuItem = getMenuItem('Quote');
        this.forwardMenuItem = getMenuItem('Forward');
        this.followMessageMenuItem = getMenuItem('Follow message');
        this.markAsUnreadMenuItem = getMenuItem('Mark as Unread');
        this.remindMenuItem = getMenuItem('Remind');
        this.saveMenuItem = getMenuItem('Save');
        this.removeFromSavedMenuItem = getMenuItem('Remove from Saved');
        this.pinToChannelMenuItem = getMenuItem('Pin to Channel');
        this.unpinFromChannelMenuItem = getMenuItem('Unpin from Channel');
        this.copyLinkMenuItem = getMenuItem('Copy Link');
        this.editMenuItem = getMenuItem('Edit');
        this.copyTextMenuItem = getMenuItem('Copy Text');
        this.deleteMenuItem = getMenuItem('Delete');
        this.flagMessageMenuItem = getMenuItem('Quarantine for Review');
        this.showTranslationMenuItem = getMenuItem('Show translation');

        // The menu items and the divider lines between them.
        this.entries = container.locator('[role="menuitem"], hr, [role="separator"]');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * Closes the menu with Escape and waits for the close animation to end. A pointer move during the
     * animation lands on the menu's backdrop, so the post never gets mouseleave and keeps showing its
     * hover controls.
     */
    async close() {
        await this.container.press('Escape');
        await expect(this.mountedContainer).toHaveCount(0);
    }

    async flagMessageMenuItemNotToBeVisible() {
        await expect(this.flagMessageMenuItem).not.toBeVisible();
    }
}
