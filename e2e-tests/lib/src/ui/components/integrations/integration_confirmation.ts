// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The "Setup Successful" confirmation page shown after an integration is created
 * (`components/integrations/confirm_integration/confirm_integration.tsx`).
 */
export default class IntegrationConfirmation {
    readonly container: Locator;

    readonly title: Locator;
    readonly successMessage: Locator;
    readonly tokenLabel: Locator;
    readonly copyText: Locator;
    readonly doneButton: Locator;
    readonly credentials: Locator;

    private readonly page: Page;

    constructor(page: Page) {
        this.page = page;
        this.container = page.locator('div.backstage-form');

        this.title = page.locator('#formTitle');
        this.successMessage = page.getByText('Setup Successful');
        this.tokenLabel = page.getByText('Token', {exact: true});
        this.copyText = page.getByTestId('copyText');
        this.doneButton = page.locator('#doneButton');
        // The client id and secret of an OAuth 2.0 application are the `code` elements of its credential rows
        this.credentials = page.locator('p', {hasText: 'Client ID'}).locator('code');
    }

    /** Any text on the confirmation page, e.g. the incoming webhook URL. */
    text(text: string, exact = false): Locator {
        return this.page.getByText(text, {exact});
    }

    /** The "Back to <site name>" link. */
    backLink(siteName: string): Locator {
        return this.page.getByText(`Back to ${siteName}`);
    }

    async toBeVisible() {
        await expect(this.successMessage).toBeVisible();
    }

    /** Verifies the page shows the token with its copy icon. */
    async toShowToken() {
        await expect(this.successMessage).toBeVisible();
        await expect(this.tokenLabel).toBeVisible();
    }

    async done() {
        await this.doneButton.click();
    }
}
