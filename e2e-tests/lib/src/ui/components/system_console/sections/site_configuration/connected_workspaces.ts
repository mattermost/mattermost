// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * A dialog of the Connected Workspaces pages that shows an invitation code and password with Copy buttons
 * ("Connection created" and "Invitation code").
 */
export class InviteDialog {
    readonly container: Locator;

    readonly heading: Locator;
    readonly instructions: Locator;
    readonly securityNote: Locator;
    readonly shareNote: Locator;
    readonly doneButton: Locator;

    constructor(container: Locator, name: string) {
        this.container = container;

        this.heading = container.getByRole('heading', {name});
        this.instructions = container.getByText(
            'Please share the invitation code and password with the administrator of the server you want to connect with.',
        );
        this.securityNote = container.getByText('Share these two separately to avoid a security compromise');
        this.shareNote = container.getByText('Share this code and password');
        this.doneButton = container.getByRole('button', {name: 'Done'});
    }

    /** The read-only textbox of a value, e.g. 'Encrypted invitation code' or 'Password'. */
    valueTextbox(groupName: string): Locator {
        return this.container.getByRole('textbox', {name: groupName});
    }

    /** The Copy button follows its textbox, and keeps being the same element when its text becomes "Copied". */
    copyButton(groupName: string): Locator {
        return this.valueTextbox(groupName).locator('xpath=following::button[1]');
    }

    /** Reads the clipboard of the browser page the dialog is shown in. */
    async readClipboard(): Promise<string> {
        return this.container.page().evaluate(() => navigator.clipboard.readText());
    }
}

/**
 * The "Accept a connection invite" dialog.
 */
export class AcceptInviteDialog {
    readonly container: Locator;

    readonly heading: Locator;
    readonly subtitle: Locator;
    readonly instructions: Locator;
    readonly acceptButton: Locator;
    readonly cancelButton: Locator;
    readonly organizationNameInput: Locator;
    readonly invitationCodeInput: Locator;
    readonly passwordInput: Locator;
    readonly errorMessage: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.heading = container.getByRole('heading', {name: 'Accept a connection invite'});
        this.subtitle = container.getByText('Accept a secure connection from another server');
        this.instructions = container.getByText(
            'Enter the encrypted invitation code shared to you by the admin of the server you are connecting with.',
        );
        this.acceptButton = container.getByRole('button', {name: 'Accept'});
        this.cancelButton = container.getByRole('button', {name: 'Cancel'});
        this.organizationNameInput = container.getByRole('textbox', {name: 'Organization name'});
        this.invitationCodeInput = container.getByRole('textbox', {name: 'Encrypted invitation code'});
        this.passwordInput = container.getByRole('textbox', {name: 'Password'});
        this.errorMessage = container.getByText('There was an error while accepting the invite.');
    }
}

/**
 * The Shared Channels section of a connection page, with its "Select channels" and "Remove channel" dialogs.
 */
export class SharedChannelsSection {
    readonly container: Locator;

    readonly emptyHeading: Locator;
    readonly emptyText: Locator;
    readonly title: Locator;
    readonly subtitle: Locator;
    readonly addChannelsButton: Locator;
    readonly rows: Locator;

    // Select channels dialog
    readonly selectDialog: Locator;
    readonly selectDialogText: Locator;
    readonly channelSearch: Locator;
    readonly shareButton: Locator;

    // Remove channel dialog
    readonly removeDialog: Locator;
    readonly removeDialogHeading: Locator;
    readonly removeDialogText: Locator;
    readonly removeConfirmButton: Locator;

    constructor(container: Locator) {
        this.container = container;
        const page = container.page();

        this.emptyHeading = container.getByRole('heading', {name: "You haven't shared any channels"});
        this.emptyText = container.getByText('Please add channels to start sharing');
        this.title = container.getByRole('heading', {name: 'Shared Channels'});
        this.subtitle = container.getByText(
            "A list of all the channels shared with your organization and channels you're sharing externally.",
        );
        this.addChannelsButton = container.getByRole('button', {name: 'Add channels'});
        this.rows = container.getByRole('table').getByRole('row');

        this.selectDialog = page.getByRole('dialog', {name: 'Select channels'});
        this.selectDialogText = this.selectDialog.getByText('Please select a team and channels to share');
        this.channelSearch = this.selectDialog.getByRole('combobox', {name: 'Search and add channels'});
        this.shareButton = this.selectDialog.getByRole('button', {name: 'Share'});

        this.removeDialog = page.getByRole('dialog', {name: 'Remove channel'});
        this.removeDialogHeading = this.removeDialog.getByRole('heading', {name: 'Remove channel'});
        this.removeDialogText = this.removeDialog.getByText(
            'The channel will be removed from this connection and will no longer be shared with it.',
        );
        this.removeConfirmButton = this.removeDialog.getByRole('button', {name: 'Remove'});
    }

    tab(name: string, selected?: boolean): Locator {
        return this.container.getByRole('tab', {name, selected});
    }

    columnHeader(name: string): Locator {
        return this.rows.first().getByRole('columnheader', {name});
    }

    /** A cell of the n-th data row (0 is the first row below the header). */
    cell(dataRowIndex: number, name: string): Locator {
        return this.rows.nth(dataRowIndex + 1).getByRole('cell', {name});
    }

    /** An option of the channel search results of the Select channels dialog. */
    channelOption(displayName: string): Locator {
        return this.container
            .page()
            .getByRole('option', {name: new RegExp(displayName)})
            .first();
    }

    /** Types into the channel search of the Select channels dialog. */
    async searchChannel(text: string) {
        await this.channelSearch.pressSequentially(text);
    }

    /** Picks the highlighted channel option. */
    async submitSearchSelection() {
        await this.channelSearch.press('Enter');
    }

    /** Clicks Remove on the n-th data row of the table. */
    async removeRow(dataRowIndex: number) {
        await this.rows
            .nth(dataRowIndex + 1)
            .getByRole('button', {name: 'Remove'})
            .click();
    }
}

/**
 * System Console -> Site Configuration -> Connected Workspaces (secure connections): the list page and the
 * connection detail/create page.
 */
export default class ConnectedWorkspaces {
    readonly container: Locator;

    // List page
    readonly section: Locator;
    readonly listHeading: Locator;
    readonly shareChannelsHeading: Locator;
    readonly emptyStateText: Locator;
    readonly addConnectionButton: Locator;
    readonly createConnectionItem: Locator;
    readonly acceptInvitationItem: Locator;
    readonly acceptInviteDialog: AcceptInviteDialog;

    // Connection page
    readonly organizationNameInput: Locator;
    readonly destinationTeamInput: Locator;
    readonly saveButton: Locator;
    readonly connectionPending: Locator;
    readonly backLink: Locator;
    readonly sharedChannels: SharedChannelsSection;

    // Delete dialog
    readonly deleteDialog: Locator;
    readonly deleteDialogHeading: Locator;
    readonly deleteConfirmButton: Locator;

    constructor(container: Locator) {
        this.container = container;
        const page = container.page();

        this.section = container.getByTestId('secureConnectionsSection');
        this.listHeading = this.section.getByRole('heading', {name: 'Connected Workspaces'});
        this.shareChannelsHeading = this.section.getByRole('heading', {name: 'Share channels'});
        this.emptyStateText = this.section.getByText(
            'Connecting with an external workspace allows you to share channels with them',
        );
        this.addConnectionButton = page.getByRole('button', {name: 'Add a connection'}).first();
        this.createConnectionItem = page.getByRole('menuitem', {name: 'Create a connection'});
        this.acceptInvitationItem = page.getByRole('menuitem', {name: 'Accept an invitation'});
        this.acceptInviteDialog = new AcceptInviteDialog(
            page.getByRole('dialog', {name: 'Accept a connection invite'}),
        );

        this.organizationNameInput = page.getByTestId('organization-name-input');
        this.destinationTeamInput = page.getByTestId('destination-team-input');
        this.saveButton = page.getByRole('button', {name: 'Save'});
        this.connectionPending = page.getByText('Connection Pending');
        this.backLink = page.locator('a.back');
        this.sharedChannels = new SharedChannelsSection(page.getByTestId('shared_channels_section'));

        this.deleteDialog = page.getByRole('dialog', {name: 'Delete secure connection'});
        this.deleteDialogHeading = this.deleteDialog.getByRole('heading', {name: 'Delete secure connection'});
        this.deleteConfirmButton = this.deleteDialog.getByRole('button', {name: 'Yes, delete'});
    }

    async toBeVisible() {
        await expect(this.listHeading).toBeVisible();
    }

    /** The list heading of the connections page, looked up on the whole page. */
    get listHeadingOnPage(): Locator {
        return this.container.page().getByRole('heading', {name: 'Connected Workspaces'});
    }

    /** The invitation dialog titled 'Connection created' or 'Invitation code'. */
    inviteDialog(name: string): InviteDialog {
        return new InviteDialog(this.container.page().getByRole('dialog', {name}), name);
    }

    /** Picks a team in the destination team select. */
    async selectDestinationTeam(displayName: string) {
        await this.destinationTeamInput.click();
        const combobox = this.destinationTeamInput.getByRole('combobox');
        await combobox.pressSequentially(displayName);
        await combobox.press('Enter');
    }

    /** The connection row of the list, a link named after the organization. */
    connectionRow(orgName: string): Locator {
        return this.container.page().getByRole('link', {name: orgName});
    }

    /** The "Connection Pending" status text of a connection row. */
    connectionRowPending(orgName: string): Locator {
        return this.connectionRow(orgName).getByText('Connection Pending');
    }

    /** The options button of a connection row. */
    rowMenuButton(orgName: string): Locator {
        return this.connectionRow(orgName).getByRole('button', {name: `Connection options for ${orgName}`});
    }

    /** An item of the open connection options menu, e.g. 'Edit', 'Generate invitation code' or 'Delete'. */
    rowMenuItem(name: string): Locator {
        return this.container.page().getByRole('menu').getByRole('menuitem', {name});
    }
}
