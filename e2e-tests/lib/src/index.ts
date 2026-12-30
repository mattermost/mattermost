// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export {test, expect, PlaywrightExtended} from './test_fixture';
export type {ExtendedFixtures} from './test_fixture';
export {testConfig, TESTCONTAINERS_SERVICE_NAMES, SERVER_DEPLOYMENTS} from './test_config';
export type {TestContainersServiceName, ServerDeployment} from './test_config';
export {
    assertUpgradeFromFreshStart,
    assertUpgradeToRequiresPriorFromRun,
    exportUpgradePathProjectSelection,
    getUpgradeFromServerImage,
    getUpgradeToServerImage,
    installedRestrictUnauthenticatedWebappPlugins,
    isUpgradeFromProjectSelected,
    isUpgradePathProjectSelected,
    isUpgradeToPhaseProjectSelected,
    logUpgradeFromServerImage,
    logUpgradeToServerImage,
    UPGRADE_FROM_SERVER_IMAGE_ENV,
} from './upgrade_env';
export {baseGlobalSetup} from './global_setup';
export {clearGlobalSetupFailure, readGlobalSetupFailure, recordGlobalSetupFailure} from './global_setup_failure';
export {TestBrowser} from './browser_context';
export {
    assetPath,
    dropAssetFile,
    getBlobFromAsset,
    getFileFromAsset,
    getFileData,
    getBlobData,
    pasteAssetFile,
} from './file';
export {
    configureWebhookServer,
    isWebhookServerReachable,
    outgoingWebhookCallbackUrl,
    postIncomingWebhook,
    requireWebhook,
    sendIncomingWebhook,
    sendMessageToChannelUrl,
    setupFileServer,
    setupLibreTranslateMockServer,
    setupWebhookServer,
} from './mock_servers';
export {trackCreatedTeams} from './tracked_teams';
export {getDayPickerDayCell, goToDisplayedMonth} from './ui/components/day_picker';
export {default as Switch} from './ui/components/switch';
export {decomposeKorean, koreanTestPhrase, typeHangulCharacterWithIme, typeHangulWithIme} from './ime';
export {type SizeObservation, type SizeWatcher, watchElementSize} from './layout_shift';
export {
    duration,
    escapeRegExp,
    getRandomId,
    getScrollTop,
    hexToRgb,
    isVisibleWithin,
    wait,
    newTestPassword,
} from './util';
export {LicenseSkus, appsPluginId, callsPluginId, demoPluginId, demoPluginUrl, playbooksPluginId} from './constant';

export {
    getAdminClient,
    makeClient,
    makeTokenClient,
    getRecentEmail,
    extractEmailLink,
    generateTotp,
    PlaywrightClient4,
    generateLdapUser,
    createLdapUser,
    updateLdapUser,
    deleteLdapUser,
    createLdapGroup,
    deleteLdapGroup,
    linkLdapGroupToChannel,
    ldapServerConfig,
    ensureOpenldap,
    createKeycloakUser,
    deleteKeycloakUser,
    listMinioObjectKeys,
    ensureMinio,
    samlServerConfig,
    ensureKeycloak,
    elasticsearchServerConfig,
    opensearchServerConfig,
    ensureElasticsearch,
    ensureOpensearch,
    ensureAzurite,
    listAzuriteBlobNames,
    ensureLocalFile,
    listMattermostDataFiles,
    ensurePostgresSearch,
    refreshPostStats,
    resolveMetricsUrl,
    ensureFeatureFlag,
    setFeatureFlags,
    disableCollapsedThreads,
    patchConfigWithRestore,
    restoreConfigSectionsAfterEach,
    withPatchedConfig,
    requireSubpathServer,
    runMmctl,
    runMmctlLocal,
    ensureMmctl,
    upgradeServerImage,
    saveUpgradePhaseLogs,
    ensureDemoPlugin,
    installAndEnablePlugin,
    getPluginStatus,
    isPluginActive,
    removePluginIfInstalled,
    expectPluginStatus,
    downloadPluginBundle,
    buildWebappPluginBundle,
    ensureTestWebappPlugins,
    postAuthTestPluginId,
    preAuthTestPluginId,
    removeTestWebappPlugins,
    testWebappPluginMarkerTestId,
    testWebappPluginRoute,
    setDefaultOnboardingPreferences,
    optionId,
} from './server';
export type {
    EnsureDemoPluginOptions,
    WebappPluginBundleOptions,
    InbucketEmail,
    LdapUser,
    KeycloakUser,
    MmctlResult,
    RestoreConfig,
    UpgradeLogPhase,
} from './server';

export {startStack, stopStack, withStackLock} from './containers';

export {
    ChannelsPage,
    CustomEmojiPage,
    LandingLoginPage,
    LoginPage,
    MfaSetupPage,
    RecapsPage,
    ResetPasswordPage,
    SignupPage,
    ScheduledPostsPage,
    SystemConsolePage,
    VerifyEmailPage,
    DraftsPage,
    ErrorPage,
    ThreadsPage,
    IntegrationsPage,
    MatterpollPlugin,
    WebhookSidecarPage,
} from './ui/pages';

export {
    components,
    AboutBuildModal,
    GlobalHeader,
    SearchBox,
    ChannelsCenterView,
    ChannelsSidebarLeft,
    ChannelsSidebarRight,
    ChannelsAppBar,
    ChannelsHeader,
    ChannelsPostCreate,
    ChannelsPostEdit,
    ChannelsPost,
    InteractiveDialog,
    MmBlocks,
    ChannelSettingsModal,
    DraftPost,
    FindChannelsModal,
    DeletePostModal,
    DeleteScheduledPostModal,
    SettingsModal,
    PostDotMenu,
    PostMenu,
    ThreadFooter,
    Footer,
    MainHeader,
    PostReminderMenu,
    CustomStatusModal,
    FilePreviewModal,
    EmojiGifPicker,
    ForwardMessageModal,
    MarketplaceModal,
    GenericConfirmModal,
    guestBadge,
    ScheduleMessageMenu,
    ScheduleMessageModal,
    ScheduledPostIndicator,
    ScheduledDraftModal,
    ScheduledPost,
    SendMessageNowModal,
    SystemConsoleFeatureDiscovery,
    MessagePriority,
    UserProfilePopover,
    UserAccountMenu,
    RestorePostConfirmationDialog,
    ProfileModal,
    WysiwygEditor,
} from './ui/components';
export type {PriorityOption} from './ui/components';

export {
    setWysiwygUserPreference,
    WYSIWYG_EDITOR_TOUR_TIP_CATEGORY,
    WYSIWYG_PREF_CATEGORY,
    WYSIWYG_PREF_NAME,
} from './wysiwyg_helpers';

export {TextInputSetting} from './ui/components/system_console/base_components';

export {default as MembershipPolicyForm} from './ui/components/system_console/sections/system_attributes/membership_policy_form';
export {default as PermissionPolicyForm} from './ui/components/system_console/sections/system_attributes/permission_policy_form';
export type {
    PermissionPolicyPermission,
    PermissionPolicyRole,
} from './ui/components/system_console/sections/system_attributes/permission_policy_form';
export {default as PolicyDataGrid} from './ui/components/system_console/sections/system_attributes/policy_data_grid';
export {default as PolicyRuleEditor} from './ui/components/system_console/sections/system_attributes/policy_rule_editor';
export {default as AccessRuleTestModal} from './ui/components/system_console/sections/system_attributes/access_rule_test_modal';
export type {TestAccessRuleResult} from './ui/components/system_console/sections/system_attributes/access_rule_test_modal';
export {default as SyncJobs} from './ui/components/system_console/sections/system_attributes/sync_jobs';
export {default as UserAttributesQuickSetup} from './ui/components/system_console/sections/system_attributes/user_attributes_quick_setup';
export {default as TeamMembershipPolicy} from './ui/components/system_console/sections/user_management/team_membership_policy';

export type {default as DataRetention} from './ui/components/system_console/sections/compliance/data_retention';
export type {default as ComplianceExport} from './ui/components/system_console/sections/compliance/compliance_export';
export type {ExportFormat} from './ui/components/system_console/sections/compliance/compliance_export';
export type {default as PermissionsSchemes} from './ui/components/system_console/sections/user_management/permissions_schemes';
export type {default as GroupDetail} from './ui/components/system_console/sections/user_management/group_detail';
export type {default as JobTable} from './ui/components/system_console/sections/compliance/job_table';
export {
    default as PermissionCheckboxes,
    moderatedPermissionCheckboxIds,
    permissionCheckboxIds,
} from './ui/components/system_console/sections/user_management/permission_checkboxes';
export {expectFilesVisible, expectFilesRedacted} from './ui/components/channels/post';
export {customStatusEmoji} from './ui/components/channels/custom_status_modal';

export {TestArgs, ScreenshotOptions} from './types';

export {
    enableAutotranslationConfig,
    disableAutotranslationConfig,
    enableChannelAutotranslation,
    disableChannelAutotranslation,
    setUserChannelAutotranslation,
    setMockSourceLanguage,
} from './autotranslation_helpers';
export type {EnableAutotranslationOptions} from './autotranslation_helpers';
export {
    hasAutotranslationLicense,
    hasEnterpriseLicense,
    hasSharedChannelsLicense,
    hasCustomPermissionsSchemesLicense,
    licenseTier,
} from './license_helpers';

// ABAC (Attribute-Based Access Control) helpers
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
} from './server';
