// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import ChannelsPage from './channels';
import CustomEmojiPage from './custom_emoji';
import KeycloakLoginPage from './keycloak_login';
import LandingLoginPage from './landing_login';
import LoginPage from './login';
import RecapsPage from './recaps';
import ResetPasswordPage from './reset_password';
import SignupPage from './signup';
import SelectTeamPage from './select_team';
import VerifyEmailPage from './verify_email';
import MfaSetupPage from './mfa_setup';
import EmailToOAuthPage from './email_to_oauth';
import OAuthToEmailPage from './oauth_to_email';
import EmailToLdapPage from './email_to_ldap';
import LdapToEmailPage from './ldap_to_email';
import SystemConsolePage from './system_console';
import TermsOfServicePage from './terms_of_service';
import ScheduledPostsPage from './scheduled_posts';
import DraftsPage from './drafts';
import ErrorPage from './error';
import ThreadsPage from './threads';
import ContentReviewPage from './content_review_dm';
import IntegrationsPage from './integrations';
import MatterpollPlugin from './third_party/matterpoll';
import WebhookSidecarPage from './third_party/webhook_sidecar';

const pages = {
    ChannelsPage,
    CustomEmojiPage,
    KeycloakLoginPage,
    LandingLoginPage,
    LoginPage,
    RecapsPage,
    ResetPasswordPage,
    SignupPage,
    SelectTeamPage,
    VerifyEmailPage,
    MfaSetupPage,
    EmailToOAuthPage,
    OAuthToEmailPage,
    EmailToLdapPage,
    LdapToEmailPage,
    ScheduledPostsPage,
    ContentReviewPage,
    IntegrationsPage,
    MatterpollPlugin,
    WebhookSidecarPage,
    SystemConsolePage,
    TermsOfServicePage,
    DraftsPage,
    ErrorPage,
    ThreadsPage,
};

export {
    pages,
    ChannelsPage,
    CustomEmojiPage,
    ContentReviewPage,
    IntegrationsPage,
    MatterpollPlugin,
    WebhookSidecarPage,
    DraftsPage,
    ErrorPage,
    ThreadsPage,
    KeycloakLoginPage,
    LandingLoginPage,
    LoginPage,
    RecapsPage,
    ResetPasswordPage,
    SignupPage,
    SelectTeamPage,
    VerifyEmailPage,
    MfaSetupPage,
    EmailToOAuthPage,
    OAuthToEmailPage,
    EmailToLdapPage,
    LdapToEmailPage,
    ScheduledPostsPage,
    SystemConsolePage,
    TermsOfServicePage,
};
