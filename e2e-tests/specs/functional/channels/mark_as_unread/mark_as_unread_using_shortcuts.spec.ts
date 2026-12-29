// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {expectSeparatorAbove, markAsUnreadFromMenu, postAs, setupUnreadChannels, switchToChannel} from './helpers';

/**
 * @objective Verify a post can be marked as unread with the Alt+click shortcut and from the RHS post menu.
 */
test('MM-T251 using shortcuts to make post unread', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {team, user, otherUser, channelA, channelB} = await setupUnreadChannels(pw);
    const post1 = await postAs(pw, otherUser, channelA, 'post1');
    const post2 = await postAs(pw, otherUser, channelA, 'post2');

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channelA.name);
    await channelsPage.toBeVisible();

    // # Hover over the post while holding Alt
    const post = await channelsPage.centerView.getPostById(post2.id);
    await post.hover();
    await page.keyboard.down('Alt');

    // * Verify the pointer cursor is shown
    await expect(post.container).toHaveClass(/cursor--pointer/);

    // # Click on the post
    await post.container.click({modifiers: ['Alt']});
    await page.keyboard.up('Alt');

    // * Verify the post is marked as unread
    await expectSeparatorAbove(channelsPage, 'post2');

    // * Verify channel A has unread in LHS
    await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

    // # Switch to channel B and back to channel A
    await switchToChannel(channelsPage, channelB);
    await switchToChannel(channelsPage, channelA);

    // * Verify channel B does not have unread in LHS
    await channelsPage.sidebarLeft.assertItemRead(channelB.name);

    // # Open the RHS (reply thread) of post1
    const rootPost = await channelsPage.centerView.getPostById(post1.id);
    await rootPost.hover();
    await rootPost.postMenu.reply();
    await channelsPage.sidebarRight.toBeVisible();

    // # Mark the post as unread from the RHS
    await markAsUnreadFromMenu(channelsPage, post1.id, true);

    // * Verify the New Messages line appears above the selected post
    await expectSeparatorAbove(channelsPage, 'post1');

    // * Verify channel A has unread in LHS
    await channelsPage.sidebarLeft.assertItemUnread(channelA.name);
});
