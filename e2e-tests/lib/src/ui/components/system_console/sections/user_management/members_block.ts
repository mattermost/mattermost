// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {saveSettingButton} from '@/ui/components/system_console/base_components';
import ConfirmModal from '@/ui/components/confirm_modal';

/**
 * The members DataGrid block of a team or channel configuration page in the System Console.
 */
export default class MembersBlock {
    readonly container: Locator;
    readonly rows: Locator;
    readonly searchInput: Locator;
    readonly saveButton: Locator;
    readonly addMembersButton: Locator;
    readonly confirmModal: ConfirmModal;

    private readonly loading: Locator;
    private readonly addMembersModal: Locator;

    /**
     * @param container - the System Console content area
     * @param kind - whether the block is on a team or on a channel configuration page
     */
    constructor(container: Locator, kind: 'team' | 'channel') {
        const page = container.page();
        this.container = container.locator(kind === 'team' ? '#teamMembers' : '#channelMembers');
        this.rows = this.container.locator('.DataGrid_rows');
        this.searchInput = this.container.locator('.DataGrid_search input[type="text"]');
        this.saveButton = saveSettingButton(page);
        this.addMembersButton = page.locator(kind === 'team' ? '#addTeamMembers' : '#addChannelMembers');
        this.confirmModal = ConfirmModal.onPage(page);

        this.loading = this.container.locator('.DataGrid_loading');
        this.addMembersModal = page.locator(kind === 'team' ? '#addUsersToTeamModal' : '#addUsersToChannelModal');
    }

    async toBeVisible() {
        await this.container.scrollIntoViewIfNeeded();
        await expect(this.container).toBeVisible();
    }

    async searchFor(term: string) {
        await this.searchInput.scrollIntoViewIfNeeded();
        await this.searchInput.fill(term);
        await expect(this.loading).toHaveCount(0);
    }

    async removeOnlyVisibleUser() {
        await expect(this.loading).toHaveCount(0);
        await this.container.locator('.UserGrid_removeRow a').click();
    }

    async selectRole(username: string, roleName: string) {
        await this.container.locator(`#userGridRoleDropdown_${username}`).click();
        await this.container.page().locator('.Menu__content').getByText(roleName, {exact: true}).click();
    }

    /**
     * Adds users through the block's add members modal: each is searched for by email and picked from the suggestions
     * (Enter alone does nothing until the suggestions have loaded), then the modal is confirmed.
     */
    async addUsersThroughModal(users: Array<{email: string; username: string}>) {
        await this.addMembersButton.click();
        const modal = this.addMembersModal;
        await expect(modal).toBeVisible();
        const input = modal.getByRole('combobox');
        for (const user of users) {
            await input.fill(user.email);

            // (a suggestion shows the username only)
            await modal.locator('.more-modal__row').filter({hasText: user.username}).first().click();
        }
        await modal.getByRole('button', {name: 'Add', exact: true}).click();
        await expect(modal).toHaveCount(0);
    }

    async save() {
        await this.saveButton.click();
        await expect(this.container).toHaveCount(0);
    }
}
