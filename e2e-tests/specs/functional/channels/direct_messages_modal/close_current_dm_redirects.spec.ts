// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

async function expectActiveChannelToBe(channelsPage: ChannelsPage, title: string, url: string) {
    // * Verify the channel title and the URL
    await channelsPage.centerView.header.toHaveTitle(title);
    await expect(channelsPage.page).toHaveURL(new RegExp(url.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
}

async function sendDirectMessageToUser(channelsPage: ChannelsPage, otherUser: UserProfile, message: string) {
    // # Open a new direct message with the other user from the Direct Messages modal
    const modal = await channelsPage.openDirectChannelsModal();
    await modal.selectUser(otherUser);
    await modal.goToChannel();

    // * Verify the channel title is the user's username
    await channelsPage.centerView.header.toHaveTitle(otherUser.username);

    // # Send a message to the user
    await channelsPage.postMessage(message);
}

/**
 * @objective Verify closing the active direct message redirects to Town Square, both from the sidebar and from the channel menu.
 */
test(
    'MM-T453_1 Closing a direct message should redirect to town square channel',
    {tag: '@direct_messages'},
    async ({pw}) => {
        const {adminClient, team, user, userClient} = await pw.initSetup();
        const [firstDMUser] = await adminClient.createUsers(team.id, 1, 'dmuser');

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Send a direct message to a user
        await sendDirectMessageToUser(channelsPage, firstDMUser, 'hi');

        // # Close the direct message via the sidebar channel menu
        const dmChannel = await userClient.createDirectChannel([user.id, firstDMUser.id]);
        await channelsPage.sidebarLeft.closeConversationAndWait(dmChannel.name);

        // * Verify the user is redirected to Town Square
        await expectActiveChannelToBe(channelsPage, 'Town Square', `/${team.name}/channels/town-square`);

        // # Send a direct message to the same user again
        await sendDirectMessageToUser(channelsPage, firstDMUser, 'hi again');

        // # Close the direct message from the channel menu
        await channelsPage.closeGroupMessage();

        // * Verify the user is redirected to Town Square
        await expectActiveChannelToBe(channelsPage, 'Town Square', `/${team.name}/channels/town-square`);
    },
);

/**
 * @objective Verify closing a different direct message does not affect the active direct message.
 */
test(
    'MM-T453_2 Closing a different direct message should not affect active direct message',
    {tag: '@direct_messages'},
    async ({pw}) => {
        const {adminClient, team, user, userClient} = await pw.initSetup();
        const [firstDMUser] = await adminClient.createUsers(team.id, 1, 'dmuser');
        const [secondDMUser] = await adminClient.createUsers(team.id, 1, 'dmuser');

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Send a direct message to a first user and then to a second user
        await sendDirectMessageToUser(channelsPage, firstDMUser, 'hi first');
        await sendDirectMessageToUser(channelsPage, secondDMUser, 'hi second');

        // # Close the direct message previously opened with the first user
        const dmChannel = await userClient.createDirectChannel([user.id, firstDMUser.id]);
        await channelsPage.sidebarLeft.closeConversationAndWait(dmChannel.name);

        // * Verify the active channel is still the direct message with the second user
        await expectActiveChannelToBe(channelsPage, secondDMUser.username, `/messages/@${secondDMUser.username}`);
    },
);

/**
 * @objective Verify visiting the root URL while viewing a direct message redirects back to that direct message.
 */
test(
    'MM-T453_3 Changing URL to root url when viewing a direct message should redirect to direct message',
    {tag: '@direct_messages'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const [firstDMUser] = await adminClient.createUsers(team.id, 1, 'dmuser');

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Send a direct message to a user
        await sendDirectMessageToUser(channelsPage, firstDMUser, 'hi');

        // # Visit the root URL
        await channelsPage.goto();

        // * Verify the direct message is shown
        await expectActiveChannelToBe(channelsPage, firstDMUser.username, `/messages/@${firstDMUser.username}`);
    },
);
