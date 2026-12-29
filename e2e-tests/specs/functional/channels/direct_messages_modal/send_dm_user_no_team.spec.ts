// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a direct message can be sent to a user who is on no team, and that the direct message is visible
 * to that user once they rejoin a team.
 */
test('MM-T451 Send a DM to someone on no team', {tag: '@direct_messages'}, async ({pw}) => {
    const {adminClient, team, user: userA} = await pw.initSetup();
    const [userB] = await adminClient.createUsers(team.id, 1, 'userb');
    const message = `hello ${pw.random.id()}`;

    // # Log in as user A and leave all teams
    const {channelsPage, page} = await pw.testBrowser.login(userA);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.clickLeaveTeam();
    await channelsPage.leaveTeamModal.confirm();
    await expect(page).toHaveURL(/\/select_team/);

    // # Log in as user B and send user A a direct message
    const {channelsPage: channelsPageB} = await pw.testBrowser.login(userB);
    await channelsPageB.goto(team.name, 'town-square');
    await channelsPageB.toBeVisible();
    const modal = await channelsPageB.openDirectChannelsModal();
    await modal.selectUser(userA);
    await modal.goToChannel();
    await channelsPageB.postMessage(message);

    // * Verify the message is sent from user B's perspective
    await channelsPageB.centerView.waitUntilLastPostContains(message);

    // * Verify the DM appears in user B's sidebar even though user A is on no team
    await expect(channelsPageB.sidebarLeft.item(userA.username)).toBeVisible();

    // # Have user A rejoin the team
    await adminClient.addToTeam(team.id, userA.id);

    // * Verify the DM channel is visible to user A in the sidebar after rejoining
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await expect(channelsPage.sidebarLeft.item(userB.username)).toBeVisible();
});
