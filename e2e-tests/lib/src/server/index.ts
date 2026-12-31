// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export {makeClient, makeTokenClient} from './client';
export {PlaywrightClient4} from './playwright_client';
export {createRandomChannel} from './channel';
export {initSetup, getAdminClient} from './init';
export {clearAdminLoginLockout, getAdminClientHealing} from './admin_lockout';
export {clearAdminLockout, restoreLockoutSettings} from './lockout';
export {keepActiveUsersBelowLimit} from './user_limit';
export {restorePendingConfigPatches} from './patch_config';
export {disableCollapsedThreads, patchConfigWithRestore, withPatchedConfig} from './patch_config';
export type {RestoreConfig} from './patch_config';
export {restoreConfigSectionsAfterEach} from './restore_config_sections';
export {resetConfig} from './reset_config';
export {resetRoles} from './roles';
export {createRandomPost} from './post';
export {optionId} from './property_field';
export {createNewTeam, createRandomTeam} from './team';
export {
    createNewUserProfile,
    createRandomUser,
    ensureChannelIntroActions,
    getDefaultAdminUser,
    isOutsideRemoteUserHour,
    setDefaultOnboardingPreferences,
} from './user';
export {extractEmailLink, getRecentEmail} from './email';
export type {InbucketEmail} from './email';
export {
    enableAIBridgeTestMode,
    configureAIBridgeMock,
    getAIBridgeMock,
    resetAIBridgeMock,
    createMockAIAgent,
    rewriteCompletion,
    recapCompletion,
} from './ai_bridge';
export {
    createUserWithAttributes,
    enableABAC,
    disableABAC,
    navigateToABACPage,
    navigateToPermissionPoliciesPage,
    navigateToAttributeBasedAccessPage,
    createBasicPolicy,
    createAdvancedPolicy,
    editPolicy,
    deletePolicy,
    runSyncJob,
    verifyUserInChannel,
    verifyUserNotInChannel,
    updateUserAttributes,
} from './abac_helpers';
export {
    defaultEnabledPluginIds,
    disableUnexpectedPlugins,
    ensureDemoPlugin,
    installAndEnablePlugin,
    isPluginActive,
    getPluginStatus,
    removePluginIfInstalled,
    expectPluginStatus,
    downloadPluginBundle,
} from './plugin';
export type {EnsureDemoPluginOptions} from './plugin';
export {
    buildWebappPluginBundle,
    ensureTestWebappPlugins,
    postAuthTestPluginId,
    preAuthTestPluginId,
    removeTestWebappPlugins,
    testWebappPluginMarkerTestId,
    testWebappPluginRoute,
} from './test_webapp_plugin';
export type {WebappPluginBundleOptions} from './test_webapp_plugin';
export {
    generateLdapUser,
    createLdapUser,
    updateLdapUser,
    deleteLdapUser,
    createLdapGroup,
    deleteLdapGroup,
    linkLdapGroupToChannel,
    ldapServerConfig,
    ensureOpenldap,
} from './openldap';
export type {LdapUser} from './openldap';
export {
    generateKeycloakUser,
    createKeycloakUser,
    deleteKeycloakUser,
    setKeycloakUserAttributes,
    suspendKeycloakUser,
    samlServerConfig,
    keycloakSamlDescriptorUrl,
    ensureKeycloak,
    openidServerConfig,
    ensureKeycloakOpenId,
} from './keycloak';
export type {KeycloakUser} from './keycloak';
export {listMinioObjectKeys, ensureMinio} from './minio';
export {elasticsearchServerConfig, ensureElasticsearch} from './elasticsearch';
export {opensearchServerConfig, ensureOpensearch} from './opensearch';
export {ensureAzurite, listAzuriteBlobNames} from './azurite';
export {ensureLocalFile, listMattermostDataFiles} from './filestore';
export {ensurePostgresSearch} from './postgres_search';
export {refreshPostStats} from './post_stats';
export {resolveMetricsUrl} from './metrics_url';
export {ensureFeatureFlag, restoreFeatureFlags, setFeatureFlags} from './feature_flags';
export {ensureDefaultServerEnv} from './default_server_env';
export {defaultFeatureFlags} from './default_feature_flags';
export {ensurePhase2MigrationCompleted} from './migrations';
export {
    ensureInternalSiteUrl,
    ensureServerEnv,
    ensureServerEnvUnset,
    ensureSiteUrl,
    requireSubpathServer,
} from './server_env';
export {generateTotp, enableUserMfa} from './mfa';
export {runMmctl, runMmctlLocal, ensureMmctl} from './mmctl';
export type {MmctlResult} from './mmctl';
export {upgradeServerImage} from './version';
export {saveUpgradePhaseLogs} from './upgrade_logs';
export type {UpgradeLogPhase} from './upgrade_logs';
