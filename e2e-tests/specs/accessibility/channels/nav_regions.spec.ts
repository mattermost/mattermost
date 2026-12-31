// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {escapeRegExp, expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function expectNavRegion(region: Locator, label: string, sortOrder: string) {
    // The composer label carries a transient "Login Successful" prefix for the first seconds after login
    await expect(region).toHaveAttribute('aria-label', new RegExp(`^(Login Successful )?${escapeRegExp(label)}$`));
    await expect(region).toHaveAttribute('data-a11y-sort-order', sortOrder);
    await expect(region).toHaveClass(/a11y__region/);
    await expect(region).toHaveClass(/a11y--active/);
}

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'test-channel', displayName: 'Test Channel', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.addToChannel(otherUser.id, channel.id);
    const {client: otherClient} = await pw.makeClient(otherUser, {useCache: false});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Post a few messages from both users
    for (let index = 0; index < 5; index++) {
        await channelsPage.postMessage(`hello from current user: ${pw.random.id()}`);
        await otherClient.createPost({
            channel_id: channel.id,
            message: `hello from ${otherUser.username}: ${pw.random.id()}`,
        });
    }

    return {channelsPage, page};
}

test.describe('Quick navigation support across different regions in the app', () => {
    /**
     * @objective Verify the post list and post input regions announce their labels and sort order.
     */
    test(
        'MM-T1460_1 Verify Navigation Support in Post List & Post Input',
        {tag: ['@accessibility', '@navigation']},
        async ({pw}) => {
            const {channelsPage, page} = await setup(pw);
            const postTextBox = channelsPage.centerView.postCreate.input;
            const accessibility = channelsPage.accessibility;

            // # Shift focus to the last post
            await postTextBox.focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('ArrowUp');
            await page.keyboard.press('ArrowDown');

            // * The post region reads out correctly
            await expectNavRegion(accessibility.messageListRegion, 'message list main region', '1');

            // # Shift focus to the post input
            await postTextBox.focus();
            await page.keyboard.press('Tab');
            await page.keyboard.press('Shift+Tab');

            // * The post input region reads out correctly
            await expectNavRegion(accessibility.centerEditorCell, 'message input complementary region', '2');
        },
    );

    /**
     * @objective Verify the RHS post list and reply input regions announce their labels and sort order.
     */
    test(
        'MM-T1460_3 Verify Navigation Support in RHS Post List & RHS Post Input',
        {tag: ['@accessibility', '@navigation']},
        async ({pw}) => {
            const {channelsPage, page} = await setup(pw);

            // # Open the RHS from the last post and reply
            const lastPost = await channelsPage.getLastPost();
            await lastPost.hover();
            await lastPost.postMenu.reply();
            await channelsPage.sidebarRight.postMessage('A reply to an older post');

            const accessibility = channelsPage.accessibility;
            const replyTextBox = channelsPage.sidebarRight.postCreate.input;

            // # Shift the focus to the last post
            await replyTextBox.focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('ArrowUp');

            // * The RHS post region reads out correctly
            await expectNavRegion(accessibility.rhsPostRegion, 'message details complementary region', '3');

            // # Shift the focus to the RHS input
            await replyTextBox.focus();
            await page.keyboard.press('Tab');
            await page.keyboard.press('Shift+Tab');

            // * The RHS input region reads out correctly
            const editorCell = accessibility.rhsEditorCell;
            await expect(editorCell).toHaveAttribute(
                'aria-label',
                /^(Login Successful )?message input complementary region$/,
            );
            await expect(editorCell).toHaveAttribute('data-a11y-sort-order', '2');
            await expect(editorCell).toHaveClass(/a11y__region/);
            await expect(replyTextBox).toHaveClass(/a11y--active/);
            await expect(replyTextBox).toHaveClass(/a11y--focused/);
        },
    );

    /**
     * @objective Verify the LHS channel navigator and channel sidebar regions announce their labels and sort order.
     */
    test(
        'MM-T1460_5 Verify Navigation Support in LHS Sidebar',
        {tag: ['@accessibility', '@navigation']},
        async ({pw}) => {
            const {channelsPage, page} = await setup(pw);

            // # Move the focus from the Add channel button to the next control
            await channelsPage.sidebarLeft.browseOrCreateChannelButton.focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('Tab');
            await page.keyboard.press('Tab');

            // * The channel navigator region reads out correctly
            await expectNavRegion(channelsPage.sidebarLeft.navigatorRegion, 'channel navigator region', '6');

            // # Move the focus into the channel sidebar
            for (let index = 0; index < 4; index++) {
                await page.keyboard.press('Tab');
            }

            // * The channel sidebar region reads out correctly
            await expectNavRegion(channelsPage.sidebarLeft.leftSidebarRegion, 'channel sidebar region', '7');
        },
    );

    /**
     * @objective Verify the channel header region announces its label and sort order.
     */
    test(
        'MM-T1460_6 Verify Navigation Support in Channel Header',
        {tag: ['@accessibility', '@navigation']},
        async ({pw}) => {
            const {channelsPage, page} = await setup(pw);

            // # Move the focus into the channel header
            await channelsPage.centerView.header.favoriteToggle.focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('Tab');

            // * The channel header region reads out correctly
            await expectNavRegion(channelsPage.centerView.header.container, 'channel header region', '8');
        },
    );

    /**
     * @objective Verify the search results region announces its label and sort order.
     */
    test(
        'MM-T1460_8 Verify Navigation Support in Search Results',
        {tag: ['@accessibility', '@navigation']},
        async ({pw}) => {
            const {channelsPage, page} = await setup(pw);

            // # Search for some text
            await channelsPage.searchFor('hello');

            // # Move the focus into the search results
            await channelsPage.accessibility.searchResultsExpandButton.focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('Tab');
            for (let index = 0; index < 4; index++) {
                await page.keyboard.press('Tab');
            }
            await page.keyboard.press('ArrowDown');
            await page.keyboard.press('ArrowUp');

            // * The search results region reads out correctly
            await expectNavRegion(
                channelsPage.sidebarRight.searchItemsContainer,
                'Search Results complementary region',
                '3',
            );
        },
    );
});
