// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {markAsUnreadFromMenu, postAs} from '../mark_as_unread/helpers';

import {setupCrt} from './crt_helpers';

function rhsSeparator(channelsPage: ChannelsPage) {
    return channelsPage.sidebarRight.container.getByTestId('NotificationSeparator');
}

/**
 * @objective Verify a new messages line is shown in the RHS for an unread thread.
 */
test(
    'MM-T4144_1 should show a new messages line for an unread thread',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, channel, others} = await setupCrt(pw);

        // # Post a root post as the current user and many replies as the other user so the new messages line is pushed up
        const root = await postAs(pw, user, channel, 'Another interesting post,');
        for (let i = 0; i < 20; i++) {
            await postAs(pw, others[0], channel, `Reply ${i}`, root.id);
        }

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Click the root post
        const post = await channelsPage.centerView.getPostById(root.id);
        await post.container.click();

        // * Verify the RHS opens and the new messages line is visible
        await channelsPage.sidebarRight.toBeVisible();
        await rhsSeparator(channelsPage).scrollIntoViewIfNeeded();
        await expect(rhsSeparator(channelsPage)).toBeVisible();

        // # Close the RHS
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify the new messages line is not shown in the RHS after the thread has been viewed.
 */
test(
    'MM-T4144_2 should not show a new messages line after viewing the thread',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, channel, others} = await setupCrt(pw);

        // # Post a root post as the current user and replies as the other user
        const root = await postAs(pw, user, channel, 'Another interesting post,');
        for (let i = 0; i < 20; i++) {
            await postAs(pw, others[0], channel, `Reply ${i}`, root.id);
        }

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # View the thread once and close it
        const post = await channelsPage.centerView.getPostById(root.id);
        await post.container.click();
        await channelsPage.sidebarRight.toBeVisible();
        await expect(rhsSeparator(channelsPage)).toBeVisible();
        await channelsPage.sidebarRight.close();

        // # Click on the message again
        await post.container.click();

        // * Verify the RHS opens and the new messages line is NOT visible
        await channelsPage.sidebarRight.toBeVisible();
        await expect(rhsSeparator(channelsPage)).toHaveCount(0);

        // # Close the RHS
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify mention counts are handled correctly when marking a thread as unread and then unfollowing it.
 */
test(
    'MM-T5671 should handle mention counts correctly when marking a thread as unread and unfollowing it',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {adminClient, team, user, channel, others} = await setupCrt(pw);
        const otherUser = others[0];

        // # Post a root post with a mention and two replies with mentions as the other user
        const root = await postAs(pw, otherUser, channel, `@${user.username} Root post for mention test`);
        const reply = await postAs(pw, otherUser, channel, `Hey @${user.username}, check this out!`, root.id);
        await postAs(pw, otherUser, channel, `Hey @${user.username}, check this out too!`, root.id);

        // # Add the user to a second team
        const otherTeam = await pw.createNewTeam(adminClient, {
            name: 'team',
            displayName: 'Team',
            type: 'O',
            unique: true,
        });
        await adminClient.addToTeam(otherTeam.id, user.id);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Click the root post to open the RHS and mark the reply as unread
        const post = await channelsPage.centerView.getPostById(root.id);
        await post.container.click();
        await channelsPage.sidebarRight.toBeVisible();
        await markAsUnreadFromMenu(channelsPage, reply.id, true);

        // # Close the RHS and switch to the other team
        await channelsPage.sidebarRight.close();
        await channelsPage.switchToTeam(otherTeam.name);
        await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(otherTeam.display_name);

        // * Verify the original team shows a mention badge
        const testTeamButton = page.locator(`#${team.name}TeamButton`);
        await expect(testTeamButton.locator('.badge')).toBeVisible();

        // # Switch back to the original team and unfollow the thread
        await channelsPage.switchToTeam(team.name);
        await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);
        const rootInChannel = await channelsPage.centerView.getPostById(root.id);
        await rootInChannel.threadFooter.container.getByText('Following', {exact: true}).click();
        await expect(rootInChannel.threadFooter.container.getByText('Follow', {exact: true})).toBeVisible();

        // # Switch to the other team, back and to the other team again
        await channelsPage.switchToTeam(otherTeam.name);
        await channelsPage.switchToTeam(team.name);
        await channelsPage.switchToTeam(otherTeam.name);
        await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(otherTeam.display_name);

        // * Verify the original team no longer shows a mention badge
        await expect(testTeamButton.locator('.badge')).toHaveCount(0);
    },
);
