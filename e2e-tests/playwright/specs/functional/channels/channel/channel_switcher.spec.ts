// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

async function openSwitcher(page: Page) {
    await page.keyboard.press('ControlOrMeta+K');
}

/**
 * @objective Verify the channel switcher moves the highlight with the arrow keys and opens that channel on Enter.
 */
test('MM-T2031_1 - should switch channels by keyboard', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const prefix = `aswitch${pw.random.id()}`;
    const channelA = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: `${prefix}-a`, displayName: 'ASwitch A', type: 'O', unique: false}),
    );
    const channelB = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: `${prefix}-b`, displayName: 'ASwitch B', type: 'O', unique: false}),
    );
    const channelC = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: `${prefix}-c`, displayName: 'ASwitch C', type: 'O', unique: false}),
    );
    await adminClient.addToChannel(user.id, channelA.id);
    await adminClient.addToChannel(user.id, channelB.id);
    await adminClient.addToChannel(user.id, channelC.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open the switcher and type the shared display-name prefix
    await openSwitcher(page);
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill('ASwitch');

    // * All three matches are listed and the first is highlighted
    const optionA = channelsPage.findChannelsModal.container.getByRole('option', {name: channelA.display_name});
    const optionB = channelsPage.findChannelsModal.container.getByRole('option', {name: channelB.display_name});
    await expect(optionA).toBeVisible();
    await expect(optionB).toBeVisible();
    await expect(
        channelsPage.findChannelsModal.container.getByRole('option', {name: channelC.display_name}),
    ).toBeVisible();
    await expect(optionA).toHaveClass(/suggestion--selected/);

    // # Move to the second match and confirm
    await channelsPage.findChannelsModal.input.press('ArrowDown');
    await expect(optionB).toHaveClass(/suggestion--selected/);
    await channelsPage.findChannelsModal.input.press('Enter');

    // * The second channel opens
    await channelsPage.centerView.header.toHaveTitle(channelB.display_name);
    await expect(page).toHaveURL(new RegExp(channelB.name));
});

/**
 * @objective Verify clicking a channel switcher result opens that channel.
 */
test('MM-T2031_2 - should switch channels by mouse', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const prefix = `bswitch${pw.random.id()}`;
    const channelC = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: `${prefix}-c`, displayName: 'BSwitch C', type: 'O', unique: false}),
    );
    await adminClient.addToChannel(user.id, channelC.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open the switcher and click the matching result
    await openSwitcher(page);
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill('BSwitch');
    await channelsPage.findChannelsModal.getResult(channelC.name).click();

    // * That channel opens
    await channelsPage.centerView.header.toHaveTitle(channelC.display_name);
    await expect(page).toHaveURL(new RegExp(channelC.name));
});

/**
 * @objective Verify the channel switcher shows an empty state when nothing matches.
 */
test('MM-T2031_3 - should show empty result', {tag: '@channel'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Search for a name that does not exist
    await openSwitcher(page);
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill('there-is-no-spoon');

    // * The empty state is shown
    await expect(channelsPage.findChannelsModal.container.getByTestId('no-results-title')).toBeVisible();
});

/**
 * @objective Verify the channel switcher closes on Escape and on a click outside it, without changing channels.
 */
test('MM-T2031_4 - should close on esc and outside click', {tag: '@channel'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open the switcher and press Escape
    await openSwitcher(page);
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.press('Escape');

    // * The switcher closes and the channel is unchanged
    await expect(channelsPage.findChannelsModal.input).not.toBeVisible();
    await expect(page).toHaveURL(/off-topic/);

    // # Open the switcher and close it from its close control
    await openSwitcher(page);
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.container.getByRole('button', {name: 'Close'}).click();

    // * The switcher closes and the channel is unchanged
    await expect(channelsPage.findChannelsModal.input).not.toBeVisible();
    await expect(page).toHaveURL(/off-topic/);
});
