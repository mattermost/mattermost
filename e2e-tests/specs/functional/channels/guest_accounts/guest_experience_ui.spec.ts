// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, guestBadge, LoginPage, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * Creates a team with a channel, and a user in both who is demoted to a guest when asked.
 */
async function setup(pw: PlaywrightExtended, {demote = true}: {demote?: boolean} = {}) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team, user: guest} = await pw.initSetup({userOptions: {prefix: 'guest'}});
    await setGuestConfig(adminClient);

    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'guest-experience',
            displayName: 'Guest Experience',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(guest.id, channel.id);
    if (demote) {
        await adminClient.demoteUserToGuest(guest.id);
    }

    return {adminClient, adminUser: adminUser!, team, channel, guest};
}

/**
 * @objective Verify a guest user has a reduced team menu, sidebar and user lists, and sees the Guest badge on their own posts.
 */
test('MM-T1354 Verify Guest User Restrictions', {tag: '@guest_account'}, async ({pw}) => {
    const {team, channel, guest} = await setup(pw);
    const {channelsPage} = await pw.testBrowser.login(guest);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open the team menu
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();

    // * The team menu has reduced options
    for (const missing of ['Invite people', 'Team settings', 'Manage members', 'Join another team', 'Create a team']) {
        await expect(channelsPage.teamMenu.getMenuItem(missing)).toHaveCount(0);
    }
    await expect(channelsPage.teamMenu.viewMembers).toBeVisible();
    await expect(channelsPage.teamMenu.leaveTeam).toBeVisible();

    // # Close the team menu
    await channelsPage.teamMenu.close();

    // * The sidebar has no button to browse or create channels
    await expect(channelsPage.sidebarLeft.browseOrCreateChannelButton).toHaveCount(0);

    // * The channel header says the channel has guests
    await expect(channelsPage.centerView.header.getDescriptionText('Channel has guests')).toBeVisible();

    // # Open the Direct Messages dialog
    const dmModal = await channelsPage.openDirectChannelsModal();

    // * Only two users are listed
    await dmModal.toHaveNResults(2);
    await dmModal.closeButton.click();

    // # Post a message as the guest
    await channelsPage.postMessage('testing');
    const post = await channelsPage.getLastPost();

    // * The post has the Guest badge
    await expect(guestBadge(post.container)).toBeVisible();

    // # Open the profile popover
    const popover = await channelsPage.openProfilePopover(post);

    // * The popover shows the Guest badge
    await expect(guestBadge(popover.container)).toBeVisible();
    await popover.close();

    // * The guest sees only the town square, off-topic and the shared channel
    await expect(channelsPage.sidebarLeft.categoryChannelLinks('CHANNELS')).toHaveCount(3);

    // # Open the team members dialog
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.viewMembers.click();

    // * The guest can see only 2 members
    await expect(channelsPage.teamMembersModal.totalCount).toHaveText('1 - 2 members of 2 total');
});

/**
 * @objective Verify guest restrictions are removed once the guest is promoted to a member.
 */
test('Verify Guest User Restrictions is removed when promoted', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channel, guest} = await setup(pw);

    // # Promote the guest to a member
    await adminClient.promoteGuestToUser(guest.id);
    const {channelsPage} = await pw.testBrowser.login(guest);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open the team menu
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();

    // * The team menu options changed
    const teamMenu = channelsPage.teamMenu.container;
    await expect(channelsPage.teamMenu.invitePeople).toBeVisible();
    await expect(channelsPage.teamMenu.viewMembers).toBeVisible();
    await expect(channelsPage.teamMenu.leaveTeam).toBeVisible();
    await expect(channelsPage.teamMenu.createTeam).toBeVisible();

    // # Close the menu
    await channelsPage.teamMenu.close();
    await expect(teamMenu).not.toBeVisible();

    // * The sidebar has the button to browse or create channels
    await expect(channelsPage.sidebarLeft.browseOrCreateChannelButton).toBeVisible();

    // * The channel header does not say the channel has guests
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await expect(channelsPage.centerView.channelIntro).toBeVisible();
    await expect(channelsPage.centerView.header.getDescriptionText('Channel has guests')).toHaveCount(0);

    // # Post a message
    await channelsPage.postMessage('testing');
    const post = await channelsPage.getLastPost();

    // * The post has no Guest badge
    await expect(guestBadge(post.container)).toHaveCount(0);

    // # Open the profile popover
    const popover = await channelsPage.openProfilePopover(post);

    // * The popover does not show the Guest badge
    await expect(guestBadge(popover.container)).toHaveCount(0);
});

/**
 * @objective Verify a guest added to a new team without any channel sees a "Channel Not Found" page.
 */
test('MM-T1417 Add Guest User to New Team from System Console', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channel, guest} = await setup(pw);

    // # Create a new team and add the guest to it
    const teamTwo = await adminClient.createTeam(await pw.random.team('test-team2', 'Test Team2'));
    await adminClient.addToTeam(teamTwo.id, guest.id);

    // # Log in as the guest and click the new team button
    const {channelsPage} = await pw.testBrowser.login(guest);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.teamSidebar.switchToTeam(teamTwo.name);

    // * "Channel Not Found" is displayed with the guest explanation
    await expect(channelsPage.channelNotFound.title).toBeVisible();
    await expect(channelsPage.channelNotFound.guestNoChannelsMessage).toBeVisible();

    // # Click Back
    await channelsPage.channelNotFound.backButton.click();

    // * The guest is redirected to a valid channel
    await expect(channelsPage.centerView.postCreate.input).toBeVisible();
});

/**
 * @objective Verify guest sessions are revoked and guests cannot log in when the Guest feature is disabled.
 */
test('MM-T1412 Revoke Guest User Sessions when Guest feature is disabled', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channel, guest} = await setup(pw);

    // # Log in as the guest
    const {channelsPage, context, page} = await pw.testBrowser.login(guest);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Disable guest access
    await setGuestConfig(adminClient, {enable: false});

    // # Log out and try to log in again as the guest
    await context.clearCookies();
    const loginPage = new LoginPage(page);
    await loginPage.goto();
    await loginPage.submitCredentials(guest.username, guest.password);

    // * The guest account is deactivated
    await expect(loginPage.accountDeactivatedError).toBeVisible();
});
