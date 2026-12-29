// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify arrow keys in Find Channels change the highlighted channel without leaving global threads, and Enter opens the highlighted channel.
 */
test(
    'MM-T4648 switches channels from global threads with arrow keys and Enter',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const [other] = await adminClient.createUsers(team.id, 1, 'other');
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        await adminClient.addToChannel(other.id, townSquare.id);
        const first = await adminClient.createPublicChannel(team.id, 'T4648A', 't4648a');
        const second = await adminClient.createPublicChannel(team.id, 'T4648B', 't4648b');
        await adminClient.addToChannel(user.id, first.id);
        await adminClient.addToChannel(user.id, second.id);

        // # Reply to two root posts so global threads has two followed threads
        for (const message of ['First post', 'Second post']) {
            const root = await adminClient.createPost({channel_id: townSquare.id, user_id: other.id, message});
            await userClient.createPost({
                channel_id: townSquare.id,
                user_id: user.id,
                message: 'Reply!',
                root_id: root.id,
            });
        }

        // # Visit the first switcher channel so it ranks above the second, then open global threads
        const {channelsPage, page, threadsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, first.name);
        await channelsPage.toBeVisible();
        await threadsPage.goto(team.name);
        await threadsPage.toBeVisible();
        await expect(page.locator('div.ThreadItem')).toHaveCount(2);

        // # Open Find Channels and filter to the two channels
        await page.keyboard.press('Control+K');
        await channelsPage.findChannelsModal.toBeVisible();
        await channelsPage.findChannelsModal.input.fill('t4648');
        const firstResult = channelsPage.findChannelsModal.getResult(first.name);
        const secondResult = channelsPage.findChannelsModal.getResult(second.name);
        await expect(firstResult).toHaveClass(/suggestion--selected/);

        // # Move between the matches
        await page.keyboard.press('ArrowDown');

        // * Verify the highlight moves and the threads page stays put
        await expect(secondResult).toHaveClass(/suggestion--selected/);
        await expect(page).toHaveURL(new RegExp(`/${team.name}/threads`));
        await page.keyboard.press('ArrowUp');
        await expect(firstResult).toHaveClass(/suggestion--selected/);
        await expect(page).toHaveURL(new RegExp(`/${team.name}/threads`));
        await page.keyboard.press('ArrowDown');
        await expect(secondResult).toHaveClass(/suggestion--selected/);
        await expect(page).toHaveURL(new RegExp(`/${team.name}/threads`));

        // # Confirm the highlighted channel
        await page.keyboard.press('Enter');

        // * Verify that channel opens
        await channelsPage.centerView.header.toHaveTitle(second.display_name);
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${second.name}`));
    },
);
