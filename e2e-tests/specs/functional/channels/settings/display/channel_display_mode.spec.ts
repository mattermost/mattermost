// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {openDisplaySettings} from './helpers';

test.use({viewport: {width: 1500, height: 660}});

async function setup(pw: PlaywrightExtended) {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Test for channel display mode');
    return {channelsPage};
}

async function expandChannelDisplay(channelsPage: ChannelsPage) {
    const {modal, display} = await openDisplaySettings(channelsPage);
    await display.channelDisplayModeEditButton.scrollIntoViewIfNeeded();
    await display.channelDisplayModeEditButton.click();
    await display.verifySectionIsExpanded('channelDisplayMode');
    return {modal, display};
}

/**
 * @objective Verify the Channel Display setting renders in its min view.
 */
test('Channel Display Mode should render in min setting view', {tag: '@account_setting'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Go to Settings > Display
    const {display} = await openDisplaySettings(channelsPage);

    // * The min view shows the title, description and Edit button
    await display.container.locator('#channel_display_modeTitle').scrollIntoViewIfNeeded();
    await expect(display.container.locator('#channel_display_modeTitle')).toContainText('Channel Display');
    await expect(display.container.locator('#channel_display_modeDesc')).toContainText('Full width');
    await expect(display.channelDisplayModeEditButton).toContainText('Edit');
});

/**
 * @objective Verify the Channel Display setting renders in its max view.
 */
test('Channel Display Mode should render in max setting view', {tag: '@account_setting'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Expand Channel Display
    const {display} = await expandChannelDisplay(channelsPage);

    // * Both options and the Save/Cancel buttons are shown
    await expect(display.container.getByText('Full width', {exact: true})).toBeVisible();
    await expect(display.container.getByText('Fixed width, centered', {exact: true})).toBeVisible();
    await expect(display.container.getByRole('button', {name: 'Save', exact: true})).toBeVisible();
    await expect(display.container.getByRole('button', {name: 'Cancel', exact: true})).toBeVisible();
});

/**
 * @objective Verify choosing "Full width" renders post content at full width.
 */
test('MM-T296 change channel display mode setting to "Full width"', {tag: '@account_setting'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Choose Full width and save
    const {modal, display} = await expandChannelDisplay(channelsPage);
    await display.container.getByRole('radio', {name: 'Full width'}).check({force: true});
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();

    // * The min view shows Full width
    await expect(display.container.locator('#channel_display_modeDesc')).toContainText('Full width');

    // # Close the Settings modal
    await modal.close();

    // * Post content is not centered
    const postContent = channelsPage.centerView.container.getByTestId('postContent').first();
    await expect(postContent).toBeVisible();
    await expect(postContent).toHaveClass(/post__content/);
    await expect(postContent).not.toHaveClass(/center/);
});

/**
 * @objective Verify choosing "Fixed width, centered" renders post content fixed and centered.
 */
test('MM-T295 Channel display mode setting to "Fixed width, centered"', {tag: '@account_setting'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Choose Fixed width, centered and save
    const {modal, display} = await expandChannelDisplay(channelsPage);
    await display.container.getByRole('radio', {name: 'Fixed width, centered'}).check({force: true});
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();

    // * The min view shows Fixed width
    await expect(display.container.locator('#channel_display_modeDesc')).toContainText('Fixed width');

    // # Close the Settings modal and go to Town Square
    await modal.close();
    await channelsPage.sidebarLeft.goToItem('town-square');

    // * Post content is fixed and centered
    const postContent = channelsPage.centerView.container.getByTestId('postContent').first();
    await expect(postContent).toBeVisible();
    await expect(postContent).toHaveClass(/post__content center/);
});
