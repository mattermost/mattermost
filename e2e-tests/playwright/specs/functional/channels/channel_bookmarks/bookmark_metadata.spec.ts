// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

const MAX_TITLE_LENGTH = 64;

/**
 * @objective Verify that entering a link in the bookmark create modal auto-fills the bookmark title from the
 * link.
 */
test('MM-T5604 auto-fills the bookmark title from the entered link', {tag: '@channels'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the bookmark create modal via the channel menu's Bookmarks Bar submenu
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.openBookmarksSubmenu();
    await channelMenu.addBookmarkLink.click();
    await channelsPage.bookmarkCreateModal.toBeVisible();

    // # Enter a link
    await channelsPage.bookmarkCreateModal.linkInput.fill('https://www.amazon.com');

    // * Verify the title field is auto-filled from the link
    await expect(channelsPage.bookmarkCreateModal.titleInput).toHaveValue(/amazon/i);

    // # Cancel without saving
    await channelsPage.bookmarkCreateModal.cancelButton.click();
    await channelsPage.bookmarkCreateModal.notToBeVisible();
});

/**
 * @objective Verify that a link bookmark whose auto-filled title is longer than the title limit saves without
 * editing the title, and that the saved title is the first 64 characters of the link without its scheme.
 */
test(
    'MM-67700 saves a link bookmark whose auto-filled title is over the title limit',
    {tag: '@channels'},
    async ({pw}) => {
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, `Long ${pw.random.id()}`);
        await adminClient.addToChannel(user.id, channel.id);

        const link = `${testConfig.baseURL}/${team.name}/channels/town-square?bookmark=${'a'.repeat(MAX_TITLE_LENGTH)}`;
        const expectedTitle = link.replace(/^https?:\/\//, '').slice(0, MAX_TITLE_LENGTH);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the bookmark create modal and enter a link longer than the title limit
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.openBookmarksSubmenu();
        await channelMenu.addBookmarkLink.click();
        await channelsPage.bookmarkCreateModal.toBeVisible();
        await channelsPage.bookmarkCreateModal.linkInput.fill(link);

        // * Verify the title is auto-filled with the first 64 characters
        await expect(channelsPage.bookmarkCreateModal.titleInput).toHaveValue(expectedTitle);

        // # Add the bookmark without editing the title
        await channelsPage.bookmarkCreateModal.addButton.click();

        // * Verify the modal closes and the bookmark is saved with the shortened title
        await channelsPage.bookmarkCreateModal.notToBeVisible();
        await expect(channelsPage.channelBookmarksBar.getBookmarkItem(expectedTitle.slice(0, 20))).toBeVisible();
        const bookmarks = await userClient.getChannelBookmarks(channel.id);
        expect(bookmarks.map((bookmark) => bookmark.display_name)).toEqual([expectedTitle]);
    },
);
