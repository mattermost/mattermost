// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {postAs, setupUnreadChannels} from './helpers';

/**
 * @objective Verify the "Mark as Unread" post menu option is not available for posts in an archived channel.
 */
test(
    'MM-T263 Mark as Unread post menu option should not be available for archived channels',
    {tag: '@mark_as_unread'},
    async ({pw}) => {
        const {team, user, otherUser, channelA} = await setupUnreadChannels(pw);

        // # Another user creates a post, since you can't mark your own posts unread
        const post1 = await postAs(pw, otherUser, channelA, 'post1');

        // # Log in as the test user and visit the channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channelA.name);
        await channelsPage.toBeVisible();

        // # Archive the channel from the channel menu
        await channelsPage.archiveChannel();

        // # Open the post menu of the post
        const post = await channelsPage.centerView.getPostById(post1.id);
        await post.hover();
        await post.postMenu.dotMenuButton.click();

        // * Verify the "Mark as Unread" option is absent in the post menu
        await expect(channelsPage.postDotMenu.container).toBeVisible();
        await expect(channelsPage.postDotMenu.markAsUnreadMenuItem).toHaveCount(0);
        await channelsPage.postDotMenu.close();

        // * Verify the post is not marked as unread
        await expect(channelsPage.centerView.notificationSeparator).toHaveCount(0);
    },
);
