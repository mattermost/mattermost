// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, ForwardMessageModal, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, ChannelsPost, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify a root direct-message post forwards back into that conversation without a channel picker.
 */
test('MM-T4936_1 Forward root post from DM', {tag: '@messaging'}, async ({pw}) => {
    const message = `Forward this message ${pw.random.id()}`;
    const {channelsPage, otherUser, post} = await openDirectMessage(pw, message);

    // # Open Forward
    const modal = await openForward(channelsPage, await channelsPage.centerView.getPostById(post.id));

    // * Verify the message can only be shared with the other person
    await expect(modal.channelInput).toHaveCount(0);
    await expect(modal.forwardButton).toBeEnabled();
    await expect(modal.container.getByTestId('notification_forward_post')).toContainText(
        'This message is from a private conversation and can only be shared with',
    );
    await expect(modal.container.getByTestId('notification_forward_post')).toContainText(otherUser.username);

    // # Forward
    await modal.forward();

    // * Verify the conversation stays open and the new post links to the original
    await channelsPage.centerView.header.toHaveTitle(otherUser.username);
    await expectForwardedLink(channelsPage, post.id);
});

/**
 * @objective Verify a direct-message reply can be forwarded with a comment.
 */
test('MM-T4936_2 Forward reply post from DM', {tag: '@messaging'}, async ({pw}) => {
    const message = `Forward this message ${pw.random.id()}`;
    const replyMessage = `Forward this reply ${pw.random.id()}`;
    const comment = 'Comment for the forwarded message';
    const {channelsPage, dmChannel, otherUser, post, userClient} = await openDirectMessage(pw, message);
    const reply = await userClient.createPost({channel_id: dmChannel.id, message: replyMessage, root_id: post.id});

    // # Open the thread and forward the reply with a comment
    await (await channelsPage.centerView.getPostById(post.id)).reply();
    await channelsPage.sidebarRight.toBeVisible();
    const modal = await openForward(channelsPage, await channelsPage.sidebarRight.getPostById(reply.id));
    await modal.commentInput.fill(comment);
    await expect(modal.container.locator('.post-error')).toHaveCount(0);
    await modal.forward();

    // * Verify the comment and a permalink to the reply are in the direct message
    await channelsPage.centerView.header.toHaveTitle(otherUser.username);
    const forwarded = await channelsPage.getLastPost();
    await expect(forwarded.container.getByRole('link', {name: new RegExp(`/pl/${reply.id}`)})).toBeVisible();
    await expect(forwarded.container).toContainText(comment);
});

/**
 * @objective Verify Escape closes the direct-message forward dialog and leaves the original post in place.
 */
test('MM-T4936_3 Forward post from DM - Cancel using escape key', {tag: '@messaging'}, async ({pw}) => {
    const message = `Forward this message ${pw.random.id()}`;
    const {channelsPage, otherUser, page, post} = await openDirectMessage(pw, message);

    // # Open Forward and dismiss it with Escape
    const modal = await openForward(channelsPage, await channelsPage.centerView.getPostById(post.id));
    await expect(modal.cancelButton).toBeEnabled();
    await page.keyboard.press('Escape');

    // * Verify the dialog is gone and the original post is still the latest
    await modal.notToBeVisible();
    await channelsPage.centerView.header.toHaveTitle(otherUser.username);
    const last = await channelsPage.getLastPost();
    await last.toHaveId(post.id);
    await expect(last.container).toContainText(message);
});

async function openDirectMessage(pw: PlaywrightExtended, message: string) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const [otherUser] = await adminClient.createUsers(team.id, 1, 'fwd-dm');
    const dmChannel = await adminClient.createDirectChannel([user.id, otherUser.id]);
    const post = await userClient.createPost({channel_id: dmChannel.id, message});
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, `@${otherUser.username}`);
    await channelsPage.toBeVisible();
    return {adminClient, channelsPage, dmChannel, otherUser, page, post, userClient};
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
