// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify a system admin is prompted before joining a private channel from its URL or a permalink, and that cancelling does not enter the channel.
 */
test(
    'MM-T3830 System admins prompted before joining private channel via permalink',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, adminUser, userClient, team} = await pw.initSetup();
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const suffix = pw.random.id();
        const privateChannel = await userClient.createChannel({
            team_id: team.id,
            name: `priv-a-${suffix}`,
            display_name: `Private A ${suffix}`,
            type: 'P',
        });
        const permalinkChannel = await userClient.createChannel({
            team_id: team.id,
            name: `priv-b-${suffix}`,
            display_name: `Private B ${suffix}`,
            type: 'P',
        });
        const secret = await userClient.createPost({
            channel_id: permalinkChannel.id,
            message: `private post ${suffix}`,
        });
        const origin = testConfig.baseURL.replace(/\/$/, '');
        const channelLink = `${origin}/${team.name}/channels/${privateChannel.name}`;
        const postLink = `${origin}/${team.name}/pl/${secret.id}`;
        await userClient.createPost({channel_id: townSquare.id, message: channelLink});
        await userClient.createPost({channel_id: townSquare.id, message: postLink});

        // # Leave the team so opening the private channel URL joins it only for this visit
        await adminClient.removeFromTeam(team.id, adminUser.id);
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await page.goto(`/${team.name}/channels/${privateChannel.name}`);
        const prompt = page.getByRole('dialog', {name: 'Join private channel'});

        // * Verify the join prompt names the private channel
        await expect(prompt).toBeVisible();
        await expect(prompt).toContainText(privateChannel.display_name);

        // # Cancel
        await prompt.getByRole('button', {name: 'Cancel', exact: true}).click();

        // * Verify the prompt is gone and the private channel was not opened
        await expect(prompt).not.toBeVisible();
        await expect(page).not.toHaveURL(new RegExp(`/${privateChannel.name}`));

        const memberships = await adminClient.getTeamsForUser(adminUser.id);
        if (!memberships.some((membership) => membership.id === team.id)) {
            await adminClient.addToTeam(team.id, adminUser.id);
        }

        // # Open the public channel that contains the private channel link and the permalink
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const channelPost = await channelsPage.centerView.getPostByText(channelLink);
        await channelPost.getLink(channelLink).click();

        // * Verify the same prompt appears and cancelling stays in Town Square
        await expect(prompt).toBeVisible();
        await expect(prompt).toContainText(privateChannel.display_name);
        await prompt.getByRole('button', {name: 'Cancel', exact: true}).click();
        await expect(prompt).not.toBeVisible();
        await channelsPage.centerView.header.toHaveTitle('Town Square');

        // # Open the permalink to the other private channel
        const permalinkPost = await channelsPage.centerView.getPostByText(postLink);
        await permalinkPost.getLink(postLink).click();

        // * Verify the prompt names the permalink's channel
        await expect(prompt).toBeVisible();
        await expect(prompt).toContainText(permalinkChannel.display_name);

        // # Join, leave, and go back
        await prompt.getByRole('button', {name: 'Join', exact: true}).click();
        await channelsPage.centerView.header.toHaveTitle(permalinkChannel.display_name);
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.leaveChannel.click();
        await channelsPage.centerView.header.toHaveTitle('Town Square');
        await page.goBack();

        // * Verify navigating back to the permalink prompts again
        await expect(prompt).toBeVisible();
        await expect(prompt).toContainText(permalinkChannel.display_name);
    },
);
