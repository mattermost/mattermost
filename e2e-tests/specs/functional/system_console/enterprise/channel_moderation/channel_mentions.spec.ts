// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, permissionCheckboxIds, test} from '@mattermost/playwright-lib';

import {postChannelMentionsAndVerifySystemMessage, setupChannelModeration, visitChannel} from './helpers';

/**
 * @objective Verify disabling Channel Mentions for Guests produces a system message on @all/@here/@channel,
 * and re-enabling it removes the message.
 */
test('MM-T1551 Channel Mentions option for Guests', {tag: ['@system_console', '@channel_moderation']}, async ({pw}) => {
    const {adminUser, channel, team, guest, restore} = await setupChannelModeration(pw);

    try {
        const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

        // # Uncheck Channel Mentions for Guests and save
        await adminConsole.channelDetail.visit(channel.name);
        await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.CHANNEL_MENTIONS_GUESTS);
        await adminConsole.channelDetail.saveConfigForChannel();

        // # Post special mentions as the guest
        const {channelsPage} = await visitChannel(pw, guest, channel, team);

        // * A system message says the mentions did not trigger notifications
        await postChannelMentionsAndVerifySystemMessage(channelsPage, channel.name, true);

        // # Check Channel Mentions for Guests again and save
        await adminConsole.channelDetail.visit(channel.name);
        await adminConsole.channelDetail.moderation.enablePermission(permissionCheckboxIds.CHANNEL_MENTIONS_GUESTS);
        await adminConsole.channelDetail.saveConfigForChannel();

        // # Post special mentions as the guest again
        const {channelsPage: guestPage} = await visitChannel(pw, guest, channel, team);

        // * No system message is shown
        await postChannelMentionsAndVerifySystemMessage(guestPage, channel.name, false);
    } finally {
        await restore();
    }
});

/**
 * @objective Verify disabling Channel Mentions for Members produces a system message on @all/@here/@channel,
 * and re-enabling it removes the message.
 */
test(
    'MM-T1552 Channel Mentions option for Members',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Uncheck Channel Mentions for Members and save
            await adminConsole.channelDetail.visit(channel.name);
            await adminConsole.channelDetail.moderation.disablePermission(
                permissionCheckboxIds.CHANNEL_MENTIONS_MEMBERS,
            );
            await adminConsole.channelDetail.saveConfigForChannel();

            // # Post special mentions as the member
            const {channelsPage} = await visitChannel(pw, user, channel, team);

            // * A system message says the mentions did not trigger notifications
            await postChannelMentionsAndVerifySystemMessage(channelsPage, channel.name, true);

            // # Check Channel Mentions for Members again and save
            await adminConsole.channelDetail.visit(channel.name);
            await adminConsole.channelDetail.moderation.enablePermission(
                permissionCheckboxIds.CHANNEL_MENTIONS_MEMBERS,
            );
            await adminConsole.channelDetail.saveConfigForChannel();

            // # Post special mentions as the member again
            const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);

            // * No system message is shown
            await postChannelMentionsAndVerifySystemMessage(memberPage, channel.name, false);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify Channel Mentions are disabled, with an explanatory message, while Create Posts is disabled
 * for the same role.
 */
test(
    'MM-T1555 Channel Mentions option removed when Create Post is disabled',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, restore} = await setupChannelModeration(pw);

        try {
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);
            await adminConsole.channelDetail.visit(channel.name);

            // # Uncheck Create Posts for Guests
            await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.CREATE_POSTS_GUESTS);

            // * Channel Mentions for Guests is disabled and explained
            await expect(adminConsole.channelDetail.channelMentionsNote('disabledGuestsDueToCreatePosts')).toHaveText(
                'Guests can not use channel mentions without the ability to create posts.',
            );
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.CHANNEL_MENTIONS_GUESTS),
            ).toBeDisabled();

            // # Check Create Posts for Guests and uncheck it for Members
            await adminConsole.channelDetail.moderation.enablePermission(permissionCheckboxIds.CREATE_POSTS_GUESTS);
            await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.CREATE_POSTS_MEMBERS);

            // * Channel Mentions for Members is disabled and explained
            await expect(adminConsole.channelDetail.channelMentionsNote('disabledMemberDueToCreatePosts')).toHaveText(
                'Members can not use channel mentions without the ability to create posts.',
            );
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.CHANNEL_MENTIONS_MEMBERS),
            ).toBeDisabled();

            // # Uncheck Create Posts for Guests too
            await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.CREATE_POSTS_GUESTS);

            // * Channel Mentions is disabled for both and explained
            await expect(adminConsole.channelDetail.channelMentionsNote('disabledBothDueToCreatePosts')).toHaveText(
                'Guests and members can not use channel mentions without the ability to create posts.',
            );
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.CHANNEL_MENTIONS_GUESTS),
            ).toBeDisabled();
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.CHANNEL_MENTIONS_MEMBERS),
            ).toBeDisabled();
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a member without Channel Mentions permission does not see @all/@here/@channel in autocomplete
 * and gets a system message when using them.
 */
test(
    'MM-T1556 Message when user without channel mention permission uses special channel mentions',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Uncheck Channel Mentions for Members and save
            await adminConsole.channelDetail.visit(channel.name);
            await adminConsole.channelDetail.moderation.disablePermission(
                permissionCheckboxIds.CHANNEL_MENTIONS_MEMBERS,
            );
            await adminConsole.channelDetail.saveConfigForChannel();

            // # Type @ in the message box as the member
            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await channelsPage.centerView.postCreate.input.fill('@');

            // * The channel mentions are not suggested
            await expect(channelsPage.centerView.postCreate.suggestionList).toBeVisible();
            await expect(channelsPage.centerView.postCreate.mentionSuggestion('here')).toHaveCount(0);
            await expect(channelsPage.centerView.postCreate.mentionSuggestion('all')).toHaveCount(0);
            await expect(channelsPage.centerView.postCreate.mentionSuggestion('channel')).toHaveCount(0);

            // # Clear the box and post the special mentions
            await channelsPage.centerView.postCreate.input.clear();

            // * A system message says nothing happened
            await postChannelMentionsAndVerifySystemMessage(channelsPage, channel.name, true);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify no confirmation dialog appears for @all/@channel/@here when the member lacks Channel Mentions
 * permission, even with the confirm-notifications setting on.
 */
test(
    'MM-T1557 Confirm sending notifications while using special channel mentions',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminClient, adminUser, channel, team, user, restore} = await setupChannelModeration(pw);
        const restoreNotifications = await patchConfigWithRestore(adminClient, {
            TeamSettings: {EnableConfirmNotificationsToChannel: true},
        });

        try {
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Uncheck Channel Mentions for Members and save
            await adminConsole.channelDetail.visit(channel.name);
            await adminConsole.channelDetail.moderation.disablePermission(
                permissionCheckboxIds.CHANNEL_MENTIONS_MEMBERS,
            );
            await adminConsole.channelDetail.saveConfigForChannel();

            // # Post the special mentions as the member
            const {channelsPage} = await visitChannel(pw, user, channel, team);

            for (const mention of ['@all', '@channel', '@here']) {
                await channelsPage.postMessage(`${mention} `);

                // * No confirmation dialog is shown
                await expect(channelsPage.confirmModal.title).toHaveCount(0);
                await expect((await channelsPage.getLastPost()).container).toContainText(
                    `The ${mention} did not trigger any notifications.`,
                );
            }
        } finally {
            await restoreNotifications();
            await restore();
        }
    },
);
