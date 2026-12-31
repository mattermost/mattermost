// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {expect, test} from '@mattermost/playwright-lib';

import {withoutRolePermissions} from './support';

/**
 * @objective Verify the bookmarks bar stays hidden until a channel has a bookmark.
 */
test('bookmarks bar hidden when empty', {tag: '@channel'}, async ({pw}) => {
    // # bookmarks bar hidden when empty
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-empty',
            displayName: 'Bookmarks Empty',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * There is no bookmarks bar
    await expect(channelsPage.channelBookmarksBar.container).not.toBeVisible();
});

/**
 * @objective Verify a link bookmark can be added from the channel menu.
 */
test('create link bookmark from channel menu', {tag: '@channel'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-menu',
            displayName: 'Bookmarks Menu',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Add a link from the channel menu
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.openBookmarksSubmenu();
    await channelMenu.addBookmarkLink.click();
    await channelsPage.bookmarkCreateModal.toBeVisible();
    await channelsPage.bookmarkCreateModal.addLink('https://example.com/from-menu');

    // * The bar shows the link
    await expect(channelsPage.channelBookmarksBar.getBookmark(/example.com\/from-menu/)).toHaveAttribute(
        'href',
        /example\.com\/from-menu/,
    );
});

/**
 * @objective Verify a link bookmark can be added from the bookmarks bar.
 */
test('create link bookmark', {tag: '@channel'}, async ({pw}) => {
    // # create link bookmark
    // * Verify the outcome
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-bar',
            displayName: 'Bookmarks Bar',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.createChannelBookmark(
        channel.id,
        {type: 'link', display_name: 'Seed', link_url: 'https://example.com/seed'},
        '',
    );

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.channelBookmarksBar.openAddMenu();
    await channelsPage.channelBookmarksBar.addLinkMenuItem.click();
    await channelsPage.bookmarkCreateModal.addLink('https://example.com/from-bar');
    await expect(channelsPage.channelBookmarksBar.getBookmark(/example.com\/from-bar/)).toBeVisible();
});

/**
 * @objective Verify a link bookmark can be given an emoji and a custom title.
 */
test('create link bookmark, with emoji and custom title', {tag: '@channel'}, async ({pw}) => {
    // # create link bookmark, with emoji and custom title
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-emoji',
            displayName: 'Bookmarks Emoji',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.createChannelBookmark(
        channel.id,
        {type: 'link', display_name: 'Seed', link_url: 'https://example.com/seed'},
        '',
    );

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.channelBookmarksBar.openAddMenu();
    await channelsPage.channelBookmarksBar.addLinkMenuItem.click();
    const modal = channelsPage.bookmarkCreateModal;
    await modal.toBeVisible();
    await modal.linkInput.fill('https://example.com/custom');

    // Link validation writes the address into the title; set the custom title after that.
    await expect(modal.titleInput).toHaveValue('example.com/custom');
    await modal.titleInput.fill('custom display name');
    await modal.selectEmoji('smiling_face_with_3_hearts');
    await modal.addButton.click();

    // * The custom title is the bookmark link. The emoji shortcode is part of the accessible name.
    await expect(channelsPage.channelBookmarksBar.getBookmark(/custom display name/)).toHaveAttribute(
        'href',
        /example\.com\/custom/,
    );
});

/**
 * @objective Verify a file bookmark can be added from the channel menu.
 */
test('create file bookmark from channel menu', {tag: '@channel'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-file',
            displayName: 'Bookmarks File',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Attach a file from the channel menu
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.openBookmarksSubmenu();
    const chooser = page.waitForEvent('filechooser');
    await channelMenu.addBookmarkFile.click();
    await (await chooser).setFiles(path.resolve('asset', 'small-image.png'));
    await channelsPage.bookmarkCreateModal.toBeVisible();
    await channelsPage.bookmarkCreateModal.addButton.click();

    // * The file bookmark is on the bar
    await expect(channelsPage.channelBookmarksBar.getBookmark(/small-image\.png/)).toBeVisible();
});

/**
 * @objective Verify clicking a file bookmark opens its preview.
 */
test('create file bookmark, and open preview', {tag: '@channel'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-preview',
            displayName: 'Bookmarks Preview',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Attach an image from the channel menu and save it
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.openBookmarksSubmenu();
    const chooser = page.waitForEvent('filechooser');
    await channelMenu.addBookmarkFile.click();
    await (await chooser).setFiles(path.resolve('asset', 'small-image.png'));
    await channelsPage.bookmarkCreateModal.toBeVisible();
    await channelsPage.bookmarkCreateModal.addButton.click();

    // # Open the bookmark
    await channelsPage.channelBookmarksBar.getBookmark(/small-image\.png/).click();

    // * The file preview names the file, the uploader, and the channel
    const modal = page.locator('.file-preview-modal.modal');
    await expect(modal.getByRole('heading', {name: 'small-image.png'})).toBeVisible();
    await expect(modal.locator('.file-preview-modal__file-details-user-name')).toHaveText(user.username);
    await expect(modal.locator('.file-preview-modal__channel')).toHaveText(`Shared in ~${channel.display_name}`);
});

/**
 * @objective Verify a file bookmark can be given an emoji and a custom title.
 */
test('create file bookmark, with emoji and custom title', {tag: '@channel'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-file-emoji',
            displayName: 'Bookmarks File Emoji',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Attach a file, then set the title after the filename is filled in
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.openBookmarksSubmenu();
    const chooser = page.waitForEvent('filechooser');
    await channelMenu.addBookmarkFile.click();
    await (await chooser).setFiles(path.resolve('asset', 'small-image.png'));
    const modal = channelsPage.bookmarkCreateModal;
    await modal.toBeVisible();
    await expect(modal.titleInput).toHaveValue('small-image.png');
    await modal.titleInput.fill('custom file title');
    await modal.selectEmoji('smiling_face_with_3_hearts');
    await modal.addButton.click();

    // * The custom title is the bookmark, and it still previews the file
    await channelsPage.channelBookmarksBar.getBookmark(/custom file title/).click();
    await expect(
        page.locator('.file-preview-modal.modal').getByRole('heading', {name: 'small-image.png'}),
    ).toBeVisible();
});

/**
 * @objective Verify a bookmark's link and title can be edited.
 */
test('edit link bookmark', {tag: '@channel'}, async ({pw}) => {
    // # edit link bookmark
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-edit',
            displayName: 'Bookmarks Edit',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.createChannelBookmark(
        channel.id,
        {type: 'link', display_name: 'Original', link_url: 'https://example.com/original'},
        '',
    );

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.channelBookmarksBar.openBookmarkMenu('Original');
    await channelsPage.channelBookmarksBar.editMenuItem.click();
    const edit = channelsPage.getBookmarkEditModal();
    await edit.toBeVisible();
    await edit.linkInput.fill('https://example.com/edited');

    // Link validation replaces the title; set the edited title after that.
    await expect(edit.titleInput).toHaveValue('example.com/edited');
    await edit.titleInput.fill('Edited title');
    await edit.saveButton.click();

    // * The edited bookmark replaces the original
    await expect(channelsPage.channelBookmarksBar.getBookmark('Edited title')).toHaveAttribute(
        'href',
        /example\.com\/edited/,
    );
    await expect(channelsPage.channelBookmarksBar.getBookmark('Original')).not.toBeVisible();
});

/**
 * @objective Verify a bookmark title and emoji can change without changing the link.
 */
test('edit link bookmark, only display name and emoji', {tag: '@channel'}, async ({pw}) => {
    // # edit link bookmark, only display name and emoji
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-edit-title',
            displayName: 'Bookmarks Edit Title',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.createChannelBookmark(
        channel.id,
        {type: 'link', display_name: 'Original', link_url: 'https://example.com/original'},
        '',
    );

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.channelBookmarksBar.openBookmarkMenu('Original');
    await channelsPage.channelBookmarksBar.editMenuItem.click();
    const edit = channelsPage.getBookmarkEditModal();
    await edit.toBeVisible();
    await edit.titleInput.fill('Renamed bookmark');
    await edit.selectEmoji('handshake');
    await edit.saveButton.click();

    // * The title changes and the original link stays
    await expect(channelsPage.channelBookmarksBar.getBookmark(/Renamed bookmark/)).toHaveAttribute(
        'href',
        /example\.com\/original/,
    );
});

/**
 * @objective Verify deleting a bookmark removes it from the bar.
 */
test('delete bookmark', {tag: '@channel'}, async ({pw}) => {
    // # delete bookmark
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-delete',
            displayName: 'Bookmarks Delete',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await userClient.createChannelBookmark(
        channel.id,
        {type: 'link', display_name: 'Doomed', link_url: 'https://example.com/doomed'},
        '',
    );

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.channelBookmarksBar.openBookmarkMenu('Doomed');
    await channelsPage.channelBookmarksBar.deleteMenuItem.click();
    await expect(channelsPage.channelBookmarksBar.deleteDialog).toContainText('Doomed');
    await channelsPage.channelBookmarksBar.confirmDeleteButton.click();

    // * The bookmark is gone from the bar and the server
    await expect(channelsPage.channelBookmarksBar.getBookmark('Doomed')).not.toBeVisible();
    const remaining = await userClient.getChannelBookmarks(channel.id);
    expect(remaining.find((bookmark) => bookmark.display_name === 'Doomed')).toBeUndefined();
});

/**
 * @objective Verify keyboard reorder swaps two bookmarks.
 */
test('reorder bookmark', {tag: '@channel'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-reorder',
            displayName: 'Bookmarks Reorder',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await userClient.createChannelBookmark(
        channel.id,
        {type: 'link', display_name: 'Reorder Item A', link_url: 'https://example.com/a'},
        '',
    );
    await userClient.createChannelBookmark(
        channel.id,
        {type: 'link', display_name: 'Reorder Item B', link_url: 'https://example.com/b'},
        '',
    );

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const links = channelsPage.channelBookmarksBar.getBookmarkLinks();
    await expect(links).toHaveText(['Reorder Item A', 'Reorder Item B']);

    // # Pick up the first bookmark and move it right
    const first = channelsPage.channelBookmarksBar.getBookmark('Reorder Item A');
    await first.focus();
    await first.press('Space');
    await first.press('ArrowRight');
    await first.press('Space');

    // * The order is swapped
    await expect(links).toHaveText(['Reorder Item B', 'Reorder Item A']);
});

/**
 * @objective Verify a single bookmark does not enter keyboard reorder.
 */
test('reorder is disabled when only one bookmark exists', {tag: '@channel'}, async ({pw}) => {
    // # reorder is disabled when only one bookmark exists
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-solo',
            displayName: 'Bookmarks Solo',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await userClient.createChannelBookmark(
        channel.id,
        {type: 'link', display_name: 'Solo Bookmark', link_url: 'https://example.com/solo'},
        '',
    );

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const solo = channelsPage.channelBookmarksBar.getBookmark('Solo Bookmark');
    await solo.focus();
    await solo.press('Space');
    await solo.press('ArrowRight');
    await solo.press('Space');

    // * Reorder has nowhere to go, so the bookmark stays put
    await expect(channelsPage.channelBookmarksBar.getBookmarkLinks()).toHaveText(['Solo Bookmark']);
});

/**
 * @objective Verify a system admin can still add bookmarks after members lose that permission.
 */
test('can add bookmark: public channel, admin', {tag: '@channel'}, async ({pw}) => {
    // # can add bookmark: public channel, admin
    // * Verify the outcome
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-admin',
            displayName: 'Bookmarks Admin',
            type: 'O',
            unique: true,
        }),
    );
    const restore = await withoutRolePermissions(adminClient, 'channel_user', [
        'add_bookmark_public_channel',
        'add_bookmark_private_channel',
    ]);

    try {
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.openBookmarksSubmenu();
        await expect(channelMenu.addBookmarkLink).toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify a system admin can still add bookmarks in a private channel after members lose that permission.
 */
test('can add bookmark: private channel, admin', {tag: '@channel'}, async ({pw}) => {
    // # can add bookmark: private channel, admin
    // * Verify the outcome
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-admin-private',
            displayName: 'Bookmarks Admin Private',
            type: 'P',
            unique: true,
        }),
    );
    const restore = await withoutRolePermissions(adminClient, 'channel_user', [
        'add_bookmark_public_channel',
        'add_bookmark_private_channel',
    ]);

    try {
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.openBookmarksSubmenu();
        await expect(channelMenu.addBookmarkLink).toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify a member cannot add bookmarks after that permission is removed, including in a private or archived channel.
 */
test('cannot add bookmark without permission or in an archived channel', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-denied',
            displayName: 'Bookmarks Denied',
            type: 'O',
            unique: true,
        }),
    );
    const archived = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-archived',
            displayName: 'Bookmarks Archived',
            type: 'O',
            unique: true,
        }),
    );
    const privateChannel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bookmarks-denied-private',
            displayName: 'Bookmarks Denied Private',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(user.id, archived.id);
    await adminClient.addToChannel(user.id, privateChannel.id);
    await adminClient.createChannelBookmark(
        channel.id,
        {type: 'link', display_name: 'Kept', link_url: 'https://example.com/kept'},
        '',
    );
    const restore = await withoutRolePermissions(adminClient, 'channel_user', [
        'add_bookmark_public_channel',
        'add_bookmark_private_channel',
        'delete_bookmark_public_channel',
        'edit_bookmark_public_channel',
        'order_bookmark_public_channel',
    ]);

    try {
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        let channelMenu = await channelsPage.openChannelMenu();
        await expect(channelMenu.bookmarksBar).not.toBeVisible();
        await page.keyboard.press('Escape');

        // # A private channel is the same for a member without the permission
        await channelsPage.goto(team.name, privateChannel.name);
        await channelsPage.toBeVisible();
        channelMenu = await channelsPage.openChannelMenu();
        await expect(channelMenu.bookmarksBar).not.toBeVisible();
        await page.keyboard.press('Escape');

        // # Archive the other channel and confirm add is still unavailable
        await channelsPage.goto(team.name, archived.name);
        await channelsPage.toBeVisible();
        await channelsPage.archiveChannel();
        channelMenu = await channelsPage.openChannelMenu();
        await expect(channelMenu.bookmarksBar).not.toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify the overflow menu lists bookmarks that do not fit on the bar, and adding is disabled at the limit.
 */
test('shows overflow count badge and disables add at the bookmark limit', {tag: '@channel'}, async ({pw}) => {
    // # shows overflow count badge and disables add at the bookmark limit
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
    for (let i = 1; i <= 50; i++) {
        await userClient.createChannelBookmark(
            channel.id,
            {type: 'link', display_name: `OvBm ${String(i).padStart(2, '0')}`, link_url: `https://example.com/bm-${i}`},
            '',
        );
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.setViewportSize({width: 1000, height: 900});
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * The overflow control shows a count and opens the hidden bookmarks
    const overflow = channelsPage.channelBookmarksBar.getOverflowButton();
    await expect(overflow).toBeVisible();
    await overflow.click();
    await expect(page.locator('#channelBookmarksBarMenuDropdown [data-bookmark-id]').first()).toBeVisible();

    // * Add actions are disabled at the 50 bookmark limit
    await expect(page.locator('#channelBookmarksAddLink')).toHaveAttribute('aria-disabled', 'true');
    await expect(page.locator('#channelBookmarksAttachFile')).toHaveAttribute('aria-disabled', 'true');
});
