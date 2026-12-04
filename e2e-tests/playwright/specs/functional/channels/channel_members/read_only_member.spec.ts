// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

const READ_ONLY_PLACEHOLDER = /This channel is read-only/;

/**
 * Sets up a team with a public channel holding the system admin and a regular user, plus one post from the admin.
 * The channel's default_user_restriction is set after both members joined, so their memberships stay writable while
 * the "Make read-only" actions become available.
 */
async function setupChannelWithMembers(pw: PlaywrightExtended) {
    const {adminClient, adminUser, user, team} = await pw.initSetup();

    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: `read-only-${pw.random.id()}`,
            displayName: 'Read Only Members',
        }),
    );
    await adminClient.addToChannel(adminUser.id, channel.id);
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.patchChannel(channel.id, {default_user_restriction: 'read_only'});

    const adminPostMessage = `Post from admin ${pw.random.id()}`;
    await adminClient.createPost({channel_id: channel.id, message: adminPostMessage, user_id: adminUser.id});

    return {adminClient, adminUser, user, team, channel, adminPostMessage};
}

/**
 * @objective Verify a channel admin can mark a member read-only and back from the channel members RHS, and that a
 * read-only member can read the channel but cannot post, react or upload until the restriction is removed.
 *
 * @precondition
 * The ReadOnlyChannelMembers feature flag is enabled.
 */
test(
    'makes a channel member read-only and removes it from the channel members RHS',
    {tag: '@channel_members'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('ReadOnlyChannelMembers', true);

        const {adminUser, user, team, channel, adminPostMessage} = await setupChannelWithMembers(pw);

        // # Log in as the admin, open the channel and its members RHS in manage mode
        const {channelsPage: adminChannelsPage, page: adminPage} = await pw.testBrowser.login(adminUser);
        await adminChannelsPage.goto(team.name, channel.name);
        await adminChannelsPage.toBeVisible();

        const channelMenu = await adminChannelsPage.openChannelMenu();
        await channelMenu.members.click();
        await adminChannelsPage.sidebarRight.toBeVisible();
        await adminChannelsPage.sidebarRight.manageMembersButton.click();

        // # Make the user read-only from the role dropdown
        const memberRow = adminPage.getByTestId(`memberline-${user.id}`);
        const roleDropdown = memberRow.getByTestId('rolechooser').locator('button.dropdown-toggle');
        await expect(roleDropdown).toContainText('Member');
        await roleDropdown.click();
        await adminPage.locator(`[id="${user.username}-make-channel-read-only"]`).click();

        // * Verify the role label reads Read-only
        await expect(roleDropdown).toContainText('Read-only');

        // # Log in as the read-only user and open the channel
        const {channelsPage: userChannelsPage, page: userPage} = await pw.testBrowser.login(user);
        await userChannelsPage.goto(team.name, channel.name);
        await userChannelsPage.toBeVisible();

        // * Verify the user can read the existing post
        const existingPost = await userChannelsPage.centerView.getPostByText(adminPostMessage);

        // * Verify the post textbox is disabled with the read-only placeholder and cannot be typed into
        const postCreate = userChannelsPage.centerView.postCreate;
        await expect(postCreate.input).toHaveAttribute('placeholder', READ_ONLY_PLACEHOLDER);
        await expect(postCreate.input).toBeDisabled();
        await expect(postCreate.input).not.toBeEditable();

        // * Verify send and the + menu (which holds file attachments) are unavailable
        await expect(postCreate.sendMessageButton).toHaveCount(0);
        await expect(postCreate.plusButton).toHaveCount(0);

        // * Verify the post menu does not offer adding a reaction
        await existingPost.hover();
        await existingPost.postMenu.toBeVisible();
        await expect(existingPost.postMenu.addReactionButton).toHaveCount(0);
        await expect(userPage.getByRole('button', {name: /add reaction/i})).toHaveCount(0);

        // # Remove read-only from the role dropdown as the admin
        await roleDropdown.click();
        await adminPage.locator(`[id="${user.username}-remove-read-only"]`).click();

        // * Verify the role label is back to Member
        await expect(roleDropdown).toContainText('Member');
        await expect(roleDropdown).not.toContainText('Read-only');

        // # Reload as the user so the new membership is applied
        await userPage.reload();
        await userChannelsPage.toBeVisible();

        // * Verify the textbox is writable again and the user can post
        await expect(postCreate.input).toBeEnabled();
        await expect(postCreate.input).not.toHaveAttribute('placeholder', READ_ONLY_PLACEHOLDER);

        const userMessage = `Post from user after read-only removed ${pw.random.id()}`;
        await userChannelsPage.centerView.postMessage(userMessage);
        await userChannelsPage.centerView.waitUntilLastPostContains(userMessage);
    },
);

/**
 * @objective Verify a system admin can mark a channel member read-only and back from System Console > User
 * Management > Channels, that the change is only applied once saved, and that the membership is stored accordingly.
 *
 * @precondition
 * The ReadOnlyChannelMembers feature flag is enabled.
 */
test(
    'makes a channel member read-only and back from the System Console channel configuration',
    {tag: '@channel_members'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('ReadOnlyChannelMembers', true);

        const {adminClient, adminUser, user, channel} = await setupChannelWithMembers(pw);

        const initialMember = await adminClient.getChannelMember(channel.id, user.id);
        expect(initialMember.scheme_restriction || '').toBe('');

        const {page} = await pw.testBrowser.login(adminUser);

        // # Open the channel configuration, change the user's role to Read-only and save
        await openChannelConfiguration(page, channel.id);
        await changeMemberRole(page, user.username, 'Member', 'Make read-only', 'Read-only');

        // * Verify nothing is persisted before saving
        expect((await adminClient.getChannelMember(channel.id, user.id)).scheme_restriction || '').toBe('');

        await saveChannelConfiguration(page);

        // * Verify the membership is stored as read-only
        await expect
            .poll(async () => (await adminClient.getChannelMember(channel.id, user.id)).scheme_restriction)
            .toBe('read_only');
        const readOnlyMember = await adminClient.getChannelMember(channel.id, user.id);
        expect(readOnlyMember.roles).toBe('channel_read_only');

        // # Reopen the channel configuration, change the role back to Member and save
        await openChannelConfiguration(page, channel.id);
        await changeMemberRole(page, user.username, 'Read-only', 'Make Channel Member', 'Member');
        await saveChannelConfiguration(page);

        // * Verify the membership is no longer read-only
        await expect
            .poll(async () => (await adminClient.getChannelMember(channel.id, user.id)).scheme_restriction || '')
            .toBe('');
        const restoredMember = await adminClient.getChannelMember(channel.id, user.id);
        expect(restoredMember.scheme_user).toBe(true);
        expect(restoredMember.roles).not.toContain('channel_read_only');
    },
);

/**
 * @objective Verify a regular user who joins a channel whose new members default to read-only gets a read-only
 * composer without any per-member action.
 *
 * @precondition
 * The ReadOnlyChannelMembers feature flag is enabled.
 */
test(
    'makes a user read-only on joining a channel whose new members default to read-only',
    {tag: '@channel_members'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('ReadOnlyChannelMembers', true);

        const {adminClient, adminUser, user, team} = await pw.initSetup();

        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: `read-only-default-${pw.random.id()}`,
                displayName: 'Read Only Default',
            }),
        );
        await adminClient.addToChannel(adminUser.id, channel.id);

        // # Set new members to default to read-only, then add the user through the API
        await adminClient.patchChannel(channel.id, {default_user_restriction: 'read_only'});
        await adminClient.addToChannel(user.id, channel.id);

        // * Verify the membership is stored as read-only
        const member = await adminClient.getChannelMember(channel.id, user.id);
        expect(member.scheme_restriction).toBe('read_only');

        // # Log in as the user and open the channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify the post textbox is disabled with the read-only placeholder
        const postCreate = channelsPage.centerView.postCreate;
        await expect(postCreate.input).toHaveAttribute('placeholder', READ_ONLY_PLACEHOLDER);
        await expect(postCreate.input).toBeDisabled();
    },
);

async function openChannelConfiguration(page: Page, channelId: string) {
    await page.goto(`/admin_console/user_management/channels/${channelId}`);
    await expect(page.getByTestId('saveSetting')).toBeVisible();
}

async function changeMemberRole(
    page: Page,
    username: string,
    currentRoleLabel: string,
    menuItemName: string,
    newRoleLabel: string,
) {
    const roleDropdown = page.locator(`#userGridRoleDropdown_${username}`);
    await expect(roleDropdown).toContainText(currentRoleLabel);
    await roleDropdown.click();
    await page.getByRole('menuitem', {name: menuItemName}).click();

    // * Verify the pending role is shown in the member grid
    await expect(roleDropdown).toContainText(newRoleLabel);
}

async function saveChannelConfiguration(page: Page) {
    const saveButton = page.getByTestId('saveSetting');
    await expect(saveButton).toBeEnabled();
    await saveButton.click();

    // Saving navigates back to the channels list once everything is applied
    await expect(page).toHaveURL(/\/admin_console\/user_management\/channels$/);
}
