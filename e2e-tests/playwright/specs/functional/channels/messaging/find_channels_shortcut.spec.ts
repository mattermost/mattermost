// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Ctrl+K finds a group message by a member's last name even when that name is not the conversation title.
 */
test('MM-T1226 Find a group message by a member name with Ctrl+K', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    const secondUser = await pw.createNewUserProfile(adminClient, {prefix: 'second'});
    const thirdUser = await pw.createNewUserProfile(adminClient, {prefix: 'third'});
    await adminClient.addToTeam(team.id, secondUser.id);
    await adminClient.addToTeam(team.id, thirdUser.id);
    const groupChannel = await userClient.createGroupChannel([user.id, secondUser.id, thirdUser.id]);

    // # Open the group message, post in it, then leave for Off-Topic
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.gotoMessage(team.name, groupChannel.name);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');
    await channelsPage.sidebarLeft.goToItem('off-topic');

    // # Open Find Channels and search by the start of the second user's last name
    await page.keyboard.press('Control+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.pressSequentially(secondUser.last_name.slice(0, 7));

    // * Verify the selected suggestion is the group message and shows a G badge
    const selected = channelsPage.findChannelsModal.container.getByRole('option', {
        name: new RegExp(secondUser.username),
    });
    await expect(selected).toBeVisible();
    await expect(selected).toContainText(secondUser.username);
    await expect(selected.getByText('G', {exact: true})).toBeVisible();
});

/**
 * @objective Verify Ctrl+K opens a direct message when its result is clicked, and the recipient sees the mention.
 */
test('MM-T1224 Open a direct message from Ctrl+K with the mouse', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const secondUser = await pw.createNewUserProfile(adminClient, {prefix: 'second'});
    await adminClient.addToTeam(team.id, secondUser.id);

    // # Open Find Channels and search by the start of the username
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await page.keyboard.press('Control+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.pressSequentially(secondUser.username.slice(0, 6));

    // # Click that person
    await expect(channelsPage.findChannelsModal.container.getByTestId(secondUser.username)).toBeVisible();
    await channelsPage.findChannelsModal.container.getByTestId(secondUser.username).click();

    // * Verify the direct message is open and the composer is focused
    await expect(page.locator('#channelIntro')).toContainText(secondUser.username);
    await expect(page.locator('#channelIntro')).toContainText(
        `This is the start of your direct message history with ${secondUser.username}`,
    );
    await expect(channelsPage.centerView.postCreate.input).toBeFocused();

    // # Send a direct message
    await channelsPage.postMessage(`Hi there, ${secondUser.username}!`);

    // # Sign in as the recipient
    const {channelsPage: recipientPage} = await pw.testBrowser.login(secondUser);
    await recipientPage.goto(team.name, 'off-topic');
    await recipientPage.toBeVisible();

    // * Verify the direct message is listed with a mention
    const directMessages = recipientPage.sidebarLeft.container.locator('.SidebarChannelGroup').filter({
        hasText: 'DIRECT MESSAGES',
    });
    const directMessage = directMessages.getByRole('link', {name: new RegExp(user.username)});
    await expect(directMessage).toBeVisible();
    await expect(directMessage).toContainText('1');
});
