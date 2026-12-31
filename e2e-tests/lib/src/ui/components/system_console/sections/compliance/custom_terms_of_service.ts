// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * System Console -> Compliance -> Custom Terms of Service
 */
export default class CustomTermsOfService {
    readonly container: Locator;

    readonly enableTrue: Locator;
    readonly textInput: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.enableTrue = container.getByTestId('SupportSettings.CustomTermsOfServiceEnabledtrue');
        this.textInput = container.getByTestId('SupportSettings.CustomTermsOfServiceTextinput');
    }

    async goto() {
        await this.container.page().goto('/admin_console/compliance/custom_terms_of_service');
    }

    /**
     * Opens the page, optionally enables the custom terms of service, and sets their text.
     * The caller saves the section.
     */
    async setTerms(text: string, {enable}: {enable: boolean}) {
        await this.goto();

        if (enable) {
            await this.enableTrue.check();
        }

        await this.textInput.fill(text);
    }
}
