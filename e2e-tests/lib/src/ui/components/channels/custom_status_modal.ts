// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import type UserAccountMenu from '../user_account_menu';
import DateTimePicker from '../date_time_picker';

/**
 * The selector of a custom status emoji by its name, as rendered by the webapp.
 */
export function customStatusEmojiSelector(name: string) {
    return `[data-emoticon="${name}"]`;
}

/**
 * Locates a custom status emoji by name within the given area (post, popover, list item, tooltip...).
 */
export function customStatusEmoji(scope: Locator, name: string): Locator {
    return scope.locator(customStatusEmojiSelector(name));
}

export default class CustomStatusModal {
    readonly container: Locator;
    readonly page: Page;

    readonly statusInput;
    readonly emojiButton;
    readonly emojiButtonIcon;
    readonly clearInputButton;
    readonly setStatusButton;
    readonly clearStatusButton;
    readonly closeButton;
    readonly recents;
    readonly suggestions;
    readonly recentRows;
    readonly firstSuggestionRow;
    readonly firstRecentRow;
    readonly suggestionsContent;
    readonly clearAfterButton;
    readonly expiryMenu;
    readonly dateTime;
    readonly dateTimePicker: DateTimePicker;
    readonly emojiPicker;

    /**
     * The user's own custom status emoji in the account menu button of the global header.
     */
    readonly headerStatusEmoji: Locator;

    constructor(page: Page, headerStatusEmoji: Locator) {
        this.page = page;
        const modal = page.getByRole('dialog', {name: 'Set a status'});
        this.container = modal;

        this.statusInput = modal.getByPlaceholder('Set a status');
        this.emojiButton = modal.getByRole('button', {name: 'select an emoji'});
        this.emojiButtonIcon = this.emojiButton.locator('.icon--emoji');
        this.clearInputButton = modal.getByTestId('input-clear');
        this.setStatusButton = modal.getByRole('button', {name: 'Set Status'});
        this.clearStatusButton = modal.getByRole('button', {name: 'Clear Status'});
        this.closeButton = modal.getByRole('button', {name: 'Close'});
        this.recents = modal.locator('#statusSuggestion__recents');
        this.suggestions = modal.locator('#statusSuggestion__suggestions');
        this.recentRows = this.recents.getByRole('button');
        this.firstSuggestionRow = modal.locator('.statusSuggestion__row').first();
        this.firstRecentRow = this.recents.locator('.statusSuggestion__row').first();
        this.suggestionsContent = modal.locator('.statusSuggestion__content');
        this.clearAfterButton = modal.getByRole('button', {name: /Clear after/});

        // The menu's aria-label is on its wrapper div (the inner ul[role=menu] has no name), so use the wrapper's id
        this.expiryMenu = page.locator('#statusExpiryMenu');
        this.dateTime = modal.locator('.dateTime');
        this.dateTimePicker = new DateTimePicker(page, modal);

        // The picker renders in a portal outside the modal, which the open modal marks aria-hidden, so role and
        // name queries cannot see it. Locate it and its items by id.
        this.emojiPicker = page.locator('#emojiPicker');

        this.headerStatusEmoji = headerStatusEmoji;
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    suggestion(text: string) {
        return this.container.getByRole('button', {name: text});
    }

    /**
     * An exact text match among the suggestions list.
     */
    suggestionText(text: string) {
        return this.suggestions.getByText(text, {exact: true});
    }

    /**
     * An exact text match anywhere in the modal.
     */
    text(text: string) {
        return this.container.getByText(text, {exact: true});
    }

    emojiPickerItem(name: string) {
        return this.emojiPicker.locator(`button[aria-label="${name.replaceAll('_', ' ')} emoji"]`).first();
    }

    /**
     * The emoji currently chosen in the status input button.
     */
    emoji(name: string) {
        return customStatusEmoji(this.emojiButton, name);
    }

    /**
     * The "Clear after" menu item at the given position (0 is "Don't clear").
     */
    expiryMenuItem(index: number) {
        return this.expiryMenu.locator(`#expiry_menu_item_${index}`);
    }

    /**
     * The clear (x) button of a row of the recent statuses list.
     */
    recentRowClearButton(row: Locator) {
        return row.locator('.suggestion-clear button');
    }

    /**
     * Opens the custom status modal through the account menu. When a status is already set, the menu item
     * is labelled with the status text, so pass that text as `menuItemText`.
     */
    async open(userAccountMenu: UserAccountMenu, menuItemText = 'Set custom status') {
        await userAccountMenu.menuItemWithText(menuItemText).click();
        await expect(this.container).toBeVisible();
    }

    /**
     * Selects the suggestion with the given text.
     */
    async selectSuggestion(statusText: string) {
        await this.suggestion(statusText).click();
    }

    /**
     * Sets a custom status: types the text, picks the emoji from the picker and confirms.
     */
    async setStatus(emoji: string, text: string) {
        await this.statusInput.fill(text);
        await this.emojiButton.click();
        await expect(this.emojiPicker).toBeVisible();
        await this.emojiPickerItem(emoji).click();
        await expect(this.emojiPicker).not.toBeVisible();
        await this.setStatusButton.click();
        await expect(this.container).not.toBeVisible();
        await expect(this.headerStatusEmoji).toHaveAttribute('data-emoticon', emoji);
    }

    /**
     * Opens the "Clear after" menu and chooses "Choose date and time".
     */
    async chooseDateAndTime() {
        await this.clearAfterButton.click();
        await this.expiryMenuItem(6).click();
        await expect(this.dateTime).toBeVisible();
    }
}
