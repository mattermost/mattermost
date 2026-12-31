// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify bot accounts are not listed in System Console > Users.
 */
test(
    'MM-T1834 Bots are not listed on the Users list in System Console > Users',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'bots-in-lists',
                displayName: 'Bots In Lists',
                type: 'O',
                unique: true,
            }),
        );

        // # Create bots and add them to the team and channel
        const bots = await Promise.all(
            [1, 2, 3].map((i) =>
                adminClient.createBot({username: `bot-${pw.random.id()}-${i}`, display_name: `Bot ${i}`}),
            ),
        );
        for (const bot of bots) {
            await adminClient.addToTeam(team.id, bot.user_id);
            await adminClient.addToChannel(bot.user_id, channel.id);
        }

        // # Go to System Console > Users
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.gotoUsers();

        for (const {username} of bots) {
            // # Search for a real user first, so the list has settled on a new result set before the bot search
            await systemConsolePage.users.searchInput.fill(adminUser.username);
            await expect(systemConsolePage.users.usersTable.bodyRows.filter({hasText: adminUser.username})).toHaveCount(
                1,
            );

            // # Search for the bot
            await systemConsolePage.users.searchInput.fill(username);

            // * Verify the bot is not in the list and no users match
            await expect(systemConsolePage.users.emptyRows).toHaveText('No data');
            await expect(systemConsolePage.users.resultCount).toHaveText('0 users');
        }
    },
);
