// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class InvitePeopleModal {
    readonly container: Locator;

    readonly closeButton: Locator;
    readonly inviteInput: Locator;
    readonly inviteButton: Locator;
    readonly copyInviteLinkButton: Locator;
    readonly copyInviteLinkTestIdButton: Locator;
    readonly options: Locator;
    readonly inviteGuestLink: Locator;
    readonly domainRestrictionError: Locator;
    readonly inviteMembersLink: Locator;
    readonly usersControl: Locator;
    readonly usersInput: Locator;
    readonly usersPlaceholder: Locator;
    readonly channelsControl: Locator;
    readonly channelsInput: Locator;
    readonly channelsPlaceholder: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.closeButton = container.getByRole('button', {name: 'Close'});
        this.inviteInput = container.getByRole('combobox', {name: 'Invite People'});
        this.inviteButton = container.getByRole('button', {name: 'Invite', exact: true});
        this.copyInviteLinkButton = container.getByText('Copy invite link');
        this.copyInviteLinkTestIdButton = container.page().getByTestId('InviteView__copyInviteLink');
        this.options = container.getByRole('option');
        this.inviteGuestLink = container.page().getByTestId('inviteGuestLink');
        const page = container.page();
        this.inviteMembersLink = page.locator('.InviteAs').getByTestId('inviteMembersLink');
        this.usersControl = page.locator('.users-emails-input__control');
        this.usersInput = this.usersControl.locator('input');
        this.usersPlaceholder = this.usersControl.locator('.users-emails-input__placeholder');
        this.channelsControl = page.locator('.channels-input__control');
        this.channelsInput = this.channelsControl.locator('input');
        this.channelsPlaceholder = this.channelsControl.locator('.channels-input__placeholder');
        this.domainRestrictionError = container.getByText(
            /The following email addresses do not belong to an accepted domain/,
        );
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async close() {
        await this.closeButton.click();
    }

    /** The suggestion of a user in the invite list. */
    userOption(username: string): Locator {
        return this.options.filter({hasText: `@${username}`});
    }

    /** The modal's title, which names the team. */
    heading(teamDisplayName: string): Locator {
        return this.container.getByRole('heading', {name: `Invite people to ${teamDisplayName}`});
    }

    /** Clicks the dimmed backdrop outside the dialog (closes the modal unless the form has input). */
    async clickBackdrop() {
        await this.container
            .page()
            .locator('.modal-backdrop')
            .click({force: true, position: {x: 2, y: 2}});
    }

    async addEmail(email: string) {
        await expect(this.inviteInput).toBeVisible();
        await this.inviteInput.click();
        await this.inviteInput.pressSequentially(email, {delay: 50});

        const listbox = this.container.getByRole('listbox');
        await expect(listbox.getByRole('option').first()).toBeVisible({timeout: 15000});
        await this.inviteInput.press('Enter');

        await expect(this.inviteInput).toHaveValue('');
    }

    async submitInvites() {
        await expect(this.inviteButton).toBeEnabled();
        await this.inviteButton.click();
    }

    async inviteByEmail(email: string) {
        await this.addEmail(email);
        await this.submitInvites();
    }

    getProfileRow(email: string) {
        const row = this.container.getByTestId(`MemberProfileInputs__row-${email.toLowerCase()}`);
        return {
            container: row,
            firstNameInput: row.getByRole('textbox', {name: 'First name'}),
            lastNameInput: row.getByRole('textbox', {name: 'Last name'}),
            usernameInput: row.getByRole('textbox', {name: 'Username'}),
        };
    }
}
