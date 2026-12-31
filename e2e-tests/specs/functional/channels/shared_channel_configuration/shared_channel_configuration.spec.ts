// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    expect,
    getRandomId,
    hasCustomPermissionsSchemesLicense,
    hasSharedChannelsLicense,
    test,
} from '@mattermost/playwright-lib';

test.describe('Shared channel configuration', () => {
    // Restore roles changed by these tests.
    test.afterEach(async ({pw}) => {
        await pw.resetRoles();
    });

    test('Section visible when all conditions are met', async ({pw}) => {
        const {adminUser, adminClient, team} = await pw.initSetup();

        const license = await adminClient.getClientLicenseOld();
        test.skip(!hasSharedChannelsLicense(license), 'Skipping test - server does not have Shared Channels license');

        await adminClient.patchConfig({
            ConnectedWorkspacesSettings: {
                EnableSharedChannels: true,
                EnableRemoteClusterService: true,
            },
        });

        const channelName = `shared-config-01-${getRandomId()}`;
        await adminClient.createChannel({
            team_id: team.id,
            name: channelName,
            display_name: 'Shared Config Test',
            type: 'O',
        });

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channelName);
        await channelsPage.toBeVisible();

        // Re-apply guard: a concurrent initSetup() may have reset ConnectedWorkspacesSettings
        // between the initial patchConfig call and this browser action.
        await adminClient.patchConfig({
            ConnectedWorkspacesSettings: {
                EnableSharedChannels: true,
                EnableRemoteClusterService: true,
            },
        });
        await pw.waitUntil(async () => {
            const cfg = await adminClient.getConfig();
            return cfg.ConnectedWorkspacesSettings?.EnableSharedChannels === true;
        });

        const channelSettingsModal = await channelsPage.openChannelSettings();
        const configurationTab = await channelSettingsModal.openConfigurationTab();

        await expect
            .poll(
                async () => {
                    await adminClient.patchConfig({
                        ConnectedWorkspacesSettings: {
                            EnableSharedChannels: true,
                            EnableRemoteClusterService: true,
                        },
                    });
                    return configurationTab.shareWithConnectedWorkspacesSection.isVisible();
                },
                {timeout: 60000, intervals: [500, 1500, 3000]},
            )
            .toBe(true);
        await expect(configurationTab.shareWithWorkspacesToggle).toBeVisible();
        await channelSettingsModal.close();
    });

    test('Section hidden when shared channels feature is disabled', async ({pw}) => {
        const {adminUser, adminClient, team} = await pw.initSetup();

        const license = await adminClient.getClientLicenseOld();
        test.skip(!hasSharedChannelsLicense(license), 'Skipping test - server does not have Shared Channels license');

        await adminClient.patchConfig({
            ConnectedWorkspacesSettings: {
                EnableSharedChannels: false,
            },
        });

        const channelName = `shared-config-02-${getRandomId()}`;
        await adminClient.createChannel({
            team_id: team.id,
            name: channelName,
            display_name: 'Shared Config Disabled',
            type: 'O',
        });

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channelName);
        await channelsPage.toBeVisible();

        const channelSettingsModal = await channelsPage.openChannelSettings();
        const configurationTab = await channelSettingsModal.openConfigurationTab();

        await expect(configurationTab.shareWithConnectedWorkspacesSection).not.toBeVisible();
        await channelSettingsModal.close();
    });

    test('Section when no connected workspace exists', async ({pw}) => {
        const {adminUser, adminClient, team} = await pw.initSetup();

        const license = await adminClient.getClientLicenseOld();
        test.skip(!hasSharedChannelsLicense(license), 'Skipping test - server does not have Shared Channels license');

        await adminClient.patchConfig({
            ConnectedWorkspacesSettings: {
                EnableSharedChannels: true,
                EnableRemoteClusterService: true,
            },
        });

        // Each CI shard gets a fresh server — there are no pre-existing remote clusters.
        // Calling deleteAllRemoteClusters() was deleting an implicit "self" cluster entry
        // that is created when EnableRemoteClusterService is enabled, which caused the
        // "Share with connected workspaces" section to disappear.  Skip the deletion.

        const channelName = `shared-config-03-${getRandomId()}`;
        await adminClient.createChannel({
            team_id: team.id,
            name: channelName,
            display_name: 'No Workspaces Test',
            type: 'O',
        });

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channelName);
        await channelsPage.toBeVisible();

        const channelSettingsModal = await channelsPage.openChannelSettings();
        const configurationTab = await channelSettingsModal.openConfigurationTab();

        await expect
            .poll(
                async () => {
                    await adminClient.patchConfig({
                        ConnectedWorkspacesSettings: {
                            EnableSharedChannels: true,
                            EnableRemoteClusterService: true,
                        },
                    });
                    return configurationTab.shareWithConnectedWorkspacesSection.isVisible();
                },
                {timeout: 60000, intervals: [2000, 4000]},
            )
            .toBe(true);

        await expect(configurationTab.shareWithWorkspacesToggle).toBeVisible();
        // When sharing is disabled and no workspaces are configured, the toggle is simply off.
        await expect(configurationTab.shareWithWorkspacesToggle).not.toBeChecked();
        await channelSettingsModal.close();
    });

    test('Section hidden for users without Shared channel manager role', async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();

        const license = await adminClient.getClientLicenseOld();
        test.skip(!hasSharedChannelsLicense(license), 'Skipping test - server does not have Shared Channels license');

        await adminClient.patchConfig({
            ConnectedWorkspacesSettings: {
                EnableSharedChannels: true,
                EnableRemoteClusterService: true,
            },
        });

        const roles = await adminClient.getRolesByNames(['system_user', 'channel_user']);
        const systemRole = roles.find((r: {name: string}) => r.name === 'system_user');
        const channelRole = roles.find((r: {name: string}) => r.name === 'channel_user');
        if (!systemRole || !channelRole) {
            throw new Error('Could not find system_user or channel_user role');
        }
        const systemPermissions = (systemRole.permissions as string[]).filter((p) => p !== 'manage_shared_channels');
        await adminClient.patchRole(systemRole.id, {permissions: systemPermissions});
        const channelPermissions = [
            ...new Set([...(channelRole.permissions as string[]), 'manage_public_channel_banner']),
        ];
        await adminClient.patchRole(channelRole.id, {permissions: channelPermissions});

        const channelName = `shared-config-04-${getRandomId()}`;
        const channel = await adminClient.createChannel({
            team_id: team.id,
            name: channelName,
            display_name: 'No Manager Role Test',
            type: 'O',
        });
        await adminClient.addToChannel(user.id, channel.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channelName);
        await channelsPage.toBeVisible();

        const channelSettingsModal = await channelsPage.openChannelSettings();
        const configurationTab = await channelSettingsModal.openConfigurationTab();

        await expect(configurationTab.shareWithConnectedWorkspacesSection).not.toBeVisible();
        await channelSettingsModal.close();
    });

    test('UI updates after permission change', async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();

        const license = await adminClient.getClientLicenseOld();
        test.skip(!hasSharedChannelsLicense(license), 'Skipping test - server does not have Shared Channels license');

        await adminClient.patchConfig({
            ConnectedWorkspacesSettings: {
                EnableSharedChannels: true,
                EnableRemoteClusterService: true,
            },
        });

        // Grant manage_shared_channels on both system_user (server-level check) and
        // channel_user (channel-level check) — the UI may check either depending on context.
        const roles = await adminClient.getRolesByNames(['system_user', 'channel_user']);
        const systemRole = roles.find((r: {name: string}) => r.name === 'system_user')!;
        const channelRole = roles.find((r: {name: string}) => r.name === 'channel_user')!;
        const withPermission = [...new Set([...(systemRole.permissions as string[]), 'manage_shared_channels'])];
        await adminClient.patchRole(systemRole.id, {permissions: withPermission});
        const channelWithPermission = [
            ...new Set([...(channelRole.permissions as string[]), 'manage_shared_channels']),
        ];
        await adminClient.patchRole(channelRole.id, {permissions: channelWithPermission});

        const channelName = `shared-config-10-${getRandomId()}`;
        const channel = await adminClient.createChannel({
            team_id: team.id,
            name: channelName,
            display_name: 'Permission Change Test',
            type: 'O',
        });
        await adminClient.addToChannel(user.id, channel.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channelName);
        await channelsPage.toBeVisible();

        // Re-apply guard: a concurrent initSetup() may have reset ConnectedWorkspacesSettings
        // between the initial patchConfig call and this browser action.
        await adminClient.patchConfig({
            ConnectedWorkspacesSettings: {
                EnableSharedChannels: true,
                EnableRemoteClusterService: true,
            },
        });
        await pw.waitUntil(async () => {
            const cfg = await adminClient.getConfig();
            return cfg.ConnectedWorkspacesSettings?.EnableSharedChannels === true;
        });

        let channelSettingsModal = await channelsPage.openChannelSettings();
        let configurationTab = await channelSettingsModal.openConfigurationTab();
        await expect
            .poll(
                async () => {
                    await adminClient.patchConfig({
                        ConnectedWorkspacesSettings: {
                            EnableSharedChannels: true,
                            EnableRemoteClusterService: true,
                        },
                    });
                    return configurationTab.shareWithConnectedWorkspacesSection.isVisible();
                },
                {timeout: 60000, intervals: [2000, 4000]},
            )
            .toBe(true);
        await channelSettingsModal.close();

        const withoutPermission = (systemRole.permissions as string[]).filter((p) => p !== 'manage_shared_channels');
        await adminClient.patchRole(systemRole.id, {permissions: withoutPermission});
        const channelWithoutPermission = (channelRole.permissions as string[]).filter(
            (p) => p !== 'manage_shared_channels',
        );
        await adminClient.patchRole(channelRole.id, {permissions: channelWithoutPermission});

        await channelsPage.page.reload();
        await channelsPage.toBeVisible();
        channelSettingsModal = await channelsPage.openChannelSettings();
        configurationTab = await channelSettingsModal.openConfigurationTab();
        await expect
            .poll(async () => !(await configurationTab.shareWithConnectedWorkspacesSection.isVisible()), {
                timeout: 45000,
                intervals: [1000, 2000, 3000],
            })
            .toBe(true);
        await channelSettingsModal.close();
    });

    test('User with manage shared channels but not manage channel properties: opens settings on Configuration tab, Info tab not visible', async ({
        pw,
    }) => {
        const {adminClient, team} = await pw.initSetup();

        const license = await adminClient.getClientLicenseOld();
        test.skip(
            !hasSharedChannelsLicense(license) || !hasCustomPermissionsSchemesLicense(license),
            'Skipping test - server does not have Shared Channels license or Custom Permission Schemes',
        );

        await adminClient.patchConfig({
            ConnectedWorkspacesSettings: {
                EnableSharedChannels: true,
                EnableRemoteClusterService: true,
            },
        });

        const roles = await adminClient.getRolesByNames(['channel_user']);
        const channelRole = roles[0];
        const withoutManageChannelProperties = (channelRole.permissions as string[]).filter(
            (p) => p !== 'manage_public_channel_properties',
        );

        const randomUser = await pw.random.user();
        const sharedChannelUser = await adminClient.createUser(randomUser, '', '');
        sharedChannelUser.password = randomUser.password;
        await adminClient.addToTeam(team.id, sharedChannelUser.id);
        await adminClient.updateUserRoles(sharedChannelUser.id, 'system_user system_shared_channel_manager');

        const channelName = `shared-config-permissions-${getRandomId()}`;
        const channel = await adminClient.createChannel({
            team_id: team.id,
            name: channelName,
            display_name: 'Shared Channels Only Test',
            type: 'O',
        });
        await adminClient.addToChannel(sharedChannelUser.id, channel.id);

        // Strip the permission after setup; afterEach restores it.
        await adminClient.patchRole(channelRole.id, {permissions: withoutManageChannelProperties});

        const {channelsPage} = await pw.testBrowser.login(sharedChannelUser);
        await channelsPage.goto(team.name, channelName);
        await channelsPage.toBeVisible();

        // Re-apply guard: a concurrent initSetup() may have reset ConnectedWorkspacesSettings
        // between the initial patchConfig call and this browser action.
        await adminClient.patchConfig({
            ConnectedWorkspacesSettings: {
                EnableSharedChannels: true,
                EnableRemoteClusterService: true,
            },
        });
        await pw.waitUntil(async () => {
            const cfg = await adminClient.getConfig();
            return cfg.ConnectedWorkspacesSettings?.EnableSharedChannels === true;
        });

        const channelSettingsModal = await channelsPage.openChannelSettings();
        await channelSettingsModal.toBeVisible();

        await expect(channelSettingsModal.configurationTab).toBeVisible();
        await expect(channelSettingsModal.infoTab).toHaveCount(0);
        await expect(channelSettingsModal.configurationSettings.container).toBeVisible();
        await expect(channelSettingsModal.configurationSettings.shareWithConnectedWorkspacesSection).toBeVisible();

        await channelSettingsModal.close();
    });
});
