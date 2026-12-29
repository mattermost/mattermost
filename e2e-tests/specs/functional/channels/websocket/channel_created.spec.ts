// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a channel created from another session appears in the sidebar of the user's current team.
 */
test('should add new channels to the sidebar when created from another session', {tag: '@websocket'}, async ({pw}) => {
    const {team, user, userClient} = await pw.initSetup();

    // # Start with a new team
    const newTeam = await userClient.createTeam(await pw.random.team('team', 'Team', 'O', true));
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(newTeam.name, 'town-square');
    await channelsPage.toBeVisible();

    // * The user has switched to the new team
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(newTeam.display_name);
    expect(newTeam.id).not.toBe(team.id);

    // # Create a new channel from another session
    const channel = await userClient.createChannel(
        pw.random.channel({teamId: newTeam.id, name: 'channel', displayName: 'channel', unique: true}),
    );

    // * The new channel is in the sidebar
    await expect(channelsPage.sidebarLeft.item(channel.name)).toBeVisible();
});
