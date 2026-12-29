// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {escapeRegExp, expect, test} from '@mattermost/playwright-lib';

type NavigationCase = {id: number; canNavigate: boolean; sidebar: string; title: string; path: string};

// Every System Console sidebar link, and whether Team Edition (no license) shows it.
const navigationCases: NavigationCase[] = [
    {
        id: 1,
        canNavigate: true,
        sidebar: 'Edition and License',
        title: 'Edition and License',
        path: '/admin_console/about/license',
    },
    {
        id: 2,
        canNavigate: false,
        sidebar: 'Subscription',
        title: 'Subscription',
        path: '/admin_console/billing/subscription',
    },
    {
        id: 3,
        canNavigate: false,
        sidebar: 'Company Information',
        title: 'Company Information',
        path: '/admin_console/billing/company_info',
    },
    {
        id: 4,
        canNavigate: true,
        sidebar: 'System Statistics',
        title: 'System Statistics',
        path: '/admin_console/reporting/system_analytics',
    },
    {
        id: 5,
        canNavigate: true,
        sidebar: 'Team Statistics',
        title: 'Team Statistics',
        path: '/admin_console/reporting/team_statistics',
    },
    {
        id: 6,
        canNavigate: true,
        sidebar: 'Server Logs',
        title: 'Server Logs',
        path: '/admin_console/reporting/server_logs',
    },
    {
        id: 7,
        canNavigate: true,
        sidebar: 'Users',
        title: 'Mattermost Users',
        path: '/admin_console/user_management/users',
    },
    {id: 8, canNavigate: true, sidebar: 'Groups', title: 'Groups', path: '/admin_console/user_management/groups'},
    {
        id: 9,
        canNavigate: true,
        sidebar: 'Teams',
        title: 'Mattermost Teams',
        path: '/admin_console/user_management/teams',
    },
    {
        id: 10,
        canNavigate: true,
        sidebar: 'Channels',
        title: 'Channels',
        path: '/admin_console/user_management/channels',
    },
    {
        id: 11,
        canNavigate: true,
        sidebar: 'Permissions',
        title: 'Permission Schemes',
        path: '/admin_console/user_management/permissions',
    },
    {
        id: 12,
        canNavigate: true,
        sidebar: 'Delegated Granular Administration',
        title: 'Delegated Granular Administration',
        path: '/admin_console/user_management/system_roles',
    },
    {
        id: 13,
        canNavigate: true,
        sidebar: 'Web Server',
        title: 'Web Server',
        path: '/admin_console/environment/web_server',
    },
    {id: 14, canNavigate: true, sidebar: 'Database', title: 'Database', path: '/admin_console/environment/database'},
    {id: 15, canNavigate: true, sidebar: 'Search', title: 'Search', path: '/admin_console/environment/elasticsearch'},
    {
        id: 16,
        canNavigate: true,
        sidebar: 'File Storage',
        title: 'File Storage',
        path: '/admin_console/environment/file_storage',
    },
    {
        id: 17,
        canNavigate: true,
        sidebar: 'Image Proxy',
        title: 'Image Proxy',
        path: '/admin_console/environment/image_proxy',
    },
    {id: 18, canNavigate: true, sidebar: 'SMTP', title: 'SMTP', path: '/admin_console/environment/smtp'},
    {
        id: 19,
        canNavigate: true,
        sidebar: 'Push Notification Server',
        title: 'Push Notification Server',
        path: '/admin_console/environment/push_notification_server',
    },
    {
        id: 20,
        canNavigate: false,
        sidebar: 'High Availability',
        title: 'High Availability',
        path: '/admin_console/environment/high_availability',
    },
    {
        id: 21,
        canNavigate: true,
        sidebar: 'Rate Limiting',
        title: 'Rate Limiting',
        path: '/admin_console/environment/rate_limiting',
    },
    {id: 22, canNavigate: true, sidebar: 'Logging', title: 'Logging', path: '/admin_console/environment/logging'},
    {
        id: 23,
        canNavigate: true,
        sidebar: 'Session Lengths',
        title: 'Session Lengths',
        path: '/admin_console/environment/session_lengths',
    },
    {
        id: 24,
        canNavigate: true,
        sidebar: 'Performance Monitoring',
        title: 'Performance Monitoring',
        path: '/admin_console/environment/performance_monitoring',
    },
    {
        id: 25,
        canNavigate: true,
        sidebar: 'Developer',
        title: 'Developer Settings',
        path: '/admin_console/environment/developer',
    },
    {
        id: 26,
        canNavigate: true,
        sidebar: 'Customization',
        title: 'Customization',
        path: '/admin_console/site_config/customization',
    },
    {
        id: 27,
        canNavigate: true,
        sidebar: 'Localization',
        title: 'Localization',
        path: '/admin_console/site_config/localization',
    },
    {
        id: 28,
        canNavigate: true,
        sidebar: 'Users and Teams',
        title: 'Users and Teams',
        path: '/admin_console/site_config/users_and_teams',
    },
    {
        id: 29,
        canNavigate: true,
        sidebar: 'Notifications',
        title: 'Notifications',
        path: '/admin_console/environment/notifications',
    },
    {
        id: 30,
        canNavigate: true,
        sidebar: 'System-wide Notifications',
        title: 'System-wide Notifications',
        path: '/admin_console/site_config/announcement_banner',
    },
    {id: 31, canNavigate: true, sidebar: 'Emoji', title: 'Emoji', path: '/admin_console/site_config/emoji'},
    {id: 32, canNavigate: true, sidebar: 'Posts', title: 'Posts', path: '/admin_console/site_config/posts'},
    {
        id: 33,
        canNavigate: true,
        sidebar: 'File Sharing and Downloads',
        title: 'File Sharing and Downloads',
        path: '/admin_console/site_config/file_sharing_downloads',
    },
    {
        id: 34,
        canNavigate: true,
        sidebar: 'Public Links',
        title: 'Public Links',
        path: '/admin_console/site_config/public_links',
    },
    {id: 35, canNavigate: true, sidebar: 'Notices', title: 'Notices', path: '/admin_console/site_config/notices'},
    {id: 36, canNavigate: true, sidebar: 'Signup', title: 'Signup', path: '/admin_console/authentication/signup'},
    {id: 37, canNavigate: true, sidebar: 'Email', title: 'Email', path: '/admin_console/authentication/email'},
    {id: 38, canNavigate: true, sidebar: 'Password', title: 'Password', path: '/admin_console/authentication/password'},
    {
        id: 39,
        canNavigate: true,
        sidebar: 'MFA',
        title: 'Multi-factor Authentication',
        path: '/admin_console/authentication/mfa',
    },
    {
        id: 40,
        canNavigate: true,
        sidebar: 'AD/LDAP',
        title: 'AD/LDAP',
        path: '/admin_console/authentication/ldap',
    },
    {id: 41, canNavigate: true, sidebar: 'SAML 2.0', title: 'SAML 2.0', path: '/admin_console/authentication/saml'},
    {id: 42, canNavigate: true, sidebar: 'GitLab', title: 'GitLab', path: '/admin_console/authentication/gitlab'},
    {
        id: 43,
        canNavigate: true,
        sidebar: 'OpenID Connect',
        title: 'OpenID Connect',
        path: '/admin_console/authentication/openid',
    },
    {
        id: 44,
        canNavigate: true,
        sidebar: 'Guest Access',
        title: 'Guest Access',
        path: '/admin_console/authentication/guest_access',
    },
    {
        id: 45,
        canNavigate: true,
        sidebar: 'Plugin Management',
        title: 'Plugin Management',
        path: '/admin_console/plugins/plugin_management',
    },
    {
        id: 46,
        canNavigate: true,
        sidebar: 'Integration Management',
        title: 'Integration Management',
        path: '/admin_console/integrations/integration_management',
    },
    {
        id: 47,
        canNavigate: true,
        sidebar: 'Bot Accounts',
        title: 'Bot Accounts',
        path: '/admin_console/integrations/bot_accounts',
    },
    {id: 48, canNavigate: true, sidebar: 'GIF', title: 'GIF', path: '/admin_console/integrations/gif'},
    {id: 49, canNavigate: true, sidebar: 'CORS', title: 'CORS', path: '/admin_console/integrations/cors'},
    {
        id: 50,
        canNavigate: false,
        sidebar: 'Data Retention Policies',
        title: 'Data Retention Policies',
        path: '/admin_console/compliance/data_retention_settings',
    },
    {
        id: 51,
        canNavigate: true,
        sidebar: 'Data Retention Policy',
        title: 'Data Retention Policy',
        path: '/admin_console/compliance/data_retention',
    },
    {
        id: 52,
        canNavigate: true,
        sidebar: 'Compliance Export',
        title: 'Compliance Export',
        path: '/admin_console/compliance/export',
    },
    {
        id: 53,
        canNavigate: false,
        sidebar: 'Compliance Monitoring',
        title: 'Compliance Monitoring',
        path: '/admin_console/compliance/monitoring',
    },
    {
        id: 54,
        canNavigate: true,
        sidebar: 'Custom Terms of Service',
        title: 'Custom Terms of Service',
        path: '/admin_console/compliance/custom_terms_of_service',
    },
    {
        id: 55,
        canNavigate: true,
        sidebar: 'Features',
        title: 'Experimental Features',
        path: '/admin_console/experimental/features',
    },
    {
        id: 56,
        canNavigate: true,
        sidebar: 'Feature Flags',
        title: 'Feature Flags',
        path: '/admin_console/experimental/feature_flags',
    },
];

test.describe('System Console - Team Edition sidebar navigation', () => {
    for (const testCase of navigationCases) {
        const verb = testCase.canNavigate ? 'can' : 'cannot';

        /**
         * @objective Verify the System Console sidebar link is shown and navigable in Team Edition when
         * the page is available there, and is hidden and redirected to Edition and License when it is not
         */
        test(
            `MM-T4263_${testCase.id} ${verb} navigate to ${testCase.title}`,
            {tag: ['@system_console', '@te_only']},
            async ({pw}) => {
                await pw.requireUnlicensedServer();
                const {adminUser} = await pw.initSetup();

                // # Go to the System Console landing page
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                await systemConsolePage.gotoEditionAndLicense();
                await systemConsolePage.toBeVisible();

                // * Verify the Edition and License page is shown
                await expect(systemConsolePage.page).toHaveURL(/\/admin_console\/about\/license/);
                await expect(systemConsolePage.header.title).toHaveText('Edition and License');

                // # Match the whole link name; an unlicensed server adds a lock icon glyph after gated links
                const link = systemConsolePage.sidebar.container.getByRole('link', {
                    name: new RegExp(`^${escapeRegExp(testCase.sidebar)}\\s*\\p{Co}?$`, 'u'),
                });

                if (testCase.canNavigate) {
                    // # Click the link on the sidebar
                    await link.scrollIntoViewIfNeeded();
                    await link.click();

                    // * Verify it redirects to the URL and the header matches
                    await expect(systemConsolePage.page).toHaveURL(new RegExp(testCase.path));
                    await expect(systemConsolePage.header.title).toContainText(testCase.title);
                } else {
                    // * Verify the link does not exist in the sidebar
                    await expect(link).toHaveCount(0);

                    // # Visit the URL directly
                    await systemConsolePage.page.goto(testCase.path);

                    // * Verify it redirects to Edition and License
                    await expect(systemConsolePage.page).toHaveURL(/\/admin_console\/about\/license/);
                }
            },
        );
    }
});
