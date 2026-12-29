// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * Creates a team with a "C1" channel (sorted before Off-Topic in the sidebar) and logs the user in on Off-Topic.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const testChannel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'c1', displayName: 'C1', type: 'O'}),
    );
    await adminClient.addToChannel(user.id, testChannel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

    return {adminClient, team, testChannel, channelsPage, page};
}

/**
 * @objective Verify Alt + Up/Down arrows switch to the previous/next channel in the sidebar.
 */
test('should switch channels when pressing the alt + arrow hotkeys', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {team, testChannel, channelsPage, page} = await setup(pw);

    // # Post any message
    await channelsPage.postMessage('hello');

    // # Press alt + up
    await page.keyboard.press('Alt+ArrowUp');

    // * Verify the channel changed to the test channel
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${testChannel.name}`));
    await channelsPage.centerView.header.toHaveTitle(testChannel.display_name);

    // # Press alt + down
    await page.keyboard.press('Alt+ArrowDown');

    // * Verify the channel changed to Off-Topic
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic`));
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');
});

/**
 * @objective Verify Alt + Shift + Up/Down arrows switch to the previous/next unread channel, skipping read channels.
 */
test(
    'should switch to unread channels when pressing the alt + shift + arrow hotkeys',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, team, testChannel, channelsPage, page} = await setup(pw);

        // # Create a second channel the user is not a member of and have another user post in the test channel
        await adminClient.createChannel(pw.random.channel({teamId: team.id, name: 'c2', displayName: 'C2', type: 'O'}));
        await adminClient.createPost({channel_id: testChannel.id, message: 'Test'});
        await channelsPage.sidebarLeft.assertItemUnread(testChannel.name);

        // # Post any message
        await channelsPage.postMessage('hello');
        const offTopicId = (await adminClient.getChannelByName(team.id, 'off-topic')).id;

        // # Press alt + shift + up
        await page.keyboard.press('Alt+Shift+ArrowUp');

        // * Verify the channel changed to the test channel
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${testChannel.name}`));
        await channelsPage.centerView.header.toHaveTitle(testChannel.display_name);

        // # Have another user post in Off-Topic
        await adminClient.createPost({channel_id: offTopicId, message: 'Test'});
        await channelsPage.sidebarLeft.assertItemUnread('off-topic');

        // # Press alt + shift + down
        await page.keyboard.press('Alt+Shift+ArrowDown');

        // * Verify the channel changed back to Off-Topic
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic`));
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');
    },
);

/**
 * @objective Verify Ctrl/Cmd + K opens and closes the channel switcher.
 */
test('should open and close channel switcher on ctrl/cmd + k', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);

    // * Verify the channel has loaded
    await expect(channelsPage.centerView.header.title).toBeVisible();

    // # Press ctrl/cmd + k
    await page.keyboard.press('ControlOrMeta+K');

    // * Verify the modal has been opened
    await channelsPage.findChannelsModal.toBeVisible();

    // # Press ctrl/cmd + k
    await page.keyboard.press('ControlOrMeta+K');

    // * Verify the modal has been closed
    await expect(channelsPage.findChannelsModal.container).not.toBeVisible();
});
