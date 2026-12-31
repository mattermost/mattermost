// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user's status set through a slash command is reflected in the center channel, in the
 * DM sidebar item and in the channel member list of another user.
 */
test(
    'MM-T423 Online Status - Statuses update in center, in member icon drop-down, and in DM LHS sidebar',
    {tag: '@direct_messages'},
    async ({pw}) => {
        const {adminClient, team, user: userA} = await pw.initSetup();
        const [userB] = await adminClient.createUsers(team.id, 1, 'userb');
        await adminClient.updateStatus({user_id: userB.id, status: 'online'});

        // # Log in as user B and post a message
        const {channelsPage: channelsPageB} = await pw.testBrowser.login(userB);
        await channelsPageB.goto(team.name, 'town-square');
        await channelsPageB.toBeVisible();
        await channelsPageB.postMessage('Hello from user B');

        // # Open a direct message with user A and post a message
        const modal = await channelsPageB.openDirectChannelsModal();
        await modal.selectUser(userA);
        await modal.goToChannel();
        await channelsPageB.postMessage('Hello user A');

        // # Set the status to away with the slash command
        const postCreate = channelsPageB.centerView.postCreate;
        await postCreate.input.fill('/');
        await expect(postCreate.suggestionList).toBeVisible();
        await postCreate.input.pressSequentially('away');
        await postCreate.input.press('Enter');
        await postCreate.input.press('Enter');

        // * Verify the ephemeral system message and the status shown for the user
        const lastPost = await channelsPageB.getLastPost();
        await expect(lastPost.textWithin('You are now away')).toBeVisible();
        await expect(lastPost.textWithin('(Only visible to you)')).toBeVisible();
        await expect(channelsPageB.globalHeader.accountStatusDescription).toContainText('Status is "Away"');

        // # Post a message
        await postCreate.postMessage('away');

        // * Verify the profile in the posted message shows the away status
        const posted = await channelsPageB.getLastPost();
        await expect(posted.avatarStatus('Away')).toBeVisible();

        // # Log in as user A and view Town Square
        const {channelsPage: channelsPageA} = await pw.testBrowser.login(userA);
        await channelsPageA.goto(team.name, 'town-square');
        await channelsPageA.toBeVisible();

        // * Verify the status of user B is shown in the DM list of the sidebar
        await expect(channelsPageA.sidebarLeft.dmStatusIcon(userB.username)).toHaveAttribute('aria-label', 'Away');

        // # Open the member list in the RHS
        await channelsPageA.centerView.header.openChannelMenu();
        await channelsPageA.channelMenu.members.click();
        await channelsPageA.sidebarRight.toBeVisible();

        // * Verify the status of user B is shown in the member list
        await expect(channelsPageA.sidebarRight.memberLine(userB.id)).toBeVisible();
        await expect(channelsPageA.sidebarRight.memberStatusBadge(userB.id)).toHaveAttribute('aria-label', 'Away');
    },
);
