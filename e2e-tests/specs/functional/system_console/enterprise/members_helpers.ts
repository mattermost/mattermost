// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';

/**
 * Wraps the members DataGrid block (`#teamMembers` or `#channelMembers`) of a team or channel
 * configuration page in the System Console.
 */
export class MembersBlock {
    readonly page: Page;
    readonly container;
    readonly rows;
    readonly searchInput;
    readonly saveButton;
    readonly confirmModalBody;

    constructor(page: Page, blockId: '#teamMembers' | '#channelMembers') {
        this.page = page;
        this.container = page.locator(blockId);
        this.rows = this.container.locator('.DataGrid_rows');
        this.searchInput = this.container.locator('.DataGrid_search input[type="text"]');
        this.saveButton = page.locator('#saveSetting');
        this.confirmModalBody = page.locator('#confirmModalBody');
    }

    async toBeVisible() {
        await this.container.scrollIntoViewIfNeeded();
        await expect(this.container).toBeVisible();
    }

    async searchFor(term: string) {
        await this.searchInput.scrollIntoViewIfNeeded();
        await this.searchInput.fill(term);
        await expect(this.container.locator('.DataGrid_loading')).toHaveCount(0);
    }

    async removeOnlyVisibleUser() {
        await expect(this.container.locator('.DataGrid_loading')).toHaveCount(0);
        await this.container.locator('.UserGrid_removeRow a').click();
    }

    async selectRole(username: string, roleName: string) {
        await this.container.locator(`#userGridRoleDropdown_${username}`).click();
        await this.page.locator('.Menu__content').getByText(roleName, {exact: true}).click();
    }

    /**
     * Adds users through the block's add members modal: each is searched for by email and picked from the suggestions
     * (Enter alone does nothing until the suggestions have loaded), then the modal is confirmed.
     */
    async addUsersThroughModal(
        modalId: '#addUsersToTeamModal' | '#addUsersToChannelModal',
        users: Array<{email: string; username: string}>,
    ) {
        const modal = this.page.locator(modalId);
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
