// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user who is not in an open team can join that team by following a link received in a direct message.
 */
test(
    'MM-T452 User with no teams should be able to join an open team from a link in direct messages',
    {tag: '@direct_messages'},
    async ({pw}) => {
        const {adminClient} = await pw.initSetup();

        // # Create a closed team with a user outside the open team
        const secondTeam = await pw.createNewTeam(adminClient, {
            name: 'mmt452-second-team',
            displayName: 'mmt452-second-team',
            type: 'I',
            unique: true,
        });
        const userOutsideOpenTeam = await pw.createNewUserProfile(adminClient);
        await adminClient.addToTeam(secondTeam.id, userOutsideOpenTeam.id);

        // # Create an open team that any user on the server can join, with a public channel
        const openTeam = await pw.createNewTeam(adminClient, {
            name: 'mmt452-open-team',
            displayName: 'mmt452-open-team',
            type: 'O',
            unique: true,
        });
        await adminClient.patchTeam({id: openTeam.id, allow_open_invite: true});
        const channel = await adminClient.createPublicChannel(openTeam.id, 'open-team-channel');

        // # Create a user in the open team
        const userInOpenTeam = await pw.createNewUserProfile(adminClient);
        await adminClient.addToTeam(openTeam.id, userInOpenTeam.id);
        await adminClient.addToChannel(userInOpenTeam.id, channel.id);

        // # Log in as the user in the open team and view the public channel
        const {channelsPage, page} = await pw.testBrowser.login(userInOpenTeam);
        await channelsPage.goto(openTeam.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.centerView.header.toHaveTitle(channel.display_name);
        const publicChannelUrl = page.url();

        // # Send the URL of the public channel in a direct message to the user outside the team
        await channelsPage.goto(openTeam.name, `@${userOutsideOpenTeam.username}`);
        await channelsPage.centerView.header.toHaveTitle(userOutsideOpenTeam.username);
        await channelsPage.postMessage(publicChannelUrl);

        // # Log in as the user outside the open team
        const {channelsPage: outsiderPage, page: outsiderBrowserPage} = await pw.testBrowser.login(userOutsideOpenTeam);

        // # Open the direct message from the user in the open team
        await outsiderPage.goto(secondTeam.name, `@${userInOpenTeam.username}`);

        // * Verify the direct message with the right user is opened
        await outsiderPage.centerView.header.toHaveTitle(userInOpenTeam.username);

        // * Verify the posted link points to the public channel of the open team
        const post = await outsiderPage.getLastPost();
        await expect(post.getLink(publicChannelUrl)).toHaveAttribute('href', publicChannelUrl);

        // # Follow the link
        await outsiderBrowserPage.goto(publicChannelUrl);

        // * Verify the URL equals the link that was sent
        await expect(outsiderBrowserPage).toHaveURL(publicChannelUrl);

        // * Verify the open team and its channel are displayed
        await expect(outsiderPage.sidebarLeft.teamMenuButton).toContainText(openTeam.display_name);
        await outsiderPage.centerView.header.toHaveTitle(channel.display_name);
    },
);
