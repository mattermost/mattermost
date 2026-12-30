// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import UserAttributesSync from './user_attributes_sync';

import {saveAndWaitForSettled, saveSettingButton} from '@/ui/components/system_console/base_components';

/**
 * System Console -> Authentication -> SAML 2.0
 */
export default class SamlSettings {
    readonly container: Locator;

    readonly guestAttributeInput: Locator;
    readonly userAttributesSync: UserAttributesSync;

    constructor(container: Locator) {
        this.container = container;

        this.guestAttributeInput = container.getByTestId('SamlSettings.GuestAttributeinput');
        this.userAttributesSync = new UserAttributesSync(container);
    }

    async goto() {
        await this.container.page().goto('/admin_console/authentication/saml');
    }

    /** Saves the page and waits for the save to finish. */
    async save() {
        await saveAndWaitForSettled(saveSettingButton(this.container));
    }
}
