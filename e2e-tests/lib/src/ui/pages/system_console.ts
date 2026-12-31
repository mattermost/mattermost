// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import LoginPage from './login';

import ConfirmModal from '@/ui/components/confirm_modal';
import {saveAndWaitForSettled, saveSettingButton} from '@/ui/components/system_console/base_components';
import SystemConsoleNavbar from '@/ui/components/system_console/navbar';
import SystemConsoleSidebar from '@/ui/components/system_console/sidebar';
import SystemConsoleHeader from '@/ui/components/system_console/header';
import EditionAndLicense from '@/ui/components/system_console/sections/about/edition_and_license';
import TeamStatistics from '@/ui/components/system_console/sections/reporting/team_statistics';
import ServerLogs from '@/ui/components/system_console/sections/reporting/server_logs';
import SiteHealth from '@/ui/components/system_console/sections/reporting/site_health';
import Users from '@/ui/components/system_console/sections/user_management/users';
import ChannelDetail from '@/ui/components/system_console/sections/user_management/channel_detail';
import DelegatedGranularAdministration from '@/ui/components/system_console/sections/user_management/delegated_granular_administration';
import TeamMembershipPolicy from '@/ui/components/system_console/sections/user_management/team_membership_policy';
import PermissionsSystemScheme from '@/ui/components/system_console/sections/user_management/permissions_system_scheme';
import MobileSecurity from '@/ui/components/system_console/sections/environment/mobile_security';
import BotAccountsSettings from '@/ui/components/system_console/sections/integrations/bot_accounts_settings';
import IntegrationManagement from '@/ui/components/system_console/sections/integrations/integration_management';
import Localization from '@/ui/components/system_console/sections/site_configuration/localization';
import Notices from '@/ui/components/system_console/sections/site_configuration/notices';
import Notifications from '@/ui/components/system_console/sections/site_configuration/notifications';
import UsersAndTeams from '@/ui/components/system_console/sections/site_configuration/users_and_teams';
import GlobalAttributes from '@/ui/components/system_console/sections/system_attributes/global_attributes';
import SystemProperties from '@/ui/components/system_console/sections/system_attributes/system_properties';
import SessionAttributes from '@/ui/components/system_console/sections/system_attributes/session_attributes';
import MembershipPolicies from '@/ui/components/system_console/sections/system_attributes/membership_policies';
import FeatureDiscovery from '@/ui/components/system_console/sections/system_users/feature_discovery';
import PluginManagement from '@/ui/components/system_console/sections/plugins/plugin_management';
import OpenIdConnect from '@/ui/components/system_console/sections/authentication/openid_connect';
import AdLdap from '@/ui/components/system_console/sections/authentication/ad_ldap';
import PasswordSettings from '@/ui/components/system_console/sections/authentication/password';
import MfaSettings from '@/ui/components/system_console/sections/authentication/mfa';
import GuestAccess from '@/ui/components/system_console/sections/authentication/guest_access';
import SamlSettings from '@/ui/components/system_console/sections/authentication/saml';
import PluginDetail from '@/ui/components/system_console/sections/plugins/plugin_detail';
import TeamChannelConfiguration from '@/ui/components/system_console/sections/user_management/team_channel_configuration';
import PublicLinks from '@/ui/components/system_console/sections/site_configuration/public_links';
import DatabaseSettings from '@/ui/components/system_console/sections/environment/database';
import WebServerSettings from '@/ui/components/system_console/sections/environment/web_server';
import SessionLengths from '@/ui/components/system_console/sections/environment/session_lengths';
import CustomTermsOfService from '@/ui/components/system_console/sections/compliance/custom_terms_of_service';
import TrueUpReview from '@/ui/components/system_console/sections/reporting/true_up_review';
import FileStorage from '@/ui/components/system_console/sections/environment/file_storage';
import HighAvailability from '@/ui/components/system_console/sections/environment/high_availability';
import Elasticsearch from '@/ui/components/system_console/sections/environment/elasticsearch';
import SiteStatistics from '@/ui/components/system_console/sections/reporting/site_statistics';
import ComplianceMonitoring from '@/ui/components/system_console/sections/compliance/compliance_monitoring';
import ComplianceExport from '@/ui/components/system_console/sections/compliance/compliance_export';
import DataRetention from '@/ui/components/system_console/sections/compliance/data_retention';
import ChannelsList from '@/ui/components/system_console/sections/user_management/channels_list';
import Teams from '@/ui/components/system_console/sections/user_management/teams';
import GroupDetail from '@/ui/components/system_console/sections/user_management/group_detail';
import ManageUserSettings from '@/ui/components/system_console/sections/user_management/manage_user_settings';
import PermissionsSchemes from '@/ui/components/system_console/sections/user_management/permissions_schemes';
import TeamsList from '@/ui/components/system_console/sections/user_management/teams_list';
import Customization from '@/ui/components/system_console/sections/site_configuration/customization';
import AnnouncementBannerSettings from '@/ui/components/system_console/sections/site_configuration/announcement_banner';
import ConnectedWorkspaces from '@/ui/components/system_console/sections/site_configuration/connected_workspaces';
import FileSharingAndDownloads from '@/ui/components/system_console/sections/site_configuration/file_sharing_downloads';
import SignupSettings from '@/ui/components/system_console/sections/authentication/signup';

export default class SystemConsolePage {
    readonly page: Page;

    // Layout
    readonly navbar: SystemConsoleNavbar;
    readonly sidebar: SystemConsoleSidebar;
    readonly header: SystemConsoleHeader;
    readonly confirmModal: ConfirmModal;

    /** The Save button every System Console section shares (data-testid saveSetting). */
    readonly saveButton: Locator;

    // About
    readonly editionAndLicense: EditionAndLicense;

    // Reporting
    readonly siteHealth: SiteHealth;
    readonly teamStatistics: TeamStatistics;
    readonly serverLogs: ServerLogs;

    // User Management
    readonly users: Users;
    readonly channelDetail: ChannelDetail;
    readonly delegatedGranularAdministration: DelegatedGranularAdministration;
    readonly permissionsSystemScheme: PermissionsSystemScheme;
    readonly teamMembershipPolicy: TeamMembershipPolicy;

    // Environment
    readonly mobileSecurity: MobileSecurity;

    // Integrations
    readonly botAccountsSettings: BotAccountsSettings;
    readonly integrationManagement: IntegrationManagement;

    // Site Configuration
    readonly localization: Localization;
    readonly notices: Notices;
    readonly notifications: Notifications;
    readonly usersAndTeams: UsersAndTeams;

    // System Attributes
    readonly globalAttributes: GlobalAttributes;
    readonly systemProperties: SystemProperties;
    readonly sessionAttributes: SessionAttributes;
    readonly membershipPolicies: MembershipPolicies;

    // Feature Discovery (license-gated features)
    readonly featureDiscovery: FeatureDiscovery;

    // Plugins
    readonly pluginManagement: PluginManagement;
    readonly pluginDetail: PluginDetail;

    // Authentication
    readonly openIdConnect: OpenIdConnect;
    readonly adLdap: AdLdap;
    readonly passwordSettings: PasswordSettings;
    readonly mfaSettings: MfaSettings;
    readonly guestAccess: GuestAccess;
    readonly samlSettings: SamlSettings;
    readonly publicLinks: PublicLinks;
    readonly databaseSettings: DatabaseSettings;
    readonly webServerSettings: WebServerSettings;
    readonly sessionLengths: SessionLengths;
    readonly customTermsOfService: CustomTermsOfService;
    readonly trueUpReview: TrueUpReview;
    readonly fileStorage: FileStorage;

    // Environment (enterprise)
    readonly highAvailability: HighAvailability;
    readonly elasticsearch: Elasticsearch;

    // Reporting (enterprise)
    readonly siteStatistics: SiteStatistics;

    // Compliance
    readonly complianceMonitoring: ComplianceMonitoring;
    readonly complianceExport: ComplianceExport;
    readonly dataRetention: DataRetention;

    // User Management (enterprise)
    readonly channelsList: ChannelsList;
    readonly teams: Teams;
    readonly groupDetail: GroupDetail;
    readonly teamChannelConfiguration: TeamChannelConfiguration;
    readonly manageUserSettings: ManageUserSettings;
    readonly permissionsSchemes: PermissionsSchemes;

    // Site Configuration (customization)
    readonly teamsList: TeamsList;
    readonly customization: Customization;
    readonly signupSettings: SignupSettings;
    readonly fileSharingAndDownloads: FileSharingAndDownloads;
    readonly announcementBanner: AnnouncementBannerSettings;
    readonly connectedWorkspaces: ConnectedWorkspaces;

    // Same page after logging out of the System Console
    readonly loginPage: LoginPage;

    constructor(page: Page) {
        this.page = page;

        // Layout
        this.navbar = new SystemConsoleNavbar(page.getByTestId('backstage-navbar'));
        this.sidebar = new SystemConsoleSidebar(page.getByTestId('admin-sidebar'));

        const adminConsoleWrapper = page.locator('#adminConsoleWrapper');
        this.header = new SystemConsoleHeader(adminConsoleWrapper);
        this.confirmModal = ConfirmModal.onPage(page);
        this.saveButton = saveSettingButton(page);

        // About
        this.editionAndLicense = new EditionAndLicense(adminConsoleWrapper);

        // Reporting
        this.siteHealth = new SiteHealth(adminConsoleWrapper);
        this.teamStatistics = new TeamStatistics(adminConsoleWrapper);
        this.serverLogs = new ServerLogs(adminConsoleWrapper);

        // User Management
        this.users = new Users(adminConsoleWrapper);
        this.channelDetail = new ChannelDetail(adminConsoleWrapper);
        this.delegatedGranularAdministration = new DelegatedGranularAdministration(adminConsoleWrapper);
        this.permissionsSystemScheme = new PermissionsSystemScheme(adminConsoleWrapper);
        this.teamMembershipPolicy = new TeamMembershipPolicy(page);

        // Environment
        this.mobileSecurity = new MobileSecurity(adminConsoleWrapper);

        // Integrations
        this.botAccountsSettings = new BotAccountsSettings(adminConsoleWrapper);
        this.integrationManagement = new IntegrationManagement(adminConsoleWrapper);

        // Site Configuration
        this.localization = new Localization(adminConsoleWrapper);
        this.notices = new Notices(adminConsoleWrapper);
        this.notifications = new Notifications(adminConsoleWrapper);
        this.usersAndTeams = new UsersAndTeams(adminConsoleWrapper);

        // System Attributes
        this.globalAttributes = new GlobalAttributes(adminConsoleWrapper);
        this.systemProperties = new SystemProperties(adminConsoleWrapper);
        this.sessionAttributes = new SessionAttributes(adminConsoleWrapper);
        this.membershipPolicies = new MembershipPolicies(adminConsoleWrapper);

        // Feature Discovery
        this.featureDiscovery = new FeatureDiscovery(adminConsoleWrapper);

        // Plugins
        this.pluginManagement = new PluginManagement(adminConsoleWrapper);
        this.pluginDetail = new PluginDetail(adminConsoleWrapper);

        // Authentication
        this.openIdConnect = new OpenIdConnect(adminConsoleWrapper);
        this.adLdap = new AdLdap(adminConsoleWrapper);
        this.passwordSettings = new PasswordSettings(adminConsoleWrapper);
        this.mfaSettings = new MfaSettings(adminConsoleWrapper);
        this.guestAccess = new GuestAccess(adminConsoleWrapper);
        this.samlSettings = new SamlSettings(adminConsoleWrapper);
        this.publicLinks = new PublicLinks(adminConsoleWrapper);
        this.databaseSettings = new DatabaseSettings(adminConsoleWrapper);
        this.webServerSettings = new WebServerSettings(adminConsoleWrapper);
        this.sessionLengths = new SessionLengths(adminConsoleWrapper);
        this.customTermsOfService = new CustomTermsOfService(adminConsoleWrapper);
        this.trueUpReview = new TrueUpReview(page.locator('body'));
        this.fileStorage = new FileStorage(adminConsoleWrapper);

        // Enterprise sections
        this.highAvailability = new HighAvailability(adminConsoleWrapper);
        this.elasticsearch = new Elasticsearch(adminConsoleWrapper);
        this.siteStatistics = new SiteStatistics(adminConsoleWrapper);
        this.complianceMonitoring = new ComplianceMonitoring(adminConsoleWrapper);
        this.complianceExport = new ComplianceExport(adminConsoleWrapper);
        this.dataRetention = new DataRetention(adminConsoleWrapper);
        this.channelsList = new ChannelsList(adminConsoleWrapper);
        this.teams = new Teams(adminConsoleWrapper);
        this.groupDetail = new GroupDetail(adminConsoleWrapper);
        this.teamChannelConfiguration = new TeamChannelConfiguration(adminConsoleWrapper);
        this.manageUserSettings = new ManageUserSettings(page);
        this.permissionsSchemes = new PermissionsSchemes(adminConsoleWrapper);

        this.teamsList = new TeamsList(adminConsoleWrapper);
        this.customization = new Customization(adminConsoleWrapper);
        this.signupSettings = new SignupSettings(adminConsoleWrapper);
        this.fileSharingAndDownloads = new FileSharingAndDownloads(adminConsoleWrapper);
        this.announcementBanner = new AnnouncementBannerSettings(adminConsoleWrapper);
        this.connectedWorkspaces = new ConnectedWorkspaces(adminConsoleWrapper);

        this.loginPage = new LoginPage(page);
    }

    /** Saves the section that is open and waits for the Save button to settle back to disabled. */
    async save() {
        await saveAndWaitForSettled(this.saveButton);
    }

    async toBeVisible() {
        await this.page.waitForLoadState('networkidle');
        await this.navbar.toBeVisible();
        await this.sidebar.toBeVisible();
    }

    async goto() {
        await this.page.goto('/admin_console');
    }

    async reload() {
        await this.page.reload();
    }

    /** Notifications settings URL is environment/notifications (sidebar groups under Site Configuration). */
    async gotoNotificationsSettings() {
        await this.page.goto('/admin_console/environment/notifications');
    }

    async gotoPluginManagement() {
        await this.page.goto('/admin_console/plugins/plugin_management');
        await this.pluginManagement.toBeVisible();
    }

    async gotoEditionAndLicense() {
        await this.page.goto('/admin_console/about/license');
        await this.editionAndLicense.toBeVisible();
    }

    async gotoSiteHealth() {
        await this.page.goto('/admin_console/reporting/site_health');
        await this.siteHealth.toBeVisible();
    }

    /**
     * @param query - Filters to open the page with, e.g. '?search=timeout&range=60'
     */
    async gotoServerLogs(query = '') {
        await this.page.goto(`/admin_console/reporting/server_logs${query}`);
        await this.page.waitForLoadState('networkidle');
    }

    async gotoOpenIdConnect() {
        await this.page.goto('/admin_console/authentication/openid');
        await this.openIdConnect.toBeVisible();
    }

    async gotoUser(userId: string) {
        await this.page.goto(`/admin_console/user_management/user/${userId}`);
        await this.users.userDetail.toBeVisible();
    }

    async gotoUsers() {
        await this.page.goto('/admin_console/user_management/users');
        await this.users.toBeVisible();
    }

    async gotoAdLdap() {
        await this.page.goto('/admin_console/authentication/ldap');
        await this.adLdap.toBeVisible();
    }

    async gotoPasswordSettings() {
        await this.page.goto('/admin_console/authentication/password');
        await this.passwordSettings.toBeVisible();
    }

    async gotoGuestAccess() {
        await this.page.goto('/admin_console/authentication/guest_access');
    }

    async gotoPluginDetail(pluginId: string) {
        await this.page.goto(`/admin_console/plugins/plugin_${pluginId}`);
    }

    async gotoChannelsList() {
        await this.page.goto('/admin_console/user_management/channels');
    }

    async gotoTeamsList() {
        await this.page.goto('/admin_console/user_management/teams');
    }

    async gotoChannelConfiguration(channelId: string) {
        await this.page.goto(`/admin_console/user_management/channels/${channelId}`);
    }

    async gotoGroup(groupId: string) {
        await this.page.goto(`/admin_console/user_management/groups/${groupId}`);
    }

    async gotoSystemScheme() {
        await this.page.goto('/admin_console/user_management/permissions/system_scheme');
    }

    async gotoBotAccounts() {
        await this.page.goto('/admin_console/integrations/bot_accounts');
    }

    async gotoIntegrationManagement() {
        await this.page.goto('/admin_console/integrations/integration_management');
    }

    async gotoMfaSettings() {
        await this.page.goto('/admin_console/authentication/mfa');
        await this.mfaSettings.toBeVisible();
    }

    async gotoNotices() {
        await this.page.goto('/admin_console/site_config/notices');
        await this.notices.toBeVisible();
    }

    async gotoPublicLinks() {
        await this.page.goto('/admin_console/site_config/public_links');
        await this.publicLinks.toBeVisible();
    }

    /** A link of the page, found by its name (e.g. the footer links of the System Console). */
    link(name: string): Locator {
        return this.page.getByRole('link', {name});
    }

    /** A setting of the open section, found by its test id (e.g. 'ServiceSettings.SiteURLinput'). */
    setting(testId: string): Locator {
        return this.page.getByTestId(testId);
    }

    /** The header of the section that is open; sections whose title is not the default heading pass their own selector. */
    sectionHeader(selector = '[data-testid="admin-console-header"]'): Locator {
        return this.page.locator(selector);
    }

    /** Opens a System Console URL directly. */
    async gotoPath(path: string) {
        await this.page.goto(path);
    }

    /** Clicks Save and waits for the save to finish: the button reads "Save" before and after, and goes back to disabled. */
    async saveSettings() {
        await expect(this.saveButton).toHaveText('Save');
        await expect(this.saveButton).toBeEnabled();
        await this.saveButton.click();
        await expect(this.saveButton).toBeDisabled();
        await expect(this.saveButton).toHaveText('Save');
    }

    async gotoCustomization() {
        await this.page.goto('/admin_console/site_config/customization');
        await this.customization.toBeVisible();
    }

    async gotoAnnouncementBanner() {
        await this.page.goto('/admin_console/site_config/announcement_banner');
    }

    async gotoUsersAndTeams() {
        await this.page.goto('/admin_console/site_config/users_and_teams');
    }

    async gotoLocalization() {
        await this.page.goto('/admin_console/site_config/localization');
    }

    async gotoFileSharingAndDownloads() {
        await this.page.goto('/admin_console/site_config/file_sharing_downloads');
    }

    async gotoMobileSecurityFeatureDiscovery() {
        await this.page.goto('/admin_console/environment/mobile_security_feature_discovery');
    }

    async gotoConnectedWorkspaces() {
        await this.page.goto('/admin_console/site_config/secure_connections');
    }

    /** Opens a user URL without waiting for the user page, e.g. for an id that redirects away. */
    async openUserUrl(userId: string) {
        await this.page.goto(`/admin_console/user_management/user/${userId}`);
    }

    async gotoSignup() {
        await this.page.goto('/admin_console/authentication/signup');
    }

    async logOut() {
        await this.sidebar.header.logOut();
        await this.loginPage.toBeVisible();
    }
}
