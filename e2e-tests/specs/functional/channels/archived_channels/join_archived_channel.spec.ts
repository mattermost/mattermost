// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

async function verifyViewingArchivedChannel(channelsPage: ChannelsPage, channel: Channel) {
    // * Verify the correct channel is shown and its header contains the archived icon
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await expect(channelsPage.page.getByTestId('channel-header-archive-icon')).toBeVisible();

    // * Verify the channel is visible in the sidebar with the archived icon
    const sidebarItem = channelsPage.sidebarLeft.item(channel.name);
    await expect(sidebarItem).toBeVisible();
    await expect(sidebarItem.locator('.icon-archive-outline')).toBeVisible();

    // * Verify the archived channel banner is visible at the bottom of the channel view
    await expect(channelsPage.archivedChannelMessage).toBeVisible();
}

/**
 * @objective Verify a user who opens a permalink to a post of an archived public channel views that channel as archived.
 */
test(
    'MM-T1682 Join an archived public channel by selecting a permalink to one of its posts',
    {tag: '@channels'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, `Permalink ${pw.random.id()}`);
        const post = await adminClient.createPost({channel_id: channel.id, message: 'post'});
        await adminClient.deleteChannel(channel.id);

        const {channelsPage} = await pw.testBrowser.login(user);

        // # Visit the permalink of the post
        await channelsPage.page.goto(`/${team.name}/pl/${post.id}`);

        // * Verify the archived channel is shown
        await verifyViewingArchivedChannel(channelsPage, channel);
    },
);

/**
 * @objective Verify a user who follows a link to an archived public channel views that channel as archived.
 */
test('MM-T1683 Join an archived channel by selecting a link to channel', {tag: '@channels'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Link ${pw.random.id()}`);
    await adminClient.deleteChannel(channel.id);

    // # Post a link to the archived channel in Off-Topic
    const linkText = `link ${pw.random.id()}`;
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    await adminClient.createPost({
        channel_id: offTopic.id,
        message: `This is a link: [${linkText}](/${team.name}/channels/${channel.name})`,
    });

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Click on the link
    const post = await channelsPage.getLastPost();
    await post.getLink(linkText).click();

    // * Verify the archived channel is shown
    await verifyViewingArchivedChannel(channelsPage, channel);
});
