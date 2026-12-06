// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type ChannelsPage} from '@mattermost/playwright-lib';

async function openInfo(channelsPage: ChannelsPage) {
    const settings = await channelsPage.openChannelSettings();
    const info = await settings.openInfoTab();
    return {settings, info};
}

async function confirmUrl(channelsPage: ChannelsPage) {
    await channelsPage.channelSettingsModal.container.getByRole('button', {name: 'Done'}).click();
}

/**
 * @objective Verify the channel settings modal opens from the channel menu and closes.
 */
test('MM-T1: Can open and close the channel settings modal', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'settings-open',
            displayName: 'Settings Open',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open channel settings
    const settings = await channelsPage.openChannelSettings();

    // * The modal is open
    await expect(settings.container.getByRole('heading', {name: 'Channel Settings'})).toBeVisible();

    // # Close it
    await settings.close();

    // * The modal is gone
    await expect(settings.container).not.toBeVisible();
});

/**
 * @objective Verify the channel settings modal moves between the Info and Archive tabs.
 */
test('MM-T2: Can navigate between tabs', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'settings-tabs',
            displayName: 'Settings Tabs',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open channel settings
    const settings = await channelsPage.openChannelSettings();
    const archiveTab = settings.container.getByRole('tab', {name: 'archive channel'});

    // * Info is selected and its panel is visible
    await expect(settings.infoTab).toHaveAttribute('aria-selected', 'true');
    await settings.infoSettings.toBeVisible();

    // # Open the Archive tab
    await archiveTab.click();

    // * Archive is selected and its panel is visible
    await expect(archiveTab).toHaveAttribute('aria-selected', 'true');
    await expect(settings.container.locator('.ChannelSettingsModal__archiveTab')).toBeVisible();

    // # Return to Info
    await settings.infoTab.click();
    await expect(settings.infoTab).toHaveAttribute('aria-selected', 'true');
    await settings.infoSettings.toBeVisible();
});

/**
 * @objective Verify editing the channel name does not change the URL, and that the name can be saved and restored.
 */
test('MM-T3: Can edit channel name and URL', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'settings-name',
            displayName: 'Settings Name',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Change the display name
    let opened = await openInfo(channelsPage);
    await opened.info.updateName('Updated Channel Name');

    // * The URL label still shows the original slug
    await expect(opened.info.urlLabel).toContainText(channel.name);

    // # Save and close
    await opened.info.save();
    await expect(opened.info.saveChangesPanel).toContainText('Settings saved');
    await opened.settings.close();

    // * The header shows the new name
    await channelsPage.centerView.header.toHaveTitle('Updated Channel Name');

    // # Restore the original name and URL
    opened = await openInfo(channelsPage);
    await opened.info.updateName(channel.display_name);
    await opened.info.updateUrl(channel.name);
    await confirmUrl(channelsPage);
    await opened.info.save();
    await expect(opened.info.saveChangesPanel).toContainText('Settings saved');
    await opened.settings.close();

    // * The header shows the original name
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
});

/**
 * @objective Verify a channel name change never rewrites the URL, and the URL changes only when it is edited.
 */
test(
    'MM-T31: Channel name changes do not auto-update URL, URL only changes when explicitly modified',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'url-behavior',
                displayName: 'URL Behavior',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);
        const explicitUrl = `explicit-url-${pw.random.id()}`;

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Change the name and save
        let opened = await openInfo(channelsPage);
        await opened.info.updateName('New Channel Name');
        await expect(opened.info.urlLabel).toContainText(channel.name);
        await opened.info.save();
        await expect(opened.info.saveChangesPanel).toContainText('Settings saved');

        // * The saved URL is still the original slug
        await expect(opened.info.urlLabel).toContainText(channel.name);

        // # Set the URL explicitly
        await opened.info.updateUrl(explicitUrl);
        await confirmUrl(channelsPage);
        await expect(opened.info.urlLabel).toContainText(explicitUrl);
        await opened.info.save();
        await expect(opened.info.saveChangesPanel).toContainText('Settings saved');
        await opened.settings.close();

        // * The browser URL uses the explicit slug
        await expect(page).toHaveURL(new RegExp(explicitUrl));

        // # Change the name again
        opened = await openInfo(channelsPage);
        await opened.info.updateName('Another Name Change');

        // * The URL stays on the explicit slug
        await expect(opened.info.urlLabel).toContainText(explicitUrl);
        await expect(opened.info.urlLabel).not.toContainText('another-name-change');
        await opened.info.save();
        await expect(opened.info.saveChangesPanel).toContainText('Settings saved');
        await expect(opened.info.urlLabel).toContainText(explicitUrl);
    },
);

/**
 * @objective Verify an empty channel name cannot be saved.
 */
test('MM-T4: Shows error for invalid channel name', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'invalid-name',
            displayName: 'Invalid Name',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Clear the name and try to save
    const {info} = await openInfo(channelsPage);
    await info.nameInput.clear();
    await info.save();

    // * The name field and the save panel report an error
    await expect(info.container.locator('.Input_fieldset')).toHaveClass(/Input_fieldset___error/);
    await expect(info.saveChangesPanel).toContainText('There are errors in the form above');
});

/**
 * @objective Verify the channel purpose and header can be edited and the header shows in the channel.
 */
test('MM-T6: Can edit channel purpose and header', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'purpose-header',
            displayName: 'Purpose Header',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Set a purpose and a header
    const {settings, info} = await openInfo(channelsPage);
    await info.updatePurpose('This is a test purpose');
    await info.updateHeader('This is a test header');
    await info.save();
    await expect(info.saveChangesPanel).toContainText('Settings saved');
    await settings.close();

    // * The channel header shows the new header
    await expect(channelsPage.centerView.header.container).toContainText('This is a test header');
});

/**
 * @objective Verify a purpose longer than 250 characters is rejected.
 */
test('MM-T7: Shows error when purpose exceeds character limit', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'long-purpose',
            displayName: 'Long Purpose',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Enter a purpose over the 250 character limit
    const {info} = await openInfo(channelsPage);
    await info.purposeInput.fill('a'.repeat(260));

    // * The purpose field and the save panel report an error
    await expect(channelsPage.page.locator('#channel_settings_purpose_textbox')).toHaveClass(/textarea--has-errors/);
    await expect(info.saveChangesPanel).toContainText('There are errors in the form above');
});

/**
 * @objective Verify a header longer than 1024 characters is rejected.
 */
test('MM-T8: Shows error when header exceeds character limit', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'long-header', displayName: 'Long Header', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Enter a header over the 1024 character limit
    const {info} = await openInfo(channelsPage);
    await info.headerInput.fill('a'.repeat(1050));

    // * The header field and the save panel report an error
    await expect(channelsPage.page.locator('#channel_settings_header_textbox')).toHaveClass(/textarea--has-errors/);
    await expect(info.saveChangesPanel).toContainText('There are errors in the form above');
});

/**
 * @objective Verify archiving from channel settings keeps the user in the archived channel until they navigate away.
 */
test('MM-T9: Can archive a channel and stay in archived channel view', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'archive-stay',
            displayName: 'Archive Stay',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Archive the channel from the Archive tab
    const settings = await channelsPage.openChannelSettings();
    await settings.container.getByRole('tab', {name: 'archive channel'}).click();
    await page.locator('#channelSettingsArchiveChannelButton').click();
    await expect(page.locator('#archiveChannelConfirmModal')).toBeVisible();
    await page.getByRole('button', {name: 'Confirm'}).click();

    // * The user stays in the archived channel
    await expect(page).toHaveURL(new RegExp(channel.name));
    await expect(channelsPage.archivedChannelMessage).toBeVisible();
    await expect(channelsPage.sidebarLeft.item(channel.name)).toBeVisible();

    // # Leave for Town Square
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * The archived channel drops out of the sidebar
    await expect(channelsPage.sidebarLeft.item(channel.name)).not.toBeVisible();
});

/**
 * @objective Verify switching tabs with unsaved channel settings is blocked and the save panel shows an error.
 */
test('MM-T10: Warns when switching tabs with unsaved changes', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'unsaved-tab', displayName: 'Unsaved Tab', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Edit the name, then try to open the Archive tab
    const {settings, info} = await openInfo(channelsPage);
    await info.updateName('Changed Name');
    await settings.container.getByRole('tab', {name: 'archive channel'}).click();

    // * Info stays selected and the save panel is in the error state
    await expect(settings.infoTab).toHaveAttribute('aria-selected', 'true');
    await expect(info.saveChangesPanel).toHaveClass(/error/);
});

/**
 * @objective Verify Reset discards an unsaved channel name and hides the save panel.
 */
test('MM-T11: Can reset changes without saving', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'reset-name', displayName: 'Reset Name', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Change the name, then reset
    const {info} = await openInfo(channelsPage);
    await info.updateName('Temporary Name');
    await info.resetChanges();

    // * The original name is restored and the save panel is gone
    await expect(info.nameInput).toHaveValue(channel.display_name);
    await expect(info.saveChangesPanel).not.toBeVisible();
});

/**
 * @objective Verify purpose and header markdown can be previewed in channel settings.
 */
test('MM-T12: Can preview purpose and header with markdown', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'markdown-preview',
            displayName: 'Markdown Preview',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Preview a purpose that uses bold and italic
    const {info} = await openInfo(channelsPage);
    await info.updatePurpose('This is **bold** and _italic_ text');
    const purposeBox = page
        .locator('#channel_settings_purpose_textbox')
        .locator('xpath=ancestor::div[contains(@class,"AdvancedTextbox")]');
    await purposeBox.locator('#PreviewInputTextButton').click();

    // * The preview renders the formatting
    const purposePreview = purposeBox.locator('.textbox-preview-area');
    await expect(purposePreview).toContainText('This is');
    await expect(purposePreview.locator('strong')).toHaveText('bold');
    await expect(purposePreview.locator('em')).toHaveText('italic');

    // # Preview a header that contains a link
    await info.updateHeader('Visit [Mattermost](https://mattermost.com)');
    const headerBox = page
        .locator('#channel_settings_header_textbox')
        .locator('xpath=ancestor::div[contains(@class,"AdvancedTextbox")]');
    await headerBox.locator('#PreviewInputTextButton').click();

    // * The preview renders the link
    const headerPreview = headerBox.locator('.textbox-preview-area');
    await expect(headerPreview).toContainText('Visit');
    await expect(headerPreview.getByRole('link', {name: 'Mattermost'})).toBeVisible();
});

/**
 * @objective Verify saving a channel URL that another channel already uses is rejected.
 */
test('MM-T13: Validates URL when editing channel name', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const first = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'first-url', displayName: 'First URL', type: 'O', unique: true}),
    );
    const second = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'second-url', displayName: 'Second URL', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, second.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, second.name);
    await channelsPage.toBeVisible();

    // # Point this channel's URL at the other channel and save
    const {info} = await openInfo(channelsPage);
    await info.updateUrl(first.name);
    await confirmUrl(channelsPage);
    await info.save();

    // * The save is rejected
    await expect(info.saveChangesPanel).toContainText('There are errors in the form above');
});
