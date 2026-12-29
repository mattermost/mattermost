// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createChannelWithGuest, useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * @objective Verify a post by a guest user shows the Guest badge and its author opens the user profile popover.
 */
test('MM-T1371 User profile popover shows guest badge', {tag: '@guest_account'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, team, user} = await pw.initSetup();
    await setGuestConfig(adminClient);
    const {channel, guest} = await createChannelWithGuest(pw, adminClient, team, [user.id]);

    // # The guest posts a message
    const {client: guestClient} = await pw.makeClient(guest);
    const post = await guestClient.createPost({channel_id: channel.id, message: 'Hello from the guest'});

    // # Log in as the regular user and visit the channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    const guestPost = await channelsPage.centerView.getPostById(post.id);
    await guestPost.toBeVisible();

    // * The post header shows the Guest badge
    await expect(guestPost.container.getByText('GUEST', {exact: true})).toBeVisible();

    // # Open the profile popover of the guest
    const popover = await channelsPage.openProfilePopover(guestPost);

    // * The popover shows the Guest badge
    await expect(popover.container.getByText('GUEST', {exact: true})).toBeVisible();
});
