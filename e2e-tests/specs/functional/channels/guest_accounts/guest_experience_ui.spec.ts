// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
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
    const {channelsPage, page} = await pw.testBrowser.login(guest);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open the team menu
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();

    // * The team menu has reduced options
    const teamMenu = channelsPage.teamMenu.container;
    for (const missing of ['Invite people', 'Team settings', 'Manage members', 'Join another team', 'Create a team']) {
        await expect(teamMenu.getByRole('menuitem', {name: missing})).toHaveCount(0);
    }
    await expect(teamMenu.getByRole('menuitem', {name: /View members/})).toBeVisible();
    await expect(channelsPage.teamMenu.leaveTeam).toBeVisible();

    // # Close the team menu
    await page.keyboard.press('Escape');

    // * The sidebar has no button to browse or create channels
    await expect(channelsPage.sidebarLeft.browseOrCreateChannelButton).toHaveCount(0);

    // * The channel header says the channel has guests
    await expect(page.locator('#channelHeaderDescription').getByText('Channel has guests')).toBeVisible();

    // # Open the Direct Messages dialog
    const dmModal = await channelsPage.openDirectChannelsModal();

    // * Only two users are listed
    await dmModal.toHaveNResults(2);
    await dmModal.container.getByRole('button', {name: 'Close'}).click();

    // # Post a message as the guest
    await channelsPage.postMessage('testing');
    const post = await channelsPage.getLastPost();

    // * The post has the Guest badge
    await expect(post.container.getByText('GUEST', {exact: true})).toBeVisible();

    // # Open the profile popover
    const popover = await channelsPage.openProfilePopover(post);

    // * The popover shows the Guest badge
    await expect(popover.container.getByText('GUEST', {exact: true})).toBeVisible();
    await popover.close();

    // * The guest sees only the town square, off-topic and the shared channel
    await expect(
        channelsPage.sidebarLeft.container
            .locator('.SidebarChannelGroup')
            .filter({hasText: 'CHANNELS'})
            .first()
            .locator('.SidebarChannel'),
    ).toHaveCount(3);

    // # Open the team members dialog
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.container.getByRole('menuitem', {name: /View members/}).click();

    // * The guest can see only 2 members
    await expect(page.locator('#searchableUserListTotal')).toHaveText('1 - 2 members of 2 total');
});

/**
 * @objective Verify guest restrictions are removed once the guest is promoted to a member.
 */
test('Verify Guest User Restrictions is removed when promoted', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channel, guest} = await setup(pw);

    // # Promote the guest to a member
    await adminClient.promoteGuestToUser(guest.id);
    const {channelsPage, page} = await pw.testBrowser.login(guest);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open the team menu
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();

    // * The team menu options changed
    const teamMenu = channelsPage.teamMenu.container;
    await expect(channelsPage.teamMenu.invitePeople).toBeVisible();
    await expect(teamMenu.getByRole('menuitem', {name: /View members/})).toBeVisible();
    await expect(channelsPage.teamMenu.leaveTeam).toBeVisible();
    await expect(channelsPage.teamMenu.createTeam).toBeVisible();

    // # Close the menu
    await page.keyboard.press('Escape');
    await expect(teamMenu).not.toBeVisible();

    // * The sidebar has the button to browse or create channels
    await expect(channelsPage.sidebarLeft.browseOrCreateChannelButton).toBeVisible();

    // * The channel header does not say the channel has guests
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await expect(channelsPage.centerView.channelIntro).toBeVisible();
    await expect(page.locator('#channelHeaderDescription').getByText('Channel has guests')).toHaveCount(0);

    // # Post a message
    await channelsPage.postMessage('testing');
    const post = await channelsPage.getLastPost();

    // * The post has no Guest badge
    await expect(post.container.getByText('GUEST', {exact: true})).toHaveCount(0);

    // # Open the profile popover
    const popover = await channelsPage.openProfilePopover(post);

    // * The popover does not show the Guest badge
    await expect(popover.container.getByText('GUEST', {exact: true})).toHaveCount(0);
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
    const {channelsPage, page} = await pw.testBrowser.login(guest);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.switchToTeam(teamTwo.name);

    // * "Channel Not Found" is displayed with the guest explanation
    await expect(page.getByText('Channel Not Found')).toBeVisible();
    await expect(
        page.getByText('Your guest account has no channels assigned. Please contact an administrator.'),
    ).toBeVisible();

    // # Click Back
    await page
        .getByRole('link', {name: 'Back'})
        .or(page.getByRole('button', {name: 'Back'}))
        .click();

    // * The guest is redirected to a valid channel
    await expect(page.getByTestId('post_textbox')).toBeVisible();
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
    await page.goto('/login');
    await page.locator('#input_loginId').fill(guest.username);
    await page.locator('#input_password-input').fill(guest.password);
    await page.getByRole('button', {name: 'Log in'}).click();

    // * The guest account is deactivated
    await expect(
        page.getByText('Login failed because your account has been deactivated. Please contact an administrator.'),
    ).toBeVisible();
});
