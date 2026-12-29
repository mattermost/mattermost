// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const hexError = "Channel names can't be in a hexadecimal format. Please enter a different channel name.";

/**
 * @objective Verify renaming a channel URL to two 26-character user IDs joined by underscores is rejected.
 */
test(
    'MM-T884_1 Renaming channel name validates against two user IDs being used in URL',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, 'Test__Channel');
        await adminClient.addToChannel(user.id, channel.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open channel settings from the channel header dropdown
        const channelSettings = await channelsPage.openChannelSettings();
        const info = await channelSettings.openInfoTab();

        // # Edit the URL and type two 26 character strings joined by two underscores
        await info.updateUrl('uzsfmtmniifsjgesce4u7yznyh__uzsfmtmniifsjgesce5u7yznyh');

        // * The appropriate errors are shown
        await expect(info.saveChangesPanel).toContainText('There are errors in the form above');
        await expect(info.container.getByRole('alert')).toContainText('User IDs are not allowed in channel URLs.');

        // # Reset the changes so the modal can be closed, then close it
        await info.resetButton.click();
        await channelSettings.close();
    },
);

/**
 * @objective Verify a new channel whose name is two 26-character user IDs joined by underscores is rejected.
 */
test(
    'MM-T884_2 Creating new channel validates against two user IDs being used as channel name',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the Create channel modal and enter the invalid name
        const modal = await channelsPage.openNewChannelModal();
        await modal.displayNameInput.fill('uzsfmtmniifsjgesce4u7yznyh__uzsfmtmniifsjgesce5u7yznyh');
        await modal.create();

        // * The hexadecimal-name error is shown
        await expect(modal.container.getByText(hexError)).toBeVisible();

        // # Cancel
        await modal.cancel();
        await expect(modal.container).not.toBeVisible();
    },
);

/**
 * @objective Verify a new channel named like a group message hash is rejected.
 */
test(
    'MM-T884_3 Creating a new channel validates against gm-like names being used as channel name',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the Create channel modal and enter a 40-character hexadecimal name
        const modal = await channelsPage.openNewChannelModal();
        await modal.displayNameInput.fill('71b03afcbb2d503d49f87f057549c43db4e19f92');
        await modal.create();

        // * The hexadecimal-name error is shown
        await expect(modal.container.getByText(hexError)).toBeVisible();

        // # Cancel
        await modal.cancel();
        await expect(modal.container).not.toBeVisible();
    },
);

/**
 * @objective Verify spaces between characters in a channel name and URL are trimmed and dashed respectively when saved.
 */
test(
    'MM-T883 Channel URL validation for spaces between characters',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const firstWord = pw.random.id(26);
        const secondWord = pw.random.id(26);
        const channel = await adminClient.createPublicChannel(
            team.id,
            'Test Channel for URL Validation',
            `test-channel-${pw.random.id(8)}`,
        );
        await adminClient.addToChannel(user.id, channel.id);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open channel settings from the channel header dropdown
        const channelSettings = await channelsPage.openChannelSettings();
        const info = await channelSettings.openInfoTab();

        // # Change the channel name to two 26-character words separated by 2 spaces
        const spaced = `${firstWord}  ${secondWord}`;
        await info.updateName(spaced);

        // # The URL no longer follows the name, so set it manually with the same spacing
        await info.updateUrl(spaced);
        await info.container.getByRole('button', {name: 'Done'}).click();

        // # Save changes
        await info.saveButton.click();

        // * The changes are saved
        await expect(info.saveChangesPanel).toContainText('Settings saved');

        // # Close the modal
        await channelSettings.close();

        // * The channel name is updated with extra spaces trimmed
        await expect(channelsPage.centerView.header.title).toHaveText(`${firstWord} ${secondWord}`);

        // * The channel URL is updated with the spaces replaced by dashes
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${firstWord}--${secondWord}$`));
    },
);
