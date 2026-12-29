// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {scrollPostListToBottom, waitForPostsInClient} from '../toast/toast_helpers';

import {markAsUnreadWithAltClick, postAs, setupUnreadChannels, switchToChannel} from './helpers';

/**
 * @objective Verify the unread toast appears when navigating to a channel with unread messages and after repeatedly
 * marking posts as unread.
 */
test(
    'MM-T1429 Toast when navigating to channel with unread messages and after repeated marking as unread',
    {tag: '@mark_as_unread'},
    async ({pw}) => {
        const {team, user, otherUser, channelA} = await setupUnreadChannels(pw, {otherUserPrefix: 'other'});
        const offTopic = {name: 'off-topic', display_name: 'Off-Topic'};

        // # Visit the channel, then navigate away: the toast only appears after first visiting the channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channelA.name);
        await channelsPage.toBeVisible();
        await switchToChannel(channelsPage, offTopic);

        // # Another user posts two messages and a page worth of messages in channel A
        const firstPost = await postAs(pw, otherUser, channelA, 'First message');
        const secondPost = await postAs(pw, otherUser, channelA, 'Second message');
        const posts = [firstPost, secondPost];
        for (let index = 0; index < 30; index++) {
            posts.push(await postAs(pw, otherUser, channelA, `${index}\nsecond line\nthird line\nfourth line`));
        }
        await waitForPostsInClient(channelsPage.page, posts);

        // # Switch to channel A, which has unread messages
        await switchToChannel(channelsPage, channelA);

        // * Verify the toast is visible
        await channelsPage.centerView.toast.toBeVisible();

        // # Scroll to the bottom of the posts
        await scrollPostListToBottom(channelsPage.page);

        // * Verify the toast is not visible
        await channelsPage.centerView.toast.notToBeVisible();

        // # Mark the first post as unread
        await markAsUnreadWithAltClick(channelsPage, firstPost.id);

        // * Verify the toast is now visible
        await channelsPage.centerView.toast.toBeVisible();

        // # Scroll to the bottom of the posts
        await scrollPostListToBottom(channelsPage.page);

        // * Verify the toast is not visible
        await channelsPage.centerView.toast.notToBeVisible();

        // # Mark the second post as unread
        await markAsUnreadWithAltClick(channelsPage, secondPost.id);

        // * Verify the toast is now visible
        await channelsPage.centerView.toast.toBeVisible();

        // # Switch channels
        await switchToChannel(channelsPage, offTopic);

        // * Verify the toast is not visible
        await channelsPage.centerView.toast.notToBeVisible();

        // # Switch channels back
        await switchToChannel(channelsPage, channelA);

        // * Verify the toast is visible again
        await channelsPage.centerView.toast.toBeVisible();
    },
);
