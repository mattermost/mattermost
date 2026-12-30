// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import {saveSettingButton} from '@/ui/components/system_console/base_components';

/**
 * The "Manage User Settings" flow of the user configuration page: the confirmation dialog, and the
 * account Settings modal that then opens in admin mode for the user. The Reply notifications locators
 * are the ones of the Settings modal of any user.
 */
export default class ManageUserSettings {
    // User list and configuration page
    readonly userSearchInput: Locator;
    readonly firstEmailCell: Locator;
    readonly manageButton: Locator;

    // Confirmation dialog
    readonly confirmTitle: Locator;
    readonly cancelButton: Locator;
    readonly confirmButton: Locator;

    // Settings modal
    readonly settingsModalTitle: Locator;
    readonly adminModeBadge: Locator;
    readonly replyNotificationsHeading: Locator;
    readonly replyNotificationsNever: Locator;
    readonly replyNotificationsAny: Locator;
    readonly saveButton: Locator;

    private readonly page: Page;

    constructor(page: Page) {
        this.page = page;

        this.userSearchInput = page.locator('#input_searchTerm');
        this.firstEmailCell = page.locator('#systemUsersTable-cell-0_emailColumn');
        this.manageButton = page.locator('.manageUserSettingsBtn');
        this.confirmTitle = page.locator('#genericModalLabel');
        this.cancelButton = page.locator('#cancelModalButton');
        this.confirmButton = page.locator('#confirmModalButton');

        this.settingsModalTitle = page.locator('span#accountSettingsModalLabel');
        this.adminModeBadge = page.locator('.adminModeBadge');
        this.replyNotificationsHeading = page.getByRole('heading', {name: 'Reply notifications'});
        this.replyNotificationsNever = page.locator('#notificationCommentsNever');
        this.replyNotificationsAny = page.locator('#notificationCommentsAny');
        this.saveButton = saveSettingButton(page).last();
    }

    /** Finds the user in the Users list and opens their configuration page. */
    async openUserConfiguration(user: {id: string; email: string}) {
        await this.page.goto('/admin_console/user_management/users');
        await this.userSearchInput.fill(user.id);
        await expect(this.firstEmailCell).toHaveText(user.email);
        await this.firstEmailCell.click();
        await expect(this.page).toHaveURL(new RegExp(`user_management/user/${user.id}`));
    }
}
