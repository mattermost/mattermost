// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, ForwardMessageModal, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, ChannelsPost} from '@mattermost/playwright-lib';

/**
 * @objective Verify a root post in a private channel forwards back into that channel without a channel picker.
 */
test('MM-T4935_1 Forward root post from private channel', {tag: '@messaging'}, async ({pw}) => {
    const message = `Forward this message ${pw.random.id()}`;
    const {user, team, adminClient, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'fwd-private',
            displayName: 'Forward Private',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const post = await userClient.createPost({channel_id: channel.id, message});

    // # Open Forward on the root post
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const modal = await openForward(channelsPage, await channelsPage.centerView.getPostById(post.id));

    // * Verify the post can only be shared back to this private channel
    await expect(modal.channelInput).toHaveCount(0);
    await expect(modal.forwardButton).toBeEnabled();
    await expect(modal.container.getByTestId('notification_forward_post')).toContainText(
        `This message is from a private channel and can only be shared with ~${channel.display_name}`,
    );

    // # Forward
    await modal.forward();

    // * Verify the channel stays put and the new post links to the original
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await expectForwardedLink(channelsPage, post.id);
});

/**
 * @objective Verify a reply in a private channel forwards back into that channel.
 */
test('MM-T4935_2 Forward reply post from private channel', {tag: '@messaging'}, async ({pw}) => {
    const message = `Forward this message ${pw.random.id()}`;
    const replyMessage = `Forward this reply ${pw.random.id()}`;
    const {user, team, adminClient, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'fwd-private-reply',
            displayName: 'Forward Private Reply',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const post = await userClient.createPost({channel_id: channel.id, message});
    const reply = await userClient.createPost({channel_id: channel.id, message: replyMessage, root_id: post.id});

    // # Open the thread and forward the reply
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await (await channelsPage.centerView.getPostById(post.id)).reply();
    await channelsPage.sidebarRight.toBeVisible();
    const modal = await openForward(channelsPage, await channelsPage.sidebarRight.getPostById(reply.id));
    await expect(modal.channelInput).toHaveCount(0);
    await expect(modal.container.getByTestId('notification_forward_post')).toContainText(
        `This message is from a private channel and can only be shared with ~${channel.display_name}`,
    );
    await modal.forward();

    // * Verify the forwarded reply links to the original reply
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await expectForwardedLink(channelsPage, reply.id);
});

async function openForward(channelsPage: ChannelsPage, post: ChannelsPost) {
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.forwardMenuItem.click();
    const modal = new ForwardMessageModal(channelsPage.page.getByRole('dialog', {name: 'Forward message'}));
    await modal.toBeVisible();
    return modal;
}

async function expectForwardedLink(channelsPage: ChannelsPage, postId: string) {
    const forwarded = await channelsPage.getLastPost();
    await expect(forwarded.container.getByRole('link', {name: new RegExp(`/pl/${postId}`)})).toBeVisible();
}
