// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {escapeRegExp, expect} from '@mattermost/playwright-lib';
import type {SystemConsolePage} from '@mattermost/playwright-lib';

// Sidebar navigation table of the System Console.
// `type` lists the server editions (team, enterprise) where the link is reachable.

export type NavigationCase = {
    type: string[];
    header: string;
    sidebar: string;
    url: string;
    headerContains?: boolean;
    headerSelector?: string;
    section?: string;
    team_header?: string;
};

export const adminConsoleNavigation: NavigationCase[] = [
    {
        type: ['team', 'enterprise'],
        header: 'Edition and License',
        sidebar: 'Edition and License',
        url: 'admin_console/about/license',
    },
    {
        type: [],
        header: 'Subscription',
        sidebar: 'Subscription',
        url: 'admin_console/billing/subscription',
    },
    {
        type: [],
        header: 'Company Information',
        sidebar: 'Company Information',
        url: 'admin_console/billing/company_info',
    },
    {
        type: ['team', 'enterprise'],
        header: 'System Statistics',
        sidebar: 'System Statistics',
        url: '/admin_console/reporting/system_analytics',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Team Statistics',
        sidebar: 'Team Statistics',
        url: '/admin_console/reporting/team_statistics',
        headerContains: true,
    },
    {
        type: ['team', 'enterprise'],
        header: 'Server Logs',
        sidebar: 'Server Logs',
        url: '/admin_console/reporting/server_logs',
        headerContains: true,
    },
    {
        type: ['team', 'enterprise'],
        header: 'Mattermost Users',
        headerSelector: '.admin-console__header #systemUsersTable-headerId',
        sidebar: 'Users',
        url: 'admin_console/user_management/users',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Groups',
        sidebar: 'Groups',
        url: 'admin_console/user_management/groups',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Mattermost Teams',
        sidebar: 'Teams',
        url: 'admin_console/user_management/teams',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Mattermost Channels',
        team_header: 'Channels',
        sidebar: 'Channels',
        url: 'admin_console/user_management/channels',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Permission Schemes',
        sidebar: 'Permissions',
        url: 'admin_console/user_management/permissions',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Delegated Granular Administration',
        sidebar: 'Delegated Granular Administration',
        url: 'admin_console/user_management/system_roles',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Web Server',
        sidebar: 'Web Server',
        url: 'admin_console/environment/web_server',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Database',
        sidebar: 'Database',
        url: 'admin_console/environment/database',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'Search',
        sidebar: 'Search',
        url: 'admin_console/environment/elasticsearch',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'File Storage',
        sidebar: 'File Storage',
        url: 'admin_console/environment/file_storage',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'Image Proxy',
        sidebar: 'Image Proxy',
        url: 'admin_console/environment/image_proxy',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'SMTP',
        sidebar: 'SMTP',
        url: 'admin_console/environment/smtp',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'Push Notification Server',
        sidebar: 'Push Notification Server',
        url: 'admin_console/environment/push_notification_server',
    },
    {
        type: ['enterprise'],
        section: 'Environment',
        header: 'High Availability',
        sidebar: 'High Availability',
        url: 'admin_console/environment/high_availability',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'Rate Limiting',
        sidebar: 'Rate Limiting',
        url: 'admin_console/environment/rate_limiting',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'Logging',
        sidebar: 'Logging',
        url: 'admin_console/environment/logging',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'Session Lengths',
        sidebar: 'Session Lengths',
        url: 'admin_console/environment/session_lengths',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'Performance Monitoring',
        sidebar: 'Performance Monitoring',
        url: 'admin_console/environment/performance_monitoring',
    },
    {
        type: ['team', 'enterprise'],
        section: 'Environment',
        header: 'Developer Settings',
        sidebar: 'Developer',
        url: 'admin_console/environment/developer',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Customization',
        sidebar: 'Customization',
        url: 'admin_console/site_config/customization',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Localization',
        sidebar: 'Localization',
        url: 'admin_console/site_config/localization',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Users and Teams',
        sidebar: 'Users and Teams',
        url: 'admin_console/site_config/users_and_teams',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Notifications',
        sidebar: 'Notifications',
        url: 'admin_console/environment/notifications',
    },
    {
        type: ['team', 'enterprise'],
        header: 'System-wide Notifications',
        sidebar: 'System-wide Notifications',
        url: 'admin_console/site_config/announcement_banner',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Emoji',
        sidebar: 'Emoji',
        url: 'admin_console/site_config/emoji',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Posts',
        sidebar: 'Posts',
        url: 'admin_console/site_config/posts',
    },
    {
        type: ['team', 'enterprise'],
        header: 'File Sharing and Downloads',
        sidebar: 'File Sharing and Downloads',
        url: 'admin_console/site_config/file_sharing_downloads',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Public Links',
        sidebar: 'Public Links',
        url: 'admin_console/site_config/public_links',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Notices',
        sidebar: 'Notices',
        url: 'admin_console/site_config/notices',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Signup',
        sidebar: 'Signup',
        url: 'admin_console/authentication/signup',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Email',
        sidebar: 'Email',
        url: 'admin_console/authentication/email',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Password',
        sidebar: 'Password',
        url: 'admin_console/authentication/password',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Multi-factor Authentication',
        sidebar: 'MFA',
        url: 'admin_console/authentication/mfa',
    },
    {
        type: ['team', 'enterprise'],
        header: 'AD/LDAP Wizard',
        sidebar: 'AD/LDAP',
        url: 'admin_console/authentication/ldap',
    },
    {
        type: ['team', 'enterprise'],
        header: 'SAML 2.0',
        sidebar: 'SAML 2.0',
        url: 'admin_console/authentication/saml',
    },
    {
        type: ['team'],
        header: 'GitLab',
        sidebar: 'GitLab',
        url: 'admin_console/authentication/gitlab',
    },
    {
        type: ['team', 'enterprise'],
        header: 'OpenID Connect',
        sidebar: 'OpenID Connect',
        url: 'admin_console/authentication/openid',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Guest Access',
        sidebar: 'Guest Access',
        url: 'admin_console/authentication/guest_access',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Plugin Management',
        sidebar: 'Plugin Management',
        url: 'admin_console/plugins/plugin_management',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Integration Management',
        sidebar: 'Integration Management',
        url: 'admin_console/integrations/integration_management',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Bot Accounts',
        sidebar: 'Bot Accounts',
        url: 'admin_console/integrations/bot_accounts',
    },
    {
        type: ['team', 'enterprise'],
        header: 'GIF',
        sidebar: 'GIF',
        url: 'admin_console/integrations/gif',
    },
    {
        type: ['team', 'enterprise'],
        header: 'CORS',
        sidebar: 'CORS',
        url: 'admin_console/integrations/cors',
    },
    {
        type: ['enterprise'],
        header: 'Data Retention Policies',
        sidebar: 'Data Retention Policies',
        url: 'admin_console/compliance/data_retention_settings',
    },
    {
        type: ['team'],
        header: 'Data Retention Policy',
        sidebar: 'Data Retention Policy',
        url: 'admin_console/compliance/data_retention',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Compliance Export',
        sidebar: 'Compliance Export',
        url: 'admin_console/compliance/export',
    },
    {
        type: ['enterprise'],
        header: 'Compliance Monitoring',
        sidebar: 'Compliance Monitoring',
        url: 'admin_console/compliance/monitoring',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Custom Terms of Service',
        sidebar: 'Custom Terms of Service',
        url: 'admin_console/compliance/custom_terms_of_service',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Experimental Features',
        sidebar: 'Features',
        url: 'admin_console/experimental/features',
    },
    {
        type: ['team', 'enterprise'],
        header: 'Feature Flags',
        sidebar: 'Feature Flags',
        url: 'admin_console/experimental/feature_flags',
    },
];

export function urlPattern(url: string) {
    return new RegExp(escapeRegExp(url));
}

/** Clicks the sidebar link of the case and verifies the page and its header. */
export async function verifyCanNavigate(systemConsolePage: SystemConsolePage, testCase: NavigationCase) {
    const {sidebar} = systemConsolePage;

    // # Click the link on the sidebar
    await expect(sidebar.container).toBeVisible();
    const link = sidebar.link(testCase.sidebar);
    await link.scrollIntoViewIfNeeded();
    await expect(link).toBeVisible();
    await link.click();

    // * Verify it redirects to the URL and matches the header
    await expect(systemConsolePage.page).toHaveURL(urlPattern(testCase.url));
    const header = systemConsolePage.sectionHeader(testCase.headerSelector);
    await expect(header).toBeVisible();
    if (testCase.headerContains) {
        await expect(header).toContainText(testCase.header);
    } else {
        await expect(header).toHaveText(testCase.header);
    }
}

/** Verifies the link is hidden from the sidebar and that visiting its URL redirects to `redirectUrl`. */
export async function verifyCannotNavigate(
    systemConsolePage: SystemConsolePage,
    testCase: NavigationCase,
    redirectUrl: string,
) {
    // * Verify the link is not in the sidebar
    await expect(systemConsolePage.sidebar.container).toBeVisible();
    await expect(systemConsolePage.sidebar.link(testCase.sidebar)).toHaveCount(0);

    // # Visit the URL directly
    await systemConsolePage.gotoPath(testCase.url);

    // * Verify it redirects to the expected page
    await expect(systemConsolePage.page).toHaveURL(urlPattern(redirectUrl));
}
