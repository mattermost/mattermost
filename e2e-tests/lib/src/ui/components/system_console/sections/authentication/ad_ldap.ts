// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import UserAttributesSync from './user_attributes_sync';

import {saveSettingButton, saveErrorMessage} from '@/ui/components/system_console/base_components';

/**
 * System Console -> Authentication -> AD/LDAP
 */
export default class AdLdap {
    readonly container: Locator;

    readonly usernameAttribute: Locator;
    readonly loginIdAttribute: Locator;
    readonly testConnectionButton: Locator;
    readonly testConnectionSuccess: Locator;
    readonly saveButton: Locator;
    readonly errorMessage: Locator;
    readonly usernameAttributeRequiredError: Locator;
    readonly loginIdAttributeRequiredError: Locator;
    readonly additionalFiltersButton: Locator;
    readonly guestFilterInput: Locator;
    readonly userAttributesSync: UserAttributesSync;

    constructor(container: Locator) {
        this.container = container;

        this.usernameAttribute = container.getByRole('textbox', {name: 'Username Attribute:'});
        this.loginIdAttribute = container.getByTestId('LdapSettings.LoginIdAttributeinput');
        this.testConnectionButton = container.getByRole('button', {name: 'Test Connection'});
        this.testConnectionSuccess = container.getByText('Test Connection Successful');
        this.saveButton = saveSettingButton(container);
        this.errorMessage = saveErrorMessage(container);
        this.usernameAttributeRequiredError = container.getByText('AD/LDAP field "Username Attribute" is required.');
        this.loginIdAttributeRequiredError = container.getByText('AD/LDAP field "Login ID Attribute" is required.');
        this.additionalFiltersButton = container.getByTestId('LdapSettings.AdditionalFiltersbutton');
        this.guestFilterInput = container.getByTestId('LdapSettings.GuestFilterinput');
        this.userAttributesSync = new UserAttributesSync(container);
    }

    async toBeVisible() {
        await expect(this.testConnectionButton).toBeVisible();
    }

    /** Expands the additional filters, which include the guest filter. */
    async openAdditionalFilters() {
        await this.additionalFiltersButton.click();
    }

    async save() {
        await expect(this.saveButton).toBeEnabled();
        await this.saveButton.click();
    }

    /** Waits for the save to finish: the Save button is disabled again and the request has gone through. */
    async expectSaveComplete() {
        await expect(this.saveButton).toBeDisabled();
        await this.container.page().waitForLoadState('networkidle');
    }
}
