// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the channel header preview button toggles the header editor between edit and preview.
 */
test('Create channel, modify header, and verify preview button functionality', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'header-preview',
            displayName: 'Header Preview',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open channel settings and type a header
    const settings = await channelsPage.openChannelSettings();
    await expect(settings.container.getByRole('heading', {name: 'Channel Settings'})).toBeVisible();
    const info = await settings.openInfoTab();
    await info.updateHeader('This is the new header content');

    const headerBox = page
        .locator('#channel_settings_header_textbox')
        .locator('xpath=ancestor::div[contains(@class,"AdvancedTextbox")]');
    const preview = headerBox.locator('#PreviewInputTextButton');

    // * Preview starts off and the editor is displayed
    await expect(preview).toHaveAttribute('aria-pressed', 'false');
    await expect(page.locator('#channel_settings_header_textbox')).toHaveCSS('display', 'block');

    // # Turn preview on
    await preview.click();

    // * The editor is hidden and preview is pressed
    await expect(page.locator('#channel_settings_header_textbox')).toHaveCSS('display', 'none');
    await expect(preview).toHaveAttribute('aria-pressed', 'true');
});
