// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * Removes the guest from a channel of the team as a sysadmin and, when asked, verifies the guest is notified.
 */
async function removeGuestFromChannel(
    channelsPage: ChannelsPage,
    adminClient: Client4,
    team: Team,
    guest: UserProfile,
    channelName: string,
    channelDisplayName: string,
    verifyAlert: boolean,
) {
    const channel = await adminClient.getChannelByName(team.id, channelName);
    await adminClient.removeFromChannel(guest.id, channel.id);

    if (verifyAlert) {
        // The modal is rendered with role=none, so it is located by its content
        // * The guest is told they were removed from the channel
        const modal = channelsPage.removedFromChannelModal(channelDisplayName);
        await expect(modal.title).toHaveText(`Removed from ${channelDisplayName}`);
        await expect(modal.container).toContainText(`removed you from ${channelDisplayName}`);
        await channelsPage.dismissRemovedFromChannelModal();
        await expect(modal.container).not.toBeVisible();
    }
}

/**
 * @objective Verify a guest removed from the last channels of a team is redirected to the other team, and to the Select Team page when removed from all channels of all teams.
 */
test('MM-T1360 Taken to login screen when removed from last channel', {tag: '@guest_account'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team: team1} = await pw.initSetup();
    await setGuestConfig(adminClient);

    const team2 = await adminClient.createTeam(await pw.random.team('test-team2', 'Test Team2'));
    const guest = await pw.createNewUserProfile(adminClient, {prefix: 'guest'});
    await adminClient.addToTeam(team1.id, guest.id);
    await adminClient.addToTeam(team2.id, guest.id);

    // # Demote the member to a guest and log in as the guest
    await adminClient.demoteUserToGuest(guest.id);
    const {channelsPage, page} = await pw.testBrowser.login(guest);
    await channelsPage.goto(team2.name, 'town-square');
    await channelsPage.toBeVisible();

    // * The team sidebar is visible
    await channelsPage.teamSidebar.toBeVisible();

    // # Remove the guest from all channels of the second team as a sysadmin
    await removeGuestFromChannel(channelsPage, adminClient, team2, guest, 'town-square', 'Town Square', true);

    // * The guest is taken to the one channel left, where the next removal is shown
    await expect(page).toHaveURL(new RegExp(`/${team2.name}/channels/off-topic`));
    // The guest is sent to the other team right away when removed from the last channel of the team, without a modal
    await removeGuestFromChannel(channelsPage, adminClient, team2, guest, 'off-topic', 'Off-Topic', false);

    // * The guest is redirected to the other team
    await expect(page).toHaveURL(new RegExp(`/${team1.name}/`));

    // * The team sidebar is not present anymore
    await expect(channelsPage.teamSidebar.container).toHaveCount(0);

    // # Remove the guest from all channels of the first team as a sysadmin
    await channelsPage.sidebarLeft.goToItem('town-square');
    await expect(page).toHaveURL(new RegExp(`/${team1.name}/channels/town-square`));
    await channelsPage.toBeVisible();
    await removeGuestFromChannel(channelsPage, adminClient, team1, guest, 'town-square', 'Town Square', true);
    await removeGuestFromChannel(channelsPage, adminClient, team1, guest, 'off-topic', 'Off-Topic', false);

    // * The guest is redirected to the Select Team page and told they have no channels
    await expect(page).toHaveURL(/\/select_team/);
    await expect(channelsPage.selectTeamPage.guestNoChannelsMessage).toHaveText(
        'Your guest account has no channels assigned. Please contact an administrator.',
    );

    // # As the sysadmin, visit the second team
    const {channelsPage: adminChannelsPage} = await pw.testBrowser.login(adminUser!);
    await adminChannelsPage.goto(team2.name, 'town-square');
    await adminChannelsPage.toBeVisible();

    // * The system messages indicate that the guest joined the team and was removed from the channel
    const lastPost = await adminChannelsPage.getLastPost();
    await expect(lastPost.container).toContainText('System');
    await expect(lastPost.container).toContainText(`You and @${guest.username} joined the team.`);
    await expect(lastPost.container).toContainText(`@${guest.username} was removed from the channel.`);
});
