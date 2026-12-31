// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * Creates a user who is a member of two teams (A and B), with a test channel in team A, and logs the user in on the
 * Off-Topic channel of team A.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, team: teamA, user, offTopicUrl} = await pw.initSetup();
    const teamB = await pw.createNewTeam(adminClient, {name: 'team', displayName: 'Team', type: 'O', unique: true});
    await adminClient.addToTeam(teamB.id, user.id);
    const testChannel = await adminClient.createChannel(
        pw.random.channel({teamId: teamA.id, name: 'test', displayName: 'Test', type: 'O'}),
    );
    await adminClient.addToChannel(user.id, testChannel.id);

    const {channelsPage, page, threadsPage} = await pw.testBrowser.login(user);
    await channelsPage.gotoUrl(offTopicUrl);
    await channelsPage.toBeVisible();

    return {teamA, teamB, testChannel, channelsPage, page, threadsPage};
}

/**
 * @objective Verify the user lands on the team's landing channel after switching teams when the Threads view was only
 * visited on the other team.
 */
test('MM-T4887 should stay on threads view when switching teams', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {teamA, teamB, channelsPage, page} = await setup(pw);

    // # Navigate to the first team's Town Square
    await channelsPage.goto(teamA.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Switch to team B
    await channelsPage.teamSidebar.switchToTeam(teamB.name);

    // * Verify the team display name changes correctly
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(teamB.display_name);

    // # Go to the Threads view on team B
    await channelsPage.sidebarLeft.goToItem('threads');
    await expect(page).toHaveURL(new RegExp(`/${teamB.name}/threads`));

    // # Switch back to team A
    await channelsPage.teamSidebar.switchToTeam(teamA.name);

    // * Verify the URL is set to the landing channel
    await expect(page).toHaveURL(new RegExp(`/${teamA.name}/channels/town-square`));
});

/**
 * @objective Verify the Threads view is restored when switching back to a team if it was the last view on that team.
 */
test(
    'MM-T4843_1 should go to threads view when switching a team if that was the last view on that team',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {teamA, teamB, channelsPage, page, threadsPage} = await setup(pw);

        // # Go to the Threads view on team A
        await channelsPage.sidebarLeft.goToItem('threads');

        // * Wait for the view to mount, since that is what records threads as the team's last viewed type
        await expect(threadsPage.globalThreads).toBeVisible();

        // # Switch to team B
        await channelsPage.teamSidebar.switchToTeam(teamB.name);

        // * Verify the team display name changes correctly
        await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(teamB.display_name);

        // # Switch back to team A
        await channelsPage.teamSidebar.switchToTeam(teamA.name);

        // * Verify the URL is set up for the threads view
        await expect(page).toHaveURL(new RegExp(`/${teamA.name}/threads`));
    },
);

/**
 * @objective Verify the Threads view is restored after leaving the current channel when it was the penultimate view.
 */
test(
    'MM-T4843_2 should go to threads view when threads view is the penultimate view and leave the current channel',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {teamA, testChannel, channelsPage, page, threadsPage} = await setup(pw);

        // # Go to the Threads view on team A
        await channelsPage.sidebarLeft.goToItem('threads');
        await expect(threadsPage.globalThreads).toBeVisible();

        // # Switch to the test channel
        await channelsPage.sidebarLeft.goToItem(testChannel.name);
        await channelsPage.centerView.header.toHaveTitle(testChannel.display_name);

        // # Leave the current channel
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.leaveChannel.click();

        // * Verify the URL is set up for the threads view when it was the penultimate view
        await expect(page).toHaveURL(new RegExp(`/${teamA.name}/threads`));
    },
);
