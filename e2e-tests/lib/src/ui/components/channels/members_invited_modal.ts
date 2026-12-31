// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class MembersInvitedModal {
    readonly container: Locator;

    readonly doneButton: Locator;
    readonly inviteMoreButton: Locator;

    readonly sentSection: Locator;
    readonly notSentSection: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.doneButton = container.getByTestId('confirm-done');
        this.inviteMoreButton = container.getByRole('button', {name: 'Invite More People'});

        this.sentSection = container.getByTestId('invitation-sent-section');
        this.notSentSection = container.getByTestId('invitation-not-sent-section');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async close() {
        await this.doneButton.click();
    }

    /** The modal's title, which names the team. */
    heading(teamDisplayName: string): Locator {
        return this.container.getByRole('heading', {name: `Members invited to ${teamDisplayName}`});
    }

    /** The reason shown for an invite result row inside the given section. */
    resultReason(section: Locator): Locator {
        return section.getByTestId('invitation-result-reason');
    }

    /**
     * Returns the result reason text for a sent invite row.
     */
    async getSentResultReason(): Promise<string> {
        await expect(this.sentSection).toBeVisible();
        return (await this.sentSection.getByTestId('invitation-result-reason').textContent()) ?? '';
    }

    /**
     * Returns the result reason text for a not-sent invite row.
     */
    async getNotSentResultReason(): Promise<string> {
        await expect(this.notSentSection).toBeVisible();
        return (await this.notSentSection.getByTestId('invitation-result-reason').textContent()) ?? '';
    }

    /**
     * Clicks the "Invite More People" button to return to the invite form.
     */
    async clickInviteMore() {
        await expect(this.inviteMoreButton).toBeVisible();
        await this.inviteMoreButton.click();
    }

    /** The result section of sent or not sent invitations. */
    getSection(kind: 'sent' | 'not-sent') {
        return kind === 'sent' ? this.sentSection : this.notSentSection;
    }

    getSectionHeading(kind: 'sent' | 'not-sent') {
        return this.getSection(kind).getByRole('heading', {level: 2});
    }

    getColumnHeader(kind: 'sent' | 'not-sent', name: string) {
        return this.getSection(kind).getByRole('columnheader', {name});
    }

    /** The result row of the invited person (email or username). */
    getRow(kind: 'sent' | 'not-sent', user: string) {
        return this.getSection(kind).getByRole('row').filter({hasText: user});
    }

    getRowReason(row: Locator) {
        return row.getByTestId('invitation-result-reason');
    }
}
