// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Ctrl+K opens the Find Channels modal and pressing it again closes the modal.
 */
test('MM-T1240 opens and closes Find Channels with Ctrl+K', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Focus the message box and open Find Channels
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('Control+K');

    // * Verify the switcher is open, the hint is shown, and the input is focused
    await channelsPage.findChannelsModal.toBeVisible();
    await expect(page.locator('#quickSwitchHint')).toBeVisible();
    await expect(channelsPage.findChannelsModal.input).toBeFocused();

    // # Press the shortcut again
    await page.keyboard.press('Control+K');

    // * Verify the switcher closes
    await expect(channelsPage.findChannelsModal.container).not.toBeVisible();
    await expect(page.locator('#quickSwitchHint')).toHaveCount(0);
});

/**
 * @objective Verify Ctrl+K can open a public channel with the arrow keys and Enter after focus has left the message box.
 */
test(
    'MM-T1243 opens a public channel with arrow keys and Enter after leaving the message box',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const first = await adminClient.createPublicChannel(team.id, 'T1243A', 't1243a');
        const second = await adminClient.createPublicChannel(team.id, 'T1243B', 't1243b');
        await adminClient.addToChannel(user.id, first.id);
        await adminClient.addToChannel(user.id, second.id);

        // # Open the first channel, then click the post list so the message box is not focused
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, first.name);
        await channelsPage.toBeVisible();
        await page.locator('#postListContent').click();
        await expect(channelsPage.centerView.postCreate.input).not.toBeFocused();

        // # Open Find Channels and filter to the two channels
        await page.keyboard.press('Control+K');
        await channelsPage.findChannelsModal.toBeVisible();
        await channelsPage.findChannelsModal.input.fill('t1243');

        // * Verify the first matching channel is selected
        const firstResult = channelsPage.findChannelsModal.getResult(first.name);
        const secondResult = channelsPage.findChannelsModal.getResult(second.name);
        await expect(firstResult).toBeVisible();
        await expect(firstResult).toHaveClass(/suggestion--selected/);

        // # Move the highlight to the next match and confirm with Enter
        await page.keyboard.press('ArrowDown');
        await expect(secondResult).toHaveClass(/suggestion--selected/);
        await page.keyboard.press('Enter');

        // * Verify the second channel opens and the message box is focused
        await channelsPage.centerView.header.toHaveTitle(second.display_name);
        await expect(channelsPage.centerView.postCreate.input).toBeFocused();
    },
);

/**
 * @objective Verify Escape closes Find Channels and leaves the user on the channel they already had open.
 */
test(
    'MM-T1244 closes Find Channels with Escape and stays in the channel',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();
        const searchTerm = `missing-${pw.random.id()}`;

        // # Open Find Channels from the sidebar button and search for a term with no match
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.sidebarLeft.findChannelButton.click();
        await channelsPage.findChannelsModal.toBeVisible();
        await channelsPage.findChannelsModal.input.fill(searchTerm);

        // * Verify the empty result is shown
        await expect(channelsPage.findChannelsModal.container.getByTestId('no-results-title')).toContainText(
            searchTerm,
        );

        // # Press Escape
        await page.keyboard.press('Escape');

        // * Verify the modal is gone and the user is still in Off-Topic
        await expect(channelsPage.findChannelsModal.container).not.toBeVisible();
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic`));
    },
);

/**
 * @objective Verify typing @ and the start of a username in Find Channels opens that user's direct message.
 */
test('MM-T1246 opens a direct message when the search starts with @', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const [other] = await adminClient.createUsers(team.id, 1, 'atname');

    // # Open Find Channels and search with @ plus the start of the username
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('Control+K');
    await channelsPage.findChannelsModal.input.fill(`@${other.username.slice(0, 3)}`);

    // # Choose that user
    await channelsPage.findChannelsModal.getResult(other.username).click();

    // * Verify the direct message opens
    await expect(page).toHaveURL(new RegExp(`/${team.name}/messages/@${other.username}`));
    await channelsPage.centerView.header.toHaveTitle(other.username);
});

/**
 * @objective Verify a user can join a public channel they are not a member of from Find Channels.
 */
test('MM-T1227 joins a public channel from Find Channels', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {adminClient, adminUser, user, team} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Joinable');

    // # Open Find Channels and search for the public channel the user has not joined
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('Control+K');
    await expect(channelsPage.findChannelsModal.input).toBeFocused();
    await channelsPage.findChannelsModal.input.fill(channel.display_name);

    // # Select the channel
    await channelsPage.findChannelsModal.getResult(channel.name).click();

    // * Verify the channel opens, is listed in the sidebar, and shows who created it
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await expect(channelsPage.sidebarLeft.item(channel.name)).toBeVisible();
    await expect(channelsPage.centerView.channelIntro).toContainText('Public channel created by');
    await expect(channelsPage.centerView.channelIntro).toContainText(adminUser.username);
});

/**
 * @objective Verify a group message can be opened with the mouse from Find Channels.
 */
test('MM-T1245 opens a group message with the mouse from Find Channels', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const [second, third] = await adminClient.createUsers(team.id, 2, 'gm');
    await adminClient.createGroupChannel([user.id, second.id, third.id]);

    // # Open Find Channels and click the group message that contains both teammates
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await page.keyboard.press('Control+K');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(second.username);
    await channelsPage.findChannelsModal.container
        .getByRole('option')
        .filter({hasText: second.username})
        .filter({hasText: third.username})
        .click();

    // * Verify the group message intro names both teammates
    await expect(channelsPage.centerView.channelIntro).toContainText(
        'This is the start of your group message history with these teammates',
    );
    await channelsPage.centerView.header.toHaveTitle(second.username);
    await channelsPage.centerView.header.toHaveTitle(third.username);
});
