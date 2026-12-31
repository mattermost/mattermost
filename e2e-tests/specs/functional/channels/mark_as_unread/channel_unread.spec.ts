// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {expectSeparatorAbove, markAsUnreadFromMenu, postAs, setupUnreadChannels, switchToChannel} from './helpers';

/**
 * @objective Verify a post one page above the bottom of a long channel can be marked as unread and the new messages
 * line is kept after switching channels.
 */
test('MM-T256 Mark unread before a page of message in Channel', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {team, user, otherUser, channelA, channelB} = await setupUnreadChannels(pw);

    // # The main user posts the first messages
    for (let index = 0; index < 5; index++) {
        await postAs(pw, user, channelA, `hello from current user: ${index}`);
    }

    // # Log in as the other user and switch to channel A
    const {channelsPage} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(team.name, channelA.name);
    await channelsPage.toBeVisible();

    // # The main user posts a page of messages while the other user is viewing the channel
    const posts = [];
    for (let index = 5; index < 40; index++) {
        posts.push(await postAs(pw, user, channelA, `hello from current user: ${index}`));
    }

    // # Mark the post which is one page above from bottom as unread
    await markAsUnreadFromMenu(channelsPage, posts[0].id);

    // * Verify the notification separator line exists and is present before the unread message
    await expectSeparatorAbove(channelsPage, 'hello from current user: 5');

    // # Switch to channel B and back to channel A
    await switchToChannel(channelsPage, channelB);
    await switchToChannel(channelsPage, channelA);

    // * Verify the notification separator line still exists before the unread message
    await expectSeparatorAbove(channelsPage, 'hello from current user: 5');
});

/**
 * @objective Verify a channel marked as unread remains unread while new messages arrive and becomes read after
 * switching away and back.
 */
test(
    'MM-T259 Mark as Unread channel remains unread when receiving new message',
    {tag: '@mark_as_unread'},
    async ({pw}) => {
        const {team, user, otherUser, channelA, channelB} = await setupUnreadChannels(pw);

        for (let index = 0; index < 5; index++) {
            await postAs(pw, user, channelA, `hello from current user: ${index}`);
        }

        // # Log in as the other user and switch to channel A
        const {channelsPage} = await pw.testBrowser.login(otherUser);
        await channelsPage.goto(team.name, channelA.name);
        await channelsPage.toBeVisible();

        // # Mark the last post as unread
        const lastPostId = await channelsPage.centerView.getLastPostID();
        await markAsUnreadFromMenu(channelsPage, lastPostId);

        // * Verify the notification separator exists before the unread message
        await expectSeparatorAbove(channelsPage, 'hello from current user: 4');

        // * Verify channel A is unread in LHS
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        for (let index = 5; index < 10; index++) {
            // # Post a message as the main user
            await postAs(pw, user, channelA, `hello from current user: ${index}`);

            // * Verify channel A is unread in LHS even when the messages are coming through
            await channelsPage.sidebarLeft.assertItemUnread(channelA.name);
        }

        // # Switch to channel B
        await switchToChannel(channelsPage, channelB);

        // * Verify channel A is unread in LHS
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);

        // # Switch to channel A
        await switchToChannel(channelsPage, channelA);

        // * Verify channel A is read in LHS
        await channelsPage.sidebarLeft.assertItemRead(channelA.name);
        await expect(channelsPage.centerView.postViews.last()).toContainText('hello from current user: 9');
    },
);
