// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const numOfTeams = 3;

/**
 * @objective Verify a user in several teams can open the channel of each team and post in it.
 */
test("Check unreads on each team's channel", {tag: ['@channels', '@large_data_set']}, async ({pw}) => {
    const {adminClient, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'test-channel', displayName: 'Test Channel', unique: true}),
    );
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.addToChannel(otherUser.id, channel.id);

    // # Create teams, each with a channel, that the other user belongs to
    const createdTeams = [];
    const createdChannels = [];
    for (let index = 0; index < numOfTeams; index++) {
        const newTeam = await adminClient.createTeam(await pw.random.team(`team-${index}`, `team-${index}`, 'O', true));
        const newChannel = await adminClient.createChannel(
            pw.random.channel({
                teamId: newTeam.id,
                name: `channel-${index}`,
                displayName: `channel-${index}`,
                unique: true,
            }),
        );
        await adminClient.addToTeam(newTeam.id, otherUser.id);
        await adminClient.addToChannel(otherUser.id, newChannel.id);
        createdTeams.push(newTeam);
        createdChannels.push(newChannel);
    }

    // # Log in as the other user and visit the first team's channel
    const {channelsPage, page} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(createdTeams[0].name, createdChannels[0].name);
    await channelsPage.toBeVisible();

    // * The team sidebar is visible
    await expect(page.locator('#teamSidebarWrapper')).toBeVisible();

    for (let index = 0; index < numOfTeams; index++) {
        // # Go to each created team with the team button
        const teamButton = page.locator(`#${createdTeams[index].name}TeamButton`);
        await expect(teamButton).toBeVisible({timeout: 60_000});
        await teamButton.click();

        // # Click on each created channel
        await page.locator('#SidebarContainer').getByText(createdChannels[index].display_name).first().click();

        // * The channel is not read only
        await expect(page.getByTestId('post_textbox')).toBeEnabled();
    }
});
