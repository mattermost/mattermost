// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify users whose usernames share a prefix do not get a mention when one of them leaves a channel.
 */
test(
    'MM-T486 Users with the same firstname in their username should not get a mention when one of them leaves a channel',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, team} = await pw.initSetup();

        // # Create two users whose usernames share a prefix and add them to the team
        const firstBase = await pw.random.user('test');
        const secondBase = await pw.random.user('test');
        const [firstUser, secondUser] = await Promise.all([
            adminClient.createUser({...firstBase}, '', ''),
            adminClient.createUser({...secondBase, username: `${firstBase.username}.one`}, '', ''),
        ]);
        firstUser.password = firstBase.password;
        secondUser.password = secondBase.password;
        await adminClient.addToTeam(team.id, firstUser.id);
        await adminClient.addToTeam(team.id, secondUser.id);
        await pw.setDefaultOnboardingPreferences(adminClient, firstUser.id);
        await pw.setDefaultOnboardingPreferences(adminClient, secondUser.id);

        // # The first user creates a channel and invites the second user
        const {client: firstClient} = await pw.makeClient(firstUser);
        const channel = await firstClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'test_channel', displayName: 'Test Channel', unique: true}),
        );
        await firstClient.addToChannel(secondUser.id, channel.id);

        // # The second user logs in and visits the team
        const {channelsPage: secondChannelsPage} = await pw.testBrowser.login(secondUser);
        await secondChannelsPage.goto(team.name, 'town-square');
        await secondChannelsPage.toBeVisible();

        // * The channel is visible with one unread mention for being invited
        const secondSidebar = secondChannelsPage.sidebarLeft;
        await expect(secondSidebar.item(channel.name)).toContainText(channel.display_name);
        await expect(secondSidebar.unreadMentionsBadge(channel.name)).toHaveText('1');

        // # Go to the test channel
        await secondSidebar.goToItem(channel.name);

        // * The mention no longer exists
        await expect(secondSidebar.unreadMentionsBadge(channel.name)).not.toBeVisible();

        // # Leave the test channel
        const channelMenu = await secondChannelsPage.openChannelMenu();
        await channelMenu.leaveChannel.click();
        await secondChannelsPage.expectOnTeamChannel(team.name, 'town-square');

        // # The first user logs in and visits town square
        const {channelsPage: firstChannelsPage, page: firstPage} = await pw.testBrowser.login(firstUser);
        await firstChannelsPage.goto(team.name, 'town-square');
        await firstChannelsPage.toBeVisible();

        // * The account menu shows the first user
        const accountMenu = await firstChannelsPage.openUserAccountMenu();
        await expect(accountMenu.container.getByText(`@${firstUser.username}`)).toBeVisible();
        await firstPage.keyboard.press('Escape');

        // * Town Square is currently selected
        await expect(
            firstChannelsPage.sidebarLeft.container
                .locator('.active')
                .filter({has: firstPage.locator('#sidebarItem_town-square')}),
        ).toBeVisible();

        // * The first user did not get a mention from the test channel when the second user left
        await expect(firstChannelsPage.sidebarLeft.item(channel.name)).toBeVisible();
        await expect(firstChannelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).not.toBeVisible();
    },
);
