// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const count = 5;

/**
 * Presses an arrow key and holds it briefly. The a11y controller only restores its highlight classes after React
 * re-renders a post while the key is still down, so an instantaneous press is not seen the way a user's would be.
 */
async function pressArrow(page: Page, key: 'ArrowUp' | 'ArrowDown') {
    await page.keyboard.press(key, {delay: 100});
}

async function setup(pw: PlaywrightExtended, {withSecondTeam = false} = {}) {
    const {adminClient, team, user} = await pw.initSetup();
    if (withSecondTeam) {
        // The search results team selector only renders when the user belongs to more than one team
        const secondTeam = await pw.createNewTeam(adminClient, {name: 'team', displayName: 'Team', unique: true});
        await adminClient.addToTeam(secondTeam.id, user.id);
    }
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

    return {channel, channelsPage, otherClient, otherUser, page, user};
}

test.describe('Keyboard usability across different regions in the app', () => {
    /**
     * @objective Verify search results can be navigated with the keyboard: tabs via arrow keys, team selector, and results via up/down arrows.
     */
    test('MM-T1513_2 Verify Keyboard support in Search Results', {tag: ['@accessibility', '@search']}, async ({pw}) => {
        const {channel, channelsPage, otherClient, otherUser, page} = await setup(pw, {
            withSecondTeam: true,
        });

        // # Post a few messages from both users
        for (let index = 0; index < count; index++) {
            await channelsPage.postMessage(`hello from current user: ${pw.random.id()}`);
            await otherClient.createPost({
                channel_id: channel.id,
                message: `hello from ${otherUser.username}: ${pw.random.id()}`,
            });
        }

        // # Search for a term
        await channelsPage.searchFor('hello');
        const accessibility = channelsPage.accessibility;
        const items = accessibility.searchResultItems;
        await expect(items).not.toHaveCount(0);

        // # Move the focus to the messages and files tabs
        await accessibility.searchResultsExpandButton.focus();
        await page.keyboard.press('Shift+Tab');
        await page.keyboard.press('Tab');
        for (let presses = 0; presses < 6; presses++) {
            if (await accessibility.messagesTab.evaluate((el: Element) => el === document.activeElement)) {
                break;
            }
            await page.keyboard.press('Tab');
        }
        await expect(accessibility.messagesTab).toBeFocused();

        // * The tabs can be switched with the left and right arrow keys
        await page.keyboard.press('ArrowRight');
        await expect(accessibility.filesTab).toHaveClass(/a11y--active/);
        await expect(accessibility.filesTab).toHaveClass(/a11y--focused/);

        await page.keyboard.press('ArrowLeft');
        await expect(accessibility.messagesTab).toHaveClass(/a11y--active/);
        await expect(accessibility.messagesTab).toHaveClass(/a11y--focused/);

        // # Move the focus to the team selector
        await page.keyboard.press('Tab');

        // * The team selector menu button is focused
        const teamSelector = channelsPage.searchResultsPanel.teamSelector.menuButton;
        await expect(teamSelector).toHaveClass(/a11y--active/);
        await expect(teamSelector).toHaveClass(/a11y--focused/);

        // # Move the focus to the search results items
        await page.keyboard.press('Tab');
        await pressArrow(page, 'ArrowDown');
        await pressArrow(page, 'ArrowUp');

        // * The results are highlighted sequentially with the down arrow
        for (let index = 0; index < count; index++) {
            const post = accessibility.searchResultPost(index);
            await expect(post).toHaveClass(/a11y--active/);
            await expect(post).toHaveClass(/a11y--focused/);
            await pressArrow(page, 'ArrowDown');
        }

        // * The results are highlighted sequentially with the up arrow
        for (let index = count; index > 0; index--) {
            const post = accessibility.searchResultPost(index);
            await expect(post).toHaveClass(/a11y--active/);
            await expect(post).toHaveClass(/a11y--focused/);
            await pressArrow(page, 'ArrowUp');
        }
    });

    /**
     * @objective Verify posts in the RHS can be navigated with the up and down arrow keys, with the highlight order reversed.
     */
    test('MM-T1513_1 Verify Keyboard support in RHS', {tag: ['@accessibility', '@rhs']}, async ({pw}) => {
        const {channel, channelsPage, otherClient, otherUser, page, user} = await setup(pw);

        // # Post a message and open it in the RHS
        const rootMessage = `hello from ${user.username}: ${pw.random.id()}`;
        await channelsPage.postMessage(rootMessage);
        const rootPost = await channelsPage.centerView.getPostByText(rootMessage);
        const postId = await rootPost.getId();
        await rootPost.hover();
        await rootPost.postMenu.reply();
        const rhs = channelsPage.sidebarRight;
        await rhs.toBeVisible();

        // # Post a few replies from both users
        for (let index = 0; index < count; index++) {
            await rhs.postMessage(`A reply ${pw.random.id()}`);
            await otherClient.createPost({
                channel_id: channel.id,
                message: `reply from ${otherUser.username}: ${pw.random.id()}`,
                root_id: postId,
            });
        }

        // * The highlight order is reversed in the RHS
        const accessibility = channelsPage.accessibility;
        const content = accessibility.rhsPostRegion;
        await expect(content).toHaveAttribute('data-a11y-order-reversed', 'true');
        await expect(content).toHaveAttribute('data-a11y-focus-child', 'true');

        // # Move the focus to the last post
        const total = count * 2 + 1;
        const posts = accessibility.rhsComments;
        await expect(posts).toHaveCount(total);
        await rhs.postCreate.input.focus();
        await page.keyboard.press('Shift+Tab');
        await pressArrow(page, 'ArrowUp');
        await pressArrow(page, 'ArrowDown');

        // * Posts are highlighted sequentially with the up arrow
        let row = total - 1;
        for (let index = count; index > 0; index--) {
            await expect(posts.nth(row)).toHaveClass(/a11y--active/);
            await expect(posts.nth(row)).toHaveClass(/a11y--focused/);
            await pressArrow(page, 'ArrowUp');
            row--;
        }

        // * Posts are highlighted sequentially with the down arrow
        for (let index = count; index > 0; index--) {
            await expect(posts.nth(row)).toHaveClass(/a11y--active/);
            await expect(posts.nth(row)).toHaveClass(/a11y--focused/);
            await pressArrow(page, 'ArrowDown');
            row++;
        }
    });

    /**
     * @objective Verify landmark regions use role=application so screen readers do not switch to virtual cursor mode.
     */
    test(
        'MM-T1499 Verify Screen reader should not switch to virtual cursor mode',
        {tag: ['@accessibility', '@screen_reader']},
        async ({pw}) => {
            const {channelsPage} = await setup(pw);
            await channelsPage.postMessage('hello');

            // # Open the RHS
            const lastPost = await channelsPage.getLastPost();
            await lastPost.hover();
            await lastPost.postMenu.reply();
            await channelsPage.sidebarRight.toBeVisible();

            // * Regions use role=application
            const accessibility = channelsPage.accessibility;
            for (const region of [
                channelsPage.sidebarLeft.leftSidebarRegion,
                accessibility.rhsPostRegion,
                accessibility.centerEditorCell,
            ]) {
                await expect(region.first()).toHaveAttribute('role', 'application');
            }
            await expect(accessibility.searchForm).toHaveAttribute('role', 'search');
        },
    );
});
