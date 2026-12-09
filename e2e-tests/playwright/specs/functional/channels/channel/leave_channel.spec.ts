// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify leaving a channel while a reply thread is open closes the RHS and returns to Town Square.
 */
test('MM-T4429_1 Leave a channel while RHS is open', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'leave-rhs', displayName: 'Leave RHS', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const root = await userClient.createPost({channel_id: channel.id, message: 'Test leave channel while RHS open'});
    await userClient.createPost({channel_id: channel.id, message: 'another reply!', root_id: root.id});

    const patched = await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

    try {
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the reply thread
        const post = await channelsPage.getLastPost();
        await post.reply();
        await channelsPage.sidebarRight.toBeVisible();
        await expect(channelsPage.sidebarRight.postCreate.input).toBeVisible();

        // # Leave the channel
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.leaveChannel.click();

        // * The RHS closes and Town Square is shown
        await expect(channelsPage.sidebarRight.container).not.toBeVisible();
        await expect(page).toHaveURL(/\/channels\/town-square/);
        await channelsPage.centerView.header.toHaveTitle('Town Square');
    } finally {
        await patched.restore();
    }
});

/**
 * @objective Verify leaving a channel while a collapsed reply thread is open closes the RHS and returns to Town Square.
 */
test('MM-T4429_2 Leave a channel while RHS is open and CRT on', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'leave-crt', displayName: 'Leave CRT', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'collapsed_reply_threads', value: 'on'},
    ]);
    const root = await userClient.createPost({channel_id: channel.id, message: 'Test leave channel while RHS open'});
    await userClient.createPost({channel_id: channel.id, message: 'another reply!', root_id: root.id});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * The message box is available with collapsed reply threads on
    await expect(channelsPage.centerView.postCreate.input).toBeVisible();

    // # Open the reply thread
    const post = await channelsPage.getLastPost();
    await post.reply();
    await channelsPage.sidebarRight.toBeVisible();
    await expect(channelsPage.sidebarRight.postCreate.input).toBeVisible();

    // # Leave the channel
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.leaveChannel.click();

    // * The RHS closes and Town Square is shown
    await expect(channelsPage.sidebarRight.container).not.toBeVisible();
    await expect(page).toHaveURL(/\/channels\/town-square/);
    await channelsPage.centerView.header.toHaveTitle('Town Square');
});
