// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the account menu stays open when another user posts.
 */
test('MM-T285 account menu stays open when a message arrives', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'poster'});
    await adminClient.addToTeam(team.id, otherUser.id);
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    await adminClient.addToChannel(otherUser.id, offTopic.id);
    const {client: otherClient} = await pw.makeClient(otherUser);

    // # Open the account menu
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const menu = await channelsPage.openUserAccountMenu();

    // # Another member posts in the channel
    await otherClient.createPost({channel_id: offTopic.id, message: 'abc'});

    // * The new post arrives and the account menu is still open
    await expect(channelsPage.centerView.container.getByText('abc', {exact: true})).toBeVisible();
    await expect(menu.container).toBeVisible();
});
