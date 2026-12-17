// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, ForwardMessageModal, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a root post in a public channel can be forwarded to another public channel.
 */
test(
    'MM-T4934_1 Forward root post from public channel to another public channel',
    {tag: '@messaging'},
    async ({pw}) => {
        const message = `Forward this message ${pw.random.id()}`;

        // # Create two public channels and post in the source channel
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
        await userClient.createPost({channel_id: source.id, message});

        // # Open Forward on that post
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, destination.name);
        await channelsPage.toBeVisible();
        await channelsPage.goto(team.name, source.name);
        await channelsPage.toBeVisible();
        const post = await channelsPage.centerView.getPostByText(message);
        const sourcePostId = await post.getId();
        await post.container.hover();
        await post.postMenu.openDotMenu();
        await channelsPage.postDotMenu.forwardMenuItem.click();
        const modal = new ForwardMessageModal(page.getByRole('dialog', {name: 'Forward message'}));
        await modal.toBeVisible();

        // # Choose the destination channel and forward
        await modal.selectChannel(destination.display_name);
        await modal.forward();

        // * Verify the app switches to the destination and the forwarded post previews the original
        await channelsPage.centerView.header.toHaveTitle(destination.display_name);
        const forwarded = await channelsPage.getLastPost();
        await expect(forwarded.container.getByRole('link', {name: new RegExp(`/pl/${sourcePostId}`)})).toBeVisible();
    },
);

/**
 * @objective Verify Cancel closes the forward dialog and leaves the message in the source channel.
 */
test('MM-T4935_3 Forward post from private channel - Cancel', {tag: '@messaging'}, async ({pw}) => {
    const message = `Do not forward ${pw.random.id()}`;

    // # Post in a private channel and open Forward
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
    await userClient.createPost({channel_id: channel.id, message});
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const post = await channelsPage.centerView.getPostByText(message);
    await post.container.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.forwardMenuItem.click();
    const modal = new ForwardMessageModal(page.getByRole('dialog', {name: 'Forward message'}));
    await modal.toBeVisible();

    // # Cancel
    await modal.cancel();

    // * Verify the dialog is gone and the original post is still the latest in this channel
    await modal.notToBeVisible();
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    const last = await channelsPage.getLastPost();
    await expect(last.container).toContainText(message);
    await expect(last.postPreview).toHaveCount(0);
});
