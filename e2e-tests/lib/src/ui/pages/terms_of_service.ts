// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

/**
 * The page that asks a user to accept the custom terms of service before they can use the app.
 */
export default class TermsOfServicePage {
    readonly page: Page;

    readonly terms: Locator;
    readonly agreeButton: Locator;

    constructor(page: Page) {
        this.page = page;

        this.terms = page.getByTestId('termsOfService');
        this.agreeButton = page.getByRole('button', {name: 'I Agree'});
    }

    async agree() {
        await this.agreeButton.click();
    }
}
