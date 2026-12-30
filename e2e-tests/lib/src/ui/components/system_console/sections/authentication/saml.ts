// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * System Console -> Authentication -> SAML 2.0
 */
export default class SamlSettings {
    readonly container: Locator;

    readonly guestAttributeInput: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.guestAttributeInput = container.getByTestId('SamlSettings.GuestAttributeinput');
    }

    async goto() {
        await this.container.page().goto('/admin_console/authentication/saml');
    }
}
