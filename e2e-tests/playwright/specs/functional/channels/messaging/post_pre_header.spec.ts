// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, ChannelsPost} from '@mattermost/playwright-lib';

/**
 * @objective Verify saving a post shows a Saved pre-header that opens saved messages, and unsaving removes it.
 */
test('MM-T3352 Properly handle Saved Posts', {tag: '@messaging'}, async ({pw}) => {
    const message = `test for saved post ${pw.random.id()}`;
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a message
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();

    // * Verify there is no pre-header yet
    await expect(post.container.locator('.post-pre-header')).toHaveCount(0);

    // # Save the post from its hover menu
    await post.hover();
    await post.postMenu.saveButton.click();

    // * Verify the Saved pre-header opens saved messages for Off-Topic
    await expectSavedHeader(channelsPage, post, message);
    const saved = channelsPage.searchResultsPanel.getResultByText(message);
    await expect(saved.locator('.search-channel__name')).toHaveText('Off-Topic');
    await pageClose(channelsPage);

    // # Unsave the post
    await post.hover();
    await post.postMenu.saveButton.click();

    // * Verify the pre-header and saved highlight are gone
    await expect(post.container.locator('.post-pre-header')).toHaveCount(0);
    await expect(post.container).not.toHaveClass(/post--pinned-or-flagged/);
});

/**
 * @objective Verify pinning adds a Pinned pre-header that opens pinned messages, and unpinning removes it.
 */
test('MM-T3353 Unpinning and pinning a post removes and adds badge', {tag: '@messaging'}, async ({pw}) => {
    const message = `test for pinning/unpinning a post ${pw.random.id()}`;
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post and pin a message
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    await expect(post.container.locator('.post-pre-header')).toHaveCount(0);
    await pin(channelsPage, post);

    // * Verify the pinned highlight, pin icon, and Pinned link
    await expect(post.container).toHaveClass(/post--pinned-or-flagged/);
    const header = post.container.locator('.post-pre-header');
    await expect(header.locator('.icon-pin')).toBeVisible();
    await expect(header.locator('.post-pre-header__text-container')).toHaveText('Pinned');
    await expect(channelsPage.searchResultsPanel.container).toHaveCount(0);

    // # Open pinned messages from the pre-header
    await header.getByRole('link', {name: 'Pinned', exact: true}).click();

    // * Verify pinned messages lists the post without its own pre-header
    await channelsPage.searchResultsPanel.toBeVisible();
    await expect(channelsPage.searchResultsPanel.container).toContainText('Pinned messages');
    await expect(channelsPage.searchResultsPanel.container).toContainText('Off-Topic');
    const result = channelsPage.searchResultsPanel.getResultByText(message);
    await expect(result).toContainText(message);
    await expect(result.locator('.post-pre-header')).toHaveCount(0);
    await pageClose(channelsPage);

    // # Unpin the post
    await unpin(channelsPage, post);

    // * Verify the pre-header and highlight are gone
    await expect(post.container.locator('.post-pre-header')).toHaveCount(0);
    await expect(post.container).not.toHaveClass(/post--pinned-or-flagged/);
});

/**
 * @objective Verify a post that is both pinned and saved shows both badges, and each sidebar keeps only the other badge.
 */
test('MM-T3354 Handle posts that are both pinned and saved', {tag: '@messaging'}, async ({pw}) => {
    const message = `test both pinned and saved ${pw.random.id()}`;
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Pin and save a post
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    await pin(channelsPage, post);
    await post.hover();
    await post.postMenu.saveButton.click();

    // * Verify the pre-header shows the pin icon, the saved icon, and both links
    await expect(post.container).toHaveClass(/post--pinned-or-flagged/);
    const header = post.container.locator('.post-pre-header');
    await expect(header.locator('.icon-pin')).toBeVisible();
    await expect(header.locator('svg[aria-label="Saved Icon"]')).toBeVisible();
    const links = header.locator('.post-pre-header__text-container').getByRole('link');
    await expect(links).toHaveCount(2);
    await expect(links.nth(0)).toHaveText('Pinned');
    await expect(links.nth(1)).toHaveText('Saved');

    // # Open saved messages from the pre-header
    await links.nth(1).click();

    // * Verify the saved result keeps only the Pinned badge
    const saved = channelsPage.searchResultsPanel.getResultByText(message);
    await expect(saved.locator('.post-pre-header__text-container')).toHaveText('Pinned');

    // # Open pinned messages from that badge
    await saved.locator('.post-pre-header__text-container').getByRole('link', {name: 'Pinned'}).click();

    // * Verify the pinned result keeps only the Saved badge
    const pinned = channelsPage.searchResultsPanel.getResultByText(message);
    await expect(pinned.locator('.post-pre-header__text-container')).toHaveText('Saved');

    // # Search for the message
    await channelsPage.searchFor(message);

    // * Verify search results show both badges
    await expect(channelsPage.searchResultsPanel.container).toContainText('Search Results');
    const found = channelsPage.searchResultsPanel.getResultByText(message);
    const foundLinks = found.locator('.post-pre-header__text-container').getByRole('link');
    await expect(foundLinks).toHaveCount(2);
    await expect(foundLinks.nth(0)).toHaveText('Pinned');
    await expect(foundLinks.nth(1)).toHaveText('Saved');
});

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

async function expectSavedHeader(channelsPage: ChannelsPage, post: ChannelsPost, message: string) {
    await post.hover();
    await expect(post.postMenu.saveButton).toHaveAttribute('aria-label', 'remove from saved');
    await expect(post.container).toHaveClass(/post--pinned-or-flagged/);
    const header = post.container.locator('.post-pre-header');
    await expect(header).toBeVisible();
    await expect(header.locator('svg[aria-label="Saved Icon"]')).toBeVisible();
    await expect(header.locator('.post-pre-header__text-container')).toHaveText('Saved');
    await expect(channelsPage.searchResultsPanel.container).toHaveCount(0);
    await header.getByRole('link', {name: 'Saved', exact: true}).click();
    await channelsPage.searchResultsPanel.toBeVisible();
    await expect(channelsPage.searchResultsPanel.container).toContainText('Saved messages');
    const result = channelsPage.searchResultsPanel.getResultByText(message);
    await expect(result).toContainText(message);
    await expect(result.locator('.post-pre-header')).toHaveCount(0);
}

async function pageClose(channelsPage: ChannelsPage) {
    await channelsPage.page.locator('#searchResultsCloseButton').click();
    await channelsPage.searchResultsPanel.notToBeVisible();
}
