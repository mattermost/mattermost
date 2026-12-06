// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    expectVisibleEndsStay,
    scrollPostList,
    scrollUntilTextOffscreen,
    visibleMessageEnds,
    waitForWebsocketFrame,
    watchWebsocket,
} from './helpers';

const attachmentMessage = 'Bla-bla-bla';

/**
 * @objective Verify deleting an image post that is above the viewport does not move the post list.
 */
test(
    'MM-T2373_1 Post list does not scroll when the offscreen-above post with image attachment is deleted',
    {tag: '@scroll'},
    async ({pw}) => {
        const {page, channelId, otherClient, frames} = await openChannelWithOtherUser(pw);

        // # The other user posts an image, then enough messages to push it off screen
        const attachment = await otherClient.createTestPost({channel_id: channelId, message: attachmentMessage}, [
            'huge-image.jpg',
        ]);
        for (let i = 0; i < 30; i++) {
            await otherClient.createPost({channel_id: channelId, message: `Other users p-${i}`});
        }
        await expect(page.locator('.post-message__text').getByText('Other users p-29', {exact: true})).toBeVisible();

        // # Load the top, then leave the image post above the viewport
        await scrollPostList(page, channelId, 0);
        await scrollUntilTextOffscreen(page, channelId, attachmentMessage, 'above');
        const before = await visibleMessageEnds(page, channelId);

        // * Verify the image post is not what the reader is looking at
        expect(before.first).not.toBe('');
        expect(before.last).not.toBe('');
        expect(before.first).not.toContain(attachmentMessage);
        expect(before.last).not.toContain(attachmentMessage);

        // # Delete the image post
        await otherClient.deletePost(attachment.id);
        await waitForWebsocketFrame(frames, ['post_deleted', attachment.id]);

        // * Verify the posts on screen do not move
        await expectVisibleEndsStay(page, channelId, before);
    },
);

/**
 * @objective Verify deleting an image post that is below the viewport does not move the post list.
 */
test(
    'MM-T2373_2 Post list does not scroll when the offscreen-below post with image attachment is deleted',
    {tag: '@scroll'},
    async ({pw}) => {
        const {page, channelId, otherClient, frames} = await openChannelWithOtherUser(pw);

        // # The other user posts a page of messages, then an image at the end
        for (let i = 0; i < 30; i++) {
            await otherClient.createPost({channel_id: channelId, message: `Other users p-${i}`});
        }
        const attachment = await otherClient.createTestPost({channel_id: channelId, message: attachmentMessage}, [
            'huge-image.jpg',
        ]);
        await expect(
            page.locator('.post-message__text').getByText(attachmentMessage, {exact: true}),
        ).toBeVisible();

        // # Scroll so the image post is below the viewport
        await scrollUntilTextOffscreen(page, channelId, attachmentMessage, 'below');
        const before = await visibleMessageEnds(page, channelId);

        // * Verify the image post is not what the reader is looking at
        expect(before.first).not.toBe('');
        expect(before.last).not.toBe('');
        expect(before.first).not.toContain(attachmentMessage);
        expect(before.last).not.toContain(attachmentMessage);

        // # Delete the image post
        await otherClient.deletePost(attachment.id);
        await waitForWebsocketFrame(frames, ['post_deleted', attachment.id]);

        // * Verify the posts on screen do not move
        await expectVisibleEndsStay(page, channelId, before);
    },
);

async function openChannelWithOtherUser(pw: PlaywrightExtended) {
    const {adminClient, user, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'scroll-image',
            displayName: 'Scroll image',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const other = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, other.id);
    await adminClient.addToChannel(other.id, channel.id);
    const {client: otherClient} = await pw.makeClient(other);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    const frames = watchWebsocket(page);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    return {
        page,
        channelId: channel.id,
        otherClient,
        frames,
    };
}
