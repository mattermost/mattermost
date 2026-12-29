// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    expectSeparatorAbove,
    markAsUnreadFromMenu,
    markAsUnreadWithAltClick,
    postAs,
    setupUnreadChannels,
    switchToChannel,
} from './helpers';

/**
 * Creates two channels the user belongs to and, in channel A, three posts from another user (post3 is a reply to
 * post1), then logs the user in on Town Square.
 */
async function setup(pw: PlaywrightExtended) {
    const setupData = await setupUnreadChannels(pw);
    const {team, user, otherUser, channelA} = setupData;

    // Another user creates posts in the channel since you can't mark your own posts unread currently
    const post1 = await postAs(pw, otherUser, channelA, 'post1');
    const post2 = await postAs(pw, otherUser, channelA, 'post2');
    const post3 = await postAs(pw, otherUser, channelA, 'post3', post1.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {...setupData, post1, post2, post3, channelsPage, page};
}

/**
 * Verifies the extra top/bottom spacing of the new messages line sits around the given posts.
 */
async function expectSeparatorSpacing(page: Page, topMessage: string, bottomMessage: string) {
    await expect(page.locator('.post-row__padding.top').filter({hasText: topMessage})).toBeVisible();
    await expect(page.locator('.post-row__padding.bottom').filter({hasText: bottomMessage})).toBeVisible();
}

async function expectPointerCursor(channelsPage: ChannelsPage, selector: string, expected: boolean) {
    const post = channelsPage.page.locator(selector);
    if (expected) {
        await expect(post).toHaveClass(/cursor--pointer/);
    } else {
        await expect(post).not.toHaveClass(/cursor--pointer/);
    }
}

/**
 * @objective Verify a channel appears unread after switching away from it, and is read after switching back, even
 * when marked as unread manually.
 */
test(
    'Channel should appear unread after switching away from channel and be read after switching back',
    {tag: '@mark_as_unread'},
    async ({pw}) => {
        const {channelsPage, channelA, channelB, post2} = await setup(pw);

        // * Verify channel A starts unread
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        // # Switch to channel A
        await switchToChannel(channelsPage, channelA);

        // * Verify it becomes read when the channel is viewed
        await channelsPage.sidebarLeft.assertItemRead(channelA.name);

        // # Mark post2 as unread
        await markAsUnreadWithAltClick(channelsPage, post2.id);

        // * Verify it becomes unread when the channel is marked as unread
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        // # Switch to channel B
        await switchToChannel(channelsPage, channelB);

        // * Verify it stays unread when switching away
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        // # Switch back to channel A
        await switchToChannel(channelsPage, channelA);

        // * Verify it becomes read when switching back
        await channelsPage.sidebarLeft.assertItemRead(channelA.name);
    },
);

/**
 * @objective Verify the latest post appears unread after marking the channel as unread from the sidebar channel menu.
 */
test(
    'MM-T5223 The latest post should appear unread after marking the channel as unread',
    {tag: '@mark_as_unread'},
    async ({pw}) => {
        const {channelsPage, channelA, channelB} = await setup(pw);

        // * Verify channel A starts unread, then becomes read after it is viewed and channel B is opened
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);
        await switchToChannel(channelsPage, channelA);
        await channelsPage.sidebarLeft.assertItemRead(channelA.name);
        await switchToChannel(channelsPage, channelB);

        // # Mark channel A as unread with the LHS "Mark as Unread" option
        await channelsPage.sidebarLeft.openChannelMenu(channelA.name);
        await channelsPage.page.getByRole('menuitem', {name: 'Mark as Unread'}).click();

        // * Verify channel A appears unread
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        // # Switch back to channel A
        await switchToChannel(channelsPage, channelA);

        // * Verify the New Messages line appears above the last post (post3)
        await expectSeparatorAbove(channelsPage, 'post3');
    },
);

/**
 * @objective Verify the latest post appears unread after marking the channel as unread with Alt/Option+click on the
 * sidebar channel item.
 */
test(
    'MM-T5224 The latest post should appear unread after marking the channel as unread with alt/option+left-click on channel sidebar item',
    {tag: '@mark_as_unread'},
    async ({pw}) => {
        const {channelsPage, channelA, channelB} = await setup(pw);

        // * Verify channel A starts unread, then becomes read after it is viewed and channel B is opened
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);
        await switchToChannel(channelsPage, channelA);
        await channelsPage.sidebarLeft.assertItemRead(channelA.name);
        await switchToChannel(channelsPage, channelB);

        // # Mark channel A as unread with Alt+click
        await channelsPage.sidebarLeft.item(channelA.name).click({modifiers: ['Alt']});

        // * Verify channel A appears unread
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        // # Switch back to channel A
        await channelsPage.sidebarLeft.goToItem(channelA.name);

        // * Verify the New Messages line appears above the last post (post3)
        await expectSeparatorAbove(channelsPage, 'post3');
    },
);

/**
 * @objective Verify channels still show as unread after leaving the main screen and coming back, and become read once
 * they are visited.
 */
test('MM-T257 Mark as Unread when bringing window into focus', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {channelsPage, team, channelA, channelB} = await setup(pw);

    // * Verify channels are unread
    await channelsPage.sidebarLeft.assertItemUnread(channelA.name);
    await channelsPage.sidebarLeft.assertItemUnread(channelB.name);

    // # Navigate to the integrations screen (away from chat), then back to the main screen
    await channelsPage.page.goto(`/${team.name}/integrations/`);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * Verify channels are still unread
    await channelsPage.sidebarLeft.assertItemUnread(channelA.name);
    await channelsPage.sidebarLeft.assertItemUnread(channelB.name);

    // # Visit both channels
    await switchToChannel(channelsPage, channelA);
    await switchToChannel(channelsPage, channelB);

    // * Verify channels are read
    await channelsPage.sidebarLeft.assertItemRead(channelA.name);
    await channelsPage.sidebarLeft.assertItemRead(channelB.name);
});

/**
 * @objective Verify the new messages line stays after switching back to a channel once and disappears after the
 * second time.
 */
test('New messages line should remain after switching back to channel', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {channelsPage, channelA, channelB, post2} = await setup(pw);

    // # Switch to channel A
    await switchToChannel(channelsPage, channelA);

    // * Verify the new messages line starts not visible
    await expect(channelsPage.centerView.notificationSeparator).toHaveCount(0);

    // # Mark post2 as unread
    await markAsUnreadWithAltClick(channelsPage, post2.id);

    // * Verify the new messages line becomes visible
    await expect(channelsPage.centerView.notificationSeparator).toHaveCount(1);

    // # Switch away and back
    await switchToChannel(channelsPage, channelB);
    await switchToChannel(channelsPage, channelA);

    // * Verify the new messages line stays when switching back to the channel
    await expect(channelsPage.centerView.notificationSeparator).toHaveCount(1);

    // # Switch away and back again
    await switchToChannel(channelsPage, channelB);
    await switchToChannel(channelsPage, channelA);

    // * Verify the new messages line finally disappears when switching back a second time
    await expect(channelsPage.centerView.notificationSeparator).toHaveCount(0);
});

/**
 * @objective Verify the extra space around the New Messages line moves with it when marking different posts as unread.
 */
test('MM-T260 Mark as Unread New Messages line extra space moves with it', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {channelsPage, page, channelA, post1, post2, post3} = await setup(pw);

    await switchToChannel(channelsPage, channelA);

    // # Mark post2 as unread
    await markAsUnreadWithAltClick(channelsPage, post2.id);

    // * Verify the New Messages line and its spacing are around post2 and post1
    await expectSeparatorAbove(channelsPage, 'post2');
    await expectSeparatorSpacing(page, 'post2', 'post1');

    // # Mark post1 as unread
    await markAsUnreadWithAltClick(channelsPage, post1.id);

    // * Verify the New Messages line and its spacing are around post1 and the system message
    await expectSeparatorAbove(channelsPage, 'post1');
    await expectSeparatorSpacing(page, 'post1', 'System');

    // # Mark post3 as unread
    await markAsUnreadWithAltClick(channelsPage, post3.id);

    // * Verify the New Messages line and its spacing are around post3 and post2
    await expectSeparatorAbove(channelsPage, 'post3');
    await expectSeparatorSpacing(page, 'post3', 'post2');
});

/**
 * @objective Verify a post can be marked as unread by Alt+clicking it in the RHS.
 */
test('Should be able to mark channel as unread by alt-clicking on RHS', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {channelsPage, channelA, post1, post3} = await setup(pw);

    await switchToChannel(channelsPage, channelA);

    // # Show the RHS thread
    const rootPost = await channelsPage.centerView.getPostById(post3.id);
    await rootPost.hover();
    await rootPost.postMenu.reply();
    await channelsPage.sidebarRight.toBeVisible();

    // # Alt+click post1 in the RHS
    await markAsUnreadWithAltClick(channelsPage, post1.id, true);

    // * Verify the New Messages line appears above post1
    await expectSeparatorAbove(channelsPage, 'post1');

    // # Alt+click post3 in the RHS
    await markAsUnreadWithAltClick(channelsPage, post3.id, true);

    // * Verify the New Messages line appears above post3
    await expectSeparatorAbove(channelsPage, 'post3');
});

/**
 * @objective Verify the pointer cursor is shown over posts only while Alt is held down.
 */
test('Should show cursor pointer when holding down alt', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {channelsPage, channelA, post1, post2, post3} = await setup(pw);

    const selectors = [
        `#post_${post1.id}`,
        `#post_${post2.id}`,
        `#post_${post3.id}`,
        `#rhsPost_${post1.id}`,
        `#rhsPost_${post3.id}`,
    ];

    await switchToChannel(channelsPage, channelA);

    // # Show the RHS thread
    const rootPost = await channelsPage.centerView.getPostById(post3.id);
    await rootPost.hover();
    await rootPost.postMenu.reply();
    await channelsPage.sidebarRight.toBeVisible();

    // Start hovering over each post and hold Alt afterwards
    for (const selector of selectors) {
        const post = channelsPage.page.locator(selector);
        await post.scrollIntoViewIfNeeded();

        // # Hover over the post
        await post.hover();

        // * Verify the pointer is not shown on hover
        await expectPointerCursor(channelsPage, selector, false);

        // # Press Alt
        await channelsPage.page.keyboard.down('Alt');

        // * Verify the pointer is shown after pressing Alt
        await expectPointerCursor(channelsPage, selector, true);

        // # Release Alt
        await channelsPage.page.keyboard.up('Alt');

        // * Verify the pointer stops being shown after releasing Alt
        await expectPointerCursor(channelsPage, selector, false);

        // # Move the mouse away from the post
        await channelsPage.page.mouse.move(0, 0);
    }

    // Hold Alt and then hover over each post
    for (const selector of selectors) {
        const post = channelsPage.page.locator(selector);

        // # Hold Alt and hover over the post
        await channelsPage.page.keyboard.down('Alt');
        await post.hover();

        // * Verify the pointer is shown
        await expectPointerCursor(channelsPage, selector, true);

        // # Move the mouse away from the post
        await channelsPage.page.mouse.move(0, 0);
        await channelsPage.page.keyboard.up('Alt');

        // * Verify the pointer is no longer shown
        await expectPointerCursor(channelsPage, selector, false);
    }
});

/**
 * @objective Verify marking a post as unread from another session updates the channel being viewed.
 */
test(
    'Marking a channel as unread from another session while viewing channel',
    {tag: '@mark_as_unread'},
    async ({pw}) => {
        const {channelsPage, channelA, channelB, post2, user, userClient} = await setup(pw);

        await switchToChannel(channelsPage, channelA);
        await channelsPage.sidebarLeft.assertItemRead(channelA.name);

        // # Mark post2 as unread from another session
        await userClient.markPostAsUnread(user.id, post2.id);

        // * Verify the channel is now unread
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        // * Verify the New Messages line appears above post2
        await expectSeparatorAbove(channelsPage, 'post2');

        // # Switch to channel B
        await switchToChannel(channelsPage, channelB);

        // * Verify the channel stays unread when switching away
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        // # Switch back to channel A
        await switchToChannel(channelsPage, channelA);

        // * Verify the channel becomes read when switching back
        await channelsPage.sidebarLeft.assertItemRead(channelA.name);

        // * Verify the New Messages line is above post2
        await expectSeparatorAbove(channelsPage, 'post2');
    },
);

/**
 * @objective Verify marking a post as unread from another session updates the sidebar while viewing another channel.
 */
test(
    'Marking a channel as unread from another session while viewing another channel',
    {tag: '@mark_as_unread'},
    async ({pw}) => {
        const {channelsPage, channelA, channelB, post2, user, userClient} = await setup(pw);

        await switchToChannel(channelsPage, channelA);
        await switchToChannel(channelsPage, channelB);
        await channelsPage.sidebarLeft.assertItemRead(channelA.name);

        // # Mark post2 as unread from another session
        await userClient.markPostAsUnread(user.id, post2.id);

        // * Verify the channel is now unread
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        // # Switch to channel A
        await switchToChannel(channelsPage, channelA);

        // * Verify the channel becomes read when switching to it
        await channelsPage.sidebarLeft.assertItemRead(channelA.name);

        // * Verify the New Messages line appears above post2
        await expectSeparatorAbove(channelsPage, 'post2');
    },
);

/**
 * @objective Verify the "Mark as Unread" post menu item is shown, also in the mobile view.
 */
test('MM-T244 Webapp: Post menu item `Mark as Unread` appearance', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {channelsPage, channelA} = await setup(pw);

    await switchToChannel(channelsPage, channelA);
    await channelsPage.sidebarLeft.assertItemRead(channelA.name);

    // # Post a message and open its post menu
    await channelsPage.postMessage('post1');
    const lastPost = await channelsPage.getLastPost();
    await lastPost.hover();
    await lastPost.postMenu.dotMenuButton.click();

    // * Verify the post menu item `Mark as Unread` is visible
    const menu = channelsPage.postDotMenu;
    await expect(menu.markAsUnreadMenuItem).toBeVisible();

    // # Shrink the window to the mobile view (the open menu is dismissed by the resize), then open the post menu again
    await channelsPage.page.keyboard.press('Escape');
    await channelsPage.page.setViewportSize({width: 320, height: 568});
    await lastPost.hover();
    await lastPost.postMenu.dotMenuButton.click();

    // * Verify the menu item is still visible in the mobile view
    await expect(menu.markAsUnreadMenuItem).toBeVisible();

    // * Verify there are no extra divider lines at the start, at the end or in a row in the menu
    const entries = await menu.container
        .locator('[role="menuitem"], hr, [role="separator"]')
        .evaluateAll((elements: Element[]) =>
            elements.map((element: Element) => (element.getAttribute('role') === 'menuitem' ? 'item' : 'divider')),
        );
    expect(entries[0]).toBe('item');
    expect(entries[entries.length - 1]).toBe('item');
    expect(entries.join(',')).not.toContain('divider,divider');
});

/**
 * @objective Verify a post can be marked as unread from its post menu in the center channel.
 */
test('Should be able to mark channel as unread from post menu', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {channelsPage, channelA, post1, post2, post3} = await setup(pw);

    await switchToChannel(channelsPage, channelA);

    // # Mark post2 as unread, then check the New Messages line
    await markAsUnreadFromMenu(channelsPage, post2.id);

    // * Verify the New Messages line is above post2
    await expectSeparatorAbove(channelsPage, 'post2');

    // # Mark post1 as unread, then check the New Messages line
    await markAsUnreadFromMenu(channelsPage, post1.id);

    // * Verify the New Messages line is above post1
    await expectSeparatorAbove(channelsPage, 'post1');

    // # Mark post3 as unread, then check the New Messages line
    await markAsUnreadFromMenu(channelsPage, post3.id);

    // * Verify the New Messages line is above post3
    await expectSeparatorAbove(channelsPage, 'post3');
});

/**
 * @objective Verify a post can be marked as unread from the RHS post menu, both for the root post and for a reply.
 */
test('Should be able to mark channel as unread from RHS post menu', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {channelsPage, channelA, post1, post3} = await setup(pw);

    await switchToChannel(channelsPage, channelA);

    // # Show the RHS thread
    const rootPost = await channelsPage.centerView.getPostById(post3.id);
    await rootPost.hover();
    await rootPost.postMenu.reply();
    await channelsPage.sidebarRight.toBeVisible();

    // # Mark post1 as unread in the RHS as the root post
    await markAsUnreadFromMenu(channelsPage, post1.id, true);

    // * Verify the New Messages line appears above post1
    await expectSeparatorAbove(channelsPage, 'post1');

    // # Mark post3 as unread in the RHS as a comment
    await markAsUnreadFromMenu(channelsPage, post3.id, true);

    // * Verify the New Messages line appears above post3
    await expectSeparatorAbove(channelsPage, 'post3');
});
