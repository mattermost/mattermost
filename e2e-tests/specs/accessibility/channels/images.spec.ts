// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify images (profile image, post thumbnails, profile popover avatar, theme icons) have accessible names.
 */
test('MM-T1508 Accessibility support in different images', {tag: ['@accessibility', '@images']}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // * The profile image in the header has an alt text
    await expect(channelsPage.globalHeader.userProfileMenu.getByAltText('user profile image')).toBeVisible();

    // # Upload an image in a post
    await channelsPage.postMessage('Image upload', ['small-image.png']);

    // * The uploaded image in the post body (not the avatar) has an accessible label
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.locator('.post__body img').first()).toHaveAttribute(
        'aria-label',
        'file thumbnail small-image.png',
    );

    // # Post a message as a different user and open their profile popover
    const channel = await adminClient.getChannelByName(team.id, 'off-topic');
    await adminClient.addToChannel(otherUser.id, channel.id);
    const {client: otherClient} = await pw.makeClient(otherUser, {useCache: false});
    const message = `hello from ${otherUser.username}: ${pw.random.id()}`;
    await otherClient.createPost({channel_id: channel.id, message});
    const otherPost = await channelsPage.centerView.getPostByText(message);
    await channelsPage.openProfilePopover(otherPost);

    // * The popover avatar has an alt text
    await expect(page.locator('.user-profile-popover .Avatar')).toHaveAttribute(
        'alt',
        `${otherUser.username} profile image`,
    );

    // # Close the popover and open Settings > Display > Theme
    await page.keyboard.press('Escape');
    const settingsModal = await channelsPage.globalHeader.openSettings();
    await settingsModal.openDisplayTab();
    await settingsModal.container.locator('#themeEdit').click();

    // * Theme images have an accessible name in each appearance picker
    for (const [scheme, theme] of [
        ['light', 'Denim'],
        ['dark', 'Onyx'],
    ]) {
        const icon = settingsModal.container
            .getByRole('group', {name: `Choose a ${scheme} theme`})
            .getByRole('img', {name: `${theme} theme icon`});
        await icon.scrollIntoViewIfNeeded();
        await expect(icon).toBeVisible();
    }
});
