// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the user is redirected to Town Square after leaving a channel with the /leave command.
 */
test(
    'Should be redirected to last channel when user leaves channel with /leave command',
    {tag: '@commands'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'leave-cmd',
                displayName: 'Leave Command',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);

        // # Log in and open Town Square
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.centerView.header.toHaveTitle('Town Square');

        // # Go to the newly created channel
        await channelsPage.sidebarLeft.item(channel.name).click();
        await expect(page).toHaveURL(new RegExp(`/channels/${channel.name}$`));

        // # Post the /leave command in the center channel
        await channelsPage.centerView.postCreate.input.fill('/leave ');
        await channelsPage.centerView.postCreate.sendMessage();

        // * Verify the user is redirected to Town Square
        await expect(page).toHaveURL(/\/channels\/town-square/);
        await channelsPage.centerView.header.toHaveTitle('Town Square');
    },
);
