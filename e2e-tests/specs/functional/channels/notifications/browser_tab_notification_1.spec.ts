// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the browser tab title and team sidebar show no unread or mention indicators when nothing is unread.
 */
test(
    'MM-T556 Browser tab and team sidebar notification - no unreads/mentions',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;
        const otherTeam = await pw.createNewTeam(adminClient, {
            name: 'team-b',
            displayName: 'Team B',
            type: 'O',
            unique: true,
        });
        await adminClient.addToTeam(otherTeam.id, user.id);

        // # Log in as the test user and view the town square of the first team
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * The browser tab shows the channel name with no unread or mention prefix
        await expect(page).toHaveTitle(`Town Square - ${team.display_name} ${siteName}`);

        // * No unread or mention indicator on either team in the team sidebar
        await channelsPage.teamSidebar.toHaveTeamNoUnread(team.display_name);
        await channelsPage.teamSidebar.toHaveTeamNoUnread(otherTeam.display_name);
    },
);
