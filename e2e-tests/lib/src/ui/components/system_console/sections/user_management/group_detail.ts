// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import MultiSelectDialog from './multi_select_dialog';

import {saveSettingButton} from '@/ui/components/system_console/base_components';
import ConfirmModal from '@/ui/components/confirm_modal';
import Switch from '@/ui/components/switch';

/**
 * System Console -> User Management -> Groups -> Group Configuration (the linked teams and channels of an AD/LDAP group)
 */
export default class GroupDetail {
    readonly container: Locator;

    readonly header: Locator;
    readonly ldapGroupsHeading: Locator;
    readonly noTeamsOrChannels: Locator;
    readonly errorMessage: Locator;
    readonly syncableRows: Locator;
    readonly discardChangesModal: Locator;
    readonly saveButton: Locator;
    readonly confirmModal: ConfirmModal;
    /** The add team or channel dialog (a searchable multi select list). */
    readonly addDialogList: MultiSelectDialog;

    readonly profileSection: Locator;
    readonly usersSection: Locator;
    readonly teamsAndChannelsSection: Locator;
    readonly teamsAndChannelsContent: Locator;
    readonly teamsAndChannelsLoading: Locator;
    readonly membershipTable: Locator;
    readonly allowReferenceSwitch: Switch;
    readonly mentionNameInput: Locator;

    private readonly syncablesBody: Locator;
    private readonly sidebarSections: Locator;
    private readonly addTeamOrChannelButton: Locator;
    private readonly addMenu: Locator;

    constructor(container: Locator) {
        this.container = container;
        const page = container.page();

        this.header = container.locator('.admin-console__header');
        this.ldapGroupsHeading = page.getByText('AD/LDAP Groups').first();
        this.noTeamsOrChannels = page.getByText('No teams or channels specified yet');
        this.errorMessage = page.locator('.error-message');
        this.syncableRows = page.locator('.group-teams-and-channels-row');
        this.discardChangesModal = page.locator('.discard-changes-modal');
        this.saveButton = saveSettingButton(page);
        this.confirmModal = ConfirmModal.onPage(page);
        this.addDialogList = new MultiSelectDialog(page);

        this.profileSection = container.locator('#group_profile');
        this.usersSection = container.locator('#group_users');
        this.teamsAndChannelsSection = container.locator('#group_teams_and_channels');
        this.teamsAndChannelsContent = container.locator('#group_teams_and_channels .group-teams-and-channels');
        this.teamsAndChannelsLoading = container.locator('.group-teams-and-channels-loading');
        this.membershipTable = container.locator('#team_and_channel_membership_table');
        this.allowReferenceSwitch = new Switch(container, 'allowReferenceSwitch-button');
        this.mentionNameInput = container.locator('#groupMention').getByRole('textbox');

        this.syncablesBody = page.locator('.group-teams-and-channels--body');
        this.sidebarSections = page.locator('.sidebar-section');
        this.addTeamOrChannelButton = page.locator('#add_team_or_channel');
        this.addMenu = page.locator('.dropdown-menu');
    }

    /** Opens the group configuration page of a linked group. */
    async goto(groupId: string) {
        await this.container.page().goto(`/admin_console/user_management/groups/${groupId}`);
    }

    /** Opens a group URL that does not exist, which falls back to the AD/LDAP groups listing. */
    async gotoInvalid() {
        await this.container.page().goto('/admin_console/user_management/groups/invalid');
    }

    /** The name of a linked team or channel, found by its text. */
    syncableName(name: string): Locator {
        return this.syncablesBody.getByText(name, {exact: true});
    }

    /** The current role of a linked team or channel. */
    currentRole(name: string): Locator {
        return this.container.page().getByTestId(`${name}_current_role`);
    }

    /** Navigates away from the page by clicking the first sidebar section. */
    async clickAway() {
        await this.sidebarSections.first().click();
    }

    /** Dismisses the discard changes warning, staying on the page. */
    async cancelNavigatingAway() {
        await this.confirmModal.cancelButton.click();
    }

    async save() {
        await this.saveButton.click();
        await expect(this.saveButton).toBeDisabled();
    }

    /** Removes a linked team or channel and confirms. */
    async remove(name: string) {
        await this.container.page().getByTestId(`${name}_groupsyncable_remove`).click();
        await this.confirmModal.confirmButton.click();
    }

    async changeRole(name: string, newRole: string) {
        await this.currentRole(name).click();
        await this.container.page().locator('.Menu__content').getByText(newRole, {exact: true}).click();
    }

    /** Opens the add team or channel dialog. */
    async openAddDialog(type: 'team' | 'channel') {
        await this.addTeamOrChannelButton.click();
        await this.addMenu.locator(`#add_${type}`).click();
    }

    /** The add team or channel dialog. */
    addDialog(type: 'team' | 'channel'): Locator {
        return this.container.page().locator(`.${type}-selector-modal`);
    }

    /** Types into the search box of the add dialog. */
    async searchInAddDialog(term: string) {
        await this.addDialogList.search(term);
    }

    /** Adds the first listed team or channel through the add dialog and returns its name. */
    async addFirstSyncable(type: 'team' | 'channel'): Promise<string> {
        await this.openAddDialog(type);
        await expect(this.addDialog(type)).toBeVisible();

        const firstRow = this.addDialogList.rows.first();
        const name = (await firstRow.locator(type === 'channel' ? '.channel-name' : '.title').innerText()).trim();
        await firstRow.click();
        await this.addDialogList.saveButton.click();

        // The dialog's own Save button shares the test id of the page's, so wait for it to go before saving the page
        await expect(this.addDialog(type)).not.toBeVisible();
        return name;
    }

    /** The text of a member of the group, e.g. their email. */
    member(text: string): Locator {
        return this.container.getByText(text);
    }

    /** The first role option of the opened role menu, found in the table cell of the given role button. */
    roleOption(name: string): Locator {
        return this.container
            .page()
            .getByRole('cell')
            .filter({has: this.currentRole(name)})
            .getByRole('menuitem')
            .getByRole('button');
    }

    /** The remove link of a linked team or channel (it asks for confirmation when clicked). */
    removeSyncableLink(name: string): Locator {
        return this.container.page().getByTestId(`${name}_groupsyncable_remove`);
    }

    /** Opens the add dialog, searches the team or channel by its exact name, picks it and confirms. */
    async addSyncable(type: 'team' | 'channel', name: string) {
        await this.openAddDialog(type);
        await this.addDialogList.addItem(name);
    }
}
