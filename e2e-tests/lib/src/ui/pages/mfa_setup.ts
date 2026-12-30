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

    /** Confirms the setup with a code and dismisses the confirmation. */
    async confirmWithCode(code: string) {
        await this.codeInput.fill(code);
        await this.saveButton.click();
        await this.okayButton.click();
    }

    async toBeVisible() {
        await expect(this.title).toBeVisible();
    }

    async toBeHidden() {
        await expect(this.title).toBeHidden();
    }
}
