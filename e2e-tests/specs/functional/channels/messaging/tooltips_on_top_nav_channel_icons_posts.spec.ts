// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify tooltips on channel header controls, a file download, and a truncated channel name.
 *
 * The original case also hovered the demo plugin's channel-header plug icon. That icon is plugin UI and is not asserted here.
 */
test('MM-T134 Visual verification of tooltips on top nav, channel icons, posts', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const longName = `Public channel with a long name ${pw.random.id()}`;
    const channel = await adminClient.createPublicChannel(team.id, longName);
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const header = page.getByRole('banner', {name: 'channel header region'});

    // * Verify the members tooltip
    await expectTooltip(page, header.locator('#member_rhs'), 'Members');

    // # Pin a post so the pinned-messages control is shown
    await channelsPage.postMessage(`pin ${pw.random.id()}`);
    const post = await channelsPage.getLastPost();
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.pinToChannelMenuItem.click();

    // * Verify pinned, saved, and favorite tooltips
    await expectTooltip(page, channelsPage.centerView.header.pinnedMessagesButton, 'Pinned messages');
    await expectTooltip(page, channelsPage.globalHeader.savedMessagesButton, 'Saved messages');
    await expectTooltip(page, header.locator('#toggleFavorite'), 'Add to Favorites');
    await header.locator('#toggleFavorite').click();
    await expectTooltip(page, header.locator('#toggleFavorite'), 'Remove from Favorites');

    // # Mute the channel
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.muteToggle.click();

    // * Verify the unmute tooltip
    await expectTooltip(page, header.locator('#toggleMute'), 'Unmute');

    // # Upload a file and hover its download control
    await channelsPage.postMessage('test file upload', ['sample_text_file.txt']);
    const attachment = await channelsPage.getLastPost();
    await attachment.fileAttachmentList.hover();
    const download = attachment.fileAttachmentList.getByRole('link', {name: 'download'});
    await download.hover();
    await expect(page.getByRole('tooltip').filter({hasText: 'Download'})).toBeVisible();
    await page.mouse.move(0, 0);

    // * Verify the truncated sidebar name shows the full channel name
    const sidebarItem = channelsPage.sidebarLeft.item(channel.name);
    await sidebarItem.hover();
    await expect(page.getByRole('tooltip').filter({hasText: longName})).toBeVisible();
});

async function expectTooltip(page: Page, target: Locator, label: string) {
    await target.hover();
    const tooltip = page.getByRole('tooltip').filter({hasText: label});
    await expect(tooltip).toBeVisible();
    await page.mouse.move(0, 0);
    await expect(tooltip).toHaveCount(0);
}
