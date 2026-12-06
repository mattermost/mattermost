// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a short channel-header system message stays on one line and a long one wraps onto more than one line.
 */
test('MM-T426 System messages wrap properly', {tag: '@messaging'}, async ({pw}) => {
    const newHeader = `${pw.random.id()} newheader`;
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Set a short channel header
    let channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.openEditHeader();
    await channelsPage.editChannelHeaderModal.setHeader(`> ${newHeader}`);
    await channelsPage.centerView.waitUntilLastPostContains(newHeader);
    let systemPost = await channelsPage.getLastPost();

    // * Verify the short update is a single-line system message from this user
    await systemPost.toContainText('System');
    await systemPost.toContainText(`@${user.username}`);
    await systemPost.toContainText('updated the channel header');
    await systemPost.toContainText(newHeader);
    expect(await lineCount(systemPost.container.locator('p').last())).toBe(1);

    // # Replace it with a long header
    channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.openEditHeader();
    await channelsPage.editChannelHeaderModal.setHeader(`> ${newHeader.repeat(20)}`);
    await channelsPage.centerView.waitUntilLastPostContains('To:');
    systemPost = await channelsPage.getLastPost();

    // * Verify the long update names the old and new headers and wraps
    await systemPost.toContainText('System');
    await systemPost.toContainText(`@${user.username} updated the channel header`);
    await systemPost.toContainText('From:');
    await systemPost.toContainText('To:');
    await systemPost.toContainText(newHeader.repeat(20));
    expect(await lineCount(systemPost.container.locator('p').last())).toBeGreaterThan(1);
});

async function lineCount(paragraph: Locator) {
    return paragraph.evaluate((element) => {
        const words = element.textContent?.split(' ') ?? [];
        const probe = element.cloneNode(false) as HTMLElement;
        probe.style.position = 'absolute';
        probe.style.visibility = 'hidden';
        probe.style.width = `${element.clientWidth}px`;
        element.parentElement?.append(probe);
        let lines = 0;
        let start = true;
        let currentTop = 0;
        words.forEach((word) => {
            const span = document.createElement('span');
            span.textContent = `${word} `;
            probe.append(span);
            const top = span.offsetTop;
            if (start) {
                lines += 1;
                currentTop = top;
                start = false;
                return;
            }
            if (top > currentTop) {
                lines += 1;
                currentTop = top;
            }
        });
        probe.remove();
        return lines;
    });
}
