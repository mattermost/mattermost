// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

const manageMembers = {
    public: 'manage_public_channel_members',
    private: 'manage_private_channel_members',
};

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

async function openAddToChannel(channelsPage: ChannelsPage, user: UserProfile) {
    await channelsPage.centerView.openUserPopover(user.username);
    await channelsPage.userProfilePopover.addToChannelButton.click();

    return channelsPage.addUserToChannelModal;
}

async function expectAddedMessage(channelsPage: ChannelsPage, testUser: UserProfile) {
    await expect(channelsPage.centerView.lastPostText).toContainText(
        `@${testUser.username} added to the channel by you.`,
    );
}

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
    const {channelsPage} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const modal = await openAddToChannel(channelsPage, testUser);

    // # Select a public channel, which is not offered to a user who cannot manage public channel members
    await modal.input.fill('Pubchan');
    await modal.input.press('Enter');

    // * The Add button is disabled
    await expect(modal.addButton).toBeDisabled();

    // # Select the private channel and add the user
    await modal.input.fill('');
    await modal.selectChannel('Privchan');
    await expect(modal.addButton).toBeEnabled();
    await modal.addButton.click();

    // * The modal closes
    await expect(modal.container).toHaveCount(0);

    // # Visit the private channel
    await channelsPage.goto(team.name, privateChannel.name);

    // * The user added message is shown
    await expectAddedMessage(channelsPage, testUser);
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
    const {channelsPage} = await pw.testBrowser.login(otherUser);
    const expectNoAddToChannel = async () => {
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.centerView.openUserPopover(testUser.username);
        await channelsPage.userProfilePopover.toBeVisible();
        await expect(channelsPage.userProfilePopover.addToChannelButton).toHaveCount(0);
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
    const {channelsPage: adminChannelsPage} = await pw.testBrowser.login(adminUser);
    await adminChannelsPage.goto(team.name, 'off-topic');
    await adminChannelsPage.toBeVisible();
    await adminChannelsPage.centerView.openUserPopover(testUser.username);

    // * The system admin can
    await expect(adminChannelsPage.userProfilePopover.addToChannelButton).toBeVisible();
});
