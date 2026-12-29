// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a group message can be closed from the channel menu and the user is redirected to Town Square.
 */
test('MM-T1799 Should Close Group Message from channel menu', {tag: '@direct_messages'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // # Add 3 users to the team
    const others = await adminClient.createUsers(team.id, 3, 'gm');

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Create a group message with the 3 users from the Direct Messages modal
    const modal = await channelsPage.openDirectChannelsModal();
    for (const other of others) {
        await modal.selectUser(other);
    }
    await modal.toHaveNUsersSelected(3);
    await modal.goToChannel();

    // # Close the group message from the channel menu
    await channelsPage.closeGroupMessage();

    // * Verify the group message is closed and the user is redirected to Town Square
    await channelsPage.centerView.header.toHaveTitle('Town Square');
    await expect(page).toHaveURL(/\/town-square/);
});
