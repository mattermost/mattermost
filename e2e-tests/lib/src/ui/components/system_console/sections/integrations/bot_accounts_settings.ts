// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * System Console -> Integrations -> Bot Accounts
 */
export default class BotAccountsSettings {
    readonly container: Locator;

    readonly enableCreationTrue: Locator;
    readonly enableCreationFalse: Locator;

    constructor(container: Locator) {
        this.container = container;

        // The radio ids are the setting key followed by the option value
        this.enableCreationTrue = container.getByTestId('ServiceSettings.EnableBotAccountCreationtrue');
        this.enableCreationFalse = container.getByTestId('ServiceSettings.EnableBotAccountCreationfalse');
    }

    async toBeVisible() {
        await expect(this.enableCreationTrue).toBeVisible();
    }

    /** Chooses "false" for Enable Bot Account Creation (the caller saves the section). */
    async disableCreation() {
        await this.enableCreationFalse.click();
    }
}
