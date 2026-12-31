// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {expectSeparatorAbove, markAsUnreadFromMenu, postAs} from './helpers';

/**
 * @objective Verify a post in a group message can be marked as unread, keeps the mention count in the sidebar while
 * away and is read after returning.
 */
test('MM-T249 Mark GM post as unread', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {adminClient, userClient, team, user} = await pw.initSetup();

    // # Create two more users and add them to the team
    const otherUser1 = await pw.createNewUserProfile(adminClient, {prefix: 'otherA'});
    const otherUser2 = await pw.createNewUserProfile(adminClient, {prefix: 'otherB'});
    await adminClient.addToTeam(team.id, otherUser1.id);
    await adminClient.addToTeam(team.id, otherUser2.id);

    // # Create a group channel for the 3 users (as the test user, so that the admin does not become a member) with
    // messages from both other users
    const gmChannel = await userClient.createGroupChannel([user.id, otherUser1.id, otherUser2.id]);
    for (let index = 0; index < 8; index++) {
        await postAs(pw, otherUser1, gmChannel, `this is from user: ${otherUser1.id}, ${index}`);
        await postAs(pw, otherUser2, gmChannel, `this is from user: ${otherUser2.id}, ${index}`);
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Go to the group message channel and reload
    await channelsPage.sidebarLeft.goToItem(gmChannel.name);
    await expect(page).toHaveURL(new RegExp(`/messages/${gmChannel.name}`));
    await channelsPage.reload();
    await channelsPage.toBeVisible();

    // # Mark the second to last post as unread
    const posts = channelsPage.centerView.postViews;
    await expect(posts.last()).toContainText(`${otherUser2.id}, 7`);
    const unreadPostText = `this is from user: ${otherUser1.id}, 7`;
    const unreadPost = await channelsPage.centerView.getPostByText(unreadPostText);
    await markAsUnreadFromMenu(channelsPage, (await unreadPost.getId()) ?? '');

    // * Verify the notification separator line exists before the unread message
    await expectSeparatorAbove(channelsPage, unreadPostText);

    const gmItem = channelsPage.sidebarLeft.item(gmChannel.name);
    const unreadLabel = `${otherUser1.username}, ${otherUser2.username} 2 mentions`;

    // * Verify the group message in LHS is unread
    await expect(gmItem).toHaveAttribute('aria-label', unreadLabel);

    // # Leave the group message channel
    await channelsPage.sidebarLeft.goToItem('town-square');

    // * Verify the group message in LHS is still unread
    await expect(gmItem).toHaveAttribute('aria-label', unreadLabel);

    // # Go to the group message channel
    await channelsPage.sidebarLeft.goToItem(gmChannel.name);

    // * Verify the group message in LHS is read
    await expect(gmItem).not.toHaveAttribute('aria-label', unreadLabel);

    // * Verify the notification separator line exists before the unread message
    await expectSeparatorAbove(channelsPage, unreadPostText);
});
