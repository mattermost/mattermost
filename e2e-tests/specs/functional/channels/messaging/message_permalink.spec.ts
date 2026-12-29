// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify a copied post permalink opens the original message from another channel in compact and standard display.
 */
test('MM-T177 Copy a permalink and paste into another channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'permalink'});
    await adminClient.addToTeam(team.id, other.id);
    await userClient.createDirectChannel([user.id, other.id]);
    const channel = await adminClient.createPublicChannel(team.id, `Permalink ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    const message = `Hello${pw.random.id()}`;

    // # Open the direct message and post the source message
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await channelsPage.goto(team.name, `@${other.username}`);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const source = await channelsPage.getLastPost();
    const postId = await source.getId();
    const permalink = `${testConfig.baseURL}/${team.name}/pl/${postId}`;

    // # Copy the post link
    await source.hover();
    await source.postMenu.openDotMenu();
    await channelsPage.postDotMenu.copyLinkMenuItem.click();

    // * Verify the clipboard holds the permalink
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(permalink);

    for (const messageDisplay of ['compact', 'clean'] as const) {
        // # Switch display mode, post the permalink in another channel, and open it
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'display_settings', name: 'message_display', value: messageDisplay},
        ]);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(permalink);
        const posted = await channelsPage.getLastPost();
        await posted.getLink(permalink).click();

        // * Verify the permalink opens the direct message on that post, then the post id leaves the URL
        await expect(page).toHaveURL(new RegExp(`/messages/@${other.username}/${postId}`));
        await expect.poll(() => page.url(), {timeout: pw.duration.ten_sec}).not.toContain(`/${postId}`);
        await expect(page).toHaveURL(new RegExp(`/messages/@${other.username}(?:\\?|#|$)`));
        await (await channelsPage.getLastPost()).toContainText(message);
    }
});

/**
 * @objective Verify a permalink highlight fades and the post id is removed from the channel URL.
 */
test('Permalink highlight fades and the channel URL drops the post id', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'fade'});
    await adminClient.addToTeam(team.id, other.id);
    const dm = await userClient.createDirectChannel([user.id, other.id]);
    const message = `Hello${pw.random.id()}`;
    const post = await userClient.createPost({channel_id: dm.id, message});

    // # Open the direct message by its post permalink
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.goto(`/${team.name}/messages/@${other.username}/${post.id}`);
    await channelsPage.toBeVisible();
    const highlighted = await channelsPage.centerView.getPostById(post.id);

    // * Verify the post is highlighted and the URL still names it
    await expect(highlighted.container).toHaveClass(/post--highlight/);
    await expect(page).toHaveURL(new RegExp(`/${post.id}`));

    // * Verify the highlight fades and the URL returns to the channel
    await expect.poll(() => page.url(), {timeout: pw.duration.ten_sec}).not.toContain(post.id);
    await expect(highlighted.container).not.toHaveClass(/post--highlight/);
});
