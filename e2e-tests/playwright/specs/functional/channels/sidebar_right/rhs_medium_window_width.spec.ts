// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ChannelsCenterView, expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

async function openThreadAtWidth(pw: PlaywrightExtended, windowWidth: number) {
    const {adminClient, user, userClient, team} = await pw.initSetup();

    // # Add the user to a second team so the team sidebar takes up width too
    const otherTeam = await adminClient.createTeam(await pw.random.team());
    await adminClient.addToTeam(otherTeam.id, user.id);

    const townSquare = await userClient.getChannelByName(team.id, 'town-square');
    const root = await userClient.createPost({channel_id: townSquare.id, message: 'Post to edit'});
    await userClient.createPost({channel_id: townSquare.id, root_id: root.id, message: 'Reply'});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.setViewportSize({width: windowWidth, height: 800});
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the thread in the RHS
    const post = await channelsPage.centerView.getPostById(root.id);
    await post.reply();
    await channelsPage.sidebarRight.toBeVisible();

    return {channelsPage, page, post};
}

for (const windowWidth of [1100, 1200]) {
    /**
     * @objective Verify that at a medium window width with room for both, the open RHS sits beside the
     * center channel instead of covering it, so the post menu of a center channel post can be clicked.
     */
    test(
        `MM-61205 RHS does not cover center channel post actions at a ${windowWidth}px window width`,
        {tag: '@channels'},
        async ({pw}) => {
            const {channelsPage, page, post} = await openThreadAtWidth(pw, windowWidth);

            // * Verify the RHS is 304px wide and starts where the center channel ends
            const rhs = channelsPage.sidebarRight.container;
            const rhsBox = await rhs.boundingBox();
            // The center channel tucks its padding under the RHS, so measure its content
            const centerBox = await channelsPage.centerView.container.locator('.channel-view-inner').boundingBox();
            expect(rhsBox?.width).toBe(304);
            expect(rhsBox!.x).toBeGreaterThanOrEqual(centerBox!.x + centerBox!.width);
            await expect(rhs).not.toHaveClass(/sidebar--right--overlaps-center/);

            // * Verify the page doesn't scroll sideways
            expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(windowWidth);

            // # Click the post menu of the center channel post and choose Edit
            await post.hover();
            await post.postMenu.clickOnDotMenu();
            await channelsPage.postDotMenu.editMenuItem.click();

            // * Verify the post opens for editing in the center channel
            await expect(channelsPage.centerView.postEdit.input).toHaveValue('Post to edit');
        },
    );
}

for (const windowWidth of [901, 1000]) {
    /**
     * @objective Verify that at a medium window width without room for both, the open RHS covers the
     * center channel instead of squeezing it below its minimum width.
     */
    test(
        `MM-61205 RHS covers the center channel instead of squeezing it at a ${windowWidth}px window width`,
        {tag: '@channels'},
        async ({pw}) => {
            const {channelsPage, page} = await openThreadAtWidth(pw, windowWidth);

            // * Verify the RHS is 304px wide and covers the center channel, which keeps its minimum width
            const rhs = channelsPage.sidebarRight.container;
            const rhsBox = await rhs.boundingBox();
            const centerBox = await channelsPage.centerView.container.boundingBox();
            expect(rhsBox?.width).toBe(304);
            await expect(rhs).toHaveClass(/sidebar--right--overlaps-center/);
            expect(centerBox!.width).toBeGreaterThanOrEqual(385);
            expect(rhsBox!.x).toBeLessThan(centerBox!.x + centerBox!.width);

            // * Verify the page doesn't scroll sideways
            expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(windowWidth);
        },
    );
}

/**
 * @objective Verify that at a window width between 901 and 1200px the RHS returns straight to its fixed
 * width after it is expanded and collapsed, instead of returning wider and then jumping to 304px.
 */
test(
    'MM-61205 RHS returns to its fixed width after collapsing at a medium window width',
    {tag: '@channels'},
    async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        const townSquare = await userClient.getChannelByName(team.id, 'town-square');
        const root = await userClient.createPost({channel_id: townSquare.id, message: 'Thread root'});
        await userClient.createPost({channel_id: townSquare.id, root_id: root.id, message: 'Reply'});

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await page.setViewportSize({width: 1100, height: 800});
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the thread in the RHS, then expand and collapse the RHS
        const post = await channelsPage.centerView.getPostById(root.id);
        await post.reply();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.expand();
        await expect(channelsPage.sidebarRight.collapseButton).toBeVisible();
        await channelsPage.sidebarRight.collapse();

        // * Verify the RHS is 304px wide while resizing stays disabled for a second after collapsing
        const rhs = channelsPage.sidebarRight.container;
        await expect(rhs).toHaveClass(/resize-disabled/);
        expect((await rhs.boundingBox())?.width).toBe(304);

        // * Verify the RHS is still 304px wide once resizing is enabled again
        await expect(rhs).not.toHaveClass(/resize-disabled/);
        expect((await rhs.boundingBox())?.width).toBe(304);
    },
);

/**
 * @objective Verify that at a window width between 901 and 1200px a channel popout, which has no left
 * sidebar, keeps the wider RHS and its resize handle.
 */
test(
    'MM-61205 Channel popout keeps a wider, resizable RHS at a medium window width',
    {tag: '@channels'},
    async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        const townSquare = await userClient.getChannelByName(team.id, 'town-square');
        const root = await userClient.createPost({channel_id: townSquare.id, message: 'Popout post'});
        await userClient.createPost({channel_id: townSquare.id, root_id: root.id, message: 'Reply'});

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Pop the channel out into its own 1100px wide window
        const [popout] = await Promise.all([
            page.waitForEvent('popup'),
            channelsPage.centerView.header.container.getByRole('button', {name: 'Open in new window'}).click(),
        ]);
        await popout.setViewportSize({width: 1100, height: 800});
        const popoutCenterView = new ChannelsCenterView(popout.locator('#channel_view'), popout);
        const popoutRhs = popout.locator('#sidebar-right');

        // # Open the thread in the popout's RHS
        const post = await popoutCenterView.getPostById(root.id);
        await post.reply();
        await expect(popoutRhs).toBeVisible();

        // * Verify the RHS keeps its 400px default width and starts where the center channel ends
        const rhsBox = await popoutRhs.boundingBox();
        const centerBox = await popoutCenterView.container.locator('.channel-view-inner').boundingBox();
        expect(rhsBox?.width).toBe(400);
        expect(rhsBox!.x).toBeGreaterThanOrEqual(centerBox!.x + centerBox!.width);

        // # Drag the resize handle to widen the RHS
        const handleBox = await popoutRhs.locator(':scope > .right').boundingBox();
        const handleY = handleBox!.y + handleBox!.height / 2;
        await popout.mouse.move(handleBox!.x + handleBox!.width / 2, handleY);
        await popout.mouse.down();
        await popout.mouse.move(handleBox!.x - 100, handleY, {steps: 10});
        await popout.mouse.up();

        // * Verify the RHS widens up to the 464px limit
        await expect.poll(async () => (await popoutRhs.boundingBox())?.width).toBe(464);
    },
);
