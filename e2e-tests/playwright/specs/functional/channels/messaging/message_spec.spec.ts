// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify consecutive messages from the same user keep a profile image only on the first one.
 */
test('MM-T77 Consecutive message does not repeat profile info', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Consecutive ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);

    // # Have someone else post, then post three messages as the test user
    await adminClient.createPost({channel_id: channel.id, message: 'Hello'});
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('One');
    const first = await channelsPage.getLastPost();

    // * Verify the first message shows profile info
    await expect(first.container).toHaveClass(/current--user/);
    await expect(first.container).toHaveClass(/other--root/);
    await expect(first.profileIcon).toBeVisible();
    await expect(first.container.locator('.post__img img')).toBeVisible();

    // # Post the next two messages
    await channelsPage.postMessage('Two');
    const second = await channelsPage.getLastPost();
    await channelsPage.postMessage('Three');
    const third = await channelsPage.getLastPost();

    // * Verify the consecutive messages do not repeat the profile image
    for (const post of [second, third]) {
        await expect(post.container).toHaveClass(/current--user/);
        await expect(post.container).toHaveClass(/same--user/);
        await expect(post.container).toHaveClass(/same--root/);
        await expect(post.container.locator('.post__img')).toBeVisible();
        await expect(post.container.locator('.post__img img, .post__img svg, .post__img span')).toHaveCount(0);
    }
});

/**
 * @objective Verify a character key returns focus to the main message box and is typed there.
 */
test('MM-T201 Focus move to main input box when a character key is selected', {tag: '@messaging'}, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup();

    // # Turn off click to open threads: otherwise the click opens the thread and its reply box takes the keystroke
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'click_to_reply', value: 'false'},
    ]);

    // # Post a message and click it so focus leaves the composer
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Message');
    const post = await channelsPage.getLastPost();
    const input = channelsPage.centerView.postCreate.input;
    await post.messageText.click();
    await expect(input).not.toBeFocused();
    await page.keyboard.press('a');

    // * Verify the character was captured in the composer. The editor inside the textbox holds it.
    await expect(input).toContainText('a');

    // # Open the post menu, then dismiss it
    await post.hover();
    await post.postMenu.openDotMenu();
    await expect(channelsPage.postDotMenu.container).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(channelsPage.postDotMenu.container).not.toBeVisible();

    // # Press another character key
    await page.keyboard.press('a');

    // * Verify focus is back in the composer and both keystrokes are there
    await expect(input).toContainText('aa');
});

/**
 * @objective Verify @here, @all, and @channel still highlight when each mention is followed by a period.
 */
test('MM-T72 @here. @all. @channel. (containing a period) still highlight', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post the mentions with trailing periods
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('@here. @all. @channel.');
    const post = await channelsPage.getLastPost();

    // * Verify the sentence keeps the periods and only the mentions are highlighted
    await expect(post.messageText).toHaveText('@here. @all. @channel.');
    await expect(post.container.locator('.mention--highlight')).toHaveText(['@here', '@all', '@channel']);
});

/**
 * @objective Verify a /me message is rendered with system-message styling.
 */
test('MM-2954 /me message should be formatted like a system message', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = 'hello there';

    // # Post a /me message
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(`/me ${message}`);

    // * Verify the post uses system-message styling
    const post = await channelsPage.getLastPost();
    await expect(post.container).toHaveClass(/post--system/);
    await post.toContainText(message);
});

/**
 * @objective Verify a shortcode emoji keeps its shortcode as hidden text inside the rendered emoji.
 */
test('message with emoji contains hidden shortcode text', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = 'This post has a shortcode emoji :raising_hand_man: within it.';

    // # Post a message that includes a shortcode emoji
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();

    // * Verify the message text keeps the shortcode and the emoji element holds it
    await expect(post.container.locator('.post-message__text')).toHaveText(message);
    await expect(post.emoticon).toHaveText(':raising_hand_man:');
});

/**
 * @objective Verify a unicode emoji inside a code span stays unicode and is not replaced by an emoji image.
 */
test(
    'message with unicode emoji displays the unicode and not a span with background image',
    {tag: '@messaging'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Post a unicode emoji inside a code span
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('This post a unicode emoji in a code snippet: `😉`');
        const post = await channelsPage.getLastPost();

        // * Verify there is no emoji image and the code span shows the unicode character
        await expect(post.emoticon).toHaveCount(0);
        await expect(post.container.locator('span.codespan__pre-wrap code')).toHaveText('😉');
    },
);

/**
 * @objective Verify focus stays in the reply box after previewing and sending a reply.
 */
test('MM-T3307 Focus remains in the RHS text box', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const reply = `focus-${pw.random.id()}`;

    // # Open a thread, type a reply, and preview it
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(`root ${pw.random.id()}`);
    await (await channelsPage.getLastPost()).reply();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarRight.postCreate.writeMessage(reply);
    await channelsPage.sidebarRight.postCreate.togglePreview();

    // # Send the reply
    await channelsPage.sidebarRight.postCreate.sendMessageButton.click();

    // * Verify focus remains in the reply box
    await (await channelsPage.sidebarRight.getLastPost()).toContainText(reply);
    await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();
});
