// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * System Console -> Authentication -> Guest Access
 */
export default class GuestAccess {
    readonly container: Locator;

    readonly enableField: Locator;
    readonly enableLabel: Locator;
    readonly enableHelpText: Locator;
    readonly enableTrue: Locator;
    readonly enableFalse: Locator;

    readonly domainsLabel: Locator;
    readonly domainsHelpText: Locator;

    readonly mfaLabel: Locator;
    readonly mfaHelpText: Locator;

    readonly errorMessage: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.enableField = container.getByTestId('GuestAccountsSettings.Enable');
        this.enableLabel = this.enableField.locator('.control-label');
        this.enableHelpText = container.getByTestId('GuestAccountsSettings.Enablehelp-text');
        this.enableTrue = container.getByTestId('GuestAccountsSettings.Enabletrue');
        this.enableFalse = container.getByTestId('GuestAccountsSettings.Enablefalse');

        this.domainsLabel = container
            .getByTestId('GuestAccountsSettings.RestrictCreationToDomains')
            .locator('.control-label');
        this.domainsHelpText = container.getByTestId('GuestAccountsSettings.RestrictCreationToDomainshelp-text');

        this.mfaLabel = container
            .getByTestId('GuestAccountsSettings.EnforceMultifactorAuthentication')
            .locator('.control-label');
        this.mfaHelpText = container.getByTestId('GuestAccountsSettings.EnforceMultifactorAuthenticationhelp-text');

        this.errorMessage = container.locator('.error-message');
    }

    async toBeVisible() {
        await expect(this.enableField).toBeVisible();
    }

    /** Selects the Enable Guest Access option. */
    async setEnabled(enable: boolean) {
        await (enable ? this.enableTrue : this.enableFalse).check();
    }
}
