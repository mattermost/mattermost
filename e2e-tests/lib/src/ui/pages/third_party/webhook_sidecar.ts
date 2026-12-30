// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import {testConfig} from '@/test_config';

/**
 * The pages of the webhook test server sidecar (`PW_WEBHOOK_BASE_URL`), which plays the part of a third-party
 * OAuth 2.0 client. Its text is the sidecar's own, not the Mattermost webapp's.
 */
export default class WebhookSidecarPage {
    readonly page: Page;

    readonly allowButton: Locator;
    readonly okMessage: Locator;
    readonly invalidCredentialsMessage: Locator;

    constructor(page: Page) {
        this.page = page;

        // The Allow button belongs to Mattermost's OAuth authorization page the sidecar redirects to
        this.allowButton = page.getByRole('button', {name: 'Allow'});
        // The sidecar's `/complete_oauth` page answers "OK" once the code exchange succeeded
        this.okMessage = page.getByText('OK', {exact: true});
        this.invalidCredentialsMessage = page.getByText('Invalid client credentials.');
    }

    /**
     * Starts the OAuth handshake from the sidecar and allows the application on Mattermost's authorization page.
     * The sidecar redirects to the authorize URL on the server's internal (container network) address, which the
     * browser cannot resolve in CI, so it is rewritten to the address the browser uses.
     */
    async startOAuthHandshake() {
        const response = await this.page.request.get(`${testConfig.webhookBaseUrl}/start_oauth`, {maxRedirects: 0});
        const location = response.headers().location;
        expect(location).toBeTruthy();
        await this.page.goto(location.replace(testConfig.internalBaseURL, testConfig.baseURL));
        await this.allowButton.click();
    }
}
