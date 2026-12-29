// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';

import {expectLastPostText, gotoChannelAs} from './helpers';

/**
 * @objective Verify /join redirects the user to the joined channel.
 */
test('MM-T683 /join', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherChannel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'other-channel', displayName: 'Other Channel', unique: true}),
    );
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');

    // # Type "/join ~other-channel"
    await channelsPage.centerView.postMessage(`/join ~${otherChannel.name} `);

    // * The user is redirected to the joined channel
    await expect(channelsPage.centerView.header.title).toContainText(otherChannel.display_name);
});

/**
 * @objective Verify /me posts a system-formatted message from the current user.
 */
test('MM-T684 /me', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');
    const message = pw.random.id();

    // # Type "/me message"
    await channelsPage.centerView.postMessage(`/me ${message}`);

    // * The message is posted by the user, formatted like a system message
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByRole('button', {name: user.username}).first()).toBeVisible();
    await expect(lastPost.messageText).toHaveText(message);
    await expect(lastPost.container).toHaveClass(/post--system/);
});

/**
 * @objective Verify /me is not case sensitive.
 */
test('MM-T685 /me not case-sensitive', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');
    const message = pw.random.id();

    // # Type "/Me message"
    await channelsPage.centerView.postMessage(`/Me ${message}`);

    // * The message is posted by the user
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByRole('button', {name: user.username}).first()).toBeVisible();
    await expect(lastPost.messageText).toHaveText(message);
});

/**
 * @objective Verify /me in the RHS is formatted as a current-user post, with a lower opacity for the reply.
 */
test('MM-T2345 /me on RHS', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // Replies only show in the center channel when collapsed reply threads are off
    const {restore} = await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});
    try {
        const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'town-square');

        // # Post a root message and open its thread in the RHS
        const rootMessage = 'root message';
        await channelsPage.centerView.postMessage(rootMessage);
        const rootPost = await channelsPage.getLastPost();
        await rootPost.reply();
        await channelsPage.sidebarRight.toBeVisible();
        const rootId = await rootPost.getId();

        // * The root post, in RHS and center, is from the current user with full opacity
        for (const post of [
            await channelsPage.sidebarRight.getPostById(rootId),
            await channelsPage.centerView.getPostById(rootId),
        ]) {
            await expect(post.container).toHaveClass(/current--user/);
            await expect(post.container).toContainText(user.username);
            await expect(post.container.getByText(rootMessage)).toHaveCSS('color', 'rgb(63, 67, 80)');
        }

        // # Post "/me reply" in the RHS
        const message = 'reply';
        await channelsPage.sidebarRight.postMessage(`/me ${message} `);

        // * The reply, in RHS and center, is from the current user with lower opacity
        const rhsReply = await channelsPage.sidebarRight.getLastPost();
        const replyId = await rhsReply.getId();
        for (const post of [
            await channelsPage.sidebarRight.getPostById(replyId),
            await channelsPage.centerView.getPostById(replyId),
        ]) {
            await expect(post.container).toHaveClass(/current--user/);
            await expect(post.container.getByText(message)).toHaveCSS('color', 'rgba(63, 67, 80, 0.75)');
        }
    } finally {
        await restore();
    }
});

/**
 * @objective Verify /mute with an unknown channel shows an error that links to the channel handle docs.
 */
test('MM-T710 /mute error message', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');
    const invalidChannel = `invalid-channel-${pw.random.id()}`;

    // # Type /mute with an unknown channel
    await channelsPage.centerView.postMessage(`/mute ${invalidChannel} `);

    // * An error message is returned
    await expectLastPostText(
        channelsPage,
        `Could not find the channel ${invalidChannel}. Please use the channel handle to identify channels.`,
    );

    // * "channel handle" links to the docs
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByRole('link', {name: 'channel handle'})).toHaveAttribute(
        'href',
        'https://docs.mattermost.com/messaging/managing-channels.html#naming-a-channel',
    );
});

/**
 * @objective Verify slash command help stays visible in the autocomplete for a system slash command.
 */
test('MM-T2834 Slash command help stays visible for system slash command', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');
    const postCreate = channelsPage.centerView.postCreate;

    // # Type the rename slash command in the textbox
    await postCreate.input.fill('/rename ');

    // * The [text] help is still visible in the suggestion list
    await expect(postCreate.suggestionList).toBeVisible();
    await expect(postCreate.suggestionList.getByText('[text]').first()).toBeVisible();

    // # Append Hello and hit enter
    await postCreate.input.pressSequentially('Hello');
    await postCreate.input.press('Enter');

    // * The textbox is empty
    await expect(postCreate.input).toHaveValue('');
});
