// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a system admin can make an archived public channel private from the System Console
 * Channel Configuration page, and that the channel stays archived with the conversion message posted.
 */
test('converts an archived channel to private from the System Console', {tag: '@system_console'}, async ({pw}) => {
    const {team, adminUser, adminClient} = await pw.initSetup();

    // # Create a public channel and archive it
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, displayName: 'Archived Channel', name: 'archived-channel', type: 'O'}),
    );
    await adminClient.deleteChannel(channel.id);

    // # Open the archived channel's configuration page
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const {page} = systemConsolePage;
    await page.goto(`/admin_console/user_management/channels/${channel.id}`);

    // * The channel is shown as archived and its privacy can be changed
    await expect(page.getByRole('button', {name: 'Unarchive Channel'})).toBeVisible();
    const privateSegment = page.getByTestId('allow-all-toggle-private');
    await expect(privateSegment).toBeEnabled();

    // # Make the channel private, save and confirm
    await privateSegment.click();
    await page.getByTestId('saveSetting').click();
    await page.getByRole('button', {name: 'Yes, convert to private channel'}).click();

    // * The page returns to the channel list after a successful save
    await page.waitForURL(/\/admin_console\/user_management\/channels$/);

    // * The channel is private and still archived
    const updated = await adminClient.getChannel(channel.id);
    expect(updated.type).toBe('P');
    expect(updated.delete_at).not.toBe(0);

    // * The conversion message is posted in the archived channel
    const posts = await adminClient.getPosts(channel.id);
    expect(posts.posts[posts.order[0]].type).toBe('system_change_chan_privacy');
});

/**
 * @objective Verify making a channel private and archiving it in one System Console save applies both changes.
 */
test('applies a privacy change saved together with archiving', {tag: '@system_console'}, async ({pw}) => {
    const {team, adminUser, adminClient} = await pw.initSetup();

    // # Create a public channel
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, displayName: 'Live Channel', name: 'live-channel', type: 'O'}),
    );

    // # Open the channel's configuration page
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const {page} = systemConsolePage;
    await page.goto(`/admin_console/user_management/channels/${channel.id}`);

    // # Make it private, then archive it, and save both together
    await page.getByTestId('allow-all-toggle-private').click();
    await page.getByRole('button', {name: 'Archive Channel'}).click();
    await page.getByTestId('saveSetting').click();
    await page.getByRole('button', {name: 'Save and Archive Channel'}).click();

    // * The page returns to the channel list after a successful save
    await page.waitForURL(/\/admin_console\/user_management\/channels$/);

    // * The channel is both private and archived
    const updated = await adminClient.getChannel(channel.id);
    expect(updated.type).toBe('P');
    expect(updated.delete_at).not.toBe(0);
});
