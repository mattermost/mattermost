// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify clicking a post timestamp opens permalink view, highlights the post, then returns to the channel.
 */
test('should render permalink view on click of post timestamp at center view', {tag: '@messaging'}, async ({pw}) => {
    const message = `test for permalink ${pw.random.id()}`;
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a message
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();

    // * Verify the post is not highlighted yet
    await expect(post.container).not.toHaveClass(/post--highlight/);

    // # Click the post timestamp
    await page.locator(`#CENTER_time_${postId}`).click();

    // * Verify the permalink URL highlights the post, then the channel URL returns and the highlight fades
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic/${postId}`));
    await expect(post.container).toHaveClass(/post--highlight/);
    await expect(page).not.toHaveURL(new RegExp(`/${postId}`), {timeout: pw.duration.ten_sec});
    await expect(post.container).not.toHaveClass(/post--highlight/);
});

/**
 * @objective Verify the post dot menu opens from its icon and closes when focus moves to the message box.
 */
test('should open dropdown menu on click of dot menu icon', {tag: '@messaging'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a message
    await channelsPage.postMessage(`test for dropdown menu ${pw.random.id()}`);
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    const dotButton = page.locator(`#CENTER_button_${postId}`);

    // * Verify the dot menu button and menu are hidden before hover
    await expect(dotButton).not.toBeVisible();
    await expect(channelsPage.postDotMenu.container).toHaveCount(0);

    // # Open the dot menu
    await post.hover();
    await post.postMenu.openDotMenu();

    // * Verify the menu is open. The open menu hides the trigger from the accessibility tree, so check its id.
    await channelsPage.postDotMenu.toBeVisible();
    await expect(dotButton).toBeVisible();

    // # Dismiss it. Opening with the keyboard leaves the post as the active section, which keeps the
    // button on screen, so click the header to clear that and then focus the message box.
    await channelsPage.postDotMenu.close();
    await channelsPage.centerView.header.title.click();
    await channelsPage.centerView.postCreate.input.focus();

    // * Verify the menu and its button are hidden again
    await expect(channelsPage.postDotMenu.container).toHaveCount(0);
    await expect(dotButton).not.toBeVisible();
});

/**
 * @objective Verify the reaction icon opens the emoji picker and focusing the message box closes it.
 */
test('should open and close Emoji Picker on click of reaction icon', {tag: '@messaging'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a message
    await channelsPage.postMessage(`test for reaction and emoji picker ${pw.random.id()}`);
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    const reactionButton = page.locator(`#CENTER_reaction_${postId}`);

    // * Verify the reaction control and emoji picker are hidden
    await expect(reactionButton).not.toBeVisible();
    await channelsPage.reactionEmojiPicker.notToBeVisible();

    // # Open the reaction picker
    await post.openReactionPicker();

    // * Verify the reaction control is active and the picker is open
    await expect(reactionButton).toBeVisible();
    await expect(reactionButton).toHaveClass(/post-menu__item--active/);
    await expect(reactionButton).toHaveClass(/post-menu__item--reactions/);
    await channelsPage.reactionEmojiPicker.toBeVisible();

    // # Dismiss the picker. Its overlay covers the reaction button, so Escape closes it, then focus the message box.
    await page.keyboard.press('Escape');
    await channelsPage.centerView.postCreate.input.click();

    // * Verify the reaction control and picker are hidden
    await expect(reactionButton).not.toBeVisible();
    await channelsPage.reactionEmojiPicker.notToBeVisible();
});

/**
 * @objective Verify the comment icon opens the right sidebar and its close button dismisses it.
 */
test('should open RHS on click of comment icon and close on RHS close button', {tag: '@messaging'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a message and open its thread
    await channelsPage.postMessage(`test for opening and closing RHS ${pw.random.id()}`);
    await (await channelsPage.getLastPost()).reply();

    // * Verify the right sidebar is open
    await channelsPage.sidebarRight.toBeVisible();

    // # Close it
    await channelsPage.sidebarRight.close();

    // * Verify the right sidebar is closed
    await expect(channelsPage.sidebarRight.container).not.toBeVisible();
});

/**
 * @objective Verify pinned and saved message panels show a searching indicator while their requests are in flight.
 */
test(
    'MM-T122 Visual verification of "Searching" animation for Saved and Pinned posts',
    {tag: '@messaging'},
    async ({pw}) => {
        const message = `Post ${pw.random.id()}`;
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Hold the pinned and saved fetches so the searching indicator can render
        const delay = async (route: {continue: () => Promise<void>}) => {
            await new Promise((resolve) => {
                setTimeout(resolve, 1500);
            });
            await route.continue();
        };
        await page.route(/\/api\/v4\/channels\/[^/]+\/pinned/, delay);
        await page.route(/\/api\/v4\/users\/[^/]+\/posts\/flagged/, delay);

        // # Pin and save a post
        await channelsPage.postMessage(message);
        const post = await channelsPage.getLastPost();
        await post.hover();
        await post.postMenu.openDotMenu();
        await channelsPage.postDotMenu.pinToChannelMenuItem.click();
        await post.hover();
        await post.postMenu.saveButton.click();

        // # Open pinned messages
        await channelsPage.centerView.header.openPinnedMessages();

        // * Verify the searching indicator appears, then the pinned post is listed
        await expect(page.getByTestId('loadingSpinner')).toBeVisible();
        await expect(page.getByTestId('loadingSpinner')).toContainText('Searching...');
        await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
        await page.locator('#searchResultsCloseButton').click();
        await channelsPage.searchResultsPanel.notToBeVisible();

        // # Open saved messages
        await channelsPage.globalHeader.openSavedMessages();

        // * Verify the searching indicator appears, then the saved post is listed
        await expect(page.getByTestId('loadingSpinner')).toBeVisible();
        await expect(page.getByTestId('loadingSpinner')).toContainText('Searching...');
        await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
        await page.locator('#searchResultsCloseButton').click();
        await channelsPage.searchResultsPanel.notToBeVisible();
    },
);
