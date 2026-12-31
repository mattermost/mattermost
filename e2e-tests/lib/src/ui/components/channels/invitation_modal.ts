// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import guestBadge from './guest_badge';
import MembersInvitedModal from './members_invited_modal';

/**
 * The Invite People modal (data-testid invitationModal), in its member and guest variants and on its result screen.
 * It is found by test id rather than by its title, which changes between "Invite people" and "Invite guests".
 */
export default class InvitationModal {
    readonly container: Locator;

    /** The result screen shown after inviting, rendered inside the same modal. */
    readonly result: MembersInvitedModal;

    readonly heading: Locator;
    readonly closeButton: Locator;
    readonly inviteGuestLink: Locator;
    readonly inviteMembersLink: Locator;
    readonly copyInviteLink: Locator;
    readonly usersInput: Locator;
    readonly channelsInput: Locator;
    readonly inviteButton: Locator;
    readonly inviteMoreButton: Locator;
    readonly addToChannelsLabel: Locator;
    readonly usersPlaceholder: Locator;
    readonly channelsPlaceholder: Locator;
    readonly options: Locator;
    readonly listboxOptions: Locator;
    readonly channelChips: Locator;
    readonly publicChannelIcon: Locator;
    readonly privateChannelIcon: Locator;
    readonly userChips: Locator;
    readonly customMessage: Locator;
    readonly customMessageTextarea: Locator;
    readonly setCustomMessageLink: Locator;
    readonly customMessageLinks: Locator;
    readonly customMessageLabel: Locator;

    constructor(container: Locator) {
        this.container = container;
        this.result = new MembersInvitedModal(container);

        this.heading = container.getByRole('heading', {level: 1});
        this.closeButton = container.getByRole('button', {name: 'Close'});
        this.inviteGuestLink = container.getByTestId('inviteGuestLink');
        this.inviteMembersLink = container.getByTestId('inviteMembersLink');
        this.copyInviteLink = container.getByTestId('InviteView__copyInviteLink');
        this.usersInput = container.getByRole('combobox', {name: 'Invite People'});
        this.channelsInput = container.getByRole('combobox', {name: 'Search and Add Channels'});
        this.inviteButton = container.getByTestId('inviteButton');
        this.inviteMoreButton = container.getByTestId('invite-more');
        this.addToChannelsLabel = container.getByText('Add to channels');
        this.usersPlaceholder = container.getByText('Enter a name or email address');
        this.channelsPlaceholder = container.getByText('e.g. Town Square');
        this.listboxOptions = container.getByRole('listbox').getByRole('option');
        this.options = container.getByRole('option');
        this.channelChips = container.locator('.channels-input__multi-value');
        this.publicChannelIcon = container.locator('.public-channel-icon');
        this.privateChannelIcon = container.locator('.private-channel-icon');
        this.userChips = container.locator('.users-emails-input__multi-value');
        this.customMessage = container.getByTestId('customMessage');
        this.customMessageTextarea = this.customMessage.locator('textarea');
        this.setCustomMessageLink = this.customMessage.getByRole('link', {name: 'Set a custom message'});
        this.customMessageLinks = this.customMessage.getByRole('link');
        this.customMessageLabel = this.customMessage.getByText('Custom message');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** A piece of text shown in the modal, e.g. an error message. */
    getText(text: string | RegExp) {
        return this.container.getByText(text);
    }

    async close() {
        await this.closeButton.click();
    }

    /** Switches the modal to the "Guest" invite type. */
    async selectGuestInvite() {
        await this.inviteGuestLink.click();
    }

    /** Switches the modal to the "Members" invite type. */
    async selectMembersInvite() {
        await this.inviteMembersLink.click();
    }

    /** Types in the "To:" input without picking a suggestion. */
    async typeInvitee(text: string) {
        await this.usersInput.click();
        await this.usersInput.pressSequentially(text, {delay: 20});
    }

    /**
     * Types in the "To:" input and picks the first suggestion, expecting the given amount of suggestions.
     */
    async addInvitee(typeText: string, resultsCount: number, verifyText: string) {
        await this.typeInvitee(typeText);

        await expect(this.listboxOptions).toHaveCount(resultsCount);
        await expect(this.listboxOptions.first()).toContainText(verifyText);
        await this.listboxOptions.first().click();
    }

    /**
     * Types in the "Add to channels" input and picks the single matching channel.
     */
    async addChannel(name: string, typeText = name) {
        await this.channelsInput.click();
        await this.channelsInput.pressSequentially(typeText, {delay: typeText === name ? 20 : undefined});

        await expect(this.listboxOptions).toHaveCount(1);
        await expect(this.listboxOptions.first()).toContainText(name);
        await this.listboxOptions.first().click();
    }

    /** The chip of an added channel. */
    channelChip(name: string) {
        return this.channelChips.filter({hasText: name});
    }

    async invite() {
        await this.inviteButton.click();
    }

    /**
     * Verifies the result screen of an invitation (sent or not sent).
     */
    async verifyResult({
        user,
        team,
        kind,
        reason,
        inviteType,
        guestBadge: withGuestBadge = false,
        exclusive = true,
    }: {
        user: string;
        team: {display_name: string};
        kind: 'sent' | 'not-sent';
        reason: string;
        /** When given, the modal heading is verified to be '<inviteType> invited to <team>'. */
        inviteType?: 'Guests' | 'Members';
        guestBadge?: boolean;
        /** Whether the other result section (sent vs not sent) must be absent. Defaults to true. */
        exclusive?: boolean;
    }) {
        if (inviteType) {
            await expect(this.heading).toHaveText(`${inviteType} invited to ${team.display_name}`);
        }

        const section = kind === 'sent' ? this.result.sentSection : this.result.notSentSection;
        if (exclusive) {
            await expect(kind === 'sent' ? this.result.notSentSection : this.result.sentSection).toHaveCount(0);
        }
        await expect(section).toBeVisible();

        await expect(this.result.getSectionHeading(kind)).toHaveText(
            kind === 'sent' ? 'Successful Invites' : 'Invitations Not Sent',
        );
        await expect(this.result.getColumnHeader(kind, 'People')).toBeVisible();
        await expect(this.result.getColumnHeader(kind, 'Details')).toBeVisible();

        const row = this.result.getRow(kind, user);
        await expect(row).toBeVisible();
        await expect(this.result.getRowReason(row)).toHaveText(reason);
        if (withGuestBadge) {
            await expect(guestBadge(row)).toBeVisible();
        }
    }

    /** Closes the invitation result screen with Done and verifies the modal is gone. */
    async closeResult() {
        await expect(this.result.doneButton).toBeEnabled();
        await this.result.doneButton.click();
        await expect(this.container).toHaveCount(0);
    }
}
