// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, ForwardMessageModal, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, ChannelsPost, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify a root group-message post forwards back into that conversation without a channel picker.
 */
test('MM-T4937_1 Forward reply post from GM (with at least 2 other users)', {tag: '@messaging'}, async ({pw}) => {
    const message = `Forward this message ${pw.random.id()}`;
    const {channelsPage, members, post} = await openGroupMessage(pw, message);

    // # Open Forward
    const modal = await openForward(channelsPage, await channelsPage.centerView.getPostById(post.id));

    // * Verify the message can only be shared with the group
    await expect(modal.channelInput).toHaveCount(0);
    await expect(modal.forwardButton).toBeEnabled();
    const notice = modal.container.getByTestId('notification_forward_post');
    await expect(notice).toContainText('This message is from a private conversation and can only be shared with');
    await expect(notice).toContainText(members[0].username);
    await expect(notice).toContainText(members[1].username);

    // # Forward
    await modal.forward();

    // * Verify the group message stays open and the new post links to the original
    await expect(channelsPage.centerView.header.title).toContainText(members[0].username);
    await expect(channelsPage.centerView.header.title).toContainText(members[1].username);
    await expectForwardedLink(channelsPage, post.id);
});

/**
 * @objective Verify a group-message reply can be forwarded with a comment.
 */
test('MM-T4937_2 Forward reply post from GM (with at least 2 other users)', {tag: '@messaging'}, async ({pw}) => {
    const message = `Forward this message ${pw.random.id()}`;
    const replyMessage = `Forward this reply ${pw.random.id()}`;
    const comment = 'Comment for the forwarded message';
    const {channelsPage, groupChannel, members, post, userClient} = await openGroupMessage(pw, message);
    const reply = await userClient.createPost({
        channel_id: groupChannel.id,
        message: replyMessage,
        root_id: post.id,
    });

    // # Open the thread and forward the reply with a comment
    await (await channelsPage.centerView.getPostById(post.id)).reply();
    await channelsPage.sidebarRight.toBeVisible();
    const modal = await openForward(channelsPage, await channelsPage.sidebarRight.getPostById(reply.id));
    await modal.commentInput.fill(comment);
    await expect(modal.container.locator('.post-error')).toHaveCount(0);
    await modal.forward();

    // * Verify the comment and a permalink to the reply are in the group message
    await expect(channelsPage.centerView.header.title).toContainText(members[0].username);
    await expect(channelsPage.centerView.header.title).toContainText(members[1].username);
    const forwarded = await channelsPage.getLastPost();
    await expect(forwarded.container.getByRole('link', {name: new RegExp(`/pl/${reply.id}`)})).toBeVisible();
    await expect(forwarded.container).toContainText(comment);
});

/**
 * @objective Verify the group-message forward dialog can be closed from its close button without forwarding.
 */
test(
    'MM-T4937_3 Forward post from GM (with at least 2 other users) - Cancel using X',
    {tag: '@messaging'},
    async ({pw}) => {
        const message = `Forward this message ${pw.random.id()}`;
        const {channelsPage, members, post} = await openGroupMessage(pw, message);

        // # Open Forward and close it with the dialog's close button
        const modal = await openForward(channelsPage, await channelsPage.centerView.getPostById(post.id));
        await modal.container.getByRole('button', {name: 'Close', exact: true}).click();

        // * Verify the dialog is gone and the original post is still the latest
        await modal.notToBeVisible();
        await expect(channelsPage.centerView.header.title).toContainText(members[0].username);
        const last = await channelsPage.getLastPost();
        await last.toHaveId(post.id);
        await expect(last.container).toContainText(message);
    },
);

async function openGroupMessage(pw: PlaywrightExtended, message: string) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const members = await adminClient.createUsers(team.id, 2, 'fwd-gm');
    const groupChannel = await adminClient.createGroupChannel([user.id, members[0].id, members[1].id]);
    const post = await userClient.createPost({channel_id: groupChannel.id, message});
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.gotoMessage(team.name, groupChannel.name);
    await channelsPage.toBeVisible();
    return {channelsPage, groupChannel, members, post, userClient};
}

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
