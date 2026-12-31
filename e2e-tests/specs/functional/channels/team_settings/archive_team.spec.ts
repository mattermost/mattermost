// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user whose previous team was archived lands on their remaining team, and visiting the
 * archived team's URL redirects to the 'Team not found' error.
 */
test('MM-T5299 User tries to go to archived team', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // # Remove the user from the default setup team so only the two new teams remain
    await adminClient.removeFromTeam(team.id, user.id);

    // # Create two teams and add the user to both
    const team1 = await adminClient.createTeam(await pw.random.team('team1', 'team1'));
    const team2 = await adminClient.createTeam(await pw.random.team('team2', 'team2'));
    await adminClient.addToTeam(team1.id, user.id);
    await adminClient.addToTeam(team2.id, user.id);

    // # Visit team 1 so it is the user's previous team
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team1.name, 'town-square');
    await channelsPage.toBeVisible();

    // * The user is part of both teams
    await expect(channelsPage.teamSidebar.teamButton(team1.name)).toBeVisible();
    await expect(channelsPage.teamSidebar.teamButton(team2.name)).toBeVisible();

    // # The admin archives team 1
    await adminClient.deleteTeam(team1.id);

    // # The user opens the app again
    await channelsPage.goto();

    // * The user lands on team 2
    await expect(page).toHaveURL(new RegExp(`/${team2.name}/channels/town-square`));

    // # Try to visit team 1 by URL
    await channelsPage.goto(team1.name, 'town-square');

    // * The user is redirected to the team not found error
    await expect(page).toHaveURL(/\/error\?type=team_not_found/);
});
