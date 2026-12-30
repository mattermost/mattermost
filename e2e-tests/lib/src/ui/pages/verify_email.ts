// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

export default class VerifyEmailPage {
    readonly page: Page;
    readonly title: Locator;
    readonly message: Locator;
    readonly resendButton: Locator;
    readonly sentConfirmation: Locator;

    constructor(page: Page) {
        this.page = page;
        this.title = page.getByText('You’re almost done!');
        this.message = page.getByText('Please verify your email address. Check your inbox for an email.');
        this.resendButton = page.getByRole('button', {name: 'Resend Email'});
        this.sentConfirmation = page.getByText('Verification email sent');
    }

    /**
     * Opens the verification link taken from the welcome email.
     */
    async gotoVerificationLink(link: string) {
        await this.page.goto(link);
    }

    async toBeVisible() {
        await expect(this.title).toBeVisible();
        await expect(this.message).toBeVisible();
    }
}
