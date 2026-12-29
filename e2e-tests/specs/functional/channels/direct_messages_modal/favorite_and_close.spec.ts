// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a group message can be favorited, shows at the top of the Favorites category, and can then be
 * closed from the sidebar.
 */
test('MM-T474 GM: Favorite, and close', {tag: '@direct_messages'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const [otherUser1, otherUser2] = [
        ...(await adminClient.createUsers(team.id, 1, 'aaa')),
        ...(await adminClient.createUsers(team.id, 1, 'bbb')),
    ];
    const gmChannel = await adminClient.createGroupChannel([user.id, otherUser1.id, otherUser2.id]);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.gotoMessage(team.name, gmChannel.name);
    await channelsPage.toBeVisible();

    // * Verify the channel's display name
    const displayName = [otherUser1.username, otherUser2.username]
        .sort((a, b) => a.localeCompare(b, 'en', {numeric: true}))
        .join(', ');
    await channelsPage.centerView.header.toHaveTitle(displayName);

    // # Favorite the channel
    await channelsPage.page.locator('#toggleFavorite').click();

    // * Verify the channel is on top of the Favorites list
    const favorites = channelsPage.sidebarLeft.container
        .locator('.SidebarChannelGroup')
        .filter({hasText: /favorites/i})
        .first();
    await expect(favorites.locator('.SidebarChannel').first()).toContainText(displayName);

    // # Close the conversation via the sidebar channel menu
    await channelsPage.sidebarLeft.closeConversation(gmChannel.name);

    // * Verify the user is switched to Town Square and the group message is gone from the sidebar
    await channelsPage.centerView.header.toHaveTitle('Town Square');
    await expect(channelsPage.sidebarLeft.container.locator(`#sidebarItem_${gmChannel.name}`)).not.toBeVisible();
});
