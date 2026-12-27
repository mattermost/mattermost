// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Copy Text puts the post message on the clipboard, from the menu item and from the keyboard shortcut.
 */
test('MM-T4688 Copy Text copies the post message', {tag: '@messaging'}, async ({pw, browserName}) => {
    test.skip(browserName === 'firefox', 'Clipboard permissions are not supported in Firefox');

    const {user, team} = await pw.initSetup();
    const first = `copy-click-${pw.random.id()}`;
    const second = `copy-key-${pw.random.id()}`;

    // # Post two messages
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(first);
    const firstId = await (await channelsPage.getLastPost()).getId();
    await channelsPage.postMessage(second);
    const secondId = await (await channelsPage.getLastPost()).getId();
    const firstPost = await channelsPage.centerView.getPostById(firstId);
    const secondPost = await channelsPage.centerView.getPostById(secondId);

    // # Copy the first message from the menu
    await firstPost.hover();
    await firstPost.postMenu.openDotMenu();
    await channelsPage.postDotMenu.copyTextMenuItem.click();

    // * Verify the clipboard has the first message
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(first);

    // # Copy the second message with the keyboard shortcut
    await secondPost.hover();
    await secondPost.postMenu.openDotMenu();
    await page.keyboard.press('c');

    // * Verify the clipboard has the second message
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(second);
});

/**
 * @objective Verify copying a code block copies the code itself and not the line numbers.
 */
test('MM-T1615 Copying a code block omits line numbers', {tag: '@messaging'}, async ({pw, browserName}) => {
    // # Copying a code block omits line numbers
    // * Verify the outcome
    test.skip(browserName === 'firefox', 'Clipboard permissions are not supported in Firefox');

    const posted = '```javascript\nvar foo = "bar"\nfunction doSomething()\nreturn 7;\n}\n```';
    const copied = 'var foo = "bar"\nfunction doSomething()\nreturn 7;\n}\n';

    // # Post a fenced code block
    const {user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(posted);
    const post = await channelsPage.getLastPost();

    // # Copy the code block
    await post.container.locator('.post-code').hover();
    await post.container.getByRole('button', {name: 'Copy code'}).click();

    // * Verify the clipboard has the code without line numbers
    await expect
        .poll(async () => (await page.evaluate(() => navigator.clipboard.readText())).trim())
        .toBe(copied.trim());
});
