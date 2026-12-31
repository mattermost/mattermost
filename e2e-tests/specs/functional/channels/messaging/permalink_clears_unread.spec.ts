// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify a channel leaves the Unreads section when the user navigates out of it through a permalink.
 */
test(
    'MM-T179 Channel is removed from Unreads when the user leaves it through a permalink',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, userClient, team, user} = await pw.initSetup();
        const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'reader'});
        await adminClient.addToTeam(team.id, otherUser.id);
        await adminClient.savePreferences(otherUser.id, [
            {
                user_id: otherUser.id,
                category: 'sidebar_settings',
                name: '',
                value: JSON.stringify({
                    grouping: 'by_type',
                    unreads_at_top: 'true',
                    favorite_at_top: 'true',
                    sorting: 'alpha',
                }),
            },
        ]);

        const channel = await adminClient.createPublicChannel(team.id, 'Permalink Unread');
        await adminClient.addToChannel(user.id, channel.id);
        const dm = await userClient.createDirectChannel([user.id, otherUser.id]);
        const dmPost = await userClient.createPost({
            channel_id: dm.id,
            message: `Hello ${pw.random.id()}`,
        });
        const permalink = `${testConfig.baseURL}/${team.name}/pl/${dmPost.id}`;

        // # Mention the other user with the DM permalink and add them to the channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(`@${otherUser.username} ${permalink}`);
        await channelsPage.centerView.container.locator('a.PostBody_addChannelMemberLink').click();
        await expect(channelsPage.centerView.container.getByText('added to the channel by you')).toBeVisible();

        // # Open Town Square as the mentioned user
        const {channelsPage: readerPage, page} = await pw.testBrowser.login(otherUser);
        await readerPage.goto(team.name, 'town-square');
        await readerPage.toBeVisible();

        // * Verify the channel is unread and carries a mention
        const unreads = readerPage.sidebarLeft.container.locator('.SidebarChannelGroup').filter({hasText: 'UNREADS'});
        await expect(unreads.locator(`#sidebarItem_${channel.name}`)).toBeVisible();
        await expect(readerPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('1');

        // # Open the channel and follow the permalink
        await readerPage.sidebarLeft.goToItem(channel.name);
        await readerPage.centerView.container.getByRole('link', {name: permalink}).click();

        // * Verify the permalink opens the direct message and then drops the post id
        await expect
            .poll(() => {
                const url = page.url();
                return url.includes(`/${team.name}/messages/@${user.username}`) && !url.includes(dmPost.id);
            })
            .toBe(true);

        // * Verify the channel is no longer unread
        await expect(unreads.locator(`#sidebarItem_${channel.name}`)).toHaveCount(0);
        await readerPage.sidebarLeft.assertItemRead(channel.name);
    },
);
