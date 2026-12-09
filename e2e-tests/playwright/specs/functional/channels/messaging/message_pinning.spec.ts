// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelsPage} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify pinning an older post leaves channel order unchanged and pinned posts list newest first.
 */
test(
    'MM-T142 Pinning or un-pinning older message does not cause it to display at bottom of channel Pinned posts display in RHS with newest at top',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, `Pins ${pw.random.id()}`);
        await adminClient.addToChannel(user.id, channel.id);

        // Messages are created oldest first, so pin-1 is the newest.
        const messages = ['pin-7', 'pin-6', 'pin-5', 'pin-4', 'pin-3', 'pin-2', 'pin-1'];
        for (const message of messages) {
            await adminClient.createPost({channel_id: channel.id, message});
        }

        // # Open the channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Pin the 4th and 6th posts from the latest, then review the pinned list
        await pinByText(channelsPage, 'pin-4');
        await pinByText(channelsPage, 'pin-6');
        await channelsPage.centerView.header.openPinnedMessages();
        await channelsPage.searchResultsPanel.toBeVisible();

        // * Verify those two posts are listed newest first
        await expect(channelsPage.searchResultsPanel.getResultItems()).toHaveCount(2);
        await expect(channelsPage.searchResultsPanel.getResultItems().nth(0)).toContainText('pin-4');
        await expect(channelsPage.searchResultsPanel.getResultItems().nth(1)).toContainText('pin-6');
        await channelsPage.sidebarRight.close();

        // # Pin the oldest post
        await pinByText(channelsPage, 'pin-7');

        // * Verify pinning it did not move it to the bottom of the channel
        const last = await channelsPage.getLastPost();
        await last.toContainText('pin-1');
        await last.toNotContainText('pin-7');

        // # Open pinned posts again
        await channelsPage.centerView.header.openPinnedMessages();
        await channelsPage.searchResultsPanel.toBeVisible();

        // * Verify three pinned posts, newest at the top and oldest at the bottom
        const pinned = channelsPage.searchResultsPanel.getResultItems();
        await expect(pinned).toHaveCount(3);
        await expect(pinned.nth(0)).toContainText('pin-4');
        await expect(pinned.nth(2)).toContainText('pin-7');

        // # Unpin the oldest post from the center
        const oldest = await channelsPage.centerView.getPostByText('pin-7');
        await openPostMenu(oldest);
        await channelsPage.postDotMenu.unpinFromChannelMenuItem.click();

        // * Verify the pinned list keeps only the two posts that are still pinned
        await expect(channelsPage.searchResultsPanel.getResultItems()).toHaveCount(2);
        await expect(channelsPage.searchResultsPanel.container).not.toContainText('pin-7');
    },
);

async function pinByText(channelsPage: ChannelsPage, text: string) {
    const post = await channelsPage.centerView.getPostByText(text);
    await openPostMenu(post);
    await channelsPage.postDotMenu.pinToChannelMenuItem.click();
}

async function openPostMenu(post: Awaited<ReturnType<ChannelsPage['centerView']['getPostByText']>>) {
    const scroller = post.container.page().locator('#postListScrollContainer');

    // The post menu stays hidden unless the header is in view and the pointer is on the post.
    await expect(async () => {
        const id = await post.container.getAttribute('id');
        await scroller.evaluate((element: HTMLElement, postId: string | null) => {
            if (!postId) {
                return;
            }
            const target = element.querySelector(`[id="${postId}"]`);
            if (!target) {
                return;
            }
            const view = element.getBoundingClientRect();
            const box = target.getBoundingClientRect();
            const topLimit = view.top + 90;
            const bottomLimit = view.bottom - 110;
            if (box.top < topLimit) {
                element.scrollTop -= topLimit - box.top;
            } else if (box.bottom > bottomLimit) {
                element.scrollTop += box.bottom - bottomLimit;
            }
        }, id);
        await post.hover();
        await expect(post.postMenu.dotMenuButton).toBeVisible({timeout: 2000});
    }).toPass({timeout: 15000});
    await post.postMenu.openDotMenu();
}
