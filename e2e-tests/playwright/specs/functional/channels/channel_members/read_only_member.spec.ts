// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

const READ_ONLY_PLACEHOLDER = /This channel is read-only/;
const COMMENTER_PLACEHOLDER = /You can reply in threads in this channel/;

/**
 * Sets up a team with a public (or private) channel holding the system admin and a regular user, plus one post from the admin.
 * The channel's default_user_restriction is set after both members joined, so their memberships stay writable while
 * the Commenter and Read-only roles become available in the role menus.
 */
async function setupChannelWithMembers(pw: PlaywrightExtended, type: 'O' | 'P' = 'O') {
    const {adminClient, adminUser, user, team} = await pw.initSetup();

    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: `read-only-${pw.random.id()}`,
            displayName: 'Read Only Members',
            type,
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
 * @objective Verify a channel admin can mark a member read-only and back from the role menu in the channel members
 * RHS, and that a read-only member can read the channel but cannot post, react or upload until the restriction is
 * removed.
 *
 * @precondition
 * The ReadOnlyChannelMembers feature flag is enabled.
 */
test(
    'makes a channel member read-only and back from the channel members RHS',
    {tag: '@channel_members'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('ReadOnlyChannelMembers', true);

        const {adminUser, user, team, channel, adminPostMessage} = await setupChannelWithMembers(pw);

        // # Log in as the admin, open the channel and its members RHS
        const {channelsPage: adminChannelsPage} = await pw.testBrowser.login(adminUser);
        await adminChannelsPage.goto(team.name, channel.name);
        await adminChannelsPage.toBeVisible();

        const channelMenu = await adminChannelsPage.openChannelMenu();
        await channelMenu.members.click();
        const adminRhs = adminChannelsPage.sidebarRight;
        await adminRhs.toBeVisible();

        // * Verify the role menu is available without a separate manage mode
        const roleButton = adminRhs.memberRoleButton(user.id);
        await expect(roleButton).toContainText('Poster');

        // # Make the user read-only from the role menu
        await adminRhs.chooseRole(roleButton, 'read_only');

        // * Verify the role label reads Read-only
        await expect(roleButton).toContainText('Read-only');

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

        // # Switch the user back to Poster from the role menu as the admin
        await adminRhs.chooseRole(roleButton, 'member');

        // * Verify the role label is back to Poster
        await expect(roleButton).toContainText('Poster');
        await expect(roleButton).not.toContainText('Read-only');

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
 * @objective Verify a channel admin can make a member a commenter from the channel members RHS, and that a
 * commenter cannot start a post in the center but can reply in a thread.
 *
 * @precondition
 * The ReadOnlyChannelMembers feature flag is enabled.
 */
test(
    'makes a channel member a commenter who can reply in threads but not post in the center',
    {tag: '@channel_members'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('ReadOnlyChannelMembers', true);

        const {adminUser, user, team, channel, adminPostMessage} = await setupChannelWithMembers(pw);

        // # Log in as the admin, open the channel members RHS and make the user a commenter
        const {channelsPage: adminChannelsPage} = await pw.testBrowser.login(adminUser);
        await adminChannelsPage.goto(team.name, channel.name);
        await adminChannelsPage.toBeVisible();

        const channelMenu = await adminChannelsPage.openChannelMenu();
        await channelMenu.members.click();
        const adminRhs = adminChannelsPage.sidebarRight;
        await adminRhs.toBeVisible();

        const roleButton = adminRhs.memberRoleButton(user.id);
        await adminRhs.chooseRole(roleButton, 'commenter');

        // * Verify the role label reads Commenter
        await expect(roleButton).toContainText('Commenter');

        // # Log in as the commenter and open the channel
        const {channelsPage: userChannelsPage} = await pw.testBrowser.login(user);
        await userChannelsPage.goto(team.name, channel.name);
        await userChannelsPage.toBeVisible();

        // * Verify the center composer is disabled with the commenter placeholder and cannot be typed into
        const centerPostCreate = userChannelsPage.centerView.postCreate;
        await expect(centerPostCreate.input).toHaveAttribute('placeholder', COMMENTER_PLACEHOLDER);
        await expect(centerPostCreate.input).toBeDisabled();
        await expect(centerPostCreate.input).not.toBeEditable();

        // # Open a thread on the admin's post
        const existingPost = await userChannelsPage.centerView.getPostByText(adminPostMessage);
        await existingPost.openAThread();
        await userChannelsPage.sidebarRight.toBeVisible();

        // * Verify the thread composer is enabled for the commenter
        const threadPostCreate = userChannelsPage.sidebarRight.postCreate;
        await expect(threadPostCreate.input).toBeEnabled();

        // # Reply in the thread
        const replyMessage = `Reply from commenter ${pw.random.id()}`;
        await userChannelsPage.sidebarRight.postMessage(replyMessage);

        // * Verify the reply is posted in the thread and the center composer stays disabled
        const lastReply = await userChannelsPage.sidebarRight.getLastPost();
        await expect(lastReply.container).toContainText(replyMessage);
        await expect(centerPostCreate.input).toBeDisabled();
    },
);

/**
 * @objective Verify the role menu only offers Commenter and Read-only once the channel default for new members
 * allows them, and shows why they are unavailable until then.
 *
 * @precondition
 * The ReadOnlyChannelMembers feature flag is enabled.
 */
test(
    'gates the Commenter and Read-only roles on the default role for new members',
    {tag: '@channel_members'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('ReadOnlyChannelMembers', true);

        const {adminClient, adminUser, user, team, channel} = await setupChannelWithMembers(pw);
        await adminClient.patchChannel(channel.id, {default_user_restriction: ''});

        // # Log in as the admin and open the channel members RHS
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.members.click();
        const rhs = channelsPage.sidebarRight;
        await rhs.toBeVisible();

        // # Open the role menu of the user while new members join as Poster
        await rhs.memberRoleButton(user.id).click();

        // * Verify Commenter and Read-only are shown as unavailable with the reason
        await expect(rhs.roleOption('commenter')).toHaveAttribute('aria-disabled', 'true');
        await expect(rhs.roleOption('read_only')).toHaveAttribute('aria-disabled', 'true');
        await expect(rhs.roleOption('commenter')).toContainText(
            'Set new members to join as Commenter or Read-only first',
        );
        await expect(rhs.roleOption('member')).toHaveAttribute('aria-checked', 'true');
        await channelsPage.page.keyboard.press('Escape');

        // # Set new members to join as Commenter
        await rhs.chooseRole(rhs.defaultRoleButton('members'), 'commenter');
        await expect(rhs.defaultRoleButton('members')).toContainText('Commenter');

        // * Verify Commenter is now available for members, and Read-only still is not
        await rhs.memberRoleButton(user.id).click();
        await expect(rhs.roleOption('commenter')).not.toHaveAttribute('aria-disabled', 'true');
        await expect(rhs.roleOption('read_only')).toHaveAttribute('aria-disabled', 'true');
        await channelsPage.page.keyboard.press('Escape');

        // * Verify only the less restrictive Poster option of the default menu warns about being re-added
        await rhs.defaultRoleButton('members').click();
        await expect(rhs.roleOption('member')).toContainText(
            'Members who leave and rejoin or are re-added get this role',
        );
        await expect(rhs.roleOption('commenter')).not.toContainText('get this role');
        await expect(rhs.roleOption('read_only')).not.toContainText('get this role');
    },
);

/**
 * @objective Verify the role menu of a private channel offers Commenter and Read-only whatever the default role for
 * new members is, since members cannot rejoin a private channel themselves, and that the default menu warns only about
 * being added again.
 *
 * @precondition
 * The ReadOnlyChannelMembers feature flag is enabled.
 */
test(
    'offers the Commenter and Read-only roles in a private channel regardless of the default role',
    {tag: '@channel_members'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('ReadOnlyChannelMembers', true);

        const {adminClient, adminUser, user, team, channel} = await setupChannelWithMembers(pw, 'P');
        await adminClient.patchChannel(channel.id, {default_user_restriction: ''});

        // # Log in as the admin and open the channel members RHS
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.members.click();
        const rhs = channelsPage.sidebarRight;
        await rhs.toBeVisible();

        // # Open the role menu of the user while new members join as Poster
        await rhs.memberRoleButton(user.id).click();

        // * Verify Commenter and Read-only are available without the default allowing them
        await expect(rhs.roleOption('commenter')).not.toHaveAttribute('aria-disabled', 'true');
        await expect(rhs.roleOption('read_only')).not.toHaveAttribute('aria-disabled', 'true');
        await expect(rhs.roleOption('commenter')).not.toContainText('Set new members to join as');
        await expect(rhs.roleOption('read_only')).not.toContainText('Set new members to join as');
        await channelsPage.page.keyboard.press('Escape');

        // # Set new members to join as Commenter, then open the default role menu
        await rhs.chooseRole(rhs.defaultRoleButton('members'), 'commenter');
        await rhs.defaultRoleButton('members').click();

        // * Verify the warning does not mention rejoining, which members cannot do in a private channel
        await expect(rhs.roleOption('member')).toContainText('Members who are removed and added again get this role');
        await expect(rhs.roleOption('member')).not.toContainText('rejoin');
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
        await changeMemberRole(page, user.username, 'Poster', 'read_only', 'Read-only');

        // * Verify nothing is persisted before saving
        expect((await adminClient.getChannelMember(channel.id, user.id)).scheme_restriction || '').toBe('');

        await saveChannelConfiguration(page);

        // * Verify the membership is stored as read-only
        await expect
            .poll(async () => (await adminClient.getChannelMember(channel.id, user.id)).scheme_restriction)
            .toBe('read_only');
        const readOnlyMember = await adminClient.getChannelMember(channel.id, user.id);
        expect(readOnlyMember.roles).toBe('channel_read_only');

        // # Reopen the channel configuration, change the role back to Poster and save
        await openChannelConfiguration(page, channel.id);
        await changeMemberRole(page, user.username, 'Read-only', 'member', 'Poster');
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

/**
 * @objective Verify a regular user who joins a channel whose new members default to Commenter gets a commenter
 * composer without any per-member action.
 *
 * @precondition
 * The ReadOnlyChannelMembers feature flag is enabled.
 */
test(
    'makes a user a commenter on joining a channel whose new members default to Commenter',
    {tag: '@channel_members'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('ReadOnlyChannelMembers', true);

        const {adminClient, adminUser, user, team} = await pw.initSetup();

        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: `commenter-default-${pw.random.id()}`,
                displayName: 'Commenter Default',
            }),
        );
        await adminClient.addToChannel(adminUser.id, channel.id);

        // # Set new members to default to Commenter, then add the user through the API
        await adminClient.patchChannel(channel.id, {default_user_restriction: 'commenter'});
        await adminClient.addToChannel(user.id, channel.id);

        // * Verify the membership is stored as commenter
        const member = await adminClient.getChannelMember(channel.id, user.id);
        expect(member.scheme_restriction).toBe('commenter');

        // # Log in as the user and open the channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify the post textbox is disabled with the commenter placeholder
        const postCreate = channelsPage.centerView.postCreate;
        await expect(postCreate.input).toHaveAttribute('placeholder', COMMENTER_PLACEHOLDER);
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
    role: 'admin' | 'member' | 'commenter' | 'read_only',
    newRoleLabel: string,
) {
    const roleDropdown = page.locator(`#userGridRoleDropdown_${username}`);
    await expect(roleDropdown).toContainText(currentRoleLabel);
    await roleDropdown.click();
    await page.getByTestId(`channelRoleOption-${role}`).click();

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
