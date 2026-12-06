// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

const gifFile = 'gif-image-file.gif';

/**
 * @objective Verify deleting a GIF reply removes its preview from the center channel and the right sidebar for someone else watching both.
 */
test(
    'MM-T114_1 Delete a GIF from RHS reply thread, other user viewing in center and RHS sees GIF preview disappear from both',
    {tag: '@messaging', timeout: 180000},
    async ({pw}) => {
        test.setTimeout(180000);
        const {adminClient, adminUser, team, user} = await pw.initSetup();
        const patched = await adminClient.patchConfig({
            ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED},
        });
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');

        try {
            // # Post a root message and a GIF reply
            const {channelsPage: authorChannels} = await pw.testBrowser.login(user);
            await authorChannels.goto(team.name, 'town-square');
            await authorChannels.toBeVisible();
            await authorChannels.postMessage(`root ${pw.random.id()}`);
            const root = await authorChannels.getLastPost();
            await root.reply();
            await authorChannels.sidebarRight.postCreate.postMessage('gif reply', [gifFile]);
            const reply = await authorChannels.sidebarRight.getLastPost();
            const replyId = await reply.getId();

            // # Watch that reply in the center channel and the sidebar as the other user
            const {channelsPage, page} = await pw.testBrowser.login(adminUser);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            const center = await channelsPage.centerView.getPostById(replyId);
            await center.reply();
            const rhs = await channelsPage.sidebarRight.getPostById(replyId);
            await expect(center.getFileAttachmentThumbnail(gifFile)).toBeVisible();
            await expect(rhs.getFileAttachmentThumbnail(gifFile)).toBeVisible();

            // # Delete the reply
            await adminClient.deletePost(replyId);

            // * Verify the GIF is gone and both places show the deleted message
            await center.toBeDeleted();
            await rhs.toBeDeleted();
            await expect(center.getFileAttachmentThumbnail(gifFile)).toHaveCount(0);
            await expect(rhs.getFileAttachmentThumbnail(gifFile)).toHaveCount(0);

            // # Reload
            await page.reload();
            await channelsPage.toBeVisible();

            // * Verify the sidebar is closed and the deleted reply is no longer in the channel
            await expect(channelsPage.sidebarRight.container).not.toBeVisible();
            await expect(page.locator(`#post_${replyId}`)).toHaveCount(0);

            // * Verify the author no longer sees the reply either
            await authorChannels.goto(team.name, townSquare.name);
            await authorChannels.toBeVisible();
            await expect(authorChannels.page.locator(`#post_${replyId}`)).toHaveCount(0);
        } finally {
            await patched.restore();
        }
    },
);

/**
 * @objective Verify deleting a GIF reply removes its preview from message details and the center channel in a phone-sized viewport.
 */
test(
    'MM-T114_2 Delete a GIF from RHS reply thread, other user viewing in center and RHS sees GIF preview disappear from both (mobile view)',
    {tag: '@messaging', timeout: 180000},
    async ({pw}) => {
        test.setTimeout(180000);
        const {adminClient, adminUser, team, user} = await pw.initSetup();
        const patched = await adminClient.patchConfig({
            ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED},
        });
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');

        try {
            // # Post a root message and a GIF reply
            const {channelsPage: authorChannels} = await pw.testBrowser.login(user);
            await authorChannels.goto(team.name, 'town-square');
            await authorChannels.toBeVisible();
            await authorChannels.postMessage(`root ${pw.random.id()}`);
            await (await authorChannels.getLastPost()).reply();
            await authorChannels.sidebarRight.postCreate.postMessage('gif reply', [gifFile]);
            const replyId = await (await authorChannels.sidebarRight.getLastPost()).getId();

            // # Open the reply in a phone-sized viewport
            const {channelsPage, page} = await pw.testBrowser.login(adminUser);
            await page.setViewportSize({width: 375, height: 667});
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            await (await channelsPage.centerView.getPostById(replyId)).reply();
            const details = await channelsPage.sidebarRight.getPostById(replyId);

            // * Verify the GIF is visible in message details
            await expect(details.getFileAttachmentThumbnail(gifFile)).toBeVisible();

            // # Close message details
            await closeMobileSidebar(channelsPage);

            // * Verify the GIF is visible in the center channel
            const center = await channelsPage.centerView.getPostById(replyId);
            await expect(center.getFileAttachmentThumbnail(gifFile)).toBeVisible();

            // # Reopen message details and delete the reply
            await center.reply();
            await adminClient.deletePost(replyId);

            // * Verify the GIF is gone from the center channel and from message details
            await expect(center.getFileAttachmentThumbnail(gifFile)).toHaveCount(0);
            await expect(
                (await channelsPage.sidebarRight.getPostById(replyId)).getFileAttachmentThumbnail(gifFile),
            ).toHaveCount(0);

            // * Verify the author no longer sees the reply
            await authorChannels.goto(team.name, townSquare.name);
            await authorChannels.toBeVisible();
            await expect(authorChannels.page.locator(`#post_${replyId}`)).toHaveCount(0);
        } finally {
            await patched.restore();
        }
    },
);

async function closeMobileSidebar(channelsPage: ChannelsPage) {
    if (await channelsPage.sidebarRight.backButton.isVisible()) {
        await channelsPage.sidebarRight.closeMobile();
        return;
    }
    await channelsPage.page.locator('#sbrSidebarCollapse').click();
    await expect(channelsPage.sidebarRight.container).not.toBeVisible();
}
