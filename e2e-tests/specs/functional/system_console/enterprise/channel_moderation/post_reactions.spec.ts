// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    checkboxesTitleToIdMap,
    deleteOrEditTeamScheme,
    disablePermission,
    enablePermission,
    expectReactionIconOnLastPost,
    goToPermissionsAndCreateTeamOverrideScheme,
    goToSystemScheme,
    saveConfigForChannel,
    saveConfigForScheme,
    seedPosts,
    setupChannelModeration,
    visitChannel,
    visitChannelConfigPage,
} from './helpers';

/**
 * @objective Verify disabling and re-enabling Post Reactions for Guests hides and shows the reaction icon for guests.
 */
test('MM-T1543 Post Reactions option for Guests', {tag: ['@system_console', '@channel_moderation']}, async ({pw}) => {
    const {adminClient, adminUser, channel, team, guest, restore} = await setupChannelModeration(pw);

    try {
        await seedPosts(adminClient, channel);
        const {page: adminPage} = await pw.testBrowser.login(adminUser);

        // # Uncheck Post Reactions for Guests and save
        await visitChannelConfigPage(adminPage, channel);
        await disablePermission(adminPage, checkboxesTitleToIdMap.POST_REACTIONS_GUESTS);
        await saveConfigForChannel(adminPage);

        // * The guest does not see the reaction icon
        const {channelsPage} = await visitChannel(pw, guest, channel, team);
        await expectReactionIconOnLastPost(channelsPage, false);

        // # Enable Post Reactions for Guests and save
        await visitChannelConfigPage(adminPage, channel);
        await enablePermission(adminPage, checkboxesTitleToIdMap.POST_REACTIONS_GUESTS);
        await saveConfigForChannel(adminPage);

        // * The guest sees the reaction icon
        const {channelsPage: guestPage} = await visitChannel(pw, guest, channel, team);
        await expectReactionIconOnLastPost(guestPage, true);
    } finally {
        await restore();
    }
});

/**
 * @objective Verify disabling and re-enabling Post Reactions for Members hides and shows the reaction icon for members.
 */
test('MM-T1544 Post Reactions option for Members', {tag: ['@system_console', '@channel_moderation']}, async ({pw}) => {
    const {adminClient, adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

    try {
        await seedPosts(adminClient, channel);
        const {page: adminPage} = await pw.testBrowser.login(adminUser);

        // # Uncheck Post Reactions for Members and save
        await visitChannelConfigPage(adminPage, channel);
        await disablePermission(adminPage, checkboxesTitleToIdMap.POST_REACTIONS_MEMBERS);
        await saveConfigForChannel(adminPage);

        // * The member does not see the reaction icon
        const {channelsPage} = await visitChannel(pw, user, channel, team);
        await expectReactionIconOnLastPost(channelsPage, false);

        // # Enable Post Reactions for Members and save
        await visitChannelConfigPage(adminPage, channel);
        await enablePermission(adminPage, checkboxesTitleToIdMap.POST_REACTIONS_MEMBERS);
        await saveConfigForChannel(adminPage);

        // * The member sees the reaction icon
        const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);
        await expectReactionIconOnLastPost(memberPage, true);
    } finally {
        await restore();
    }
});

/**
 * @objective Verify removing Post Reactions for guests and then members in the System Scheme disables the
 * channel-level options with an explanatory message and hides the reaction icon.
 */
test(
    'MM-T1545 Post Reactions option removed for Guests and Members in System Scheme',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminClient, adminUser, channel, team, user, guest, restore} = await setupChannelModeration(pw);

        try {
            await seedPosts(adminClient, channel);
            const {page: adminPage} = await pw.testBrowser.login(adminUser);

            // # Remove Post Reactions for Guests in the System Scheme and save
            await goToSystemScheme(adminPage);
            await adminPage.locator('.guest').getByText('Post Reactions').click();
            await saveConfigForScheme(adminPage);

            // # Visit the channel configuration page
            await visitChannelConfigPage(adminPage, channel);

            // * Post Reactions is disabled for guests only, with a message
            await expect(
                adminPage.getByTestId('admin-channel_settings-channel_moderation-postReactions-disabledGuest'),
            ).toHaveText('Post reactions for guests are disabled in System Scheme.');
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.POST_REACTIONS_MEMBERS)).toBeEnabled();
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.POST_REACTIONS_GUESTS)).toBeDisabled();

            // # Remove Post Reactions for all members in the System Scheme and save
            await goToSystemScheme(adminPage);
            await adminPage.locator('#all_users-posts-reactions').click();
            await saveConfigForScheme(adminPage);

            await visitChannelConfigPage(adminPage, channel);

            // * Post Reactions is disabled for both, with a message
            await expect(
                adminPage.getByTestId('admin-channel_settings-channel_moderation-postReactions-disabledBoth'),
            ).toHaveText('Post reactions for members and guests are disabled in System Scheme.');
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.POST_REACTIONS_MEMBERS)).toBeDisabled();
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.POST_REACTIONS_GUESTS)).toBeDisabled();

            // * The guest does not see the reaction icon
            const {channelsPage: guestPage} = await visitChannel(pw, guest, channel, team);
            await expectReactionIconOnLastPost(guestPage, false);

            // * The member does not see the reaction icon
            const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);
            await expectReactionIconOnLastPost(memberPage, false);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify removing Post Reactions for members in a Team Override Scheme disables the channel-level option
 * and hides the reaction icon. Guest permissions do not exist in team override schemes, so only members are covered.
 */
test(
    'MM-T1546_4 Post Reactions option removed for Guests & Members in Team Override Scheme',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminClient, adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            await pw.ensurePhase2MigrationCompleted();
            await seedPosts(adminClient, channel);
            const teamOverrideSchemeName = `post_reactions_${pw.random.id()}`;
            const {page: adminPage} = await pw.testBrowser.login(adminUser);

            // # Create a new team override scheme
            await goToPermissionsAndCreateTeamOverrideScheme(adminPage, teamOverrideSchemeName, team);
            await visitChannelConfigPage(adminPage, channel);

            // * Post Reactions for members is checked
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.POST_REACTIONS_MEMBERS)).toBeChecked();

            // * The member sees the reaction icon
            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await expectReactionIconOnLastPost(channelsPage, true);

            // # Remove Post Reactions for all members in the team scheme and save
            await deleteOrEditTeamScheme(adminPage, teamOverrideSchemeName, 'edit');
            await adminPage.locator('#all_users-posts-reactions').click();
            await saveConfigForScheme(adminPage, false);

            await visitChannelConfigPage(adminPage, channel);

            // * Post Reactions for members is disabled
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.POST_REACTIONS_MEMBERS)).toBeDisabled();

            // * The member does not see the reaction icon
            const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);
            await expectReactionIconOnLastPost(memberPage, false);
        } finally {
            await restore();
        }
    },
);
