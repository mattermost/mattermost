// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Team} from '@mattermost/types/teams';

import type {ChannelsPage} from '@mattermost/playwright-lib';
import {expect, extractEmailLink, getRecentEmail} from '@mattermost/playwright-lib';

/**
 * Restricts the team to a single allowed email domain through Team Settings > Access.
 */
export async function allowOnlyUsersFromDomain(channelsPage: ChannelsPage, domain: string) {
    const teamSettings = await channelsPage.openTeamSettings();
    const accessSettings = await teamSettings.openAccessTab();
    await accessSettings.enableAllowedDomains();
    await accessSettings.addDomain(domain);
    await teamSettings.save();
    await teamSettings.verifySavedMessage();
    await teamSettings.close();
    await expect(teamSettings.container).not.toBeVisible();
}

/**
 * Invites an email address through the team menu's Invite people modal, checks the result dialog and closes it.
 */
export async function inviteUserByEmail(channelsPage: ChannelsPage, team: Team, email: string) {
    const inviteModal = await openInvitePeopleModal(channelsPage, team);
    await inviteModal.inviteByEmail(email);

    const membersInvitedModal = await channelsPage.getMembersInvitedModal(team.display_name);
    await membersInvitedModal.toBeVisible();

    // # Dismiss the result dialog, which otherwise keeps the rest of the page inert
    await membersInvitedModal.close();
    await expect(membersInvitedModal.container).not.toBeVisible();
}

/**
 * Opens the team menu's Invite People modal for the team.
 */
export async function openInvitePeopleModal(channelsPage: ChannelsPage, team: Team) {
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();
    await channelsPage.teamMenu.clickInvitePeople();

    const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
    await inviteModal.toBeVisible();

    return inviteModal;
}

/**
 * Reads the team invitation email sent to `email`, verifies its subject and content, and returns the join link.
 */
export async function getVerifiedInviteLink({
    sender,
    email,
    team,
    siteName,
    receivedAfter,
}: {
    sender: string;
    email: string;
    team: Team;
    siteName: string;
    receivedAfter: Date;
}) {
    const mail = await getRecentEmail(email, {receivedAfter});

    // * Verify the email subject and body
    expect(mail.subject).toContain(`[${siteName}] ${sender} invited you to join ${team.display_name} Team`);
    expect(mail.body.text).toContain(`${sender} invited you to join the ${team.display_name} team.`);
    expect(mail.body.text).toContain('Start collaborating with your team on Mattermost');

    return extractEmailLink(mail, '/signup_user_complete/');
}
