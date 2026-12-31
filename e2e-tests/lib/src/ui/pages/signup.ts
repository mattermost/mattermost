// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import {expect} from '@playwright/test';

import {duration, wait} from '@/util';
import {testConfig} from '@/test_config';
import {components} from '@/ui/components';

export default class SignupPage {
    readonly page: Page;

    readonly title;
    readonly subtitle;
    readonly bodyCard;
    readonly emailInput;
    readonly usernameInput;
    readonly passwordInput;
    readonly passwordToggleButton;
    readonly termsAndPrivacyCheckBox;
    readonly termsAndPrivacyAcceptableUsePolicyLink;
    readonly termsAndPrivacyPrivacyPolicyLink;
    readonly createAccountButton;
    readonly loginLink;
    readonly emailError;
    readonly invalidSignupLinkError;
    readonly emailAlreadyExistsError;
    readonly usernameError;
    readonly passwordError;
    readonly passwordLengthError;
    readonly passwordComplexityError;
    readonly domainRestrictionError;
    readonly noSignInMethods;
    readonly createAccountWithFollowing;
    readonly gitlabButton;
    readonly emailAddressLabel;
    readonly choosePasswordPlaceholder;
    readonly adminChosenUsernameMessage;
    readonly adLdapCredentialsLabel;
    readonly presetName;
    readonly backButton;
    readonly backButtonIcon;
    readonly logoLink;
    readonly bodyCardTitle;
    readonly bodyMessageTitle;
    readonly alternateLinkMessage;
    readonly alternateLink;
    readonly usernameHint;
    readonly passwordHint;
    readonly termsAgreementText;

    readonly header;
    readonly footer;

    constructor(page: Page) {
        this.page = page;

        this.title = page.getByRole('heading', {name: 'Let’s get started'});
        this.subtitle = page.getByText('Create your Mattermost account to start collaborating with your team');
        this.bodyCard = page.getByTestId('signup-body-card');
        this.loginLink = page.getByText('Log in');
        this.emailInput = page.locator('#input_email');
        this.usernameInput = page.locator('#input_name');
        this.passwordInput = page.locator('#input_password-input');
        this.passwordToggleButton = page.locator('#password_toggle');
        this.createAccountButton = page.getByRole('button', {name: 'Create account'});
        this.emailError = page.getByText('Please enter a valid email address');
        this.invalidSignupLinkError = page.getByText('The signup link does not appear to be valid.');
        this.emailAlreadyExistsError = page.getByText('An account with that email already exists.');
        this.usernameError = page.getByText(
            'Usernames have to begin with a lowercase letter and be 3-22 characters long. You can use lowercase letters, numbers, periods, dashes, and underscores.',
        );
        this.passwordError = page.getByText(/Must be \d+-72 characters long\./);
        this.passwordLengthError = page.getByText(/Your password must be \d+-72 characters long\.$/);
        this.passwordComplexityError = page.getByText(
            /Your password must be \d+-72 characters long and include both lowercase and uppercase letters, numbers, and special characters\./,
        );
        this.domainRestrictionError = page.getByText(
            'The email you provided does not belong to an accepted domain. Please contact your administrator or sign up with a different email.',
        );
        this.noSignInMethods = page.getByText('This server doesn’t have any sign-in methods enabled');
        this.createAccountWithFollowing = page.getByText('Create your account with one of the following:');
        this.gitlabButton = page.getByRole('link', {name: 'GitLab'});
        this.emailAddressLabel = page.getByText('Email address');
        this.choosePasswordPlaceholder = page.getByPlaceholder('Choose a Password');
        this.adminChosenUsernameMessage = page.getByText('Your username was chosen by your admin.');
        this.adLdapCredentialsLabel = page.getByText('AD/LDAP Credentials');
        this.presetName = page.getByTestId('signup-body-card-preset-name');
        this.backButton = page.getByTestId('back_button');
        this.backButtonIcon = page.locator('#back_button_icon');
        this.logoLink = page.locator('.header-logo-link');
        this.bodyCardTitle = page.locator('.signup-body-card-title');
        this.bodyMessageTitle = page.locator('.signup-body-message-title');
        this.alternateLinkMessage = page.locator('.alternate-link__message');
        this.alternateLink = page.locator('.alternate-link__link');
        this.usernameHint = page.getByText('You can use lowercase letters, numbers, periods, dashes, and underscores.');
        this.passwordHint = page.getByText(/Your password must be \d+-72 characters long\./);
        this.termsAgreementText = page.getByText(/I agree to the/i);

        const signupBodyCard = page.getByTestId('signup-body-card');
        this.termsAndPrivacyCheckBox = signupBodyCard.getByRole('checkbox', {
            name: 'Terms and privacy policy checkbox',
        });
        this.termsAndPrivacyAcceptableUsePolicyLink = signupBodyCard.getByText('Acceptable Use Policy');
        this.termsAndPrivacyPrivacyPolicyLink = signupBodyCard.getByText('Privacy Policy');

        this.header = new components.MainHeader(page.getByTestId('hfroute-header'));
        this.footer = new components.Footer(page.getByTestId('hfroute-footer'));
    }

    /** The error shown after signing up through an invite link with an email outside the team's allowed domains. */
    invitedDomainRestrictionError(domain: string) {
        return this.page.getByText(
            `The following email addresses do not belong to an accepted domain: ${domain}. Please contact your System Administrator for details.`,
        );
    }

    async toBeVisible() {
        await this.page.waitForLoadState('networkidle');
        await this.page.waitForLoadState('domcontentloaded');
        await wait(duration.half_sec);
        await expect(this.title).toBeVisible();
        await expect(this.emailInput).toBeVisible();
        await expect(this.usernameInput).toBeVisible();
        await expect(this.passwordInput).toBeVisible();
    }

    /** Drops the cookies of the browser context, ending any session in it. */
    async clearCookies() {
        await this.page.context().clearCookies();
    }

    async goto(url = '/signup_user_complete') {
        await this.page.goto(url);
    }

    /**
     * Verifies the address bar has no `undefined` in it, as when the team name of an invite link got lost.
     */
    async expectUrlWithoutUndefined() {
        expect(this.page.url()).not.toContain('undefined');
    }

    async create(user: {email: string; username: string; password: string}, waitForRedirect = true) {
        await this.emailInput.fill(user.email);
        await this.usernameInput.fill(user.username);
        await this.passwordInput.fill(user.password);
        await this.termsAndPrivacyCheckBox.check();
        await this.createAccountButton.click();

        if (waitForRedirect) {
            await this.page.waitForNavigation();
        }
    }

    async createInvitedUser(password: string) {
        await this.passwordInput.fill(password);
        await this.termsAndPrivacyCheckBox.check();
        await this.createAccountButton.click();
        await this.page.waitForURL((url) => !url.pathname.startsWith(testConfig.withSubpath('/signup_user_complete')));
    }
}
