// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, permissionCheckboxIds, test} from '@mattermost/playwright-lib';

import {READ_ONLY_PLACEHOLDER, setupChannelModeration, visitChannel} from './helpers';

/**
 * @objective Verify disabling and re-enabling Create Posts for Guests makes the channel read-only and writable for guests.
 */
test('MM-T1541 Create Post option for Guests', {tag: ['@system_console', '@channel_moderation']}, async ({pw}) => {
    const {adminUser, channel, team, guest, restore} = await setupChannelModeration(pw);

    try {
        const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

        // # Uncheck the Create Posts option for Guests and save
        await adminConsole.channelDetail.visit(channel.name);
        await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.CREATE_POSTS_GUESTS);
        await adminConsole.channelDetail.saveConfigForChannel();

        // # Visit the channel as a guest
        const {channelsPage} = await visitChannel(pw, guest, channel, team);
        const textbox = channelsPage.centerView.postCreate.input;

        // * The channel is read-only and the textbox is disabled
        await expect(textbox).toHaveAttribute('placeholder', READ_ONLY_PLACEHOLDER);
        await expect(textbox).toBeDisabled();

        // # Allow Create Posts for Guests again and save
        await adminConsole.channelDetail.visit(channel.name);
        await adminConsole.channelDetail.moderation.enablePermission(permissionCheckboxIds.CREATE_POSTS_GUESTS);
        await adminConsole.channelDetail.saveConfigForChannel();

        // # Visit the channel as a guest again
        const {channelsPage: guestPage} = await visitChannel(pw, guest, channel, team);
        const writableTextbox = guestPage.centerView.postCreate.input;

        // * The guest can write to the channel
        await expect(writableTextbox).toHaveAttribute('placeholder', `Write to ${channel.display_name}`);
        await expect(writableTextbox).toBeEnabled();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify disabling and re-enabling Create Posts for Members makes the channel read-only and writable for members.
 */
test('MM-T1542 Create Post option for Members', {tag: ['@system_console', '@channel_moderation']}, async ({pw}) => {
    const {adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

    try {
        const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

        // # Uncheck the Create Posts option for Members and save
        await adminConsole.channelDetail.visit(channel.name);
        await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.CREATE_POSTS_MEMBERS);
        await adminConsole.channelDetail.saveConfigForChannel();

        // # Visit the channel as a member
        const {channelsPage} = await visitChannel(pw, user, channel, team);
        const textbox = channelsPage.centerView.postCreate.input;

        // * The channel is read-only and the textbox is disabled
        await expect(textbox).toHaveAttribute('placeholder', READ_ONLY_PLACEHOLDER);
        await expect(textbox).toBeDisabled();

        // # Allow Create Posts for Members again and save
        await adminConsole.channelDetail.visit(channel.name);
        await adminConsole.channelDetail.moderation.enablePermission(permissionCheckboxIds.CREATE_POSTS_MEMBERS);
        await adminConsole.channelDetail.saveConfigForChannel();

        // # Visit the channel as a member again
        const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);
        const writableTextbox = memberPage.centerView.postCreate.input;

        // * The member can write to the channel
        await expect(writableTextbox).toHaveAttribute('placeholder', `Write to ${channel.display_name}`);
        await expect(writableTextbox).toBeEnabled();
    } finally {
        await restore();
    }
});
