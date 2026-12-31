// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import UserDetail from '../user_detail';

import {ColumnToggleMenu, DateRangeMenu, FilterMenu, FilterPopover} from './menus';
import {ManageRolesModal, ResetPasswordModal, RevokeAllSessionsModal, UpdateEmailModal} from './modals';
import {UsersTable, waitForUsersReportResponse} from './users_table';

import GenericConfirmModal from '@/ui/components/channels/generic_confirm_modal';
import ConfirmModal from '@/ui/components/confirm_modal';

// Re-export sub-components for external use
export {ColumnToggleMenu, DateRangeMenu, FilterMenu, FilterPopover} from './menus';
export {ManageRolesModal, ResetPasswordModal, RevokeAllSessionsModal, UpdateEmailModal} from './modals';
export {UserActionMenu} from './user_action_menu';
export {UserRow, UsersTable} from './users_table';

/**
 * System Console -> User Management -> Users
 */
export default class Users {
    readonly container: Locator;
    private readonly page;

    // User Detail page (accessed by clicking on a user row)
    readonly userDetail: UserDetail;

    // Modals (opened from user actions)
    readonly confirmModal: ConfirmModal;
    readonly exportModal: GenericConfirmModal;
    readonly exportInProgressTitle: Locator;
    readonly manageRolesModal: ManageRolesModal;
    readonly resetPasswordModal: ResetPasswordModal;
    readonly revokeAllSessionsModal: RevokeAllSessionsModal;
    readonly updateEmailModal: UpdateEmailModal;

    // Header
    readonly header: Locator;
    readonly revokeAllSessionsButton: Locator;

    // Filters section
    readonly searchInput: Locator;
    readonly filtersButton: Locator;
    readonly columnToggleMenuButton: Locator;
    readonly dateRangeSelectorMenuButton: Locator;
    readonly exportButton: Locator;

    // Loading indicator
    readonly loadingSpinner: Locator;

    // Empty state and result count of the list table
    readonly emptyRows: Locator;
    readonly resultCount: Locator;

    // Table
    readonly usersTable: UsersTable;

    // Menus and Popovers (populated from page-level locators)
    readonly columnToggleMenu: ColumnToggleMenu;
    readonly filterPopover: FilterPopover;
    readonly roleFilterMenu: FilterMenu;
    readonly statusFilterMenu: FilterMenu;
    readonly dateRangeMenu: DateRangeMenu;

    // Pagination
    readonly paginationInfo: Locator;
    readonly previousPageButton: Locator;
    readonly nextPageButton: Locator;
    readonly rowsPerPageSelector: Locator;

    constructor(container: Locator) {
        this.container = container;
        this.page = container.page();

        this.userDetail = new UserDetail(container);

        // Modals
        this.confirmModal = ConfirmModal.onPage(this.page);
        this.exportModal = new GenericConfirmModal(
            this.page.getByRole('dialog', {name: 'Export user data'}),
            'Export data',
        );
        this.exportInProgressTitle = this.page.getByText('Export is in progress');
        this.manageRolesModal = new ManageRolesModal(this.page.locator('#manageRolesModal'));
        this.resetPasswordModal = new ResetPasswordModal(this.page.locator('#resetPasswordModal'));
        this.revokeAllSessionsModal = new RevokeAllSessionsModal(this.page.locator('#confirmModal'));
        this.updateEmailModal = new UpdateEmailModal(this.page.locator('#resetEmailModal'));

        // The title reads "<site name> Users", so match on its id rather than the text.
        this.header = container.locator('#systemUsersTable-headerId');
        this.revokeAllSessionsButton = container.getByRole('button', {name: 'Revoke All Sessions'});

        this.searchInput = container.getByRole('textbox', {name: 'Search users'});
        this.filtersButton = container.getByRole('button', {name: /Filters/});
        this.columnToggleMenuButton = container.locator('#systemUsersColumnTogglerMenuButton');
        this.dateRangeSelectorMenuButton = container.locator('#systemUsersDateRangeSelectorMenuButton');
        this.exportButton = container.getByText('Export');

        this.loadingSpinner = container.getByText('Loading');

        this.emptyRows = container.locator('.noRows');
        this.resultCount = container.locator('.adminConsoleListTabletOptionalHead > span');

        this.usersTable = new UsersTable(container.locator('#systemUsersTable'));

        this.columnToggleMenu = new ColumnToggleMenu(this.page.locator('#systemUsersColumnTogglerMenu'));
        this.filterPopover = new FilterPopover(this.page.locator('#systemUsersFilterPopover'));
        this.roleFilterMenu = new FilterMenu(this.page.getByTestId('dropdownMenu').first());
        this.statusFilterMenu = new FilterMenu(this.page.getByTestId('dropdownMenu').first());
        this.dateRangeMenu = new DateRangeMenu(this.page.locator('#systemUsersDateRangeSelectorMenu'));

        const footer = container.getByTestId('listTableFoot');
        this.paginationInfo = footer.getByTestId('listTableFoot-paginationInfo');
        this.previousPageButton = footer.getByRole('button', {name: 'Previous page'});
        this.nextPageButton = footer.getByRole('button', {name: 'Next page'});
        this.rowsPerPageSelector = footer.getByTestId('listTableFoot-pageSize').getByRole('combobox');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
        await expect(this.header).toBeVisible();
    }

    /**
     * Wait for loading to complete
     */
    async isLoadingComplete() {
        await expect(this.loadingSpinner).toHaveCount(0);
    }

    /**
     * Search for users by typing in the search input
     */
    /** A piece of text shown anywhere in the users list, e.g. an email address. */
    getText(text: string) {
        return this.container.getByText(text);
    }

    async searchUsers(searchTerm: string) {
        // Filling the value the box already holds fires no new request, so there is nothing to wait for
        if ((await this.searchInput.inputValue()) === searchTerm) {
            await expect(this.usersTable.getColumnHeader('User details')).toBeEnabled();
            return;
        }

        const responsePromise = waitForUsersReportResponse(this.page, searchTerm);
        await this.searchInput.fill(searchTerm);
        // SystemUsersSearch debounces dispatch by 500ms before fetching.
        await responsePromise;
        await expect(this.usersTable.getColumnHeader('User details')).toBeEnabled();
    }

    async openUserActions(searchTerm: string) {
        await this.searchUsers(searchTerm);
        const row = await this.usersTable.getRowByUsername(searchTerm);
        return row.openActionMenu();
    }

    /**
     * Clear the search input
     */
    async clearSearch() {
        await this.searchInput.clear();
    }

    /**
     * Get the current filter count from the Filters button
     */
    async getFilterCount(): Promise<number> {
        const buttonText = await this.filtersButton.textContent();
        const match = buttonText?.match(/Filters \((\d+)\)/);
        return match ? parseInt(match[1], 10) : 0;
    }

    /**
     * Open the column toggle menu
     */
    async openColumnToggleMenu(): Promise<ColumnToggleMenu> {
        await expect(this.columnToggleMenuButton).toBeVisible();
        await this.columnToggleMenuButton.click();
        await this.columnToggleMenu.toBeVisible();
        return this.columnToggleMenu;
    }

    /**
     * Open the filter popover
     */
    async openFilterPopover(): Promise<FilterPopover> {
        await expect(this.filtersButton).toBeVisible();
        await this.filtersButton.click();
        await this.filterPopover.toBeVisible();
        return this.filterPopover;
    }

    /**
     * Open the date range selector menu
     */
    async openDateRangeSelectorMenu(): Promise<DateRangeMenu> {
        await expect(this.dateRangeSelectorMenuButton).toBeVisible();
        await this.dateRangeSelectorMenuButton.click();
        await this.dateRangeMenu.toBeVisible();
        return this.dateRangeMenu;
    }

    /**
     * Click the Export button
     */
    async clickExport() {
        await this.exportButton.click();
    }

    /**
     * Click Revoke All Sessions button
     */
    async clickRevokeAllSessions() {
        await this.revokeAllSessionsButton.click();
    }

    /**
     * Go to next page
     */
    async goToNextPage() {
        await this.nextPageButton.click();
    }

    /**
     * Go to previous page
     */
    async goToPreviousPage() {
        await this.previousPageButton.click();
    }

    /**
     * Get the pagination info text (e.g., "Showing 1 - 10 of 212 users")
     */
    async getPaginationInfo(): Promise<string> {
        return (await this.paginationInfo.textContent()) ?? '';
    }

    /**
     * Get the total user count from pagination info
     */
    async getTotalUserCount(): Promise<number> {
        const text = await this.getPaginationInfo();
        const match = text.match(/of (\d+) users/);
        return match ? parseInt(match[1], 10) : 0;
    }
}
