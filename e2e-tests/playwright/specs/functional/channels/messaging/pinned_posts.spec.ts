// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, ChannelsPost, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify pinning a post lists it under pinned messages, with the badge only in the center channel.
 */
test('MM-T2167 Pin a post, view pinned posts', {tag: '@messaging'}, async ({pw}) => {
    const message = `This is a post that is going to be pinned. ${pw.random.id()}`;
    const {channelsPage, channel} = await openFreshChannel(pw, 'Pin View');

    // # Pin a post and open pinned messages
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    await pin(channelsPage, post);
    await channelsPage.centerView.header.openPinnedMessages();

    // * Verify the pinned list names the channel and shows the post without a center-style badge
    await expect(channelsPage.searchResultsPanel.container).toContainText('Pinned messages');
    await expect(channelsPage.searchResultsPanel.container).toContainText(channel.display_name);
    await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
    await expect(post.container.getByText('Pinned', {exact: true})).toBeVisible();
    await expect(
        channelsPage.searchResultsPanel.getResultByText(message).getByText('Pinned', {exact: true}),
    ).toHaveCount(0);
});

/**
 * @objective Verify unpinning a post removes it from the pinned messages list and removes its badge.
 */
test('MM-T2168 Un-pin a post, disappears from pinned posts RHS', {tag: '@messaging'}, async ({pw}) => {
    const message = `This is a post that is going to be pinned then removed. ${pw.random.id()}`;
    const {channelsPage} = await openFreshChannel(pw, 'Pin Remove');

    // # Pin a post and open pinned messages
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    await pin(channelsPage, post);
    await expect(post.container.getByText('Pinned', {exact: true})).toBeVisible();
    await channelsPage.centerView.header.openPinnedMessages();
    await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();

    // # Unpin it from the center channel
    await unpin(channelsPage, post);

    // * Verify it leaves the pinned list and loses the badge
    await expect(channelsPage.searchResultsPanel.getResultByText(message)).toHaveCount(0);
    await expect(post.container.getByText('Pinned', {exact: true})).toHaveCount(0);
});

/**
 * @objective Verify unpinning a post removes the Pinned badge from search results while the result stays listed.
 */
test(
    'MM-T2169 Un-pinning a post in center also removes badge from *search results* RHS',
    {tag: '@messaging'},
    async ({pw}) => {
        const message = `Hello ${pw.random.id()}`;
        const {channelsPage} = await openFreshChannel(pw, 'Pin Search');

        // # Pin a post and search for it
        await channelsPage.postMessage(message);
        const post = await channelsPage.getLastPost();
        await pin(channelsPage, post);
        await channelsPage.searchFor(message);

        // * Verify the search result shows the Pinned badge
        const result = channelsPage.searchResultsPanel.getResultByText(message);
        await expect(result.getByText('Pinned', {exact: true})).toBeVisible();

        // # Unpin the post
        await unpin(channelsPage, post);

        // * Verify the result remains and the badge is gone
        await expect(result).toBeVisible();
        await expect(result.getByText('Pinned', {exact: true})).toHaveCount(0);
    },
);

/**
 * @objective Verify unpinning from permalink view removes the Pinned badge in the center channel and in saved messages.
 */
test(
    'MM-T2170 Un-pinning a post in *permalink* view also removes badge from saved posts RHS',
    {tag: '@messaging'},
    async ({pw}) => {
        const message = `Permalink post. ${pw.random.id()}`;
        const {channelsPage} = await openFreshChannel(pw, 'Pin Permalink');

        // # Pin and save a post, then jump to it from saved messages
        await channelsPage.postMessage(message);
        const post = await channelsPage.getLastPost();
        await pin(channelsPage, post);
        await post.hover();
        await post.postMenu.saveButton.click();
        await channelsPage.globalHeader.openSavedMessages();
        await channelsPage.searchResultsPanel.jumpToResultWithText(message);

        // * Verify the center post is highlighted
        await expect(post.container).toHaveClass(/post--highlight/);

        // # Unpin it from permalink view
        await unpin(channelsPage, post);

        // * Verify the badge is gone in the center channel and in saved messages
        await expect(post.container.getByText('Pinned', {exact: true})).toHaveCount(0);
        await expect(
            channelsPage.searchResultsPanel.getResultByText(message).getByText('Pinned', {exact: true}),
        ).toHaveCount(0);
    },
);

/**
 * @objective Verify pinning and unpinning in the center channel adds and removes the Pinned badge in saved messages.
 */
test(
    'MM-T2171 Un-pinning and pinning a post in center also removes and adds badge in *saved posts* RHS',
    {tag: '@messaging'},
    async ({pw}) => {
        const message = `pinned then removed, then pinned again ${pw.random.id()}`;
        const {channelsPage} = await openFreshChannel(pw, 'Pin Saved');

        // # Pin, save, and open saved messages
        await channelsPage.postMessage(message);
        const post = await channelsPage.getLastPost();
        await pin(channelsPage, post);
        await post.hover();
        await post.postMenu.saveButton.click();
        await channelsPage.globalHeader.openSavedMessages();
        const result = channelsPage.searchResultsPanel.getResultByText(message);
        await expect(result.getByText('Pinned', {exact: true})).toBeVisible();

        // # Unpin in the center channel
        await unpin(channelsPage, post);

        // * Verify the badge is gone in both places
        await expect(post.container.getByText('Pinned', {exact: true})).toHaveCount(0);
        await expect(result.getByText('Pinned', {exact: true})).toHaveCount(0);

        // # Pin it again
        await pin(channelsPage, post);

        // * Verify the badge returns in both places
        await expect(post.container.getByText('Pinned', {exact: true})).toBeVisible();
        await expect(result.getByText('Pinned', {exact: true})).toBeVisible();
    },
);

/**
 * @objective Verify a pinned parent is listed in pinned messages and an unpinned reply is not.
 */
test(
    'MM-T2172 Non-pinned replies do not appear with parent post in pinned posts RHS',
    {tag: '@messaging'},
    async ({pw}) => {
        const message = `This is a post that is going to be pinned and replied. ${pw.random.id()}`;
        const reply = `This is a reply ${pw.random.id()}`;
        const {channelsPage} = await openFreshChannel(pw, 'Pin Reply');

        // # Pin a post and reply to it
        await channelsPage.postMessage(message);
        const post = await channelsPage.getLastPost();
        await pin(channelsPage, post);
        await post.reply();
        await channelsPage.sidebarRight.postMessage(reply);

        // # Open pinned messages
        await channelsPage.centerView.header.openPinnedMessages();

        // * Verify the parent is listed and the reply is not
        await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
        await expect(channelsPage.searchResultsPanel.getResultByText(reply)).toHaveCount(0);
    },
);

async function openFreshChannel(pw: PlaywrightExtended, name: string) {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `${name} ${Date.now()}`);
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    return {channelsPage, channel};
}

async function pin(channelsPage: ChannelsPage, post: ChannelsPost) {
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.pinToChannelMenuItem.click();
}

async function unpin(channelsPage: ChannelsPage, post: ChannelsPost) {
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.unpinFromChannelMenuItem.click();
}
