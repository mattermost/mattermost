// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the status menu stays open when a new message arrives.
 */
test('MM-T285 Status Menu stays open', {tag: '@account_setting'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const channel = await adminClient.getChannelByName(team.id, 'off-topic');

    // # Open the user account (status) menu
    await channelsPage.openUserAccountMenu();
    await expect(channelsPage.userAccountMenu.container).toBeVisible();

    // # Another user posts a message in the channel
    const message = `abc ${pw.random.id()}`;
    await adminClient.createPost({channel_id: channel.id, message});
    await expect(channelsPage.page.getByText(message, {exact: true})).toBeVisible();

    // * The menu is still visible
    await expect(channelsPage.userAccountMenu.container).toBeVisible();
});
