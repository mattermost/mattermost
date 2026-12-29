// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {Client4} from '@mattermost/client';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const manageMembers = {
    public: 'manage_public_channel_members',
    private: 'manage_private_channel_members',
};

const sanitizedTeamMember =
    "Server bug: TeamMember.SanitizeRoleData sets delete_at to -1 on other users' team membership for anyone who cannot " +
    'manage team roles, which is not a valid value (0 or a timestamp), so the popover check delete_at === 0 hides Add to a Channel';

/**
 * Sets whether a built-in role can manage the members of public and/or private channels.
 * Roles are reset before every test.
 */
async function setManageMembers(
    adminClient: Client4,
    roleName: string,
    {public: allowPublic, private: allowPrivate}: {public: boolean; private: boolean},
) {
    const role = await adminClient.getRoleByName(roleName);
    const permissions = role.permissions.filter((p) => !Object.values(manageMembers).includes(p));
    if (allowPublic) {
        permissions.push(manageMembers.public);
    }
    if (allowPrivate) {
        permissions.push(manageMembers.private);
    }
    await adminClient.patchRole(role.id, {permissions});
}

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team, user: testUser, userClient} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);

    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    const publicChannel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'pubchan', displayName: 'Pubchan', type: 'O', unique: true}),
    );
    const privateChannel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'privchan', displayName: 'Privchan', type: 'P', unique: true}),
    );

    // The profile popover is opened from a post of the test user in Off-Topic
    await userClient.createPost({channel_id: offTopic.id, message: 'Hi there'});

    return {adminClient, adminUser: adminUser!, team, testUser, otherUser, publicChannel, privateChannel};
}

async function openProfilePopover(page: Page, user: UserProfile) {
    await page.locator('#postListContent').getByText(user.username, {exact: true}).first().click();
}

async function openAddToChannel(page: Page, user: UserProfile) {
    await openProfilePopover(page, user);
    await page.locator('#addToChannelButton').click();

    return page.locator('div[aria-labelledby="addChannelModalLabel"]');
}

async function selectChannel(page: Page, modal: ReturnType<Page['locator']>, text: string) {
    const input = modal.locator('input');
    await input.fill(text);
    await expect(page.locator('#suggestionList').first()).toBeVisible();
    await input.press('Enter');
}

const addButton = (modal: ReturnType<Page['locator']>) => modal.locator('#add-user-to-channel-modal__add-button');

async function expectAddedMessage(page: Page, testUser: UserProfile) {
    await expect(page.getByTestId('postView').last().locator('.post-message__text')).toContainText(
        `@${testUser.username} added to the channel by you.`,
    );
}

/**
 * @objective Verify the Add to a Channel modal reports an error when the user is already a member of the selected channel.
 */
test('MM-T2 Add user - Error if already in channel', {tag: '@profile_popover'}, async ({pw}) => {
    test.fixme(true, sanitizedTeamMember);
    const {team, testUser, otherUser} = await setup(pw);

    // # Log in as the other user, open Off-Topic and the Add to a Channel modal of the test user
    const {channelsPage, page} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const modal = await openAddToChannel(page, testUser);

    // # Select Town Square, where the test user already is
    await selectChannel(page, modal, 'Town');

    // * An error is shown and the Add button is disabled
    const fullName = `${testUser.first_name} ${testUser.last_name}`.trim() || `@${testUser.username}`;
    await expect(modal.locator('#add-user-to-channel-modal__user-is-member')).toHaveText(
        `${fullName} is already a member of that channel`,
    );
    await expect(addButton(modal)).toBeDisabled();
});

/**
 * @objective Verify a user without permission to manage private channel members cannot add someone to a private channel.
 */
test('MM-T3 Add user - Public ON / Private OFF', {tag: '@profile_popover'}, async ({pw}) => {
    test.fixme(true, sanitizedTeamMember);
    const {adminClient, team, testUser, otherUser, privateChannel} = await setup(pw);

    // # Disable managing private channel members for all users
    await setManageMembers(adminClient, 'channel_user', {public: true, private: false});
    await adminClient.addToChannel(otherUser.id, privateChannel.id);

    // # Log in as the other user and open the Add to a Channel modal of the test user
    const {channelsPage, page} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const modal = await openAddToChannel(page, testUser);

    // # Select the private channel
    await modal.locator('input').fill('Privchan');
    await modal.locator('input').press('Enter');

    // * The Add button is disabled
    await expect(addButton(modal)).toBeDisabled();
});

/**
 * @objective Verify a user without permission to manage public channel members cannot add someone to a public channel but can to a private one.
 */
test('MM-T4 Add user - Public OFF / Private ON', {tag: '@profile_popover'}, async ({pw}) => {
    test.fixme(true, sanitizedTeamMember);
    const {adminClient, team, testUser, otherUser, privateChannel} = await setup(pw);

    // # Disable managing public channel members for all users
    await setManageMembers(adminClient, 'channel_user', {public: false, private: true});
    await adminClient.addToChannel(otherUser.id, privateChannel.id);

    // # Log in as the other user and open the Add to a Channel modal of the test user
    const {channelsPage, page} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const modal = await openAddToChannel(page, testUser);

    // # Select a public channel
    await selectChannel(page, modal, 'Town');

    // * The Add button is disabled
    await expect(addButton(modal)).toBeDisabled();

    // # Select the private channel
    await modal.locator('input').fill('');
    await selectChannel(page, modal, 'Privchan');

    // * The Add button is enabled
    await expect(addButton(modal)).toBeEnabled();
});

/**
 * @objective Verify channel admins who can only manage public channel members can add someone to a public channel but not to a private one.
 */
test('MM-T6 Add User - Channel Admins (Public only)', {tag: '@profile_popover'}, async ({pw}) => {
    test.fixme(true, sanitizedTeamMember);
    const {adminClient, team, testUser, otherUser, publicChannel, privateChannel} = await setup(pw);

    // # Only channel admins can manage public channel members
    await setManageMembers(adminClient, 'channel_user', {public: false, private: false});
    await setManageMembers(adminClient, 'channel_admin', {public: true, private: false});

    // # Make the other user a channel admin of the public channel and a member of the private channel
    await adminClient.addToChannel(otherUser.id, publicChannel.id);
    await adminClient.updateChannelMemberSchemeRoles(publicChannel.id, otherUser.id, true, true);
    await adminClient.addToChannel(otherUser.id, privateChannel.id);

    // # Log in as the other user and open the Add to a Channel modal of the test user
    const {channelsPage, page} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const modal = await openAddToChannel(page, testUser);

    // # Select the public channel
    await selectChannel(page, modal, 'Pubchan');

    // * The Add button is enabled
    await expect(addButton(modal)).toBeEnabled();

    // # Select the private channel
    await modal.locator('input').fill('');
    await selectChannel(page, modal, 'Privchan');

    // * The Add button is disabled
    await expect(addButton(modal)).toBeDisabled();

    // # Select the public channel again and add the user
    await modal.locator('input').fill('');
    await selectChannel(page, modal, 'Pubchan');
    await addButton(modal).click();

    // * The modal closes
    await expect(modal).toHaveCount(0);

    // # Visit the public channel
    await channelsPage.goto(team.name, publicChannel.name);

    // * The user added message is shown
    await expectAddedMessage(page, testUser);
});

/**
 * @objective Verify team admins who can only manage private channel members can add someone to a private channel but not to a public one.
 */
test('MM-T7 Add User - Team admins (Private only)', {tag: '@profile_popover'}, async ({pw}) => {
    const {adminClient, team, testUser, otherUser, privateChannel} = await setup(pw);

    // # Only team admins can manage private channel members
    await setManageMembers(adminClient, 'channel_user', {public: false, private: false});
    await setManageMembers(adminClient, 'channel_admin', {public: false, private: false});
    await setManageMembers(adminClient, 'team_admin', {public: false, private: true});

    // # Make the other user a team admin and a member of the private channel
    await adminClient.updateTeamMemberSchemeRoles(team.id, otherUser.id, true, true);
    await adminClient.addToChannel(otherUser.id, privateChannel.id);

    // # Log in as the other user and open the Add to a Channel modal of the test user
    const {channelsPage, page} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const modal = await openAddToChannel(page, testUser);

    // # Select a public channel, which is not offered to a user who cannot manage public channel members
    await modal.locator('input').fill('Pubchan');
    await modal.locator('input').press('Enter');

    // * The Add button is disabled
    await expect(addButton(modal)).toBeDisabled();

    // # Select the private channel and add the user
    await modal.locator('input').fill('');
    await selectChannel(page, modal, 'Privchan');
    await expect(addButton(modal)).toBeEnabled();
    await addButton(modal).click();

    // * The modal closes
    await expect(modal).toHaveCount(0);

    // # Visit the private channel
    await channelsPage.goto(team.name, privateChannel.name);

    // * The user added message is shown
    await expectAddedMessage(page, testUser);
});

/**
 * @objective Verify any user who can manage channel members can add someone only to channels they belong to.
 */
test('MM-T9 Add User - Any user (can add users)', {tag: '@profile_popover'}, async ({pw}) => {
    test.fixme(true, sanitizedTeamMember);
    const {adminClient, team, testUser, otherUser, publicChannel, privateChannel} = await setup(pw);

    // # The other user is a member of the public and private channels, but not of another channel
    await adminClient.addToChannel(otherUser.id, publicChannel.id);
    await adminClient.addToChannel(otherUser.id, privateChannel.id);
    await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'nomember', displayName: 'No Member', type: 'O', unique: true}),
    );

    // # Log in as the other user and open the Add to a Channel modal of the test user
    const {channelsPage, page} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const modal = await openAddToChannel(page, testUser);

    // # Select the channel the other user is not a member of
    await selectChannel(page, modal, 'No Member');

    // * The Add button is disabled
    await expect(addButton(modal)).toBeDisabled();

    // # Select the private channel
    await modal.locator('input').fill('');
    await selectChannel(page, modal, 'Privchan');

    // * The Add button is enabled
    await expect(addButton(modal)).toBeEnabled();

    // # Select the public channel and add the user
    await modal.locator('input').fill('');
    await selectChannel(page, modal, 'Pubchan');
    await expect(addButton(modal)).toBeEnabled();
    await addButton(modal).click();

    // * The modal closes
    await expect(modal).toHaveCount(0);

    // # Visit the public channel
    await channelsPage.goto(team.name, publicChannel.name);

    // * The user added message is shown
    await expectAddedMessage(page, testUser);
});

/**
 * @objective Verify only system admins get the Add to a Channel option when no other role can manage channel members.
 */
test('MM-T1 Add User - System Admin only', {tag: '@profile_popover'}, async ({pw}) => {
    const {adminClient, adminUser, team, testUser, otherUser, publicChannel} = await setup(pw);

    // # Disable managing members of public and private channels for all users, channel admins and team admins
    for (const role of ['channel_user', 'channel_admin', 'team_admin']) {
        await setManageMembers(adminClient, role, {public: false, private: false});
    }
    await adminClient.addToChannel(otherUser.id, publicChannel.id);

    // # Log in as the other user
    const {channelsPage, page} = await pw.testBrowser.login(otherUser);
    const expectNoAddToChannel = async () => {
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await openProfilePopover(page, testUser);
        await channelsPage.userProfilePopover.toBeVisible();
        await expect(page.locator('#addToChannelButton')).toHaveCount(0);
    };

    // * A regular member cannot add the user to a channel
    await expectNoAddToChannel();

    // * A channel admin cannot either
    await adminClient.updateChannelMemberSchemeRoles(publicChannel.id, otherUser.id, true, true);
    await expectNoAddToChannel();

    // * A team admin cannot either
    await adminClient.updateTeamMemberSchemeRoles(team.id, otherUser.id, true, true);
    await expectNoAddToChannel();

    // # Log in as the system admin
    const {channelsPage: adminChannelsPage, page: adminPage} = await pw.testBrowser.login(adminUser);
    await adminChannelsPage.goto(team.name, 'off-topic');
    await adminChannelsPage.toBeVisible();
    await openProfilePopover(adminPage, testUser);

    // * The system admin can
    await expect(adminPage.locator('#addToChannelButton')).toBeVisible();
});
