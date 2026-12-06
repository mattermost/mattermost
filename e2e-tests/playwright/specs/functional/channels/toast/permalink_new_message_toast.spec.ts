// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

import {postList, scrollPostListToBottom, seedPosts, setupToastChannel} from './toast_helpers';

/**
 * @objective Verify a permalink view still shows the new-messages toast, and Jump reveals the latest post and drops the post id from the URL.
 */
test('MM-T1794 Permalink post view combined with New Message toast', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);
    const posts = await seedPosts(otherClient, channel.id, 30, token);
    const target = posts[posts.length - 1];
    const earlier = posts[1];

    // # Read the channel, then post a permalink to its latest message
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await scrollPostListToBottom(page);
    const permalink = `${testConfig.baseURL}/${team.name}/pl/${target.id}`;
    await channelsPage.postMessage(permalink);

    // # Open the permalink
    const permalinkPost = await channelsPage.getLastPost();
    await permalinkPost.body.getByRole('link', {name: permalink}).click();

    // * Verify the URL points at the linked post
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${channel.name}/${target.id}`));

    // # Scroll up to an older post so the latest messages are below the viewport
    const earlierLocator = channelsPage.centerView.postById(earlier.id);
    const list = postList(page);
    await expect
        .poll(async () => {
            if (await earlierLocator.count()) {
                return true;
            }
            await list.evaluate((element) => {
                element.scrollTop = Math.max(0, element.scrollTop - element.clientHeight);
            });
            return false;
        })
        .toBe(true);
    const earlierPost = await channelsPage.centerView.getPostById(earlier.id);
    await earlierPost.container.scrollIntoViewIfNeeded();
    await otherClient.createPost({channel_id: channel.id, message: 'Random Message'});
    await otherClient.createPost({channel_id: channel.id, message: 'Last Message'});

    // * Verify the newest message is not on screen and the toast offers a jump
    const lastMessage = channelsPage.centerView.postViews.getByText('Last Message', {exact: true});
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText(/new message/);
    await expect(lastMessage).not.toBeInViewport();

    // # Jump from the toast
    await channelsPage.centerView.toast.clickJump();

    // * Verify the newest message is on screen and the URL is the channel again
    await expect(lastMessage).toBeInViewport();
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${channel.name}(?:\\?|#|$)`));
    await expect(page).not.toHaveURL(new RegExp(target.id));
});
