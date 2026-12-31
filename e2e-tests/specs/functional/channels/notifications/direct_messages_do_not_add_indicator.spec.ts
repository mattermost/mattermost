// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a direct message updates the browser tab title but does not add an unread or mention indicator on the other team's icon.
 */
test(
    'MM-T561 Browser tab and team sidebar - direct messages do not add indicator on team icon in team sidebar (but do in browser tab)',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, team: team1, user: user1} = await pw.initSetup();
        const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;
        const user2 = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
        const team2 = await pw.createNewTeam(adminClient, {
            name: 'team-b',
            displayName: 'Team B',
            type: 'O',
            unique: true,
        });
        await adminClient.addToTeam(team1.id, user2.id);
        await adminClient.addToTeam(team2.id, user1.id);
        await adminClient.addToTeam(team2.id, user2.id);
        const {client: user2Client} = await pw.makeClient(user2);

        // # User A joins teams A and B and opens team A
        const {channelsPage, page} = await pw.testBrowser.login(user1);
        await channelsPage.goto(team1.name, 'town-square');
        await channelsPage.toBeVisible();

        // # User B posts a direct message to user A
        const dmChannel = await adminClient.createDirectChannel([user1.id, user2.id]);
        await user2Client.createPost({channel_id: dmChannel.id, message: `@${user1.username}`});

        // * The browser tab shows (1) Town Square - [team name] [site name]
        await expect(page).toHaveTitle(`(1) Town Square - ${team1.display_name} ${siteName}`);

        // * The team sidebar shows no unread or mention indicator on team B
        await channelsPage.teamSidebar.toHaveTeamNoUnread(team2.display_name);
    },
);
