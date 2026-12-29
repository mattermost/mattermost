// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';
import type {
    AccessControlSettings,
    AdminConfig,
    AnnouncementSettings,
    ClusterSettings,
    ElasticsearchSettings,
    EmailSettings,
    ExperimentalSettings,
    ImageProxySettings,
    IntuneSettings,
    LdapSettings,
    LogSettings,
    Office365Settings,
    PasswordSettings,
    PrivacySettings,
    SamlSettings,
    ServiceSettings,
    SSOSettings,
    TeamSettings,
} from '@mattermost/types/config';

import {testConfig} from '@/test_config';

/** Live-reloadable on-prem overrides only — safe for patchConfig (no restart-required keys). */
export function getOnPremServerConfigPatch(): Partial<AdminConfig> {
    return onPremServerConfig() as Partial<AdminConfig>;
}

type TestAdminConfig = {
    AccessControlSettings: Partial<AccessControlSettings>;
    AnnouncementSettings: Partial<AnnouncementSettings>;
    ClusterSettings: Partial<ClusterSettings>;
    ElasticsearchSettings: Partial<ElasticsearchSettings>;
    EmailSettings: Partial<EmailSettings>;
    ExperimentalSettings: Partial<ExperimentalSettings>;
    ImageProxySettings: Partial<ImageProxySettings>;
    LogSettings: Partial<LogSettings>;
    PasswordSettings: Partial<PasswordSettings>;
    PrivacySettings: Partial<PrivacySettings>;
    ServiceSettings: Partial<ServiceSettings>;
    TeamSettings: Partial<TeamSettings>;
    GitLabSettings: Partial<SSOSettings>;
    GoogleSettings: Partial<SSOSettings>;
    IntuneSettings: Partial<IntuneSettings>;
    Office365Settings: Partial<Office365Settings>;
    OpenIdSettings: Partial<SSOSettings>;
    SamlSettings: Partial<SamlSettings>;
    LdapSettings: Partial<LdapSettings>;
};

// On-prem setting that is different from the default.
//
// Carries no PluginSettings: patchConfig replaces the PluginStates map wholesale, which would
// clobber the plugins a running spec enabled. Specs enable and disable plugins per id instead.
const onPremServerConfig = (): Partial<TestAdminConfig> => {
    return {
        AccessControlSettings: {
            EnableAttributeBasedAccessControl: true,
            EnableUserManagedAttributes: true,
        },
        AnnouncementSettings: {
            // An in-product notice opens a modal over the channel view and swallows clicks near it.
            AdminNoticesEnabled: false,
            UserNoticesEnabled: false,
        },
        ClusterSettings: {
            Enable: testConfig.haClusterEnabled,
            ClusterName: testConfig.haClusterName,
        },
        // Server defaults, listed so the Elasticsearch/OpenSearch specs don't leave search and autocomplete on the
        // engine for later specs: its channel autocomplete matches names only, not purposes like the database does.
        ElasticsearchSettings: {
            EnableIndexing: false,
            EnableSearching: false,
            EnableAutocomplete: false,
        },
        EmailSettings: {
            FeedbackName: 'Mattermost',
            PushNotificationServer: testConfig.pushNotificationServer,
            EnableSignUpWithEmail: true,
            EnableSignInWithEmail: true,
            EnableSignInWithUsername: true,
            RequireEmailVerification: false,
        },
        // Server default, listed so the image proxy specs don't leave it on: it rewrites file-server images to
        // the internal SiteURL, which the browser can't resolve.
        ImageProxySettings: {
            Enable: false,
        },
        LogSettings: {
            EnableDiagnostics: false,
        },
        PasswordSettings: {
            MinimumLength: 14,
            Lowercase: false,
            Number: false,
            Uppercase: false,
            Symbol: false,
            EnableForgotLink: true,
        },
        PrivacySettings: {
            // Server defaults, listed so specs that hide them don't leak that to later specs.
            ShowEmailAddress: true,
            ShowFullName: true,
            UseAnonymousURLs: false,
        },
        ServiceSettings: {
            // SiteURL is the server's own view of itself (e.g. for building plugin callback
            // URLs), so it must use an address the server can reach itself with. In `testcontainers` mode
            // testConfig.baseURL is a host-mapped port the server's own container can't reach;
            // internalBaseURL is the Docker network alias there, and the same as baseURL in
            // `external` mode — correct in both cases.
            SiteURL: testConfig.internalBaseURL,
            // Server defaults, listed so specs that disable them don't leak that to later specs.
            CollapsedThreads: CollapsedThreads.ALWAYS_ON,
            // Server default, listed so the mm_blocks override specs don't leave webhook posts authored as "webhook".
            EnablePostUsernameOverride: false,
            // Specs create and manage bot accounts; the server default (off) rejects createBot.
            EnableBotAccountCreation: true,
            // Server default, listed so the self-deleting messages specs don't leave a shorter burn-on-read timer.
            BurnOnReadDurationSeconds: 600,
            // Specs drive the classic textarea composer; rich text specs opt in per user.
            DefaultMessageEditor: 'markdown',
            EnableTutorial: true,
            EnableOnboardingFlow: false,
            EnableSecurityFixAlert: false,
            GiphySdkKey: 's0glxvzVg9azvPipKxcPLpXV0q1x1fVP',
            EnableMultifactorAuthentication: false,
            EnforceMultifactorAuthentication: false,
            MaximumLoginAttempts: 10,
            ExperimentalEnableAuthenticationTransfer: true,
            EnableEmailInvitations: false,
            MaximumPersonalAccessTokenLifetimeDays: 0,
        },
        TeamSettings: {
            EnableOpenServer: true,
            MaxUsersPerTeam: 2000,
            EnableUserCreation: true,
            RestrictCreationToDomains: '',
            // Server default, listed so the DM restriction specs don't leave DM search scoped to the current team.
            RestrictDirectMessage: 'any',
        },
        // Disabled by default; SSO specs enable them.
        GitLabSettings: {Enable: false},
        GoogleSettings: {Enable: false},
        IntuneSettings: {Enable: false},
        Office365Settings: {Enable: false},
        OpenIdSettings: {Enable: false},
        SamlSettings: {Enable: false, EnableSyncWithLdap: false},
        LdapSettings: {Enable: false},
    };
};
