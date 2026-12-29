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
        const {page} = await pw.testBrowser.login(adminUser);
        await page.goto('/admin_console/user_management/users');

        for (const {username} of bots) {
            // # Search for the bot
            await page.locator('#input_searchTerm').fill(username);

            // * Verify the bot is not in the list and no users match
            await expect(page.locator('.noRows')).toHaveText('No data');
            await expect(page.locator('.adminConsoleListTabletOptionalHead > span')).toHaveText('0 users');
        }
    },
);
