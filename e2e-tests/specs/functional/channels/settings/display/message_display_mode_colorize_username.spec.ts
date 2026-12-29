// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {openDisplaySettings, setMessageDisplay} from './helpers';

const colorizeName = 'Colorize usernames: Use colors to distinguish users in compact mode';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);
    const channel = await adminClient.getChannelByName(team.id, 'off-topic');
    await adminClient.addToChannel(otherUser.id, channel.id);

    // # Post a message from each user
    const {client: otherClient} = await pw.makeClient(otherUser);
    await otherClient.createPost({channel_id: channel.id, message: 'Other message'} as any);
    await userClient.createPost({channel_id: channel.id, message: 'Test message'} as any);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    return {user, otherUser, channelsPage, page};
}

async function openMessageDisplay(channelsPage: ChannelsPage) {
    const {modal, display} = await openDisplaySettings(channelsPage);
    await display.messageDisplayEditButton.scrollIntoViewIfNeeded();
    await display.messageDisplayEditButton.click();
    await display.verifySectionIsExpanded('messageDisplay');
    return {modal, display};
}

async function saveAndClose(
    channelsPage: ChannelsPage,
    display: Awaited<ReturnType<typeof openMessageDisplay>>['display'],
) {
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(display.messageDisplayEditButton).toBeVisible();
    await channelsPage.settingsModal.close();
}

/**
 * @objective Verify the colorize usernames option does not exist in Standard message display.
 */
test(
    'MM-T4984_1 Message Display: colorize usernames option should not exist in Standard mode',
    {tag: '@account_setting'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);

        // # Select Standard display
        await setMessageDisplay(channelsPage, 'Standard');

        // # Go to Settings > Display > Message Display
        const {display} = await openMessageDisplay(channelsPage);

        // * The colorize option does not exist
        await expect(display.container.getByRole('checkbox', {name: colorizeName})).toHaveCount(0);

        await saveAndClose(channelsPage, display);
    },
);

/**
 * @objective Verify the colorize usernames option exists in Compact mode, is on by default, and gives each user a stable distinct color.
 */
test(
    'MM-T4984_2 Message Display: colorize usernames option should exist in Compact mode and function as expected',
    {tag: '@account_setting'},
    async ({pw}) => {
        const {user, otherUser, channelsPage, page} = await setup(pw);

        // # Select Compact display
        await setMessageDisplay(channelsPage, 'Compact');

        // # Go to Settings > Display > Message Display
        const {display} = await openMessageDisplay(channelsPage);

        // * The colorize option exists and is checked by default
        const checkbox = display.container.getByRole('checkbox', {name: colorizeName});
        await expect(checkbox).toBeChecked();
        await saveAndClose(channelsPage, display);

        // # Read the colors of both usernames
        const firstName = channelsPage.centerView.container.getByText(user.username, {exact: true}).first();
        const otherName = channelsPage.centerView.container.getByText(otherUser.username, {exact: true}).first();
        const firstColor = await firstName.getAttribute('style');
        const otherColor = await otherName.getAttribute('style');

        // * The colors are different
        expect(firstColor).toBeTruthy();
        expect(firstColor).not.toEqual(otherColor);

        // # Reload
        await page.reload();
        await channelsPage.toBeVisible();

        // * The colors are the same after reload
        await expect(firstName).toHaveAttribute('style', firstColor as string);
        await expect(otherName).toHaveAttribute('style', otherColor as string);
    },
);

/**
 * @objective Verify disabling the colorize usernames option reverts usernames to the normal text color.
 */
test(
    'MM-T4984_3 Message Display: disabling colorize should revert colors to normal color',
    {tag: '@account_setting'},
    async ({pw}) => {
        const {user, otherUser, channelsPage} = await setup(pw);

        // # Record the default username color in Standard display
        await setMessageDisplay(channelsPage, 'Standard');
        const firstName = channelsPage.centerView.container.getByText(user.username, {exact: true}).first();
        const otherName = channelsPage.centerView.container.getByText(otherUser.username, {exact: true}).first();
        const defaultColor = await firstName.evaluate((el: Element) => getComputedStyle(el).color);

        // # Select Compact display and uncheck colorize
        await setMessageDisplay(channelsPage, 'Compact');
        const {display} = await openMessageDisplay(channelsPage);
        const checkbox = display.container.getByRole('checkbox', {name: colorizeName});
        await expect(checkbox).toBeChecked();
        await checkbox.uncheck({force: true});
        await expect(checkbox).not.toBeChecked();
        await saveAndClose(channelsPage, display);

        // * The usernames are back to the normal color
        await expect(firstName).toHaveCSS('color', defaultColor);
        await expect(otherName).toHaveCSS('color', defaultColor);
    },
);
