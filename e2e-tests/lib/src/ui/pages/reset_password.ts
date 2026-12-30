// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import {expect} from '@playwright/test';

import {components} from '@/ui/components';

export default class ResetPasswordPage {
    readonly page: Page;

    readonly title;
    readonly subtitle;
    readonly emailInput;
    readonly resetButton;

    // The confirmation shown after the reset email was requested
    readonly emailSent;
    readonly emailSentTitle;
    readonly emailSentAddress;
    readonly emailSentCheckInbox;

    // The form behind the link of the reset email
    readonly newPasswordInput;
    readonly changePasswordButton;

    readonly header;
    readonly footer;

    constructor(page: Page) {
        this.page = page;

        this.title = page.getByRole('heading', {name: 'Password Reset'});
        this.subtitle = page.getByText('To reset your password, enter the email address you used to sign up');
        this.emailInput = page.locator('#passwordResetEmailInput');
        this.resetButton = page.locator('#passwordResetButton');

        this.emailSent = page.locator('#passwordResetEmailSent');
        this.emailSentTitle = this.emailSent.getByText(
            'If the account exists, a password reset email will be sent to:',
        );
        this.emailSentAddress = this.emailSent.locator('div b').first();
        this.emailSentCheckInbox = this.emailSent.getByText('Please check your inbox.');

        this.newPasswordInput = page.locator('#resetPasswordInput');
        this.changePasswordButton = page.locator('#resetPasswordButton');

        this.header = new components.MainHeader(page.getByTestId('signup-header'));
        this.footer = new components.Footer(page.locator('#footer_section'));
    }

    async toBeVisible() {
        await this.page.waitForLoadState('networkidle');
        await expect(this.title).toBeVisible();
        await expect(this.subtitle).toBeVisible();
        await expect(this.emailInput).toBeVisible();
        await expect(this.resetButton).toBeVisible();
    }

    async goto() {
        await this.page.goto('/reset_password');
    }

    /** Opens the link of the password reset email. */
    async gotoResetLink(resetLink: string) {
        await this.page.goto(resetLink);
    }

    async reset(email: string) {
        await this.emailInput.fill(email);
        await Promise.all([this.page.waitForNavigation(), this.resetButton.click()]);
    }
}
