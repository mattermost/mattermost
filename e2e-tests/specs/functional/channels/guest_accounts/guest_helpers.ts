// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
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

export function invitationModal(page: Page) {
    return page.getByTestId('invitationModal');
}

/**
 * Opens the Invite People modal from the team menu, optionally switching to the "Guest" invite type.
 */
export async function openInviteModal(channelsPage: ChannelsPage, {guest = true}: {guest?: boolean} = {}) {
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.clickInvitePeople();

    const modal = invitationModal(channelsPage.page);
    await expect(modal).toBeVisible();

    if (guest) {
        await modal.getByTestId('inviteGuestLink').click();
    }

    return modal;
}

export function usersInput(modal: Locator) {
    return modal.getByRole('combobox', {name: 'Invite People'});
}

export function channelsInput(modal: Locator) {
    return modal.getByRole('combobox', {name: 'Search and Add Channels'});
}

/**
 * Types in the "To:" input and picks the first suggestion, expecting the given amount of suggestions.
 */
export async function addInvitee(modal: Locator, typeText: string, resultsCount: number, verifyText: string) {
    const input = usersInput(modal);
    await input.click();
    await input.pressSequentially(typeText, {delay: 20});

    const options = modal.getByRole('listbox').getByRole('option');
    await expect(options).toHaveCount(resultsCount);
    await expect(options.first()).toContainText(verifyText);
    await options.first().click();
}

/**
 * Types in the "Add to channels" input and picks the single matching channel.
 */
export async function addChannel(modal: Locator, name: string) {
    const input = channelsInput(modal);
    await input.click();
    await input.pressSequentially(name, {delay: 20});

    const options = modal.getByRole('listbox').getByRole('option');
    await expect(options).toHaveCount(1);
    await expect(options.first()).toContainText(name);
    await options.first().click();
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
    await addInvitee(modal, typeText, resultsCount, verifyText);
    for (const name of Array.isArray(channelNames) ? channelNames : [channelNames]) {
        await addChannel(modal, name);
    }

    if (clickInvite) {
        await modal.getByTestId('inviteButton').click();
    }

    return modal;
}

/**
 * Verifies the result screen of an invitation (sent or not sent), then closes it with Done.
 */
export async function verifyInvitationResult(
    modal: Locator,
    {
        user,
        team,
        kind,
        reason,
        inviteType,
        guestBadge = false,
        exclusive = true,
    }: {
        user: string;
        team: Team;
        kind: 'sent' | 'not-sent';
        reason: string;
        /** When given, the modal heading is verified to be '<inviteType> invited to <team>'. */
        inviteType?: 'Guests' | 'Members';
        guestBadge?: boolean;
        /** Whether the other result section (sent vs not sent) must be absent. Defaults to true. */
        exclusive?: boolean;
    },
) {
    if (inviteType) {
        await expect(modal.getByRole('heading', {level: 1})).toHaveText(
            `${inviteType} invited to ${team.display_name}`,
        );
    }

    const sent = modal.getByTestId('invitation-sent-section');
    const notSent = modal.getByTestId('invitation-not-sent-section');
    const section = kind === 'sent' ? sent : notSent;
    if (exclusive) {
        await expect(kind === 'sent' ? notSent : sent).toHaveCount(0);
    }
    await expect(section).toBeVisible();

    await expect(section.getByRole('heading', {level: 2})).toHaveText(
        kind === 'sent' ? 'Successful Invites' : 'Invitations Not Sent',
    );
    await expect(section.getByRole('columnheader', {name: 'People'})).toBeVisible();
    await expect(section.getByRole('columnheader', {name: 'Details'})).toBeVisible();

    const row = section.getByRole('row').filter({hasText: user});
    await expect(row).toBeVisible();
    await expect(row.getByTestId('invitation-result-reason')).toHaveText(reason);
    if (guestBadge) {
        await expect(row.getByText('GUEST', {exact: true})).toBeVisible();
    }
}

/**
 * Closes the invitation result screen with Done and verifies the modal is gone.
 */
export async function closeInvitationResult(modal: Locator) {
    const done = modal.getByTestId('confirm-done');
    await expect(done).toBeEnabled();
    await done.click();
    await expect(modal).toHaveCount(0);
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
