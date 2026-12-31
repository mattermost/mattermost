// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the history back and forward arrows are not shown on the regular webapp.
 */
test('should not show history arrows on the regular webapp', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();

    // # Log in and visit the team's Town Square
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * Verify we are on the new team
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

    // * Verify both buttons do not exist
    await expect(channelsPage.sidebarLeft.navigatorBackButton).toHaveCount(0);
    await expect(channelsPage.sidebarLeft.navigatorForwardButton).toHaveCount(0);
});

/**
 * @objective Verify the channel switcher opens from the sidebar and switches to the selected channel of a team.
 */
test('should switch to channel when using the channel switcher', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // # Add the user to a second team and start in it
    const secondTeam = await pw.createNewTeam(adminClient, {
        name: 'team',
        displayName: 'Team',
        type: 'O',
        unique: true,
    });
    await adminClient.addToTeam(secondTeam.id, user.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(secondTeam.name, 'town-square');
    await channelsPage.toBeVisible();
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(secondTeam.display_name);

    // # Click the Find Channels button
    await channelsPage.sidebarLeft.findChannelButton.click();
    await channelsPage.findChannelsModal.toBeVisible();

    // # Search for Off-Topic
    await channelsPage.findChannelsModal.input.fill('Off-Topic');

    // * Verify the suggestions are listed, including the Off-Topic channel of each team
    await expect(channelsPage.findChannelsModal.searchList.first()).toBeVisible();
    const secondTeamOption = channelsPage.findChannelsModal.searchList.filter({hasText: secondTeam.display_name});
    await expect(channelsPage.findChannelsModal.searchList.filter({hasText: team.display_name})).toHaveCount(1);

    // # Select the Off-Topic channel of the current team
    await secondTeamOption.first().click();

    // * Verify the channel switcher is closed and the active channel is now Off-Topic
    await expect(channelsPage.findChannelsModal.container).not.toBeVisible();
    await channelsPage.expectOnTeamChannel(secondTeam.name, 'off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');
    await expect(channelsPage.sidebarLeft.activeChannel('Off-Topic')).toBeVisible();
});
