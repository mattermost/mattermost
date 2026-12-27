// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, ForwardMessageModal, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, ChannelsPost, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify a long forward comment is rejected when it exceeds the post limit, then forwards with a shorter comment that can be expanded.
 */
test(
    'MM-T4934_2 Forward root post from public channel to another public channel, long comment',
    {tag: '@messaging'},
    async ({pw}) => {
        const {channelsPage, page, destination, post, userClient} = await setupPublicForward(pw);
        const config = await userClient.getClientConfig();
        const maxPostSize = parseInt(config.MaxPostSize, 10);
        const comment = 'M'.repeat(6000);

        // # Open Forward and choose the destination
        const modal = await openForward(channelsPage, await channelsPage.centerView.getPostById(post.id));
        await expect(modal.forwardButton).toBeDisabled();
        await modal.selectChannel(destination.display_name);

        // # Enter a comment longer than the limit
        await modal.commentInput.fill('M'.repeat(maxPostSize));

        // * Verify the comment is rejected and Forward stays disabled
        await expect(modal.container.locator('.post-error')).toContainText('Your message is too long.');
        await expect(modal.forwardButton).toBeDisabled();

        // # Enter a long comment that still fits
        await modal.commentInput.fill(comment);
        await expect(modal.container.locator('.post-error')).toHaveCount(0);
        await expect(modal.forwardButton).toBeEnabled();
        await modal.forward();

        // * Verify the destination shows the comment, its show-more control, and a permalink to the original
        await channelsPage.centerView.header.toHaveTitle(destination.display_name);
        const forwarded = await expectForwardedLink(channelsPage, post.id);
        await expect(forwarded.container).toContainText(comment);
        const showMore = forwarded.container.locator('#showMoreButton');
        await expect(showMore).toContainText('Show more');
        await showMore.click();
        await expect(showMore).toContainText('Show less');
        await showMore.click();
        await expect(showMore).toContainText('Show more');
        await expect(page).toHaveURL(new RegExp(`/${destination.name}`));
    },
);

/**
 * @objective Verify a reply in a public channel can be forwarded to another public channel.
 */
test(
    'MM-T4934_3 Forward reply post from public channel to another public channel',
    {tag: '@messaging'},
    async ({pw}) => {
        const replyMessage = `Forward this reply ${pw.random.id()}`;
        const setup = await setupPublicForward(pw);
        const reply = await setup.userClient.createPost({
            channel_id: setup.source.id,
            message: replyMessage,
            root_id: setup.post.id,
        });

        // # Open the thread and forward the reply
        await (await setup.channelsPage.centerView.getPostById(setup.post.id)).reply();
        await setup.channelsPage.sidebarRight.toBeVisible();
        const modal = await openForward(
            setup.channelsPage,
            await setup.channelsPage.sidebarRight.getPostById(reply.id),
        );
        await modal.selectChannel(setup.destination.display_name);
        await modal.forward();

        // * Verify the destination has a permalink to the reply
        await setup.channelsPage.centerView.header.toHaveTitle(setup.destination.display_name);
        await expectForwardedLink(setup.channelsPage, reply.id);
    },
);

/**
 * @objective Verify a public-channel reply can be forwarded from global threads.
 */
test('MM-T4934_4 Forward public channel post from global threads', {tag: '@messaging'}, async ({pw}) => {
    const replyMessage = `Forward this reply ${pw.random.id()}`;
    const setup = await setupPublicForward(pw);
    const reply = await setup.userClient.createPost({
        channel_id: setup.source.id,
        message: replyMessage,
        root_id: setup.post.id,
    });

    // # Open the thread from global threads and forward the reply
    await setup.threadsPage.goto(setup.team.name);
    await setup.threadsPage.toBeVisible();
    await setup.threadsPage.selectThread(setup.message);
    const replyPost = await setup.threadsPage.getLastPost();
    await replyPost.toContainText(replyMessage);
    const modal = await openForward(setup.channelsPage, replyPost);
    await modal.selectChannel(setup.destination.display_name);
    await modal.forward();

    // * Verify the app opens the destination with a permalink to the reply
    await setup.channelsPage.centerView.header.toHaveTitle(setup.destination.display_name);
    await expectForwardedLink(setup.channelsPage, reply.id);
});

/**
 * @objective Verify a public-channel post can be forwarded to a private channel.
 */
test('MM-T4934_6 Forward public channel post to Private channel', {tag: '@messaging'}, async ({pw}) => {
    const setup = await setupPublicForward(pw);
    const privateChannel = await setup.adminClient.createChannel(
        pw.random.channel({
            teamId: setup.team.id,
            name: 'fwd-private-dst',
            displayName: 'Forward Private Dest',
            type: 'P',
            unique: true,
        }),
    );
    await setup.adminClient.addToChannel(setup.user.id, privateChannel.id);

    // # Forward the root post to the private channel
    const modal = await openForward(setup.channelsPage, await setup.channelsPage.centerView.getPostById(setup.post.id));
    await modal.selectChannel(privateChannel.display_name);
    await modal.forward();

    // * Verify the private channel opens with a permalink to the original post
    await setup.channelsPage.centerView.header.toHaveTitle(privateChannel.display_name);
    await expectForwardedLink(setup.channelsPage, setup.post.id);
});

/**
 * @objective Verify a public-channel post can be forwarded to a group message.
 */
test('MM-T4934_7 Forward public channel post to GM', {tag: '@messaging'}, async ({pw}) => {
    const setup = await setupPublicForward(pw);
    const members = await setup.adminClient.createUsers(setup.team.id, 2, 'fwd-gm');
    await setup.adminClient.createGroupChannel([setup.user.id, members[0].id, members[1].id]);

    // # Forward the root post to the group message
    const modal = await openForward(setup.channelsPage, await setup.channelsPage.centerView.getPostById(setup.post.id));
    await modal.selectChannel(members[0].username);
    await modal.forward();

    // * Verify the group message opens with a permalink to the original post
    await expect(setup.channelsPage.centerView.header.title).toContainText(members[0].username);
    await expect(setup.channelsPage.centerView.header.title).toContainText(members[1].username);
    await expectForwardedLink(setup.channelsPage, setup.post.id);
});

/**
 * @objective Verify a public-channel post can be forwarded to a direct message.
 */
test('MM-T4934_8 Forward public channel post to DM', {tag: '@messaging'}, async ({pw}) => {
    const setup = await setupPublicForward(pw);
    const [otherUser] = await setup.adminClient.createUsers(setup.team.id, 1, 'fwd-dm');
    await setup.adminClient.createDirectChannel([setup.user.id, otherUser.id]);

    // # Forward the root post to the direct message
    const modal = await openForward(setup.channelsPage, await setup.channelsPage.centerView.getPostById(setup.post.id));
    await modal.selectChannel(otherUser.username);
    await modal.forward();

    // * Verify the direct message opens with a permalink to the original post
    await setup.channelsPage.centerView.header.toHaveTitle(otherUser.username);
    await expectForwardedLink(setup.channelsPage, setup.post.id);
});

async function setupPublicForward(pw: PlaywrightExtended) {
    const message = `Forward this message ${pw.random.id()}`;
    const {user, team, adminClient, userClient} = await pw.initSetup();
    const source = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'fwd-src',
            displayName: 'Forward Source',
            type: 'O',
            unique: true,
        }),
    );
    const destination = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'fwd-dst',
            displayName: 'Forward Destination',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, source.id);
    await adminClient.addToChannel(user.id, destination.id);
    const post = await userClient.createPost({channel_id: source.id, message});
    const {channelsPage, page, threadsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, source.name);
    await channelsPage.toBeVisible();
    return {adminClient, channelsPage, destination, message, page, post, source, team, threadsPage, user, userClient};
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
    return forwarded;
}
