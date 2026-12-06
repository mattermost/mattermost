// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {exactMessage, expectNotInView, scrollContainer, scrollPostList} from './helpers';

/**
 * @objective Verify a channel with a short history opens scrolled to the latest post, past the channel intro.
 */
test('MM-T2378 Channel with only a few posts opens at the bottom', {tag: '@scroll'}, async ({pw}) => {
    const {channelsPage, page, channel} = await openScrollChannel(pw);
    const {userClient} = channel;

    // # Open the channel, then post a short history that is still tall enough to scroll
    await channelsPage.goto(channel.teamName, channel.name);
    await channelsPage.toBeVisible();
    await userClient.createPost({channel_id: channel.id, message: 'This is the first post'});
    for (let i = 0; i < 40; i++) {
        await userClient.createPost({
            channel_id: channel.id,
            message: `p-${i + 1} ${'line '.repeat(12)}`,
        });
    }
    await userClient.createPost({channel_id: channel.id, message: 'This is the last post'});
    await expect(exactMessage(channelsPage.centerView.container, 'This is the last post')).toBeInViewport();

    // # Reload the channel
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the intro has scrolled out of view and the latest post is on screen
    await expect(exactMessage(channelsPage.centerView.container, 'This is the last post')).toBeInViewport();
    await expectNotInView(channelsPage.centerView.channelIntro);
    await expectNotInView(exactMessage(channelsPage.centerView.container, 'This is the first post'));
});

/**
 * @objective Verify the center channel stays at the bottom as new posts from another user arrive.
 */
test('MM-T2382 Center channel scroll', {tag: '@scroll'}, async ({pw}) => {
    const {adminClient, channelsPage, channel} = await openScrollChannel(pw);
    const {userClient} = channel;

    const other = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(channel.teamId, other.id);
    await adminClient.addToChannel(other.id, channel.id);
    const {client: otherClient} = await pw.makeClient(other);

    // # Open the channel and fill it so the first posts sit above the viewport
    await channelsPage.goto(channel.teamName, channel.name);
    await channelsPage.toBeVisible();
    await userClient.createPost({channel_id: channel.id, message: 'This is the first post'});
    for (let i = 0; i < 30; i++) {
        await userClient.createPost({channel_id: channel.id, message: `p-${i + 1}`});
    }

    // * Verify the earliest post is scrolled out of view
    await expect(exactMessage(channelsPage.centerView.container, `p-${30}`)).toBeInViewport();
    await expectNotInView(exactMessage(channelsPage.centerView.container, 'This is the first post'));

    // # Another user posts, and the channel follows those posts
    for (let i = 1; i <= 3; i++) {
        await otherClient.createPost({channel_id: channel.id, message: `Other users p-${i}`});

        // * Verify the new post is on screen and earlier posts stay scrolled away
        await expect(exactMessage(channelsPage.centerView.container, `Other users p-${i}`)).toBeInViewport();
        await expectNotInView(exactMessage(channelsPage.centerView.container, `p-${i}`));
        await expectNotInView(exactMessage(channelsPage.centerView.container, `p-${i + 1}`));
    }
});

/**
 * @objective Verify compact message display puts the author's username on the message row.
 */
test('MM-T2367 Compact view', {tag: '@scroll'}, async ({pw}) => {
    const {channelsPage, page, channel} = await openScrollChannel(pw);
    const message = 'This is the first post';

    // # Show standard message display, open the channel, and post two messages
    await channel.userClient.savePreferences(channel.userId, [
        {user_id: channel.userId, category: 'display_settings', name: 'message_display', value: 'clean'},
    ]);
    await channelsPage.goto(channel.teamName, channel.name);
    await channelsPage.toBeVisible();
    await channel.userClient.createPost({channel_id: channel.id, message});
    await channel.userClient.createPost({channel_id: channel.id, message});
    await expect(channelsPage.centerView.container.getByText(message).last()).toBeVisible();

    // * Verify the message body is only the message, without the username beside it
    const standardPost = await channelsPage.getLastPost();
    await expect(standardPost.container).not.toHaveClass(/post--compact/);
    await expect(standardPost.messageText).toHaveText(message);
    await expect(standardPost.container.locator('strong.colon')).toHaveCount(0);

    // # Switch to compact display and reopen the channel
    await channel.userClient.savePreferences(channel.userId, [
        {user_id: channel.userId, category: 'display_settings', name: 'message_display', value: 'compact'},
    ]);
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the username and message sit together on the compact row
    const compactPost = await channelsPage.getLastPost();
    await expect(compactPost.container).toHaveClass(/post--compact/);
    await expect(compactPost.container.locator('strong.colon')).toBeVisible();
    await expect(compactPost.container).toContainText(channel.username);
    await expect(compactPost.container).toContainText(message);
});

/**
 * @objective Verify membership system messages do not pull the reader away from the top of the channel.
 */
test('MM-T2374 System Messages', {tag: '@scroll'}, async ({pw}) => {
    const {adminClient, userClient, channelsPage, page, channel} = await openScrollChannel(pw);
    const firstPost = '<< This is the first post><';
    const lastPost = '<< This is the last post><';
    const filler = Array.from({length: 6}, (_, line) => `membership filler ${line}`).join('\n');

    // # Open the channel and post enough history that it can scroll
    await channelsPage.goto(channel.teamName, channel.name);
    await channelsPage.toBeVisible();
    await userClient.createPost({channel_id: channel.id, message: firstPost});
    for (let i = 0; i < 12; i++) {
        await userClient.createPost({channel_id: channel.id, message: `${filler} ${i}`});
    }
    await userClient.createPost({channel_id: channel.id, message: lastPost});
    await expect(exactMessage(channelsPage.centerView.container, lastPost)).toBeInViewport();

    // # Scroll to the top
    await scrollPostList(page, channel.id, 0);

    // * Verify the reader is at the top of the channel
    await expect(exactMessage(channelsPage.centerView.container, firstPost)).toBeInViewport();
    await expectNotInView(exactMessage(channelsPage.centerView.container, lastPost));

    // # Add members, then remove some of them
    const members = [];
    for (let i = 0; i < 3; i++) {
        const member = await pw.createNewUserProfile(adminClient, {prefix: 'member'});
        await adminClient.addToTeam(channel.teamId, member.id);
        await adminClient.addToChannel(member.id, channel.id);
        members.push(member);
    }
    await adminClient.removeFromChannel(members[0].id, channel.id);
    await adminClient.removeFromChannel(members[1].id, channel.id);
    await expect
        .poll(async () => {
            const result = await userClient.getPosts(channel.id, 0, 100);
            return Object.values(result.posts).some((post) => post.type === 'system_remove_from_channel');
        })
        .toBe(true);

    // * Verify the reader is still at the top after the system messages arrive
    expect(await scrollContainer(page, channel.id).evaluate((element) => element.scrollTop)).toBeLessThan(50);
    await expect(exactMessage(channelsPage.centerView.container, firstPost)).toBeInViewport();
    await expectNotInView(exactMessage(channelsPage.centerView.container, lastPost));
});

type ScrollChannel = {
    id: string;
    name: string;
    teamId: string;
    teamName: string;
    userId: string;
    username: string;
    userClient: Awaited<ReturnType<PlaywrightExtended['initSetup']>>['userClient'];
};

async function openScrollChannel(pw: PlaywrightExtended) {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const channel = await userClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'scroll',
            displayName: 'Scroll',
            type: 'O',
            unique: true,
        }),
    );
    const session = await pw.testBrowser.login(user);

    const opened: ScrollChannel = {
        id: channel.id,
        name: channel.name,
        teamId: team.id,
        teamName: team.name,
        userId: user.id,
        username: user.username,
        userClient,
    };

    return {adminClient, userClient, channelsPage: session.channelsPage, page: session.page, channel: opened};
}
