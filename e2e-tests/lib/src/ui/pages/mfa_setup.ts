// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import {expect} from '@playwright/test';

export default class MfaSetupPage {
    readonly page: Page;
    readonly title: ReturnType<Page['getByText']>;
    readonly secretText: ReturnType<Page['getByText']>;
    readonly codeInput: ReturnType<Page['getByPlaceholder']>;
    readonly saveButton: ReturnType<Page['getByRole']>;
    readonly okayButton: ReturnType<Page['getByRole']>;

    constructor(page: Page) {
        this.page = page;
        this.title = page.getByText('Multi-factor Authentication Setup', {exact: true});
        this.secretText = page.getByText(/^Secret: /);
        this.codeInput = page.getByPlaceholder('MFA Code');
        this.saveButton = page.getByRole('button', {name: 'Save'});
        this.okayButton = page.getByRole('button', {name: 'Okay'});
    }

    /** The manual-entry secret shown beside the QR code. */
    async getSecret() {
        const secretText = await this.secretText.textContent();
        return secretText!.replace('Secret:', '').trim();
    }

    /**
     * Confirms the setup with a code made from the secret the page shows, and dismisses the confirmation. The server can
     * refuse a code ("Invalid MFA token") when its time step ends first, so the secret is read again and a new code is
     * sent until one is accepted. Returns the secret and the code that was accepted.
     */
    async completeSetup(generateCode: (secret: string) => string) {
        let secret = '';
        let code = '';
        await expect(async () => {
            secret = await this.getSecret();
            code = generateCode(secret);
            await this.codeInput.fill(code);
            await this.saveButton.click();
            await expect(this.okayButton).toBeVisible({timeout: 5000});
        }).toPass({timeout: 40000});
        await this.okayButton.click();
        return {secret, code};
    }

    async toBeVisible() {
        await expect(this.title).toBeVisible();
    }

    async toBeHidden() {
        await expect(this.title).toBeHidden();
    }
}
