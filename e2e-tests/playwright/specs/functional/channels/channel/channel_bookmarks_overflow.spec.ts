// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

import type {Locator, Page} from '@playwright/test';

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

const OVERFLOW_COUNT = 15;

async function overflowCount(button: Locator) {
    const text = await button.innerText();
    return Number(text.replace(/\D/g, ''));
}

async function itemLabel(item: Locator) {
    const text = (await item.innerText()).split('\n')[0].trim();
    return text;
}

async function seedOverflow(pw: PlaywrightExtended, count = OVERFLOW_COUNT) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-overflow',
            displayName: 'Bookmarks Overflow',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    for (let i = 1; i <= count; i++) {
        await userClient.createChannelBookmark(
            channel.id,
            {
                type: 'link',
                display_name: `OvBm ${String(i).padStart(2, '0')}`,
                link_url: `https://example.com/bm-${i}`,
            },
            '',
        );
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.setViewportSize({width: 1000, height: 900});
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const overflow = page.locator('#channelBookmarksBarMenuButton');
    await expect(overflow).toBeVisible();
    return {team, userClient, channel, channelsPage, page, overflow};
}

async function openOverflow(page: Page) {
    const dropdown = page.locator('#channelBookmarksBarMenuDropdown');
    await page.locator('#channelBookmarksBarMenuButton').click();
    await expect(dropdown).toBeVisible();
    return dropdown;
}

async function closeOverflow(page: Page) {
    const dropdown = page.locator('#channelBookmarksBarMenuDropdown');
    if (!(await dropdown.isVisible())) {
        return;
    }

    // A reorder hides the menu backdrop, so fall back to the overflow button.
    const backdrop = page.locator('#backdropForMenuComponent');
    if (await backdrop.count()) {
        await backdrop.click({force: true});
    } else {
        await page.locator('#channelBookmarksBarMenuButton').click({force: true});
    }
    await expect(dropdown).toBeHidden();
}

/**
 * @objective Verify the overflow button shows a positive count of bookmarks that do not fit.
 */
test('shows overflow count badge', {tag: '@channel'}, async ({pw}) => {
    // # shows overflow count badge
    const {overflow} = await seedOverflow(pw);

    // * The button text includes how many bookmarks are hidden
    expect(await overflowCount(overflow)).toBeGreaterThan(0);
});

/**
 * @objective Verify the overflow menu lists the hidden bookmarks and the add actions.
 */
test('opens overflow menu and shows items', {tag: '@channel'}, async ({pw}) => {
    const {page} = await seedOverflow(pw);

    // # Open the overflow menu
    const dropdown = await openOverflow(page);

    // * Hidden bookmarks and the add actions are listed
    expect(await dropdown.locator('[data-bookmark-id]').count()).toBeGreaterThanOrEqual(2);
    await expect(page.locator('#channelBookmarksAddLink')).toBeVisible();
    await expect(page.locator('#channelBookmarksAttachFile')).toBeVisible();
});

/**
 * @objective Verify keyboard reorder swaps two bookmarks inside the overflow menu.
 */
test('keyboard reorder within overflow', {tag: '@channel'}, async ({pw}) => {
    const {page} = await seedOverflow(pw);
    const dropdown = await openOverflow(page);
    const items = dropdown.locator('[data-bookmark-id]');
    const firstName = await itemLabel(items.nth(0));
    const secondName = await itemLabel(items.nth(1));

    // # Pick up the first overflow bookmark and move it down
    const first = items.nth(0);
    await first.focus();
    await first.press(' ');
    await first.press('ArrowDown');
    await first.press(' ');

    // * The menu stays open and the two bookmarks have swapped
    await expect(dropdown).toBeVisible();
    await expect(items.nth(0)).toContainText(secondName);
    await expect(items.nth(1)).toContainText(firstName);
});

/**
 * @objective Verify Escape cancels a keyboard reorder in the overflow menu.
 */
test('keyboard reorder: Escape cancels', {tag: '@channel'}, async ({pw}) => {
    const {page} = await seedOverflow(pw);
    const dropdown = await openOverflow(page);
    const items = dropdown.locator('[data-bookmark-id]');
    const firstName = await itemLabel(items.nth(0));

    // # Start a move, then cancel it. Keys stay on the focused bookmark;
    // the first-item locator points at a different row after the move.
    const first = items.nth(0);
    await first.focus();
    await page.keyboard.press(' ');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Escape');

    // * Cancelling the move also closes the overflow menu
    await expect(dropdown).toBeHidden();

    // * The original first bookmark is still first
    const again = await openOverflow(page);
    await expect(again.locator('[data-bookmark-id]').nth(0)).toContainText(firstName);
});

/**
 * @objective Verify a bookmark can be renamed from the overflow menu.
 */
test('edit from overflow dot menu', {tag: '@channel'}, async ({pw}) => {
    const {page, channelsPage} = await seedOverflow(pw);
    const dropdown = await openOverflow(page);
    const item = dropdown.locator('[data-bookmark-id]').first();

    // # Edit the first overflow bookmark
    await item.getByRole('button', {name: 'Bookmark menu'}).click({force: true});
    await channelsPage.channelBookmarksBar.editMenuItem.click();
    const edit = channelsPage.getBookmarkEditModal();
    await edit.toBeVisible();
    await edit.titleInput.fill('Edited overflow bookmark');
    await edit.saveButton.click();
    await edit.notToBeVisible();

    // * The new title is on the bar or still in the overflow menu
    const again = await openOverflow(page);
    await expect(again.getByText('Edited overflow bookmark')).toBeVisible();
});

/**
 * @objective Verify Copy link in the overflow menu copies the bookmark URL.
 */
test('copy link from overflow dot menu', {tag: '@channel'}, async ({pw}) => {
    const {page, userClient, channel} = await seedOverflow(pw);
    const dropdown = await openOverflow(page);
    const item = dropdown.locator('[data-bookmark-id]').first();
    const bookmarkId = await item.getAttribute('data-bookmark-id');

    // # Copy the first overflow bookmark
    await item.getByRole('button', {name: 'Bookmark menu'}).click({force: true});
    await page.getByRole('menuitem', {name: 'Copy link'}).click();

    // * The clipboard holds that bookmark's URL
    const bookmarks = await userClient.getChannelBookmarks(channel.id);
    const bookmark = bookmarks.find((entry) => entry.id === bookmarkId);
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(bookmark?.link_url);
    await expect(page.locator('#channelBookmarksDotMenuDropdown')).toBeHidden();
});

/**
 * @objective Verify a bookmark can be deleted from the overflow menu.
 */
test('delete from overflow dot menu', {tag: '@channel'}, async ({pw}) => {
    const {page, channelsPage} = await seedOverflow(pw);
    const dropdown = await openOverflow(page);
    const item = dropdown.locator('[data-bookmark-id]').first();
    const name = await itemLabel(item);

    // # Delete the first overflow bookmark
    await item.getByRole('button', {name: 'Bookmark menu'}).click({force: true});
    await channelsPage.channelBookmarksBar.deleteMenuItem.click();
    await channelsPage.channelBookmarksBar.confirmDeleteButton.click();
    await expect(channelsPage.channelBookmarksBar.deleteDialog).toBeHidden();

    // * It is gone from the overflow menu
    const again = await openOverflow(page);
    await expect(again.locator('[data-bookmark-id]').filter({hasText: name})).toHaveCount(0);
});

/**
 * @objective Verify shrinking the window moves more bookmarks into overflow.
 */
test('overflow recalculates on viewport resize', {tag: '@channel'}, async ({pw}) => {
    const {page, overflow} = await seedOverflow(pw);
    const before = await overflowCount(overflow);

    // # Shrink the window
    await page.setViewportSize({width: 800, height: 660});

    // * More bookmarks are hidden
    await expect.poll(() => overflowCount(overflow)).toBeGreaterThan(before);
});

/**
 * @objective Verify ArrowDown from the open overflow menu focuses the first bookmark.
 */
test('ArrowDown on open menu panel focuses first overflow item', {tag: '@channel'}, async ({pw}) => {
    const {page} = await seedOverflow(pw);
    const dropdown = await openOverflow(page);
    const firstId = await dropdown.locator('[data-bookmark-id]').first().getAttribute('data-bookmark-id');

    // # Move from the menu panel onto the first bookmark
    await dropdown.focus();
    await page.keyboard.press('ArrowDown');

    // * That bookmark is focused
    await expect
        .poll(() =>
            page.evaluate(
                () => document.activeElement?.closest('[data-bookmark-id]')?.getAttribute('data-bookmark-id') ?? '',
            ),
        )
        .toBe(firstId);
});

/**
 * @objective Verify ArrowRight from the last visible bookmark moves it into overflow.
 */
test('keyboard reorder: ArrowRight moves last bar item into overflow', {tag: '@channel'}, async ({pw}) => {
    const {page, channelsPage, userClient, channel} = await seedOverflow(pw);
    const links = channelsPage.channelBookmarksBar.getBookmarkLinks();
    const lastName = (await links.last().innerText()).trim();

    // # Move the last visible bookmark to the right
    await links.last().focus();
    await page.keyboard.press(' ');
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press(' ');

    // * It is now later in the order and listed in the overflow menu
    const bookmarks = await userClient.getChannelBookmarks(channel.id);
    expect(bookmarks.findIndex((entry) => entry.display_name === lastName)).toBeGreaterThan(0);
    await expect(page.locator('#channelBookmarksBarMenuDropdown')).toContainText(lastName);
    await closeOverflow(page);
    const barNames = await channelsPage.channelBookmarksBar.getBookmarkLinks().allInnerTexts();
    expect(barNames.map((name: string) => name.trim())).not.toContain(lastName);
});

/**
 * @objective Verify ArrowUp from the first overflow bookmark moves it onto the bar.
 */
test('keyboard reorder: ArrowUp moves first overflow item into bar', {tag: '@channel'}, async ({pw}) => {
    const {page, channelsPage} = await seedOverflow(pw);
    const dropdown = await openOverflow(page);
    const first = dropdown.locator('[data-bookmark-id]').first();
    const name = await itemLabel(first);

    // # Move the first overflow bookmark up onto the bar and confirm
    await first.focus();
    await first.press(' ');
    await first.press('ArrowUp');
    await expect(dropdown).toBeHidden();
    await page.keyboard.press(' ');

    // * The bookmark is visible on the bar
    await expect(channelsPage.channelBookmarksBar.getBookmark(name)).toBeVisible();
});

/**
 * @objective Verify ArrowRight on an overflow bookmark opens its menu, and ArrowLeft closes it.
 */
test('ArrowRight opens dot menu from overflow item', {tag: '@channel'}, async ({pw}) => {
    const {page} = await seedOverflow(pw);
    const dropdown = await openOverflow(page);
    const first = dropdown.locator('[data-bookmark-id]').first();

    // # Open the bookmark menu from the keyboard, then close it
    await first.focus();
    await first.press('ArrowRight');
    await expect(page.locator('#channelBookmarksDotMenuDropdown')).toBeVisible();
    await page.locator('#channelBookmarksDotMenuDropdown').press('ArrowLeft');

    // * The bookmark menu is closed
    await expect(page.locator('#channelBookmarksDotMenuDropdown')).toBeHidden();
});

/**
 * @objective Verify confirming a keyboard reorder does not follow the bookmark link.
 */
test('keyboard reorder Space confirm does not activate link', {tag: '@channel'}, async ({pw}) => {
    const {page, channel, team} = await seedOverflow(pw);
    const dropdown = await openOverflow(page);
    const first = dropdown.locator('[data-bookmark-id]').first();

    // # Reorder the first overflow bookmark with Space
    await first.focus();
    await first.press(' ');
    await first.press('ArrowDown');
    await first.press(' ');

    // * The channel URL is unchanged
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${channel.name}`));
});

/**
 * @objective Verify the overflow button's accessible name includes the hidden count.
 */
test('overflow menu button aria-label reflects count', {tag: '@channel'}, async ({pw}) => {
    // # overflow menu button aria-label reflects count
    const {overflow} = await seedOverflow(pw);

    // * The accessible name says how many more bookmarks there are
    await expect(overflow).toHaveAttribute('aria-label', /more bookmark/i);
});

/**
 * @objective Verify a much longer bookmark title pushes more bookmarks into overflow.
 */
test('overflow recalculates when a bookmark is renamed to a much longer name', {tag: '@channel'}, async ({pw}) => {
    const {userClient, channel, overflow} = await seedOverflow(pw);
    const before = await overflowCount(overflow);
    const bookmarks = await userClient.getChannelBookmarks(channel.id);

    // # Widen the first bookmark
    await userClient.updateChannelBookmark(
        channel.id,
        bookmarks[0].id,
        {display_name: 'A very very very very very very very long renamed bookmark'},
        '',
    );

    // * More bookmarks no longer fit on the bar
    await expect.poll(() => overflowCount(overflow)).toBeGreaterThan(before);
});

/**
 * @objective Verify leaving the channel and coming back still detects overflow.
 */
test('channel switch preserves overflow detection', {tag: '@channel'}, async ({pw}) => {
    const {channelsPage, team, channel, overflow} = await seedOverflow(pw);

    // # Leave and return
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * Overflow is still detected
    expect(await overflowCount(overflow)).toBeGreaterThan(0);
});

/**
 * @objective Verify Open in the overflow menu follows the bookmark once.
 */
test('dot menu Open action fires exactly once', {tag: '@channel'}, async ({pw}) => {
    const {page} = await seedOverflow(pw);
    await page.evaluate(() => {
        const tracked = window as Window & {openCount?: number};
        tracked.openCount = 0;
        window.open = (() => {
            tracked.openCount = (tracked.openCount ?? 0) + 1;
            return null;
        }) as typeof window.open;
    });
    const dropdown = await openOverflow(page);

    // # Activate Open from the keyboard
    await dropdown
        .locator('[data-bookmark-id]')
        .first()
        .getByRole('button', {name: 'Bookmark menu'})
        .click({force: true});
    await page.getByRole('menuitem', {name: 'Open'}).focus();
    await page.getByRole('menuitem', {name: 'Open'}).press('Enter');

    // * The bookmark opens once
    await expect.poll(() => page.evaluate(() => (window as Window & {openCount?: number}).openCount ?? 0)).toBe(1);
});

/**
 * @objective Verify cancelling a file upload clears the preview and blocks save until a file is chosen again.
 */
test('create file bookmark, progress and cancel upload', {tag: '@channel'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-cancel',
            displayName: 'Bookmarks Cancel',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Slow the upload so the in-progress preview can be cancelled
    const uploadPath = path.join(os.tmpdir(), `bookmark-upload-${pw.random.id()}.bin`);
    fs.writeFileSync(uploadPath, Buffer.alloc(128 * 1024, 7));
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('Network.enable');
    await cdp.send('Network.emulateNetworkConditions', {
        offline: false,
        latency: 0,
        downloadThroughput: -1,
        uploadThroughput: 8 * 1024,
    });
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.openBookmarksSubmenu();
    const chooser = page.waitForEvent('filechooser');
    await channelMenu.addBookmarkFile.click();
    await (await chooser).setFiles(uploadPath);
    const modal = channelsPage.bookmarkCreateModal;
    await modal.toBeVisible();
    await modal.container.locator('a.file-preview__remove').click();

    // * The preview is empty and the bookmark cannot be saved
    await expect(modal.container.locator('.file-preview__container.empty')).toBeVisible();
    await expect(modal.addButton).toBeDisabled();

    // # Upload a small file again and save
    await cdp.send('Network.emulateNetworkConditions', {
        offline: false,
        latency: 0,
        downloadThroughput: -1,
        uploadThroughput: -1,
    });
    await modal.container
        .locator('#bookmark-create-file-input-in-modal')
        .setInputFiles(path.resolve('asset', 'small-image.png'));
    await expect(modal.titleInput).toHaveValue('small-image.png');
    await modal.addButton.click();
    await expect(channelsPage.channelBookmarksBar.getBookmark(/small-image\.png/)).toBeVisible();
});
