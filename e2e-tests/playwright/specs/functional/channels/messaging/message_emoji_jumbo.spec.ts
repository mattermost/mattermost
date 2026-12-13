// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify emoji-only replies render at jumbo size and an emoji mixed with text stays at the inline size.
 */
test('MM-T162 Emojis show as jumbo in reply thread', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const cases = [
        {message: 'This is a normal reply with emoji :smile:', size: '21px'},
        {message: ':smile:', size: '32px'},
        {message: ':smile: :yum:', size: '32px'},
    ];

    // # Open Off-Topic, post a root message, and open its thread
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('This is a test message');
    await (await channelsPage.getLastPost()).reply();
    await channelsPage.sidebarRight.toBeVisible();

    for (const testCase of cases) {
        // # Post the reply
        await channelsPage.sidebarRight.postMessage(testCase.message);
        const reply = await channelsPage.sidebarRight.getLastPost();
        const emoticons = reply.container.locator('span.emoticon');

        // * Verify each emoji in the reply is the expected size
        await expect(emoticons.first()).toBeVisible();
        const count = await emoticons.count();
        for (let i = 0; i < count; i++) {
            await expect(emoticons.nth(i)).toHaveCSS('height', testCase.size);
            await expect(emoticons.nth(i)).toHaveCSS('width', testCase.size);
        }
    }
});
