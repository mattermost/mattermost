// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    exactMessage,
    expectVisibleEndsStay,
    scrollPostList,
    visibleMessageEnds,
    waitForWebsocketFrame,
    watchWebsocket,
} from './helpers';

const multiline = `A
    multiline
    message`;

/**
 * @objective Verify deleting a multiline post that is off screen does not move the post list.
 */
test('MM-T2372 Post list does not scroll when the offscreen post is deleted', {tag: '@scroll'}, async ({pw}) => {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const channel = await userClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'scroll-delete',
            displayName: 'Scroll delete',
            type: 'O',
            unique: true,
        }),
    );

    // # Open the channel, then have another user hide a multiline post under later messages
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, other.id);
    await adminClient.addToChannel(other.id, channel.id);
    const {client: otherClient} = await pw.makeClient(other);
    const {channelsPage, page} = await pw.testBrowser.login(user);
    const frames = watchWebsocket(page);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const multilinePost = await otherClient.createPost({channel_id: channel.id, message: multiline});
    for (let i = 0; i < 30; i++) {
        await otherClient.createPost({channel_id: channel.id, message: `Other users p-${i}`});
    }
    await expect(exactMessage(channelsPage.centerView.container, 'Other users p-29')).toBeVisible();

    // # Scroll to the bottom, where the multiline post is off screen
    await scrollPostList(page, channel.id, 1);
    const before = await visibleMessageEnds(page, channel.id);

    // * Verify the multiline post is not in the visible range
    expect(before.first).not.toBe('');
    expect(before.last).not.toBe('');
    expect(`${before.first} ${before.last}`).not.toContain('multiline');

    // # Delete the off-screen multiline post
    await otherClient.deletePost(multilinePost.id);
    await waitForWebsocketFrame(frames, ['post_deleted', multilinePost.id]);

    // * Verify the posts on screen do not move
    await expectVisibleEndsStay(page, channel.id, before);
});
