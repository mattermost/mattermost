// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the reply composer grows with extra lines up to its maximum and the latest reply stays put.
 */
test('MM-T209 Input box on reply thread can expand', {tag: '@messaging'}, async ({pw}) => {
    const replyCount = 15;
    const {adminClient, userClient, user, team} = await pw.initSetup();
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    const root = await userClient.createPost({channel_id: offTopic.id, message: `Hello ${pw.random.id()}`});
    for (let i = 1; i <= replyCount; i++) {
        await userClient.createPost({channel_id: offTopic.id, message: `post ${i}`, root_id: root.id});
    }

    // # Open the thread
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, offTopic.name);
    await channelsPage.toBeVisible();
    await (await channelsPage.centerView.getPostById(root.id)).reply();
    await channelsPage.sidebarRight.toBeVisible();
    const lastReply = channelsPage.sidebarRight.container.getByText(`post ${replyCount}`, {exact: true});

    // * Verify the latest reply is visible and the empty composer is below half the viewport
    await expect(lastReply).toBeVisible();
    const composer = channelsPage.sidebarRight.container.locator('.post-create__container');
    const textbox = channelsPage.sidebarRight.postCreate.input;
    const viewportHeight = page.viewportSize()?.height ?? 0;
    const initialComposer = await composer.evaluate((el: HTMLElement) => el.getBoundingClientRect().height);
    const initialTextbox = await textbox.evaluate((el: HTMLElement) => el.getBoundingClientRect().height);
    expect(initialComposer).toBeLessThan(viewportHeight / 2);
    expect(initialTextbox).toBeLessThan(initialComposer);

    // # Enter enough lines to hit the composer maximum, then add more
    for (const lineCount of [25, 50]) {
        await textbox.fill(`${'line\n'.repeat(lineCount)}end`);
        const metrics = await textbox.evaluate((el: HTMLElement) => {
            const style = getComputedStyle(el);
            return {
                height: el.getBoundingClientRect().height,
                styleHeight: parseFloat(el.style.height),
                maxHeight: parseFloat(style.maxHeight),
            };
        });

        // * Verify the latest reply is unchanged and the textbox is capped at its max height
        await expect(lastReply).toBeVisible();
        expect(metrics.height).toBeGreaterThan(initialTextbox);
        expect(Math.abs(metrics.height - metrics.maxHeight)).toBeLessThan(4);
        expect(metrics.styleHeight).toBeGreaterThan(metrics.height);
    }

    // # Scroll to the first reply and type more into the composer
    await channelsPage.sidebarRight.container.getByText('post 1', {exact: true}).scrollIntoViewIfNeeded();
    await textbox.pressSequentially('new message');

    // * Verify the latest reply is still the last posted reply
    await expect(lastReply).toBeVisible();
    await expect(lastReply).toHaveText(`post ${replyCount}`);
});
