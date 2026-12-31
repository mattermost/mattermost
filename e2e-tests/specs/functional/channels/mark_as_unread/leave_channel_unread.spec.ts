// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {markAsUnreadWithAltClick, postAs, setupUnreadChannels, switchToChannel} from './helpers';

/**
 * @objective Verify a channel is marked as read as soon as the user leaves it.
 */
test('MM-T2924_1 Channel is marked as read as soon as user leaves', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {team, user, otherUser, channelA, channelB} = await setupUnreadChannels(pw);
    await postAs(pw, otherUser, channelA, 'post1');

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Switch to channel A and have another user post while it is open
    await switchToChannel(channelsPage, channelA);
    await postAs(pw, otherUser, channelA, 'post2');
    await channelsPage.centerView.waitUntilLastPostContains('post2');

    // # Switch to channel B
    await switchToChannel(channelsPage, channelB);

    // * Verify channel A does not have unread in LHS
    await channelsPage.sidebarLeft.assertItemRead(channelA.name);
});

/**
 * @objective Verify a channel is left unread if a post is manually marked as unread and the user leaves.
 */
test(
    'MM-T2924_2 Channel is left unread if post is manually marked as unread and user leaves',
    {tag: '@mark_as_unread'},
    async ({pw}) => {
        const {team, user, otherUser, channelA, channelB} = await setupUnreadChannels(pw);
        const post1 = await postAs(pw, otherUser, channelA, 'post1');

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Switch to channel A and mark post1 as unread
        await switchToChannel(channelsPage, channelA);
        await markAsUnreadWithAltClick(channelsPage, post1.id);

        // # Switch to channel B
        await switchToChannel(channelsPage, channelB);

        // * Verify channel A has unread in LHS
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);
    },
);
