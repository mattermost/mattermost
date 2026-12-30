// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';

import {expect, extractEmailLink, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, InbucketEmail, PlaywrightExtended} from '@mattermost/playwright-lib';

type GuestSettings = {
    /** GuestAccountsSettings.Enable */
    enable?: boolean;
    /** ServiceSettings.EnableEmailInvitations */
    emailInvitations?: boolean;
    /** GuestAccountsSettings.RestrictCreationToDomains */
    domains?: string;
    /** GuestAccountsSettings.EnforceMultifactorAuthentication */
    enforceMfa?: boolean;
};

/**
 * Registers an afterEach hook that restores the guest-related settings changed through the returned function to
 * the values the server had before the first change of the test. Call it at describe (or file) scope.
 */
export function useGuestConfig() {
    let restore: (() => Promise<void>) | undefined;

    test.afterEach(async () => {
        await restore?.();
        restore = undefined;
    });

    return async (adminClient: Client4, settings: GuestSettings = {}) => {
        const {enable = true, emailInvitations = true, domains = '', enforceMfa} = settings;
        const original = await adminClient.getConfig();

        if (!restore) {
            restore = async () => {
                await adminClient.patchConfig({
                    GuestAccountsSettings: {
                        Enable: original.GuestAccountsSettings.Enable,
                        RestrictCreationToDomains: original.GuestAccountsSettings.RestrictCreationToDomains,
                        EnforceMultifactorAuthentication:
                            original.GuestAccountsSettings.EnforceMultifactorAuthentication,
                    },
                    ServiceSettings: {
                        EnableEmailInvitations: original.ServiceSettings.EnableEmailInvitations,
                        EnableMultifactorAuthentication: original.ServiceSettings.EnableMultifactorAuthentication,
                    },
                });
            };
        }

        await adminClient.patchConfig({
            GuestAccountsSettings: {
                Enable: enable,
                RestrictCreationToDomains: domains,
                ...(enforceMfa === undefined ? {} : {EnforceMultifactorAuthentication: enforceMfa}),
            },
            ServiceSettings: {EnableEmailInvitations: emailInvitations},
        });
    };
}

/**
 * Creates a guest user (a user demoted to guest), without any team membership.
 */
export async function createGuestUser(pw: PlaywrightExtended, adminClient: Client4) {
    const guest = await pw.createNewUserProfile(adminClient, {prefix: 'guest'});
    await adminClient.demoteUserToGuest(guest.id);
    return guest;
}

/**
 * Opens a fresh logged out browser page that skips the "View in App / View in Browser" landing page, so the
 * sign up and login screens are shown directly.
 */
export async function newLoggedOutPage(pw: PlaywrightExtended) {
    const {context, page} = await pw.testBrowser.newPage();
    await context.addInitScript(() => {
        window.localStorage.setItem('__landingPageSeen__', 'true');
    });
    return page;
}

/**
 * Opens the Invite People modal from the team menu, optionally switching to the "Guest" invite type.
 */
export async function openInviteModal(channelsPage: ChannelsPage, {guest = true}: {guest?: boolean} = {}) {
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.clickInvitePeople();

    const modal = channelsPage.invitationModal;
    await modal.toBeVisible();

    if (guest) {
        await modal.selectGuestInvite();
    }

    return modal;
}

/**
 * Opens the invite modal as a guest invite, adds the invitee and channels, and optionally clicks Invite.
 */
export async function inviteGuest(
    channelsPage: ChannelsPage,
    typeText: string,
    resultsCount: number,
    verifyText: string,
    channelNames: string | string[] = 'Town Square',
    clickInvite = true,
) {
    const modal = await openInviteModal(channelsPage);
    await modal.addInvitee(typeText, resultsCount, verifyText);
    for (const name of Array.isArray(channelNames) ? channelNames : [channelNames]) {
        await modal.addChannel(name);
    }

    if (clickInvite) {
        await modal.invite();
    }

    return modal;
}

/**
 * Creates a public channel in the team, plus a guest who belongs to the team and the channel.
 */
export async function createChannelWithGuest(
    pw: PlaywrightExtended,
    adminClient: Client4,
    team: Team,
    memberIds: string[] = [],
) {
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'guest-channel',
            displayName: 'Guest Channel',
            type: 'O',
            unique: true,
        }),
    );
    const guest = await createGuestUser(pw, adminClient);
    await adminClient.addToTeam(team.id, guest.id);
    await adminClient.addToChannel(guest.id, channel.id);
    for (const id of memberIds) {
        await adminClient.addToChannel(id, channel.id);
    }

    return {channel, guest};
}

/**
 * Asserts the guest invitation email is addressed from the inviter for the team and returns the sign-up link in it.
 */
export function verifyGuestInvitationEmail(
    email: InbucketEmail,
    {inviter, team}: {inviter: string; team: Team},
): string {
    // * The subject is about joining the team as a guest
    expect(email.subject).toContain(`${inviter} invited you to join the team ${team.display_name} as a guest`);

    // * The body mentions the team and offers the join link
    expect(email.body.text).toContain(team.display_name);
    expect(email.body.text).toContain(inviter);

    return extractEmailLink(email, '/signup_user_complete');
}

/**
 * Prepares an invitation test: requires the license, applies the guest settings, creates a team and logs in as the
 * sysadmin on that team's town square.
 */
export async function setupInviteTest(
    pw: PlaywrightExtended,
    setGuestConfig: (adminClient: Client4, settings?: GuestSettings) => Promise<void>,
    settings?: GuestSettings,
) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team} = await pw.initSetup();
    await setGuestConfig(adminClient, settings);

    const {channelsPage, page, context} = await pw.testBrowser.login(adminUser!);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {adminClient, adminUser: adminUser!, team, channelsPage, page, context};
}
