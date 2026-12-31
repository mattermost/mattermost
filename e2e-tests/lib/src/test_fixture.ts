// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Browser, Page} from '@playwright/test';
import {test as base} from '@playwright/test';
import type {AxeResults} from 'axe-core';
import {AxeBuilder} from '@axe-core/playwright';

import {TestBrowser, patchGotoToUseBaseUrl} from './browser_context';
import {isUpgradePathProjectSelected} from './upgrade_env';
import {readGlobalSetupFailure} from './global_setup_failure';
import {
    ensureLicense,
    ensurePluginsLoaded,
    removeLicense,
    restoreLicense,
    restoreLicenseIfRemoved,
    ensureServerDeployment,
    shouldHaveCallsEnabled,
    shouldHaveFeatureFlag,
    shouldRunInLinux,
    requireUnlicensedServer,
    skipIfNoLicense,
} from './flag';
import {getBlobFromAsset, getFileFromAsset} from './file';
import {
    configureAIBridgeMock,
    createKeycloakUser,
    createLdapGroup,
    createLdapUser,
    createMockAIAgent,
    createNewTeam,
    createNewUserProfile,
    createRandomChannel,
    createRandomPost,
    createRandomTeam,
    createRandomUser,
    createUserWithAttributes,
    deleteKeycloakUser,
    deleteLdapUser,
    elasticsearchServerConfig,
    enableAIBridgeTestMode,
    ensureAzurite,
    ensureChannelIntroActions,
    ensureDemoPlugin,
    ensureElasticsearch,
    ensureFeatureFlag,
    ensureDefaultServerEnv,
    restoreFeatureFlags,
    ensureInternalSiteUrl,
    ensurePhase2MigrationCompleted,
    ensureKeycloak,
    ensureKeycloakOpenId,
    ensureLocalFile,
    ensureMinio,
    ensureMmctl,
    ensureOpenldap,
    ensureOpensearch,
    ensurePostgresSearch,
    refreshPostStats,
    enableUserMfa,
    ensureServerEnv,
    ensureServerEnvUnset,
    ensureSiteUrl,
    requireSubpathServer,
    generateKeycloakUser,
    generateLdapUser,
    getAdminClient,
    getAdminClientHealing,
    getAIBridgeMock,
    initSetup,
    installAndEnablePlugin,
    isOutsideRemoteUserHour,
    isPluginActive,
    keycloakSamlDescriptorUrl,
    ldapServerConfig,
    linkLdapGroupToChannel,
    listAzuriteBlobNames,
    listMattermostDataFiles,
    listMinioObjectKeys,
    makeClient,
    openidServerConfig,
    opensearchServerConfig,
    recapCompletion,
    resetAIBridgeMock,
    resetConfig,
    resetRoles,
    restorePendingConfigPatches,
    rewriteCompletion,
    runMmctl,
    samlServerConfig,
    saveUpgradePhaseLogs,
    setDefaultOnboardingPreferences,
    setKeycloakUserAttributes,
    suspendKeycloakUser,
    updateLdapUser,
    upgradeServerImage,
    restoreLockoutSettings,
    keepActiveUsersBelowLimit,
} from './server';
import {
    toBeFocusedWithFocusVisible,
    hideDynamicChannelsContent,
    waitForAnimationEnd,
    waitUntil,
    logFocusedElement,
} from './test_action';
import {requireWebhook, setupWebhookServer} from './mock_servers';
import {testConfig} from './test_config';
import {pages} from './ui/pages';
import {matchSnapshot} from './visual';
import {
    clearCapturedNotifications,
    clickNotification,
    closeWebsockets,
    connectWebsockets,
    mockWebsockets,
    stubNotification,
    waitForNotification,
} from './mock_browser_api';
import {duration, getRandomId, newTestPassword, simpleEmailRe, wait} from './util';

/**
 * Tags of specs that change server-wide settings that could lock the admin out or break the specs after them if left
 * behind, one per kind of change. CI dispatches them last, in this order, least disruptive first (the sort-last input
 * of the dispatch workflows lists the same tags in the same order). After each of them the settings are restored
 * whatever the outcome. Specs write the literal strings, which the dispatcher reads.
 */
const LOCKOUT_SETTING_TAGS = [
    '@domain_restriction',
    '@email_verification_required',
    '@signin_restriction',
    '@mfa_enforcement',
    '@restrict_system_admin',
];
const LICENSE_REMOVAL_TAG = '@license_removal';

export {expect} from './expect';

export type WorkerFixtures = {
    webhookServer: void;
};

export type ExtendedFixtures = {
    axe: AxeBuilderExtended;
    pw: PlaywrightExtended;
    cleanServerEnv: void;
    resetConfigAndRoles: void;
    destructiveSafetyNet: void;
};

type AxeBuilderOptions = {
    disableColorContrast?: boolean;
    disableLinkInTextBlock?: boolean;
};

let lastSpecFile: string | undefined;

export const test = base.extend<ExtendedFixtures, WorkerFixtures>({
    // Overrides the built-in baseURL fixture (normally frozen to testConfig.baseURL's value at
    // config-load time, see test_config.ts) to read it fresh per test instead. Fixtures resolve at
    // test-run time, after global setup has resolved/corrected testConfig.baseURL (testcontainers
    // host, subpath mode, etc.), so this reflects whatever value is current, not a stale snapshot.
    baseURL: async ({}, use) => {
        await use(testConfig.baseURL);
    },
    // Every page (default fixture, or wrapped in a page object) goes through here, so goto() always
    // resolves against the current testConfig.baseURL instead of Playwright's own frozen/path-dropping
    // baseURL merge. See patchGotoToUseBaseUrl().
    page: async ({page}, use) => {
        patchGotoToUseBaseUrl(page);
        await use(page);
    },
    axe: async ({}, use) => {
        const ab = new AxeBuilderExtended();
        await use(ab);
    },
    pw: async ({browser, page, isMobile}, use) => {
        const pw = new PlaywrightExtended(browser, page, isMobile);
        await use(pw);
        await pw.testBrowser.close();
    },
    // One webhook test server per worker, and a worker owns its Mattermost server (see e2e-tests/AGENTS.md), so one per
    // server. Started on the host, like setupFileServer(); see setupWebhookServer().
    webhookServer: [
        async ({}, use) => {
            const stop = await setupWebhookServer();
            await use();
            stop();
        },
        {scope: 'worker', auto: true},
    ],
    // Reset config and roles before every test. Role defaults are generated from current
    // master and can reference permissions an upgrade-path from-image predates, so skip the
    // role reset there -- those projects verify an unmodified upgrade, not role content.
    // Once per spec file, so a spec only sees the server env it sets itself (ensureFeatureFlag(), ensureMinio(), ...).
    cleanServerEnv: [
        async ({}, use, testInfo) => {
            if (testInfo.file !== lastSpecFile && !readGlobalSetupFailure()) {
                lastSpecFile = testInfo.file;
                await ensureDefaultServerEnv();
                await restoreFeatureFlags();
            }
            await use();
        },
        {auto: true},
    ],
    resetConfigAndRoles: [
        // eslint-disable-next-line @typescript-eslint/no-unused-vars -- listed so it runs before this fixture
        async ({cleanServerEnv}, use) => {
            // globalSetup() records here instead of throwing when it fails, so Playwright still
            // attempts this spec's tests. Fail them loudly with the recorded reason rather than
            // silently proceeding against a server that never got into a known-good state.
            const globalSetupFailure = readGlobalSetupFailure();
            if (globalSetupFailure) {
                throw new Error(globalSetupFailure);
            }

            const {adminClient} = await getAdminClientHealing();
            await resetConfig(adminClient);
            if (!isUpgradePathProjectSelected()) {
                await resetRoles(adminClient);
            }
            await use();
            await restorePendingConfigPatches();
        },
        {auto: true},
    ],
    destructiveSafetyNet: [
        // Depends on resetConfigAndRoles so this teardown runs first: restoring the pending config patches needs an
        // admin that the settings restored here have not locked out.
        // eslint-disable-next-line @typescript-eslint/no-unused-vars -- listed so it runs before this fixture
        async ({resetConfigAndRoles}, use, testInfo) => {
            try {
                await use();
            } finally {
                if (testInfo.tags.some((tag) => LOCKOUT_SETTING_TAGS.includes(tag))) {
                    await restoreLockoutSettings();
                }
                if (testInfo.tags.includes(LICENSE_REMOVAL_TAG)) {
                    await restoreLicenseIfRemoved();
                }
                await keepActiveUsersBelowLimit();
            }
        },
        {auto: true},
    ],
});

export class PlaywrightExtended {
    // ./browser_context
    readonly testBrowser;

    // ./flag
    readonly shouldHaveCallsEnabled;
    readonly shouldHaveFeatureFlag;
    readonly shouldRunInLinux;
    readonly ensureLicense;
    readonly ensureServerDeployment;
    readonly skipIfNoLicense;
    readonly requireUnlicensedServer;
    readonly removeLicense;
    readonly restoreLicense;

    // ./file
    readonly getBlobFromAsset;
    readonly getFileFromAsset;

    // ./server
    readonly ensureChannelIntroActions;
    readonly ensurePluginsLoaded;
    readonly getAdminClient;
    readonly resetConfig;
    readonly resetRoles;
    readonly initSetup;
    readonly enableAIBridgeTestMode;
    readonly configureAIBridgeMock;
    readonly getAIBridgeMock;
    readonly resetAIBridgeMock;
    readonly createMockAIAgent;
    readonly rewriteCompletion;
    readonly recapCompletion;
    readonly ensureDemoPlugin;
    readonly installAndEnablePlugin;
    readonly isPluginActive;

    // ./server/openldap, ./server/keycloak, ./server/elasticsearch, ./server/opensearch, ./server/minio
    readonly createKeycloakUser;
    readonly createLdapGroup;
    readonly createLdapUser;
    readonly deleteKeycloakUser;
    readonly deleteLdapUser;
    readonly elasticsearchServerConfig;
    readonly ensureAzurite;
    readonly ensureElasticsearch;
    readonly ensureFeatureFlag;
    readonly ensureKeycloak;
    readonly ensureKeycloakOpenId;
    readonly ensureLocalFile;
    readonly ensureMinio;
    readonly ensureMmctl;
    readonly ensureOpenldap;
    readonly ensureOpensearch;
    readonly ensurePostgresSearch;
    readonly refreshPostStats;
    readonly enableUserMfa;
    readonly ensureInternalSiteUrl;
    readonly ensurePhase2MigrationCompleted;
    readonly ensureServerEnv;
    readonly ensureServerEnvUnset;
    readonly ensureSiteUrl;
    readonly requireSubpathServer;
    readonly requireWebhook;
    readonly generateKeycloakUser;
    readonly generateLdapUser;
    readonly keycloakSamlDescriptorUrl;
    readonly ldapServerConfig;
    readonly linkLdapGroupToChannel;
    readonly listAzuriteBlobNames;
    readonly listMattermostDataFiles;
    readonly listMinioObjectKeys;
    readonly openidServerConfig;
    readonly opensearchServerConfig;
    readonly runMmctl;
    readonly samlServerConfig;
    readonly setKeycloakUserAttributes;
    readonly suspendKeycloakUser;
    readonly updateLdapUser;

    // ./server/version
    readonly upgradeServerImage;
    // ./server/upgrade_logs
    readonly saveUpgradePhaseLogs;

    // ./test_action
    readonly toBeFocusedWithFocusVisible;
    readonly hideDynamicChannelsContent;
    readonly waitForAnimationEnd;
    readonly waitUntil;
    readonly logFocusedElement;

    // ./mock_browser_api
    readonly stubNotification;
    readonly clearCapturedNotifications;
    readonly waitForNotification;
    readonly clickNotification;
    readonly mockWebsockets;
    readonly connectWebsockets;
    readonly closeWebsockets;

    // ./server
    readonly createNewUserProfile;
    readonly createNewTeam;
    readonly isOutsideRemoteUserHour;
    readonly makeClient;
    readonly setDefaultOnboardingPreferences;

    // ./visual
    readonly matchSnapshot;

    // ./util
    readonly duration;
    readonly newTestPassword;
    readonly simpleEmailRe;
    readonly wait;

    // random
    readonly random;

    // unauthenticated page
    readonly loginPage;
    readonly keycloakLoginPage;
    readonly landingLoginPage;
    readonly signupPage;
    readonly selectTeamPage;
    readonly verifyEmailPage;
    readonly mfaSetupPage;
    readonly resetPasswordPage;
    readonly errorPage;
    readonly emailToOAuthPage;
    readonly oauthToEmailPage;
    readonly emailToLdapPage;
    readonly ldapToEmailPage;

    // Same default page as above, post-login, for specs that authenticate it directly.
    readonly channelsPage;

    readonly hasSeenLandingPage;

    constructor(browser: Browser, page: Page, isMobile: boolean) {
        // ./browser_context
        this.testBrowser = new TestBrowser(browser);

        // ./flag
        this.shouldHaveCallsEnabled = shouldHaveCallsEnabled;
        this.shouldHaveFeatureFlag = shouldHaveFeatureFlag;
        this.shouldRunInLinux = shouldRunInLinux;
        this.ensureLicense = ensureLicense;
        this.ensureServerDeployment = ensureServerDeployment;
        this.skipIfNoLicense = skipIfNoLicense;
        this.requireUnlicensedServer = requireUnlicensedServer;
        this.removeLicense = removeLicense;
        this.restoreLicense = restoreLicense;

        // ./file
        this.getBlobFromAsset = getBlobFromAsset;
        this.getFileFromAsset = getFileFromAsset;

        // ./server
        this.ensureChannelIntroActions = ensureChannelIntroActions;
        this.ensurePluginsLoaded = ensurePluginsLoaded;
        this.initSetup = initSetup;
        this.getAdminClient = getAdminClient;
        this.resetConfig = resetConfig;
        this.resetRoles = resetRoles;
        this.enableAIBridgeTestMode = enableAIBridgeTestMode;
        this.configureAIBridgeMock = configureAIBridgeMock;
        this.getAIBridgeMock = getAIBridgeMock;
        this.resetAIBridgeMock = resetAIBridgeMock;
        this.createMockAIAgent = createMockAIAgent;
        this.rewriteCompletion = rewriteCompletion;
        this.recapCompletion = recapCompletion;
        this.isOutsideRemoteUserHour = isOutsideRemoteUserHour;
        this.ensureDemoPlugin = ensureDemoPlugin;
        this.installAndEnablePlugin = installAndEnablePlugin;
        this.isPluginActive = isPluginActive;

        // ./server/openldap, ./server/keycloak, ./server/elasticsearch, ./server/opensearch, ./server/minio
        this.createKeycloakUser = createKeycloakUser;
        this.createLdapGroup = createLdapGroup;
        this.createLdapUser = createLdapUser;
        this.deleteKeycloakUser = deleteKeycloakUser;
        this.deleteLdapUser = deleteLdapUser;
        this.elasticsearchServerConfig = elasticsearchServerConfig;
        this.ensureAzurite = ensureAzurite;
        this.ensureElasticsearch = ensureElasticsearch;
        this.ensureFeatureFlag = ensureFeatureFlag;
        this.ensureKeycloak = ensureKeycloak;
        this.ensureKeycloakOpenId = ensureKeycloakOpenId;
        this.ensureLocalFile = ensureLocalFile;
        this.ensureMinio = ensureMinio;
        this.ensureMmctl = ensureMmctl;
        this.ensureOpenldap = ensureOpenldap;
        this.ensureOpensearch = ensureOpensearch;
        this.ensurePostgresSearch = ensurePostgresSearch;
        this.refreshPostStats = refreshPostStats;
        this.enableUserMfa = enableUserMfa;
        this.ensureInternalSiteUrl = ensureInternalSiteUrl;
        this.ensurePhase2MigrationCompleted = ensurePhase2MigrationCompleted;
        this.ensureServerEnv = ensureServerEnv;
        this.ensureServerEnvUnset = ensureServerEnvUnset;
        this.ensureSiteUrl = ensureSiteUrl;
        this.requireSubpathServer = requireSubpathServer;
        this.requireWebhook = requireWebhook;
        this.generateKeycloakUser = generateKeycloakUser;
        this.generateLdapUser = generateLdapUser;
        this.keycloakSamlDescriptorUrl = keycloakSamlDescriptorUrl;
        this.ldapServerConfig = ldapServerConfig;
        this.linkLdapGroupToChannel = linkLdapGroupToChannel;
        this.listAzuriteBlobNames = listAzuriteBlobNames;
        this.listMattermostDataFiles = listMattermostDataFiles;
        this.listMinioObjectKeys = listMinioObjectKeys;
        this.openidServerConfig = openidServerConfig;
        this.opensearchServerConfig = opensearchServerConfig;
        this.runMmctl = runMmctl;
        this.samlServerConfig = samlServerConfig;
        this.setKeycloakUserAttributes = setKeycloakUserAttributes;
        this.suspendKeycloakUser = suspendKeycloakUser;
        this.updateLdapUser = updateLdapUser;

        // ./server/version
        this.upgradeServerImage = upgradeServerImage;
        // ./server/upgrade_logs
        this.saveUpgradePhaseLogs = saveUpgradePhaseLogs;

        // ./test_action
        this.toBeFocusedWithFocusVisible = toBeFocusedWithFocusVisible;
        this.hideDynamicChannelsContent = hideDynamicChannelsContent;
        this.waitForAnimationEnd = waitForAnimationEnd;
        this.waitUntil = waitUntil;
        this.logFocusedElement = logFocusedElement;

        // unauthenticated page
        this.loginPage = new pages.LoginPage(page);
        this.keycloakLoginPage = new pages.KeycloakLoginPage(page);
        this.landingLoginPage = new pages.LandingLoginPage(page, isMobile);
        this.signupPage = new pages.SignupPage(page);
        this.selectTeamPage = new pages.SelectTeamPage(page);
        this.verifyEmailPage = new pages.VerifyEmailPage(page);
        this.mfaSetupPage = new pages.MfaSetupPage(page);
        this.resetPasswordPage = new pages.ResetPasswordPage(page);
        this.errorPage = new pages.ErrorPage(page);
        this.emailToOAuthPage = new pages.EmailToOAuthPage(page);
        this.oauthToEmailPage = new pages.OAuthToEmailPage(page);
        this.emailToLdapPage = new pages.EmailToLdapPage(page);
        this.ldapToEmailPage = new pages.LdapToEmailPage(page);

        // Same default page as above, post-login
        this.channelsPage = new pages.ChannelsPage(page);

        // ./mock_browser_api
        this.stubNotification = stubNotification;
        this.clearCapturedNotifications = clearCapturedNotifications;
        this.waitForNotification = waitForNotification;
        this.clickNotification = clickNotification;
        this.mockWebsockets = mockWebsockets;
        this.connectWebsockets = connectWebsockets;
        this.closeWebsockets = closeWebsockets;

        // ./server
        this.createNewUserProfile = createNewUserProfile;
        this.createNewTeam = createNewTeam;
        this.makeClient = makeClient;
        this.setDefaultOnboardingPreferences = setDefaultOnboardingPreferences;

        // ./visual
        this.matchSnapshot = matchSnapshot;

        // ./util
        this.duration = duration;
        this.wait = wait;
        this.newTestPassword = newTestPassword;
        this.simpleEmailRe = simpleEmailRe;

        this.random = {
            id: getRandomId,
            channel: createRandomChannel,
            post: createRandomPost,
            team: createRandomTeam,
            user: createRandomUser,
            userWithAttributes: createUserWithAttributes,
        };

        this.hasSeenLandingPage = async (url = '/') => {
            // Visit the base URL to be able to set the localStorage
            await page.goto(url);
            return waitUntilLocalStorageIsSet(page, '__landingPageSeen__', 'true');
        };
    }
}

export class AxeBuilderExtended {
    readonly builder: (page: Page, options?: AxeBuilderOptions) => AxeBuilder;

    // See https://github.com/dequelabs/axe-core/blob/master/doc/API.md#axe-core-tags
    readonly tags: string[] = ['wcag2a', 'wcag2aa', 'wcag21aa'];

    constructor() {
        this.builder = (page: Page, options: AxeBuilderOptions = {}) => {
            // See https://github.com/dequelabs/axe-core/blob/master/doc/rule-descriptions.md#wcag-20-level-a--aa-rules
            const disabledRules: string[] = [];

            if (options.disableColorContrast) {
                // Disabled in pages due to impact to overall theme of Mattermost.
                // Option: make use of custom theme to improve color contrast.
                disabledRules.push('color-contrast');
            }

            if (options.disableLinkInTextBlock) {
                // Disabled in pages due to impact to overall theme of Mattermost.
                // Option: make use of custom theme to improve color contrast.
                disabledRules.push('link-in-text-block');
            }

            return new AxeBuilder({page}).withTags(this.tags).disableRules(disabledRules);
        };
    }

    violationFingerprints(accessibilityScanResults: AxeResults) {
        const fingerprints = accessibilityScanResults.violations.map((violation) => ({
            rule: violation.id,
            description: violation.description,
            helpUrl: violation.helpUrl,
            targets: violation.nodes.map((node) => {
                return {target: node.target, impact: node.impact, html: node.html};
            }),
        }));

        return JSON.stringify(fingerprints, null, 2);
    }
}

async function waitUntilLocalStorageIsSet(page: Page, key: string, value: string, timeout = duration.ten_sec) {
    await waitUntil(
        () =>
            page.evaluate(
                ({key, value}) => {
                    if (localStorage.getItem(key) === value) {
                        return true;
                    }
                    localStorage.setItem(key, value);
                    return false;
                },
                {key, value},
            ),
        {timeout},
    );
}
