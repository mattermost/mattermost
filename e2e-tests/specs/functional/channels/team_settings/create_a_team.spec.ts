// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user can create a new team from the team menu and land in its Town Square.
 */
test('MM-T383 Create a new team', {tag: '@team_settings'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open the team menu and click 'Create a team'
    const createTeamForm = await channelsPage.openCreateTeamForm();

    // # Enter the team name and continue
    const teamName = 'Team Test';
    await createTeamForm.fillTeamName(teamName);
    await createTeamForm.submitDisplayName();

    // # Enter the team URL and finish
    const teamURL = `team-${pw.random.id()}`;
    await createTeamForm.fillTeamURL(teamURL);
    await createTeamForm.submitTeamURL();

    // * The user lands in Town Square of the new team
    await expect(channelsPage.centerView.header.title).toContainText('Town Square');
    await expect(page).toHaveURL(new RegExp(`${teamURL}/channels/town-square`));
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(teamName);
});

/**
 * @objective Verify creating a team with a reserved word as its URL is rejected with an explanatory error.
 */
test('MM-T1437 Try to create a new team using restricted words', {tag: '@team_settings'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);

    const reservedTeamPaths = ['plugins', 'login', 'admin', 'channel', 'post', 'api', 'oauth', 'error', 'help'];
    for (const reservedTeamPath of reservedTeamPaths) {
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the 'Create a team' form and enter the reserved word as name and URL
        const createTeamForm = await channelsPage.openCreateTeamForm();
        await createTeamForm.fillTeamName(reservedTeamPath);
        await createTeamForm.submitDisplayName();
        await createTeamForm.fillTeamURL(reservedTeamPath);
        await createTeamForm.submitTeamURL();

        // * An error about reserved or unavailable URLs is shown
        await expect(createTeamForm.teamURLError).toContainText('starts with a reserved word');
        await expect(createTeamForm.teamURLError).toContainText('is unavailable. Please try another.');

        // # Go back to the previous step
        await createTeamForm.goBack();
        await expect(createTeamForm.teamNameInput).toBeVisible();
    }
});
