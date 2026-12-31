// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify turning on "Ignore mentions for @channel, @here and @all" leaves the channel unread without a mention badge.
 */
test(
    'MM-T567 Channel Notifications - Turn on Ignore mentions for @channel, @here and @all',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, team, user, userClient} = await pw.initSetup();
        const [userB] = await adminClient.createUsers(team.id, 1, 'ignore-mentions');
        const channelA = await adminClient.createPublicChannel(team.id, 'Channel A');
        const channelB = await adminClient.createPublicChannel(team.id, 'Channel B');
        await adminClient.addToChannel(user.id, channelA.id);
        await adminClient.addToChannel(user.id, channelB.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channelA.name);
        await channelsPage.toBeVisible();

        // # Add another user to the channel
        await userClient.addToChannel(userB.id, channelA.id);

        // * The system message says the user was added to the channel by the current user
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container).toContainText('added to the channel by you');

        // # Turn on ignore mentions in the channel notification preferences
        const notificationPreferences = await channelsPage.openChannelNotificationPreferences();
        await notificationPreferences.ignoreMentionsCheckbox.check();
        await expect(notificationPreferences.ignoreMentionsCheckbox).toBeChecked();
        await notificationPreferences.save();
        await expect(notificationPreferences.container).not.toBeVisible();

        // # Go to a different channel
        await channelsPage.sidebarLeft.goToItem(channelB.name);
        await channelsPage.centerView.header.toHaveTitle(channelB.display_name);

        // # Another user posts channel-wide mentions in the first channel
        await adminClient.createPost({channel_id: channelA.id, user_id: userB.id, message: '@all test'});
        await adminClient.createPost({channel_id: channelA.id, user_id: userB.id, message: '@channel test'});
        await adminClient.createPost({channel_id: channelA.id, user_id: userB.id, message: '@here test'});

        // * The channel is unread with no mention badge
        await channelsPage.sidebarLeft.assertItemUnread(channelA.name);
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channelA.name)).not.toBeVisible();
    },
);
