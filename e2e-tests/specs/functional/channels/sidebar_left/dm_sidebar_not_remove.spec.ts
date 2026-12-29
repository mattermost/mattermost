// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a DM that was only viewed (no message sent) is not removed from the sidebar after a refresh.
 */
test(
    'MM-T3832 DMs/GMs should not be removed from the sidebar when only viewed (no message)',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Create a DM with the other user and have them post a message
        const dmChannel = await adminClient.createDirectChannel([user.id, otherUser.id]);
        await adminClient.createPost({
            channel_id: dmChannel.id,
            user_id: otherUser.id,
            message: `Hey ${user.username}`,
        });

        // # Click on the new DM channel to mark it read
        await channelsPage.sidebarLeft.goToItem(dmChannel.name);

        // # Click on Town Square
        await channelsPage.sidebarLeft.goToItem('town-square');

        // * Verify we are on Town Square
        await expect(page).toHaveURL(/town-square/);

        // # Refresh the page
        await channelsPage.goto();
        await channelsPage.toBeVisible();

        // * Verify the DM we just read remains in the sidebar
        await expect(channelsPage.sidebarLeft.item(dmChannel.name)).toBeVisible();
    },
);
