// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, ChannelsPost} from '@mattermost/playwright-lib';

/**
 * @objective Verify Save and Remove from Saved in the post menu flag and unflag a post.
 */
test('MM-T4948_1 Save menu item should save post', {tag: '@messaging'}, async ({pw}) => {
    const message = `save-menu-${pw.random.id()}`;
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Save the post from the dot menu
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.saveMenuItem.click();

    // * Verify the post is saved
    await expectSaved(channelsPage, post, message);

    // # Remove it from saved from the dot menu
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.removeFromSavedMenuItem.click();

    // * Verify the post is no longer saved
    await expectUnsaved(channelsPage, post, message);
});

/**
 * @objective Verify the S hotkey in the open post menu saves and unsaves a post.
 */
test('MM-T4948_2 Save hotkey should save post', {tag: '@messaging'}, async ({pw}) => {
    const message = `save-hotkey-${pw.random.id()}`;
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open the dot menu and press S
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    await post.hover();
    await post.postMenu.openDotMenu();
    await page.keyboard.press('s');

    // * Verify the post is saved
    await expectSaved(channelsPage, post, message);

    // # Open the dot menu and press S again
    await post.hover();
    await post.postMenu.openDotMenu();
    await page.keyboard.press('s');

    // * Verify the post is no longer saved
    await expectUnsaved(channelsPage, post, message);
});

async function expectSaved(channelsPage: ChannelsPage, post: ChannelsPost, message: string) {
    await post.hover();
    await expect(post.postMenu.saveButton).toHaveAttribute('aria-label', 'remove from saved');
    await post.postMenu.openDotMenu();
    await expect(channelsPage.postDotMenu.removeFromSavedMenuItem).toBeVisible();
    await channelsPage.page.keyboard.press('Escape');
    await expect(post.container).toHaveClass(/post--pinned-or-flagged/);
    const header = post.container.locator('.post-pre-header');
    await expect(header.locator('svg[aria-label="Saved Icon"]')).toBeVisible();
    await expect(header.locator('.post-pre-header__text-container')).toHaveText('Saved');
    await expect(channelsPage.searchResultsPanel.container).toHaveCount(0);

    // # Open saved messages from the pre-header
    await header.getByText('Saved', {exact: true}).click();
    await channelsPage.searchResultsPanel.toBeVisible();
    await expect(channelsPage.searchResultsPanel.container).toContainText('Saved messages');
    const result = channelsPage.searchResultsPanel.getResultByText(message);
    await expect(result).toContainText(message);
    await expect(result.locator('.post-pre-header')).toHaveCount(0);
    await channelsPage.page.locator('#searchResultsCloseButton').click();
    await channelsPage.searchResultsPanel.notToBeVisible();
}

async function expectUnsaved(channelsPage: ChannelsPage, post: ChannelsPost, message: string) {
    await post.hover();
    await expect(post.postMenu.saveButton).toHaveAttribute('aria-label', 'save message');
    await post.postMenu.openDotMenu();
    await expect(channelsPage.postDotMenu.saveMenuItem).toBeVisible();
    await channelsPage.page.keyboard.press('Escape');
    await expect(post.container).not.toHaveClass(/post--pinned-or-flagged/);
    await expect(post.container.locator('.post-pre-header')).toHaveCount(0);
    const searched = channelsPage.page.waitForResponse(
        (response) => response.url().includes('/posts/flagged') && response.ok(),
    );
    await channelsPage.globalHeader.openSavedMessages();
    await searched;
    await channelsPage.searchResultsPanel.toBeVisible();
    await expect(channelsPage.searchResultsPanel.container).toContainText('Saved messages');
    await expect(channelsPage.searchResultsPanel.getResultByText(message)).toHaveCount(0);
    await channelsPage.page.locator('#searchResultsCloseButton').click();
    await channelsPage.searchResultsPanel.notToBeVisible();
}
