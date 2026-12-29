// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import {CustomStatusDuration} from '@mattermost/types/users';
import type {Locator, Page} from '@playwright/test';

import {expect, getDayPickerDayCell, goToDisplayedMonth, type ChannelsPage} from '@mattermost/playwright-lib';

export const defaultCustomStatuses = [
    'In a meeting',
    'Out for lunch',
    'Out sick',
    'Working from home',
    'On a vacation',
];

export const defaultDurations = [
    "Don't clear",
    '30 minutes',
    '1 hour',
    '4 hours',
    'Today',
    'This week',
    'Choose date and time',
];

export function getCustomStatusModal(page: Page) {
    const modal = page.getByRole('dialog', {name: 'Set a status'});

    return {
        container: modal,
        statusInput: modal.getByPlaceholder('Set a status'),
        emojiButton: modal.getByRole('button', {name: 'select an emoji'}),
        clearInputButton: modal.getByTestId('input-clear'),
        setStatusButton: modal.getByRole('button', {name: 'Set Status'}),
        clearStatusButton: modal.getByRole('button', {name: 'Clear Status'}),
        closeButton: modal.getByRole('button', {name: 'Close'}),
        suggestion: (text: string) => modal.getByRole('button', {name: text}),
        recents: modal.locator('#statusSuggestion__recents'),
        suggestions: modal.locator('#statusSuggestion__suggestions'),
        recentRows: modal.locator('#statusSuggestion__recents').getByRole('button'),
        clearAfterButton: modal.getByRole('button', {name: /Clear after/}),
        // The menu's aria-label is on its wrapper div (the inner ul[role=menu] has no name), so use the wrapper's id
        expiryMenu: page.locator('#statusExpiryMenu'),
        dateTime: modal.locator('.dateTime'),
        dateInput: modal.locator('.dateTime__date .date-time-input'),
        datePicker: page.locator('.rdp'),
        timeButton: modal.locator('.dateTime__time button[data-testid="time_button"]'),
        // The picker renders in a portal outside the modal, which the open modal marks aria-hidden, so role and
        // name queries cannot see it. Locate it and its items by id.
        emojiPicker: page.locator('#emojiPicker'),
        emojiPickerItem: (name: string) =>
            page
                .locator('#emojiPicker')
                .locator(`button[aria-label="${name.replaceAll('_', ' ')} emoji"]`)
                .first(),
        emoji: (name: string) => modal.getByRole('button', {name: 'select an emoji'}).locator(emojiSelector(name)),
    };
}

export function emojiSelector(name: string) {
    return `[data-emoticon="${name}"]`;
}

/**
 * The user's own custom status emoji in the account menu button of the global header.
 */
export function headerStatusEmoji(page: Page): Locator {
    return page.locator('#userAccountMenuButton').locator('..').locator('.emoticon');
}

/**
 * Opens the custom status modal and selects the suggestion with the given text.
 */
export async function openModalWithStatusSelected(channelsPage: ChannelsPage, statusText: string) {
    const modal = await openCustomStatusModal(channelsPage);
    await modal.suggestion(statusText).click();

    return modal;
}

/**
 * Opens the custom status modal through the account menu. When a status is already set, the menu item
 * is labelled with the status text, so pass that text as `menuItemText`.
 */
export async function openCustomStatusModal(channelsPage: ChannelsPage, menuItemText = 'Set custom status') {
    const menu = await channelsPage.openUserAccountMenu();
    await menu.container.getByText(menuItemText, {exact: false}).first().click();

    const modal = getCustomStatusModal(channelsPage.page);
    await expect(modal.container).toBeVisible();

    return modal;
}

/**
 * Sets a custom status through the modal: types the text, picks the emoji from the picker and confirms.
 */
export async function setCustomStatusThroughModal(channelsPage: ChannelsPage, emoji: string, text: string) {
    const modal = await openCustomStatusModal(channelsPage);
    await modal.statusInput.fill(text);
    await modal.emojiButton.click();
    await expect(modal.emojiPicker).toBeVisible();
    await modal.emojiPickerItem(emoji).click();
    await expect(modal.emojiPicker).not.toBeVisible();
    await modal.setStatusButton.click();
    await expect(modal.container).not.toBeVisible();
    await expect(headerStatusEmoji(channelsPage.page)).toHaveAttribute('data-emoticon', emoji);

    return modal;
}

/**
 * Opens the "Clear after" menu of the custom status modal and chooses "Choose date and time".
 */
export async function chooseDateAndTime(modal: ReturnType<typeof getCustomStatusModal>) {
    await modal.clearAfterButton.click();
    await modal.expiryMenu.locator('#expiry_menu_item_6').click();
    await expect(modal.dateTime).toBeVisible();
}

/**
 * Opens the date picker of the custom status modal and picks the day `daysAhead` days from now.
 * Returns the picked date.
 */
export async function pickDateAhead(modal: ReturnType<typeof getCustomStatusModal>, daysAhead: number) {
    const today = new Date();
    const date = new Date(today.getFullYear(), today.getMonth(), today.getDate() + daysAhead);
    await modal.dateInput.click();
    await expect(modal.datePicker).toBeVisible();
    await goToDisplayedMonth(modal.datePicker, date);
    await getDayPickerDayCell(modal.datePicker, date.getDate()).click();

    return date;
}

/**
 * Sets the user's custom status through the API.
 */
export async function setCustomStatusThroughApi(
    client: Client4,
    status: {emoji: string; text: string; duration?: CustomStatusDuration; expiresAt?: Date},
) {
    await client.updateCustomStatus({
        emoji: status.emoji,
        text: status.text,
        duration: status.duration ?? CustomStatusDuration.DONT_CLEAR,
        expires_at: status.expiresAt?.toISOString(),
    });
}

/**
 * Formats a date the way the webapp shows custom status expiry times (e.g. "3:45 PM").
 */
export function formatExpiryTime(date: Date) {
    const hours = date.getHours();
    const minutes = String(date.getMinutes()).padStart(2, '0');
    return `${hours % 12 || 12}:${minutes} ${hours >= 12 ? 'PM' : 'AM'}`;
}

/**
 * The expiry time formatted for the given date and for the minute either side of it, since the
 * browser's and the server's calculations can differ slightly.
 */
export function acceptableExpiryTimes(expiresAt: Date) {
    return [-1, 0, 1].map((offset) => formatExpiryTime(new Date(expiresAt.getTime() + offset * 60 * 1000)));
}

export function expiryRegExp(expiresAt: Date) {
    return new RegExp(`(${acceptableExpiryTimes(expiresAt).join('|')})`);
}

/**
 * Makes the webapp see a user as created `days` days ago. The server sets a user's create time itself and ignores
 * one sent on creation, and the "Update your status" call to action and the pulsating dot only show for accounts
 * older than 7 days. The webapp keeps the current user in its profile store, which later user lookups (post
 * authors, status, ids) overwrite, so every users API response that carries the user is rewritten. Call it before
 * reloading, so the page load picks it up.
 */
export async function backdateUser(page: Page, userId: string, days: number) {
    const createAt = Date.now() - days * 24 * 60 * 60 * 1000;
    await page.route(/\/api\/v4\/users(\/|\?|$)/, async (route) => {
        const response = await route.fetch();
        const contentType = response.headers()['content-type'] ?? '';
        if (route.request().method() !== 'GET' || !contentType.includes('application/json')) {
            await route.fulfill({response});
            return;
        }

        const body = await response.json();
        const rewrite = (item: unknown) => {
            const isUser = Boolean(item) && typeof item === 'object' && (item as {id?: string}).id === userId;
            return isUser ? {...(item as object), create_at: createAt} : item;
        };
        await route.fulfill({response, json: Array.isArray(body) ? body.map(rewrite) : rewrite(body)});
    });
}
