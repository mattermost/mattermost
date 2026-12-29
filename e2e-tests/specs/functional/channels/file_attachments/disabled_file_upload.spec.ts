// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {dropAssetFile, expect, pasteAssetFile, test, withPatchedConfig} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

const attachmentsDisabledError = 'File attachments are disabled.';

async function openChannel(channelsPage: ChannelsPage, teamName: string) {
    await channelsPage.goto(teamName, 'town-square');
    await channelsPage.toBeVisible();
}

/**
 * @objective Verify no file attachment option is offered in the center channel, the RHS and in search when file
 * sharing is disabled.
 */
test('MM-T1147_1 Disallow file sharing in the channel', {tag: ['@file_attachments']}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    await withPatchedConfig(adminClient, {FileSettings: {EnableFileAttachments: false}}, async () => {
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await openChannel(channelsPage, team.name);
        const centerPostCreate = channelsPage.centerView.postCreate;

        // * Verify the attachment input does not exist in the center composer
        await expect(centerPostCreate.container.locator('#fileUploadInput')).toHaveCount(0);

        // * Verify attach is not offered in the center composer's + menu
        await centerPostCreate.openPlusMenu();
        await expect(centerPostCreate.attachFilesItem).toHaveCount(0);
        await page.keyboard.press('Escape');

        // * Verify the channel header files icon is not visible
        await expect(page.locator('#channel-header').locator('#channelHeaderFilesButton')).toHaveCount(0);

        // # Post a message and open its thread in the RHS
        await channelsPage.postMessage('sample');
        const post = await channelsPage.getLastPost();
        await post.reply();
        await channelsPage.sidebarRight.toBeVisible();
        const rhsPostCreate = channelsPage.sidebarRight.postCreate;

        // * Verify the attachment input does not exist in the reply composer
        await expect(rhsPostCreate.container.locator('#fileUploadInput')).toHaveCount(0);

        // * Verify attach is not offered in the reply composer's + menu
        await rhsPostCreate.openPlusMenu();
        await expect(rhsPostCreate.attachFilesItem).toHaveCount(0);
        await page.keyboard.press('Escape');

        // # Open the search box
        await channelsPage.globalHeader.openSearch();
        await channelsPage.searchBox.toBeVisible();

        // * Verify the search hints do not have the Files button
        await expect(channelsPage.searchBox.filesButton).toHaveCount(0);

        // # Search for the posted message
        await channelsPage.searchBox.search('sample');
        await channelsPage.searchResultsPanel.toBeVisible();

        // * Verify the search results do not have the Files tab
        await expect(page.locator('.files-tab')).toHaveCount(0);
    });
});

/**
 * @objective Verify dragging and dropping a file on the center channel and on the RHS produces an error when file
 * sharing is disabled.
 */
test(
    'MM-T1147_2 drag and drop a file on center and RHS should produce an error',
    {tag: ['@file_attachments']},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();

        await withPatchedConfig(adminClient, {FileSettings: {EnableFileAttachments: false}}, async () => {
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await openChannel(channelsPage, team.name);

            // # Drag and drop a file in the center channel
            await dropAssetFile(page.locator('.row.main'), 'mattermost-icon.png', 'image/png');

            // * Verify an error is shown saying file attachments are disabled
            await expect(channelsPage.centerView.postCreate.container.locator('.has-error')).toContainText(
                attachmentsDisabledError,
            );

            // # Post a message and open its thread in the RHS
            await channelsPage.postMessage('sample');
            const post = await channelsPage.getLastPost();
            await post.reply();
            await channelsPage.sidebarRight.toBeVisible();

            // # Drag and drop a file in the RHS
            await dropAssetFile(page.locator('.ThreadViewer'), 'mattermost-icon.png', 'image/png');

            // * Verify an error is shown saying file attachments are disabled
            await expect(channelsPage.sidebarRight.postCreate.container.locator('.has-error')).toContainText(
                attachmentsDisabledError,
            );
        });
    },
);

/**
 * @objective Verify pasting a file in the message box and in the reply box produces an error when file sharing is
 * disabled.
 */
test(
    'MM-T1147_3 copy a file and paste in message box and reply box should produce an error',
    {tag: ['@file_attachments']},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();

        await withPatchedConfig(adminClient, {FileSettings: {EnableFileAttachments: false}}, async () => {
            const {channelsPage} = await pw.testBrowser.login(user);
            await openChannel(channelsPage, team.name);

            // # Paste a file in the center channel
            await pasteAssetFile(channelsPage.centerView.postCreate.input, 'mattermost-icon.png', 'image/png');

            // * Verify an error is shown saying file attachments are disabled
            await expect(channelsPage.centerView.postCreate.container.locator('.has-error')).toContainText(
                attachmentsDisabledError,
            );

            // # Post a message and open its thread in the RHS
            await channelsPage.postMessage('sample');
            const post = await channelsPage.getLastPost();
            await post.reply();
            await channelsPage.sidebarRight.toBeVisible();

            // # Paste a file in the RHS
            await pasteAssetFile(channelsPage.sidebarRight.postCreate.input, 'mattermost-icon.png', 'image/png');

            // * Verify an error is shown saying file attachments are disabled
            await expect(channelsPage.sidebarRight.postCreate.container.locator('.has-error')).toContainText(
                attachmentsDisabledError,
            );
        });
    },
);

/**
 * @objective Verify the CMD/CTRL+U keyboard shortcut produces an error when file sharing is disabled.
 */
test('MM-T1147_4 keyboard shortcut CMD/CTRL+U should produce an error', {tag: ['@file_attachments']}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    await withPatchedConfig(adminClient, {FileSettings: {EnableFileAttachments: false}}, async () => {
        const {channelsPage} = await pw.testBrowser.login(user);
        await openChannel(channelsPage, team.name);

        // # Press the CMD/CTRL+U shortcut in the post textbox
        await channelsPage.centerView.postCreate.input.press('ControlOrMeta+u');

        // * Verify an error is shown saying file attachments are disabled
        await expect(channelsPage.centerView.postCreate.container.locator('.has-error')).toContainText(
            attachmentsDisabledError,
        );
    });
});
