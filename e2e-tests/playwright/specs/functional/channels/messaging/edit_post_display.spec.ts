// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the center composer does not overlap the right-hand side while a thread is open on a tablet.
 */
test('MM-T210 Center composer does not overlap the right-hand side', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Off-Topic at a tablet size and start a thread
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.setViewportSize({width: 768, height: 1024});
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await expect(channelsPage.centerView.postCreate.input).toBeFocused();
    await channelsPage.postMessage('Hello');
    await (await channelsPage.getLastPost()).reply();
    await channelsPage.sidebarRight.toBeVisible();

    // * Verify focus moved to the reply box
    await expect(channelsPage.centerView.postCreate.input).not.toBeFocused();
    await expect(channelsPage.sidebarRight.postCreate.input).toBeVisible();

    // # Post several replies
    for (let i = 1; i <= 15; i++) {
        await channelsPage.sidebarRight.postMessage(`post ${i}`);
    }

    // * Verify the reply box is on top of the center composer
    const replyBox = channelsPage.sidebarRight.postCreate.input;
    await expect(replyBox).toBeVisible();
    const rhsBox = await replyBox.boundingBox();
    expect(rhsBox).not.toBeNull();
    const replyIsOnTop = await page.evaluate(
        ({x, y}) => {
            const hit = document.elementFromPoint(x, y);
            return Boolean(hit?.closest('#sidebar-right'));
        },
        {x: rhsBox!.x + rhsBox!.width / 2, y: rhsBox!.y + rhsBox!.height / 2},
    );
    expect(replyIsOnTop).toBe(true);
});

/**
 * @objective Verify saving an edit with no changes does not mark the post as edited.
 */
test('MM-T2139 Cancelling an unchanged edit makes no changes', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = `message-${pw.random.id()}`;

    // # Post a message and open it for editing
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    await channelsPage.centerView.postEdit.toBeVisible();

    // # Save without changing the text
    await channelsPage.centerView.postEdit.sendMessage();

    // * Verify the edit box closed and the post is not marked edited
    await channelsPage.centerView.postEdit.toNotBeVisible();
    await post.toContainText(message);
    await expect(post.editedIndicator).toHaveCount(0);
});

/**
 * @objective Verify an edited post shows Edited in the center and in the thread, on a phone and on the desktop.
 */
test('MM-T2140 Edited message shows Edited in the center and the thread', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = `edited-${pw.random.id()}`;

    // # Use a phone-sized window, post, and edit
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.setViewportSize({width: 375, height: 667});
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    let post = await channelsPage.getLastPost();
    let postId = await post.getId();
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    await channelsPage.centerView.postEdit.input.pressSequentially(' more');
    await channelsPage.centerView.postEdit.sendMessage();

    // * Verify Edited is shown on the post
    await post.toBeEdited();

    // # Open the thread
    await post.reply();

    // * Verify Edited is shown in the thread
    await (await channelsPage.sidebarRight.getPostById(postId)).toBeEdited();

    // # Return to a desktop window, post, open the thread, and edit from there
    await page.setViewportSize({width: 1280, height: 900});
    await channelsPage.sidebarRight.close();
    await channelsPage.postMessage(message);
    post = await channelsPage.getLastPost();
    postId = await post.getId();
    await post.reply();
    const rhsPost = await channelsPage.sidebarRight.getPostById(postId);
    await rhsPost.hover();
    await rhsPost.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    const threadEdit = page.getByTestId('post-edit-container').filter({
        has: page.getByRole('textbox', {name: 'Edit the post...'}),
    });
    await threadEdit.getByTestId('edit_textbox').pressSequentially(' more');
    await threadEdit.getByRole('button', {name: 'Save'}).click();

    // * Verify Edited is shown in the center and in the thread
    await post.toBeEdited();
    await (await channelsPage.sidebarRight.getPostById(postId)).toBeEdited();
});

/**
 * @objective Verify a post can be edited into a numbered list.
 */
test('MM-T2141 Edit a post into a numbered list', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const secondItem = new Array(32).fill('Two').join(' ');

    // # Post a plain message and replace it with a numbered list
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Post');
    const post = await channelsPage.getLastPost();
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    const edit = channelsPage.centerView.postEdit;
    await edit.toBeVisible();
    await edit.writeMessage('1. One');
    await edit.input.press('Shift+Enter');
    await edit.input.pressSequentially(`2. ${secondItem}`);
    await edit.sendMessage();

    // * Verify both list items rendered
    const list = post.container.locator('ol.markdown__list');
    await expect(list).toBeVisible();
    await expect(list).toContainText('One');
    await expect(list).toContainText(secondItem);
});

/**
 * @objective Verify editing a code block keeps it as code and marks the post edited.
 */
test('MM-T2142 Edit a code block', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post an indented code block and append to it
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('    test');
    const post = await channelsPage.getLastPost();
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    await channelsPage.centerView.postEdit.toBeVisible();
    await channelsPage.centerView.postEdit.input.pressSequentially(' update');
    await channelsPage.centerView.postEdit.sendMessage();

    // * Verify the code block contains the update and the post is edited
    await expect(post.container.locator('.post-code')).toHaveText('test update');
    await post.toBeEdited();
});

/**
 * @objective Verify the up arrow opens the edit box for the latest post and saves the replacement.
 */
test('MM-T2144 Up arrow opens the edit box', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const replacement = `replacement-${pw.random.id()}`;

    // # Post a message and press the up arrow
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello');
    await channelsPage.centerView.postCreate.input.press('ArrowUp');
    const edit = channelsPage.centerView.postEdit;
    await edit.toBeVisible();

    // # Replace the message
    await edit.writeMessage(replacement);
    await edit.sendMessage();

    // * Verify the post shows the new text and Edited
    const post = await channelsPage.getLastPost();
    await post.toContainText(replacement);
    await post.toBeEdited();
});

/**
 * @objective Verify another member sees Edited on a post in the channel and in the thread.
 */
test('MM-T2145 Another user sees Edited', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'reader'});
    await adminClient.addToTeam(team.id, otherUser.id);
    const message = `shared-${pw.random.id()}`;

    // # Post and edit a message in Off-Topic
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    await channelsPage.centerView.postCreate.input.press('ArrowUp');
    await channelsPage.centerView.postEdit.input.pressSequentially(' more');
    await channelsPage.centerView.postEdit.sendMessage();
    await post.toBeEdited();

    // # Sign in as the other member
    const {channelsPage: otherPage} = await pw.testBrowser.login(otherUser);
    await otherPage.goto(team.name, 'off-topic');
    await otherPage.toBeVisible();

    // * Verify they see Edited, including after opening the thread
    const otherPost = await otherPage.centerView.getPostById(postId);
    await otherPost.toBeEdited();
    await otherPost.reply();
    await (await otherPage.sidebarRight.getPostById(postId)).toBeEdited();
});

/**
 * @objective Verify a post can be edited from search results and shows Edited there and in the channel.
 */
test('MM-T2149 Edit a message from search results', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = `search-edit-${pw.random.id()}`;
    const replacement = `replaced-${pw.random.id()}`;

    // # Post a message and search for it
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    await channelsPage.searchFor(message);

    // # Edit it from the search result
    await channelsPage.searchResultsPanel.openResultDotMenu(message);
    await channelsPage.postDotMenu.editMenuItem.click();
    const editBox = channelsPage.page.getByTestId('edit_textbox');
    await expect(editBox).toBeVisible();
    await editBox.fill(replacement);
    await channelsPage.page.getByTestId('post-edit-container').getByRole('button', {name: 'Save'}).click();

    // * Verify Edited is shown in the search results and on the post
    await expect(channelsPage.searchResultsPanel.getResultByText(replacement).getByText('Edited')).toBeVisible();
    await post.toBeEdited();
    await channelsPage.sidebarRight.close();
});

/**
 * @objective Verify the edit box grows when the message being edited is long.
 */
test('MM-T2152 Edit box expands for a long message', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const huge = `${'long message '.repeat(400)}end`;

    // # Post a long message and open it for editing
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('short');
    await channelsPage.centerView.postCreate.input.press('ArrowUp');
    const shortBox = await channelsPage.centerView.postEdit.input.boundingBox();
    await channelsPage.centerView.postEdit.input.press('Escape');

    await channelsPage.postMessage(huge);
    const post = await channelsPage.getLastPost();
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    const edit = channelsPage.centerView.postEdit;
    await edit.toBeVisible();

    // * Verify the edit box is taller than it is for a short message
    const tallBox = await edit.input.boundingBox();
    expect(shortBox).not.toBeNull();
    expect(tallBox).not.toBeNull();
    expect(tallBox!.height).toBeGreaterThan((shortBox?.height ?? 0) + 40);

    // # Save an extra word
    await edit.input.pressSequentially(' test');
    await edit.sendMessage();

    // * Verify the post is marked edited
    await post.toBeEdited();
});

/**
 * @objective Verify @ autocomplete works inside the edit box.
 */
test('MM-T2204 @ autocomplete works inside the edit box', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user was not available');
    }
    await adminClient.addToTeam(team.id, adminUser.id);

    // # Post a message and open it for editing
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello');
    const post = await channelsPage.getLastPost();
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    const edit = channelsPage.centerView.postEdit;
    await edit.toBeVisible();

    // # Type the start of the admin username
    await edit.input.pressSequentially(` @${adminUser.username.slice(0, 2)}`);

    // * Verify the admin user is suggested
    await expect(edit.suggestionList.getByText(`@${adminUser.username}`)).toBeVisible();

    // # Accept the suggestion and save
    await edit.suggestionList.getByText(`@${adminUser.username}`).click();
    await edit.sendMessage();

    // * Verify the mention was saved
    await post.toContainText(`@${adminUser.username}`);
});
