// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {expectSeparatorAbove, markAsUnreadFromMenu, postAs, setupUnreadChannels, switchToChannel} from './helpers';

/**
 * @objective Verify posts with mentions can be marked as unread, keep their mention badge and new messages line
 * across channel switches and reloads.
 */
test('MM-T247 Marks posts with mentions as unread', {tag: '@mark_as_unread'}, async ({pw}) => {
    // userA authors the posts; userB is the one being mentioned and viewing the channels
    const {team, user: userA, otherUser: userB, channelA, channelB} = await setupUnreadChannels(pw);

    // # Log in as userB
    const {channelsPage} = await pw.testBrowser.login(userB);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Navigate to both channels, so the new messages line appears above posts
    await switchToChannel(channelsPage, channelA);
    await switchToChannel(channelsPage, channelB);

    const mention = (suffix: string) => `@${userB.username} : ${suffix}`;
    const sidebar = channelsPage.sidebarLeft;

    // # Mention userB in channel A as userA
    await postAs(pw, userA, channelA, mention('hello1'));

    // * Verify that channel A has unread and one unread mention in LHS
    await sidebar.assertItemUnread(channelA.name);
    await expect(sidebar.unreadMentionsBadge(channelA.name)).toHaveText('1');

    // # Navigate to channel A
    await switchToChannel(channelsPage, channelA);

    // * Verify channel A no longer has an unread mention in LHS
    await expect(sidebar.unreadMentionsBadge(channelA.name)).toHaveCount(0);

    // * Verify the new message separator exists above the unread message
    await expectSeparatorAbove(channelsPage, mention('hello1'));

    // # Navigate to channel B and back to channel A
    await switchToChannel(channelsPage, channelB);
    await switchToChannel(channelsPage, channelA);

    // * Verify the new message separator is gone
    await expect(channelsPage.centerView.notificationSeparator).toHaveCount(0);

    // # Mention userB in channel B as userA
    await postAs(pw, userA, channelB, mention('hello2'));

    // # Navigate to channel B
    await switchToChannel(channelsPage, channelB);

    // * Verify the new message separator exists above the unread message
    await expectSeparatorAbove(channelsPage, mention('hello2'));

    // # Refresh the page
    await channelsPage.reload();
    await channelsPage.toBeVisible();

    // * Verify the new message separator is gone
    await expect(channelsPage.centerView.notificationSeparator).toHaveCount(0);

    // # Mention userB in channel A as userA
    await postAs(pw, userA, channelA, mention('hello3'));

    // # Navigate to channel A
    await switchToChannel(channelsPage, channelA);

    // * Verify the new message separator exists above the unread message
    await expectSeparatorAbove(channelsPage, mention('hello3'));

    // # Mark the last post as unread from the post menu
    await markAsUnreadFromMenu(channelsPage, await channelsPage.centerView.getLastPostID());

    // * Verify the new message separator still exists above the unread message
    await expectSeparatorAbove(channelsPage, mention('hello3'));

    // * Verify that channel A has unread and one unread mention in LHS
    await sidebar.assertItemUnread(channelA.name);
    await expect(sidebar.unreadMentionsBadge(channelA.name)).toHaveText('1');

    // # Navigate to channel B and back to channel A
    await switchToChannel(channelsPage, channelB);
    await switchToChannel(channelsPage, channelA);

    // * Verify the new message separator still exists above the unread message
    await expectSeparatorAbove(channelsPage, mention('hello3'));

    // * Verify that channel A no longer has an unread mention in LHS
    await expect(sidebar.unreadMentionsBadge(channelA.name)).toHaveCount(0);

    // # Mention userB in channel B as userA
    await postAs(pw, userA, channelB, mention('hello4'));

    // # Navigate to channel B
    await switchToChannel(channelsPage, channelB);

    // # Mark the last post as unread from the post menu
    await markAsUnreadFromMenu(channelsPage, await channelsPage.centerView.getLastPostID());

    // * Verify the new message separator exists above the unread message
    await expectSeparatorAbove(channelsPage, mention('hello4'));

    // * Verify that channel B has one unread mention in LHS
    await expect(sidebar.unreadMentionsBadge(channelB.name)).toHaveText('1');

    // # Refresh the page
    await channelsPage.reload();
    await channelsPage.toBeVisible();

    // * Verify the new message separator still exists above the unread message
    await expectSeparatorAbove(channelsPage, mention('hello4'));

    // # Navigate to channel A
    await switchToChannel(channelsPage, channelA);

    // * Verify that channel B no longer has an unread mention in LHS
    await expect(sidebar.unreadMentionsBadge(channelB.name)).toHaveCount(0);
});
